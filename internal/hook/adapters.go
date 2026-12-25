package hook

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
)

// An Adapter translates one AI tool's hook events and answers.
//
// Each adapter follows the tool's official page as read on 25 December 2026.
// What each tool cannot do is listed in docs/INTEGRATIONS.md.
type Adapter struct {
	Name string
	// Parse turns the tool's event into the common form.
	Parse func(raw []byte, hint Hint) (Event, error)
	// Render turns a decision into the tool's answer. An empty answer
	// means "no objection".
	Render func(ev Event, d Decision) Answer
}

// Hint is what the hook knows besides the event itself. Some tools do not
// write the event's name into the event, and one passes the prompt in the
// environment.
type Hint struct {
	Event  string              // from --event
	Getenv func(string) string // the hook's environment
	Cwd    string              // the hook's working folder
}

// Answer is what the hook gives back to the tool.
type Answer struct {
	Stdout []byte
	Stderr string
	Exit   int
}

func jsonAnswer(v any) Answer { return Answer{Stdout: marshal(v)} }

// pathKeys and commandKeys are the argument names tools use for files and
// for shell commands. They are used for tools whose pages do not name their
// arguments, and for tools that did not exist when this was written.
var (
	pathKeys    = map[string]bool{"file_path": true, "filePath": true, "path": true, "absolute_path": true, "notebook_path": true, "target_file": true, "dir_path": true, "directory": true}
	commandKeys = map[string]bool{"command": true, "cmd": true, "script": true}
)

// guessToolEvent sorts a tool call's arguments into paths, a command and
// other text, by the names of the arguments.
func guessToolEvent(ev *Event, tool string, in map[string]any) {
	ev.Tool = tool
	for key, val := range in {
		s, isString := val.(string)
		switch {
		case isString && commandKeys[key]:
			ev.Command = s
		case isString && pathKeys[key]:
			ev.Paths = append(ev.Paths, s)
		default:
			ev.Texts = append(ev.Texts, stringsIn(val, 0)...)
		}
	}
	sort.Strings(ev.Paths)
	sort.Strings(ev.Texts)
}

// object reads a value that is a JSON object, or a string holding one.
func object(v any) map[string]any {
	switch t := v.(type) {
	case map[string]any:
		return t
	case string:
		var m map[string]any
		if json.Unmarshal([]byte(t), &m) == nil {
			return m
		}
		return map[string]any{"text": t}
	}
	return nil
}

// Adapters are the supported tools, by the name given to --agent.
var Adapters = map[string]Adapter{}

// AdapterNames returns the supported names, sorted.
func AdapterNames() []string {
	var names []string
	for n := range Adapters {
		names = append(names, n)
	}
	sort.Strings(names)
	return names
}

// ErrNotForUs marks an event the hook has nothing to say about.
var ErrNotForUs = errors.New("event not handled")

func marshal(v any) []byte {
	out, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return out
}

func str(m map[string]any, key string) string {
	s, _ := m[key].(string)
	return s
}

// patchPaths returns the files an apply_patch body names.
func patchPaths(patch string) []string {
	var out []string
	for _, line := range strings.Split(patch, "\n") {
		for _, head := range []string{"*** Update File: ", "*** Add File: ", "*** Delete File: ", "*** Move to: "} {
			if rest, ok := strings.CutPrefix(line, head); ok {
				out = append(out, strings.TrimSpace(rest))
			}
		}
	}
	return out
}

// ---- Claude Code ------------------------------------------------------------
//
// Source: https://code.claude.com/docs/en/hooks

type claudeEvent struct {
	Event    string         `json:"hook_event_name"`
	Cwd      string         `json:"cwd"`
	Tool     string         `json:"tool_name"`
	Input    map[string]any `json:"tool_input"`
	Response any            `json:"tool_response"`
	Prompt   string         `json:"prompt"`
}

// toolEvent fills in the paths, command and texts of a tool call, from the
// field names the Claude Code family of tools uses.
func toolEvent(ev *Event, tool string, in map[string]any) {
	ev.Tool = tool
	switch tool {
	case "Read", "Write", "Edit", "MultiEdit", "NotebookEdit", "Glob", "Grep", "LS":
		for _, key := range []string{"file_path", "notebook_path", "path"} {
			if p := str(in, key); p != "" {
				ev.Paths = append(ev.Paths, p)
			}
		}
		for _, key := range []string{"content", "new_string", "new_source"} {
			if t := str(in, key); t != "" {
				ev.Texts = append(ev.Texts, t)
			}
		}
	case "Bash", "PowerShell":
		ev.Command = str(in, "command")
	default:
		// MCP tools, web tools and anything new: every text they carry is
		// checked for an original, and nothing is read as a path.
		ev.Texts = stringsIn(map[string]any(in), 0)
	}
}

func init() {
	Adapters["claude-code"] = Adapter{
		Name: "claude-code",
		Parse: func(raw []byte, _ Hint) (Event, error) {
			var c claudeEvent
			if err := json.Unmarshal(raw, &c); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: c.Cwd}
			switch c.Event {
			case "SessionStart":
				ev.Kind = SessionStart
			case "UserPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, c.Prompt
			case "PreToolUse":
				ev.Kind = PreTool
				toolEvent(&ev, c.Tool, c.Input)
			case "PostToolUse":
				ev.Kind, ev.Tool, ev.Output = PostTool, c.Tool, c.Response
			default:
				return ev, ErrNotForUs
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				if d.Context == "" {
					return Answer{}
				}
				return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName": "SessionStart", "additionalContext": d.Context}})
			case Prompt:
				if !d.Deny {
					return Answer{}
				}
				// A prompt cannot be rewritten, only stopped. The original
				// prompt is kept off the screen.
				return jsonAnswer(map[string]any{"decision": "block", "reason": d.Reason, "hookSpecificOutput": map[string]any{
					"hookEventName": "UserPromptSubmit", "suppressOriginalPrompt": true}})
			case PreTool:
				if !d.Deny {
					return Answer{}
				}
				return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": d.Reason}})
			case PostTool:
				if !d.Replaced {
					return Answer{}
				}
				// The replacement keeps the structure the tool returned, with
				// only the text inside it changed.
				return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName": "PostToolUse", "updatedToolOutput": d.Output, "additionalContext": d.Context}})
			}
			return Answer{}
		},
	}
}

// ---- Codex ------------------------------------------------------------------
//
// Source: https://developers.openai.com/codex/hooks (redirects to
// https://learn.chatgpt.com/docs/hooks)

func init() {
	Adapters["codex"] = Adapter{
		Name: "codex",
		Parse: func(raw []byte, _ Hint) (Event, error) {
			var c claudeEvent // the same field names
			if err := json.Unmarshal(raw, &c); err != nil {
				return Event{}, err
			}
			ev := Event{Cwd: c.Cwd}
			switch c.Event {
			case "SessionStart":
				ev.Kind = SessionStart
			case "UserPromptSubmit":
				ev.Kind, ev.Prompt = Prompt, c.Prompt
			case "PreToolUse":
				ev.Kind, ev.Tool = PreTool, c.Tool
				switch c.Tool {
				case "Bash", "PowerShell", "shell":
					ev.Command = str(c.Input, "command")
				case "apply_patch":
					patch := str(c.Input, "command")
					ev.Paths, ev.Texts = patchPaths(patch), []string{patch}
				default:
					ev.Texts = stringsIn(map[string]any(c.Input), 0)
				}
			case "PostToolUse":
				ev.Kind, ev.Tool, ev.Output = PostTool, c.Tool, c.Response
			default:
				return ev, ErrNotForUs
			}
			return ev, nil
		},
		Render: func(ev Event, d Decision) Answer {
			switch ev.Kind {
			case SessionStart:
				if d.Context == "" {
					return Answer{}
				}
				return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName": "SessionStart", "additionalContext": d.Context}})
			case Prompt:
				if !d.Deny {
					return Answer{}
				}
				return jsonAnswer(map[string]any{"decision": "block", "reason": d.Reason})
			case PreTool:
				if !d.Deny {
					return Answer{}
				}
				return jsonAnswer(map[string]any{"hookSpecificOutput": map[string]any{
					"hookEventName": "PreToolUse", "permissionDecision": "deny", "permissionDecisionReason": d.Reason}})
			case PostTool:
				if !d.Replaced {
					return Answer{}
				}
				// Codex cannot rewrite a tool result. It can replace the
				// result with a message, so the message carries the masked output.
				return jsonAnswer(map[string]any{"decision": "block",
					"reason": d.Context + "\nThe output, with masks in place:\n" + d.OutputText})
			}
			return Answer{}
		},
	}
}
