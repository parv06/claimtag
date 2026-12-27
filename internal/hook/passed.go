package hook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// This file is about what reaches a model without the hook for output being
// asked.
//
// Claude Code can watch a command (its tool Monitor) and gives the model what
// it prints as it comes, in messages of its own. The hook for prompts is shown
// each of them, as if somebody had typed it.
//
// Codex gives the model what a command has printed after some seconds, whether
// it has ended or not. Its hook for output runs when the command has ended and
// is shown the last part. No hook is told of the parts before that, nor of what
// the model types into a command that was given a terminal. So a terminal is
// refused. Of the rest, claimtag can only say afterwards what went out: the
// owner has to replace it then. Codex waits for the end of each command when
// the machine asks for it: see "claimtag agents install codex --system".

// ---- Claude Code: messages that nobody typed

const (
	watchTool  = "a watch in the background (Monitor)"
	maxWatched = 20 // in one message; what comes after them is judged without the command
)

// claudeNotice says whether a prompt is a message that Claude Code made by
// itself, and returns what programs printed in it, as the output of the calls
// that started them.
func claudeNotice(prompt, transcript string) (calls []Event, own bool) {
	const begin = "<task-notification>"
	for _, about := range strings.Split(prompt, begin)[1:] {
		if !strings.Contains(about, "<event>") {
			continue // how a task has ended, or what a subagent says
		}
		call := Event{Kind: PostTool}
		if _, task, ok := strings.Cut(about, "<task-id>"); ok && len(calls) < maxWatched {
			task, _, _ = strings.Cut(task, "</task-id>")
			watched(&call, transcript, task)
		}
		call.Tool = watchTool
		// A line that names its file begins with the name.
		call.Output = strings.NewReplacer("<event>", "\n", "</event>", "\n").Replace(about)
		calls = append(calls, call)
	}
	return calls, strings.HasPrefix(prompt, begin)
}

// watched fills in the call that started a watch, by the number that Claude
// Code gave it in its answer to that call.
func watched(ev *Event, transcript, task string) {
	if task == "" || len(task) > 100 {
		return
	}
	raw, _ := lastBytes(transcript, maxCallFile)
	each := func(mark string, f func(b map[string]any)) {
		backwards(raw, []byte(mark), func(line []byte) bool {
			var l transcriptLine
			if json.Unmarshal(line, &l) == nil {
				blocks(&l, f)
			}
			return false
		})
	}
	id := ""
	each("(task "+task, func(b map[string]any) {
		// The first text that holds the number is that answer. A later one
		// may be anything that was printed since.
		if text := flatten(b["content"]); b["type"] == "tool_result" && strings.Contains(text, "(task "+task) {
			id, _ = b["tool_use_id"].(string)
		}
	})
	if id == "" {
		return
	}
	each(string(marshal(id)), func(b map[string]any) {
		if input, ok := b["input"].(map[string]any); ok && b["type"] == "tool_use" && b["id"] == id {
			toolEvent(ev, "Monitor", input)
		}
	})
}

// notice looks at such a message. What a program printed is judged like any
// output, and the rest of the message is compared with the vault. A hook can
// keep the message back and not change it.
func notice(ev Event, v Vault, p Policy) Decision {
	_, d := leftover(ev, v, p)
	if _, found, err := v.Mask(ev.Prompt); err == nil && len(d.Found) == 0 {
		d.Found = found
	}
	if len(d.Found) == 0 && len(d.Hidden) == 0 {
		return Decision{}
	}
	v.Note("block-prompt", "refused", "a message from the background held "+batchLog(d))
	d.Deny, d.Reason = true, "claimtag kept a message from the background from the model, and nothing of it was sent: it holds "+d.what()+". Claude Code does not tell the model that the message is missing. If it was the output of a watch, the watch goes on."
	return d
}

// ---- Codex: what went out while a command was running

// codexAdvice is what the model is told at the start of a session.
const codexAdvice = "\n- What a command prints while it is still running reaches you before claimtag can look at it. Send the output of a server, or of anything else that goes on running, to a file, and read the file with a command of its own. A command that asks for a terminal (tty) is refused."

const codexNoFile = "claimtag: this session keeps no file (--ephemeral), and Codex tells its hooks neither the folder that a command runs in nor whether it gets a terminal. So claimtag cannot refuse a command for these. Leave --ephemeral out, or start Codex with: claimtag run --gate -- codex"

const terminalReason = "claimtag: this command asks for a terminal (tty). Codex tells no hook what is typed into it later, nor what it prints until it ends, so nobody could look at that. Run it without tty, and give it what it is to read in the command itself, for example with a here-document."

const (
	// How much of the output of a turn is looked at once more: at its end, and
	// with the next prompt if it was cut off, where a user is waiting.
	maxGiven, maxCutOff = 64 << 20, 16 << 20

	runningOut = "a command that was still running"
)

// codexTurn returns the output that the model was given in one turn, each with
// the call that it came from. Of more than most bytes it is the last part.
func codexTurn(name, turn string, most int) []Event {
	if name == "" || turn == "" || len(turn) > 200 {
		return nil
	}
	var out []Event
	size, sizes := 0, []int{}
	calls, running := map[string]Event{}, map[string]Event{}
	mark := marshal(turn)
	eachLine(name, -1, func(line []byte) {
		if !bytes.Contains(line, mark) {
			return
		}
		var l struct {
			Type    string `json:"type"`
			Payload struct {
				Type      string         `json:"type"`
				Name      string         `json:"name"`
				Call      string         `json:"call_id"`
				Arguments string         `json:"arguments"`
				Action    map[string]any `json:"action"`
				Output    any            `json:"output"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &l) != nil || l.Type != "response_item" {
			return
		}
		is := l.Payload
		if !strings.HasSuffix(is.Type, "_output") {
			args := object(is.Arguments)
			if args == nil {
				args = is.Action
			}
			var call Event
			guessToolEvent(&call, is.Name, args)
			call.Kind, call.Tool, call.At = PostTool, "a call of "+is.Name, str(args, "workdir")
			if before, ok := running[fmt.Sprint(args["session_id"])]; ok {
				call = before
			}
			calls[is.Call] = call
			return
		}
		call := calls[is.Call]
		if text, ok := is.Output.(string); ok {
			head, _, _ := strings.Cut(text, "\nOutput:\n")
			if _, number, ok := strings.Cut(head, "Process running with session ID "); ok {
				number, _, _ = strings.Cut(number, "\n")
				call.Tool = runningOut
				running[number] = call
			}
		}
		call.Kind, call.Output = PostTool, is.Output
		out, size, sizes = append(out, call), size+len(line), append(sizes, len(line))
		for size > most && len(out) > 1 {
			size, out, sizes = size-sizes[0], out[1:], sizes[1:]
		}
	}, `_call"`, `_call_output"`)
	return append(out, codexTyped(name, turn)...)
}

// codexCutOff returns what the model was given in the turn before a prompt, if
// the user ended that turn: the hook for the end of a turn does not run then.
func codexCutOff(name string) []Event {
	raw, _ := lastBytes(name, lastPart)
	turn := ""
	backwards(raw, []byte(`"type":"event_msg"`), func(line []byte) bool {
		var l struct {
			Payload struct {
				Type string `json:"type"`
				Turn string `json:"turn_id"`
			} `json:"payload"`
		}
		if json.Unmarshal(line, &l) != nil {
			return false
		}
		if l.Payload.Type == "turn_aborted" {
			turn = l.Payload.Turn
		}
		return turn != "" || l.Payload.Type == "task_complete"
	})
	return codexTurn(name, turn, maxCutOff)
}

// ended looks once more at what the model was given in a turn that is over.
// Nothing can be held back any more. The owner is told of it, once.
func ended(ev Event, v Vault, p Policy) Decision {
	if ev.Session.Given == nil {
		return Decision{}
	}
	from, d := leftover(Event{Cwd: ev.Cwd, Calls: ev.Session.Given()}, v, p)
	if len(from) == 0 {
		return Decision{}
	}
	slices.Sort(from)
	from = slices.Compact(from)
	why := "The hook for output had no say in it: it may have failed, or have taken too long."
	if slices.Contains(from, runningOut) {
		why = "Codex asks no hook about what a command prints before it ends. To close this gap: claimtag agents install codex --system, or start Codex with: claimtag run --gate -- codex"
	} else if slices.Contains(from, typedCommand) {
		why = "Codex asks no hook about such output when the model is at work while you type the command, or when a /goal comes after it. To close this gap, start Codex with: claimtag run --gate -- codex"
	}
	v.Note("see-output", "error", "went to the model past the hooks: the output of "+from[0]+" held "+wentWith(d))
	return Decision{Found: d.Found, Hidden: d.Hidden, Warn: "claimtag: a secret has gone to the model. The output of " + strings.Join(from, " and of ") + " held " + d.what() +
		". Replace that secret where it was made. " + why}
}
