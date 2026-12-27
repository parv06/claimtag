package hook

import (
	"encoding/json"
	"strings"
	"testing"
)

// Grok Build, Devin and Trae start the hooks in Claude Code's settings file as
// well. Each gets its own answer, and the log says what became of the event.
func TestOtherToolsThatStartTheHooksOfClaudeCode(t *testing.T) {
	_, project, policy := testHome(t)
	type obj = map[string]any
	with := func(event obj, more ...any) obj {
		out := obj{"cwd": project}
		for k, v := range event {
			out[k] = v
		}
		for i := 0; i < len(more); i += 2 {
			out[more[i].(string)] = more[i+1]
		}
		return out
	}
	key := obj{"command": "cat ~/.ssh/id_ed25519"}
	env := obj{"command": "env"}
	for _, c := range []struct {
		name     string
		env      string
		event    obj
		has, not string // in the answer
		note     string
	}{
		{"Grok Build in a terminal: a call", "", with(obj{"hookEventName": "PreToolUse", "toolName": "run_terminal_command", "toolInput": key}), `"decision":"deny"`, "hookSpecificOutput", "deny"},
		{"Grok Build in a terminal: a prompt", "", with(obj{"hookEventName": "UserPromptSubmit", "prompt": "use " + secret}), `"decision":"block"`, "hookSpecificOutput", "block-prompt:refused"},
		{"Grok Build in a terminal: an output", "", with(obj{"hookEventName": "PostToolUse", "toolName": "run_terminal_command", "toolInput": env, "toolResult": "K=" + secret}), "", "updatedToolOutput", "see-output:error"},
		{"Grok Build in its window: a call", "", with(obj{"hook_event_name": "preToolUse", "tool_name": "Shell", "tool_input": key}), `"permission":"deny"`, "hookSpecificOutput", "deny"},
		{"the same, with Claude Code's name", "", with(obj{"hook_event_name": "PreToolUse", "cursor_version": "9.1", "tool_name": "Shell", "tool_input": key}), `"permission":"deny"`, "hookSpecificOutput", "deny"},
		{"Grok Build in its window: a prompt", "", with(obj{"hook_event_name": "UserPromptSubmit", "cursor_version": "9.1", "prompt": "use " + secret}), `"continue":false`, "hookSpecificOutput", "block-prompt:refused"},
		{"Grok Build in its window: an output", "", with(obj{"hook_event_name": "PostToolUse", "cursor_version": "9.1", "tool_name": "Shell", "tool_input": env, "tool_output": "K=" + secret}), `"additional_context"`, "updatedToolOutput", "see-output:error"},
		{"Devin: a call", "DEVIN_PROJECT_DIR", with(obj{"hook_event_name": "PreToolUse", "tool_name": "exec", "tool_input": key}), `"decision":"block"`, "permissionDecision", "deny"},
		{"Devin: an output", "DEVIN_PROJECT_DIR", with(obj{"hook_event_name": "PostToolUse", "tool_name": "exec", "tool_input": env, "tool_response": "K=" + secret}), `"additionalContext"`, "updatedToolOutput", "see-output:error"},
		{"Trae: a call", "TRAE_PROJECT_DIR", with(obj{"hook_event_name": "PreToolUse", "tool_name": "Bash", "tool_input": key}), `"permissionDecision":"deny"`, "", "deny"},
		{"Trae: an output", "TRAE_PROJECT_DIR", with(obj{"hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_input": env, "tool_response": "K=" + secret}), `"additionalContext"`, "updatedToolOutput", "see-output:error"},
		// Claude Code itself, started from a terminal of one of them.
		{"Claude Code: a call", "DEVIN_PROJECT_DIR", with(obj{"hook_event_name": "PreToolUse", "transcript_path": "/x.jsonl", "tool_name": "Bash", "tool_input": key}), `"permissionDecision":"deny"`, "", "deny"},
		{"Claude Code: an output", "TRAE_PROJECT_DIR", with(obj{"hook_event_name": "PostToolUse", "transcript_path": "/x.jsonl", "tool_name": "Bash", "tool_input": env, "tool_response": obj{"stdout": "K=" + secret}}), `"updatedToolOutput"`, "", "mask-output:ok"},
	} {
		v := &fakeVault{}
		raw, _ := json.Marshal(c.event)
		out := Run("claude-code", raw, Hint{Getenv: func(name string) string {
			if name == c.env {
				return project
			}
			return ""
		}}, v, policy)
		answer := string(out.Stdout)
		if out.Failed != "" || !strings.Contains(answer, c.has) || c.not != "" && strings.Contains(answer, c.not) || strings.Contains(answer, secret) {
			t.Errorf("%s: %s %q", c.name, answer, out.Failed)
		}
		if !noted(v.notes, c.note) {
			t.Errorf("%s: the log says %q", c.name, v.notes)
		}
	}
}

// What claimtag could not look at is said, for every tool, and an event that
// it has no part in is not.
func TestWhatWasNotLookedAtIsSaid(t *testing.T) {
	_, _, policy := testHome(t)
	for _, agent := range AdapterNames() {
		for name, c := range map[string]struct {
			event, hint string
			failed      string
		}{
			"no JSON":                 {"not JSON", "", "could not read this event"},
			"no JSON, but a name":     {"not JSON", "PreToolUse", "could not read this event"},
			"cut off":                 {`{"hook_event_name":"PreToolUse","tool_name":"Ba`, "PreToolUse", "could not read this event"},
			"nothing":                 {"", "PreToolUse", "could not read this event"},
			"no name":                 {`{"tool_name":"Bash"}`, "", "could not read this event"},
			"a name nobody knows":     {`{"hook_event_name":"SomethingNew","hookEventName":"SomethingNew","event":"SomethingNew"}`, "SomethingNew", ""},
			"a harmless event at the": {`{"hook_event_name":"Stop","hookEventName":"Stop","event":"Stop"}`, "Stop", ""},
		} {
			v := &fakeVault{}
			out := Run(agent, []byte(c.event), Hint{Event: c.hint}, v, policy)
			if (c.failed == "") != (out.Failed == "") || !strings.Contains(out.Failed, c.failed) {
				t.Errorf("%s, %s: %q", agent, name, out.Failed)
			}
			if len(out.Stdout) > 0 || out.Stderr != "" || out.Exit != 0 || len(v.notes) > 0 {
				t.Errorf("%s, %s: an answer all the same: %+v %q", agent, name, out, v.notes)
			}
		}
		// A fault inside claimtag.
		out := Run(agent, []byte(`{"hook_event_name":"PreToolUse","hookEventName":"PreToolUse","tool_name":"Bash","toolName":"bash","tool_input":{"command":"ls"},"toolArgs":{"command":"ls"}}`),
			Hint{Event: "PreToolUse", Getenv: func(string) string { panic("a fault") }}, &brokenVault{}, policy)
		if out.Failed != "" && !strings.Contains(out.Failed, "a fault in claimtag") {
			t.Errorf("%s: %q", agent, out.Failed)
		}
	}
	if out := Run("someone-else", []byte("{}"), Hint{}, &fakeVault{}, policy); !strings.Contains(out.Failed, "does not know this tool") {
		t.Errorf("a tool nobody knows: %+v", out)
	}
	if out := Run("claude-code", []byte(`{"hook_event_name":"UserPromptSubmit","prompt":"x"}`), Hint{}, &brokenVault{}, policy); !strings.Contains(out.Failed, "a fault in claimtag") {
		t.Errorf("a fault: %+v", out)
	}
}

// brokenVault fails as a mistake in the code does. No vault at all (nil) would
// not do: that raises an exception of the processor, and on some machines with
// Windows the stack of a goroutine is too small for one, which ends the whole
// program.
type brokenVault struct{ fakeVault }

func (*brokenVault) Mask(string) (string, []Found, error) { panic("a fault") }
func (*brokenVault) Summary() (int, string, error)        { panic("a fault") }
func (*brokenVault) IsMask(string) bool                   { panic("a fault") }
func (*brokenVault) Note(string, string, string)          { panic("a fault") }
