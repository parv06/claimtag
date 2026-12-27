package hook

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// An AI tool keeps a session in a file, one JSON object per line, and sends
// the whole conversation with every request. Some output stands in it as it
// came, because no hook is given it to change:
//
//   - in Claude Code, the output of a call that failed. The turn is ended
//     before it is sent (see batch), and the next prompt would send it;
//   - in Claude Code and Codex, the output of a command that the user typed
//     with "!". No hook is told of it at all. Codex keeps it until the next
//     prompt, and so does Claude Code with the setting NoShellReply.
//
// So the file is looked at before a prompt goes out. Neither tool promises
// that the form of its file stays as it is: packaging/test-agents.sh tries it
// with the program that is installed.

// Session gives what stands in a session as it came.
type Session struct {
	// Unmasked returns it as calls with their output. The name of the tool
	// in each says for a person what it was.
	Unmasked func() []Event
	// Back tells the user how to get rid of it.
	Back string
	// Given returns what the model has been given in a turn, for a tool that
	// passes some of it by the hooks: see passed.go.
	Given func() []Event
	// Quiet keeps the tool from sending the session, or the ones before it, to
	// a model later on: see gemini.go.
	Quiet func(held Decision, v Vault, p Policy)
}

const (
	maxTranscript = 256 << 20 // of a longer file, the end is read
	maxUnmasked   = 2000      // the last ones are looked at
	settle        = 300 * time.Millisecond
)

// NoShellReply is the setting of Claude Code that, set to false, keeps the
// output of a command typed with "!" until the next prompt.
const NoShellReply = "respondToBashCommands"

// A step back is written to the file of Claude Code with the next entry alone.
const claudeBack = "Start a new session with /clear; or go back to a point before it with /rewind and then type ! true, so that the step back is written down. If it was no secret, leave Claude Code and go on with CLAIMTAG_HIDE_UNKNOWN=off claude --continue."

const codexBack = "Start a new session with /new; or press Esc twice, choose a prompt from before that command, and go on from there. If it was no secret, leave Codex and go on with CLAIMTAG_HIDE_UNKNOWN=off codex resume --last."

const typedCommand = `a command that you typed with "!"`

func claudeSession(name string) Session {
	if name == "" {
		return Session{}
	}
	return Session{Unmasked: func() []Event { return claudeUnmasked(name) }, Back: claudeBack}
}

func codexSession(name string) Session {
	if name == "" {
		return Session{}
	}
	return Session{Unmasked: func() []Event {
		settled(name)
		all := codexUnmasked(name, -1, 0)
		return all[max(0, len(all)-maxUnmasked):]
	}, Back: codexBack}
}

// settled waits a moment when a file was written just now. A tool writes its
// file a little after the fact, and a prompt that waited for a command to end
// is sent in the same moment.
func settled(name string) {
	if info, err := os.Stat(name); err == nil && time.Since(info.ModTime()) < settle {
		time.Sleep(settle)
	}
}

// eachLine calls f for the lines of a file that hold one of the marks, up to
// the place end (-1 for all of it).
func eachLine(name string, end int64, f func(line []byte), marks ...string) {
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		return
	}
	file, err := os.Open(name)
	if err != nil {
		return
	}
	defer file.Close()
	if end < 0 || end > info.Size() {
		end = info.Size()
	}
	from := max(0, end-maxTranscript)
	if _, err := file.Seek(from, io.SeekStart); err != nil {
		return
	}
	for r := bufio.NewReaderSize(io.LimitReader(file, end-from), 1<<20); ; {
		line, err := r.ReadBytes('\n')
		for _, mark := range marks {
			if bytes.Contains(line, []byte(mark)) {
				f(line)
				break
			}
		}
		if err != nil {
			return
		}
	}
}

// ---- Claude Code

type transcriptLine struct {
	UUID      string `json:"uuid"`
	Parent    string `json:"parentUuid"`
	Sidechain bool   `json:"isSidechain"` // the conversation of a subagent
	Message   struct {
		Content any `json:"content"`
	} `json:"message"`
}

func blocks(l *transcriptLine, f func(b map[string]any)) {
	list, _ := l.Message.Content.([]any)
	for _, item := range list {
		if b, ok := item.(map[string]any); ok {
			f(b)
		}
	}
}

func claudeUnmasked(name string) []Event {
	settled(name)
	each := func(f func(l *transcriptLine), marks ...string) {
		eachLine(name, -1, func(line []byte) {
			var l transcriptLine
			if json.Unmarshal(line, &l) == nil && !l.Sidechain {
				f(&l)
			}
		}, marks...)
	}

	type found struct {
		call         Event
		uuid, parent string
	}
	var all []found
	byID := map[string]int{}
	typed := ""
	each(func(l *transcriptLine) {
		if text, ok := l.Message.Content.(string); ok {
			if command, ok := strings.CutPrefix(text, "<bash-input>"); ok {
				typed = strings.TrimSuffix(command, "</bash-input>")
			} else if strings.HasPrefix(text, "<bash-stdout>") {
				all = append(all, found{Event{Kind: PostTool, Tool: typedCommand, Command: typed, Output: text}, l.UUID, l.Parent})
			}
			return
		}
		blocks(l, func(b map[string]any) {
			if b["type"] == "tool_result" && b["is_error"] == true {
				id, _ := b["tool_use_id"].(string)
				byID[id] = len(all)
				all = append(all, found{Event{Kind: PostTool, Tool: "a call that failed", Output: b["content"]}, l.UUID, l.Parent})
			}
		})
	}, `"is_error":true`, "<bash-")
	if len(all) == 0 {
		return nil
	}
	// What the calls were: a file's name says how its content is judged.
	if len(byID) > 0 {
		each(func(l *transcriptLine) {
			blocks(l, func(b map[string]any) {
				id, _ := b["id"].(string)
				at, ok := byID[id]
				tool, _ := b["name"].(string)
				if input, isMap := b["input"].(map[string]any); ok && isMap && b["type"] == "tool_use" && tool != "" {
					toolEvent(&all[at].call, tool, input)
					all[at].call.Tool = "a " + tool + " call that failed"
				}
			})
		}, `"tool_use"`)
	}

	// Going back in a session leaves the old lines in the file. What will be
	// sent is what the last line leads back to. The results of calls that ran
	// side by side hang on that line one step off it.
	parents, last := map[string]string{}, ""
	eachLine(name, -1, func(line []byte) { // all of them, so nothing else in them is read
		var l struct {
			UUID      string `json:"uuid"`
			Parent    string `json:"parentUuid"`
			Sidechain bool   `json:"isSidechain"`
		}
		if json.Unmarshal(line, &l) == nil && !l.Sidechain && l.UUID != "" {
			parents[l.UUID], last = l.Parent, l.UUID
		}
	}, `"uuid":"`)
	sent := map[string]bool{}
	for at := last; at != "" && !sent[at]; at = parents[at] {
		sent[at] = true
	}
	var out []Event
	for _, c := range all[max(0, len(all)-maxUnmasked):] {
		if c.uuid == "" || sent[c.uuid] || sent[c.parent] {
			out = append(out, c.call)
		}
	}
	return out
}

// ---- Codex

type codexLine struct {
	Ordinal int64  `json:"ordinal"`
	Type    string `json:"type"`
	Payload struct {
		codexItem
		Turns   int         `json:"num_turns"`
		History []codexItem `json:"replacement_history"`
		// Base says that the conversation begins in an earlier file: of the
		// session Thread, up to a place in it.
		Base *struct {
			Thread string `json:"thread_id"`
			Before int64  `json:"end_ordinal_exclusive"`
			End    int64  `json:"end_byte_offset"`
		} `json:"history_base"`
	} `json:"payload"`
}

type codexItem struct {
	Type    string `json:"type"`
	Role    string `json:"role"`
	Content []struct {
		Text string `json:"text"`
	} `json:"content"`
}

// codexCall returns the arguments of a call as the model gave them. Codex tells
// its hooks the command alone, and neither the folder it runs in nor anything
// else that the call says of it. The call stands in the file of the session
// before a hook is asked about it, under the same number.
func codexCall(name, id string) map[string]any {
	if name == "" || id == "" || len(id) > 200 {
		return nil
	}
	for try := 0; ; try++ {
		args, more := callIn(name, id, lastPart)
		switch {
		case args != nil:
			return args
		case try < 5: // it is written in the same moment
			time.Sleep(10 * time.Millisecond)
		case more: // a command that ran for long, and much happened since
			args, _ = callIn(name, id, maxCallFile)
			return args
		default:
			return nil // it comes out of a script, and the file has the script alone
		}
	}
}

const (
	lastPart    = 1 << 20 // the call that a hook is asked about is one of the last lines
	maxCallFile = 64 << 20
)

// lastBytes returns the last part of a session's file. more says that the file
// is longer than that.
func lastBytes(name string, size int64) (raw []byte, more bool) {
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil, false
	}
	file, err := os.Open(name)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	from := max(0, info.Size()-size)
	raw = make([]byte, info.Size()-from)
	n, _ := file.ReadAt(raw, from)
	return raw[:n], from > 0
}

// backwards calls f for each line that holds the mark, the last one first,
// until f says that this is enough.
func backwards(raw, mark []byte, f func(line []byte) bool) {
	for {
		at := bytes.LastIndex(raw, mark)
		if at < 0 {
			return
		}
		begin := bytes.LastIndexByte(raw[:at], '\n') + 1
		line := raw[begin:]
		if end := bytes.IndexByte(line, '\n'); end >= 0 {
			line = line[:end]
		}
		if f(line) {
			return
		}
		raw = raw[:begin]
	}
}

// callIn looks for a call in the last bytes of a session's file. more says that
// the file is longer than that.
func callIn(name, id string, size int64) (args map[string]any, more bool) {
	raw, more := lastBytes(name, size)
	backwards(raw, marshal(id), func(line []byte) bool {
		var l struct {
			Payload struct {
				Type      string         `json:"type"`
				Call      string         `json:"call_id"`
				Arguments string         `json:"arguments"`
				Action    map[string]any `json:"action"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &l) == nil && l.Payload.Call == id {
			switch l.Payload.Type {
			case "function_call":
				args = object(l.Payload.Arguments)
			case "local_shell_call":
				if args = l.Payload.Action; args != nil {
					args["workdir"] = args["working_directory"]
				}
			}
		}
		return args != nil
	})
	return args, more
}

const maxCodexFiles = 64 // files that one conversation may be spread over

// codexUnmasked returns the output of the commands that the user typed with
// "!", from the file of a session up to the place end.
func codexUnmasked(name string, end int64, depth int) []Event {
	type found struct {
		call Event
		turn int
	}
	var all []found
	turn := 0
	item := func(it codexItem) {
		if it.Type != "message" || it.Role != "user" {
			return
		}
		own := false
		for _, c := range it.Content {
			rest, ok := strings.CutPrefix(c.Text, "<user_shell_command>")
			if !ok {
				own = own || !strings.HasPrefix(c.Text, "<") // what the tool adds stands in a tag
				continue
			}
			call := Event{Kind: PostTool, Tool: typedCommand, Output: rest}
			if _, command, ok := strings.Cut(rest, "<command>\n"); ok {
				call.Command, _, _ = strings.Cut(command, "\n</command>")
			}
			all = append(all, found{call, turn})
		}
		if own {
			turn++
		}
	}
	eachLine(name, end, func(raw []byte) {
		var l codexLine
		if json.Unmarshal(raw, &l) != nil {
			return
		}
		switch {
		case l.Type == "session_meta" && l.Payload.Base != nil && depth < maxCodexFiles:
			b := l.Payload.Base
			for _, call := range codexUnmasked(codexBase(name, b.Thread, b.Before, b.End), b.End, depth+1) {
				all = append(all, found{call, turn})
			}
		case l.Type == "response_item":
			item(l.Payload.codexItem)
		case l.Type == "compacted":
			all, turn = nil, 0
			for _, it := range l.Payload.History {
				item(it)
			}
		case l.Type == "event_msg" && l.Payload.Type == "thread_rolled_back":
			// Versions that keep one file per session note here how many
			// prompts the user went back.
			turn = max(0, turn-l.Payload.Turns)
			for len(all) > 0 && all[len(all)-1].turn > turn {
				all = all[:len(all)-1]
			}
		}
	}, `"history_base"`, `"role":"user"`, `"type":"compacted"`, `"thread_rolled_back"`)
	var out []Event
	for _, f := range all {
		out = append(out, f.call)
	}
	return out
}

// codexBase returns the file in which the first part of a conversation
// stands: of the files of that session older than name, the newest that has a
// line ending at end and starts before the entry number before.
func codexBase(name, thread string, before, end int64) string {
	if thread == "" || strings.ContainsAny(thread, `*?[\/`) || end <= 0 {
		return ""
	}
	days := filepath.Dir(filepath.Dir(filepath.Dir(filepath.Dir(name)))) // sessions/2026/12/27/rollout-....jsonl
	files, _ := filepath.Glob(filepath.Join(days, "*", "*", "*", "rollout-*"+thread+"*.jsonl"))
	for _, file := range slices.Backward(files) { // the names begin with the time
		if filepath.Base(file) >= filepath.Base(name) || !endsLineAt(file, end) {
			continue
		}
		first := int64(-1)
		if f, err := os.Open(file); err == nil {
			line, _ := bufio.NewReader(io.LimitReader(f, 16<<20)).ReadBytes('\n')
			f.Close()
			var l codexLine
			if json.Unmarshal(line, &l) == nil {
				first = l.Ordinal
			}
		}
		if first >= 0 && first < before {
			return file
		}
	}
	return ""
}

func endsLineAt(name string, end int64) bool {
	f, err := os.Open(name)
	if err != nil {
		return false
	}
	defer f.Close()
	b := make([]byte, 1)
	_, err = f.ReadAt(b, end-1)
	return err == nil && b[0] == '\n'
}
