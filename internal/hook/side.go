package hook

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// An AI tool makes some requests beside the conversation: a side chat, a recap,
// a name for the session. They carry what stands in the session, with the
// output that no hook could mask (see transcript.go), and most of them ask no
// hook. This file does what can be done from here:
//
//   - A side chat of Codex (/side) does ask the hook for prompts. It begins as
//     a copy of the session that it was opened from and keeps no file, so the
//     hook is given no file to look at. The file of that session is looked for
//     instead: see codexParents.
//   - The other commands are named to the user where they would send a secret:
//     when a prompt is refused for what stands in the session, and when a
//     session that holds such output is taken up again.
//   - Claude Code shows each of these requests to a module, and the one of
//     claimtag takes the secrets out of them. A hook is not told whether that
//     module runs, so the texts here do not promise it.
//
// Seen with Claude Code 2.1.358 and Codex 0.164.0. "claimtag run --gate" looks
// at each of these requests itself.

const (
	// What sends the session and asks no hook.
	claudeUnasked = "/rename without a name, /recap, /btw and /subtask"
	claudeUntil   = " Until then, " + claudeUnasked + " may send it too: none of them asks a hook, and only claimtag's module can take it out there. 'claimtag doctor' says whether that runs."
	codexUntil    = " Until then, /goal would send it too: Codex starts to work on a goal without asking a hook."

	// Codex makes its recaps out of what stands in its window, and a prompt that
	// was refused stands there like any other. For a recap it switches the hooks
	// off, which it cannot do with the hooks for the whole machine.
	codexStays = " Codex keeps the text of this prompt in its window and makes its recaps of what stands there. The hooks for the whole machine stop such a recap. With other hooks /recap sends the text, and so does the recap that Codex makes by itself after half an hour, unless auto_recap is off. Go on in a new session: /new."

	codexSideNote = "claimtag: a side chat keeps no file. What stands in the main chat is looked at before each prompt here, but what a command prints that you type with ! in this chat is seen by nobody, and the next prompt sends it. Type such a command in the main chat. Codex also tells its hooks neither the folder that a command runs in here nor whether it gets a terminal."

	codexSideBack = "This chat keeps no file. If it is a side chat, it has taken along what stands in the main chat, so claimtag looked at the sessions that were last used in this folder. Go back to the main chat, and start a new session there with /new; or press Esc twice there, choose a prompt from before that command, and go on from there. If it is no side chat, let Codex keep a file for it, and claimtag looks at that one alone. If it was no secret, leave Codex and go on with CLAIMTAG_HIDE_UNKNOWN=off codex resume --last."
)

// stays adds to the refusal of a prompt what becomes of its text.
func (ev Event) stays(d Decision) Decision {
	d.Reason += ev.Stays
	return d
}

// takenUp says at the start of a session what stands in it already and no hook
// could mask. The next prompt will be refused because of it. What asks no hook
// would send it before that.
func takenUp(ev Event, v Vault, p Policy) string {
	if ev.Session.Unmasked == nil || ev.Unasked == "" {
		return ""
	}
	tools, d := leftover(Event{Cwd: ev.Cwd, Calls: ev.Session.Unmasked()}, v, p)
	if len(tools) == 0 {
		return ""
	}
	v.Note("session-start", "error", "output in this session that no hook could mask held "+batchLog(d))
	return fmt.Sprintf("claimtag: the output of %s stands in this session as it came, and it holds %s. Your next prompt will be stopped because of it. %s may send it: none of them asks a hook, and only claimtag's module can take it out there. 'claimtag doctor' says whether that runs. %s", tools[0], d.what(), ev.Unasked, ev.Session.Back)
}

// ---- Codex

// codexHeld gives what stands in a session of Codex as it came.
func codexHeld(c claudeEvent, hint Hint) Session {
	if c.Transcript != "" {
		s := codexSession(c.Transcript)
		s.Back += codexUntil
		return s
	}
	// "codex exec" has no side chats. It keeps no file either with --ephemeral.
	if hint.StartedAs != nil {
		if words := hint.StartedAs("codex"); len(words) > 1 && (words[1] == "exec" || words[1] == "e") {
			return Session{}
		}
	}
	home := hint.Getenv("CODEX_HOME")
	if home == "" && hint.Home != "" {
		home = filepath.Join(hint.Home, ".codex")
	}
	if home == "" {
		return Session{}
	}
	return Session{Unmasked: func() []Event {
		var all []Event
		for _, name := range codexParents(filepath.Join(home, "sessions"), c.Cwd) {
			settled(name)
			all = append(all, codexUnmasked(name, -1, 0)...)
		}
		return all[max(0, len(all)-maxUnmasked):]
	}, Back: codexSideBack}
}

// codexTyped returns the output of commands typed with "!" that the model was
// given for the first time in one turn. The hook for prompts keeps such output
// back. It is not asked when a command is typed while the model is at work: the
// output then goes out with the next request of the same turn. Nor is it asked
// about a turn that Codex begins by itself, for a goal.
func codexTyped(name, turn string) (out []Event) {
	var waiting []Event
	mark := marshal(turn)
	eachLine(name, -1, func(line []byte) {
		var l codexLine
		if json.Unmarshal(line, &l) != nil {
			return
		}
		switch is := l.Payload.codexItem; {
		case l.Type != "response_item": // the session was made shorter
			waiting = nil
		case is.Role != "user" && is.Role != "developer" && !strings.HasSuffix(is.Type, "_output"): // the model wrote it
			if bytes.Contains(line, mark) {
				out = append(out, waiting...)
			}
			waiting = nil
		case is.Role == "user":
			waiting = append(waiting, codexTypedIn(is)...)
		}
	}, `"type":"response_item"`, `"type":"compacted"`, `"thread_rolled_back"`)
	return out
}

func codexTypedIn(is codexItem) (out []Event) {
	for _, c := range is.Content {
		rest, ok := strings.CutPrefix(c.Text, "<user_shell_command>")
		if !ok {
			continue
		}
		call := Event{Kind: PostTool, Tool: typedCommand, Output: rest}
		if _, command, ok := strings.Cut(rest, "<command>\n"); ok {
			call.Command, _, _ = strings.Cut(command, "\n</command>")
		}
		out = append(out, call)
	}
	return out
}

const maxSessions = 500 // that are looked at to find the one of a side chat

// codexParents returns the files of the sessions that a chat without a file may
// have been opened from. Codex tells its hooks nothing about that. It is the
// session of this folder that was written last; and where several windows are
// open, it may be one of those before it. One that was last written before the
// next one began does not count: the user had left it, for example with /new.
func codexParents(dir, cwd string) (names []string) {
	type file struct {
		name string
		at   time.Time
	}
	var files []file
	filepath.WalkDir(dir, func(path string, e fs.DirEntry, err error) error {
		if err != nil || !e.Type().IsRegular() || !strings.HasPrefix(e.Name(), "rollout-") || !strings.HasSuffix(path, ".jsonl") {
			return nil
		}
		if info, err := e.Info(); err == nil {
			files = append(files, file{path, info.ModTime()})
		}
		return nil
	})
	slices.SortFunc(files, func(a, b file) int { return b.at.Compare(a.at) })
	var last time.Time // when the latest of the sessions that count began
	for _, f := range files[:min(len(files), maxSessions)] {
		if f.at.Before(last) {
			break
		}
		if began, here := codexBegan(f.name, cwd); here {
			names = append(names, f.name)
			if began.After(last) {
				last = began
			}
		}
	}
	return names
}

// codexBegan says when the file of a session was begun, and whether the session
// works in the folder cwd.
func codexBegan(name, cwd string) (began time.Time, here bool) {
	type entry struct {
		Time    string `json:"timestamp"`
		Payload struct {
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	file, err := os.Open(name)
	if err != nil {
		return began, false
	}
	defer file.Close()
	line, _ := bufio.NewReader(io.LimitReader(file, 16<<20)).ReadBytes('\n')
	var first entry
	if json.Unmarshal(line, &first) != nil {
		return began, false
	}
	began, _ = time.Parse(time.RFC3339, first.Time)
	is := func(dir string) bool {
		return cwd == "" || dir != "" && PathKey(filepath.Clean(dir)) == PathKey(filepath.Clean(cwd))
	}
	if here = is(first.Payload.Cwd); here {
		return began, here
	}
	// It may have been taken up again in another folder.
	raw, _ := lastBytes(name, lastPart)
	backwards(raw, []byte(`"turn_context"`), func(line []byte) bool {
		var turn entry
		if json.Unmarshal(line, &turn) != nil || turn.Payload.Cwd == "" {
			return false
		}
		here = is(turn.Payload.Cwd)
		return true
	})
	return began, here
}
