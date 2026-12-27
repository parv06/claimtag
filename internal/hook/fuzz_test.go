package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// What a tool hands over may be anything, and a fault ends the look at it. Run
// turns a fault into an answer; here it is called without that.

// FuzzEvent gives events to the adapter of a tool.
func FuzzEvent(f *testing.F) {
	home, project, policy := testHome(f)
	fill := fillPaths(home, project)
	for _, c := range table {
		f.Add(c.agent, "", fill.Replace(c.event))
	}
	for _, c := range moreTable {
		f.Add(c.agent, c.hintEvent, fill.Replace(c.event))
	}
	for _, c := range familyTable {
		f.Add(c.agent, c.hintEvent, fill.Replace(c.event))
	}
	for name := range Adapters {
		f.Add(name, "PreToolUse", "null")
		f.Add(name, "PostToolUse", `{"tool_name":[],"tool_input":"{\"a\":1}","tool_response":{"a":[null,1.50,"`+secret+`"]}}`)
	}
	f.Fuzz(func(t *testing.T, agent, name, event string) {
		a, known := Adapters[agent]
		if !known {
			return
		}
		ev, err := a.Parse([]byte(event), Hint{Event: name, Getenv: func(string) string { return "" }, Cwd: project, Home: home})
		if err != nil {
			return
		}
		v := &fakeVault{}
		out := a.Render(ev, Decide(ev, v, policy))
		if len(out.Stdout) > 0 && !json.Valid(out.Stdout) && ev.Kind != SessionStart { // Kiro takes the text itself there
			t.Errorf("%s: the answer to %s is no JSON: %s", agent, event, out.Stdout)
		}
		if strings.Contains(string(out.Stdout)+out.Stderr+strings.Join(v.notes, " "), secret) && !strings.Contains(ev.Tool, secret) {
			t.Errorf("%s: the answer to %s, or the log, holds the original: %s %s %q", agent, event, out.Stdout, out.Stderr, v.notes)
		}
		// Claude Code takes a changed output in the form of the tool's own. The
		// output of a command that failed comes as a text and goes back as an object.
		var got struct {
			Of struct {
				Output any `json:"updatedToolOutput"`
			} `json:"hookSpecificOutput"`
		}
		_, failed := ev.Output.(string)
		if agent == "claude-code" && ev.Kind == PostTool && !failed && decode(out.Stdout, &got) == nil && got.Of.Output != nil && !sameForm(ev.Output, got.Of.Output) {
			t.Errorf("the output of %s came back in another form: %s", event, out.Stdout)
		}
	})
}

// sameForm says whether two values of JSON differ in their texts alone.
func sameForm(a, b any) bool {
	switch x := a.(type) {
	case string:
		_, ok := b.(string)
		return ok
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for i := range x {
			if !sameForm(x[i], y[i]) {
				return false
			}
		}
		return true
	case map[string]any:
		y, ok := b.(map[string]any)
		if !ok || len(x) != len(y) {
			return false
		}
		for k := range x {
			if v, there := y[k]; there && !sameForm(x[k], v) { // a name may hold a secret, too
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}

// FuzzCommand reads command lines. A line in front that opens a protected file
// is refused, whatever comes after it.
func FuzzCommand(f *testing.F) {
	home, project, _ := testHome(f)
	fillLogins(f, home)
	policy := NewPolicy(home, []string{filepath.Join(home, "vaults")})
	for _, command := range strings.Split(strings.TrimSpace(everyday), "\n") {
		f.Add(command)
	}
	for _, command := range []string{"tar -xzf a.tgz -C ~", "cat <<'E' | sh\ncat a\nE", `"a$(b "c")"`, "a() { b; }; case a in b) c;; esac", "$env:A = \"b\"; gc a | % { $_ }"} {
		f.Add(command)
	}
	f.Fuzz(func(t *testing.T, command string) {
		for _, at := range []string{project, home} {
			for _, before := range []string{"", "cat ~/.ssh/id_ed25519\n"} {
				d := Decide(Event{Kind: PreTool, Tool: "Bash", Cwd: at, Command: before + command}, &fakeVault{}, policy)
				if before != "" && !d.Deny {
					t.Errorf("not refused in %s: %q", at, before+command)
				}
			}
		}
		ev := Event{Kind: PostTool, Tool: "Bash", Cwd: project, Command: command, Output: "K=" + secret + "\n" + command}
		if out := flatten(Decide(ev, &fakeVault{}, policy).Output); strings.Contains(out, secret) {
			t.Errorf("the output of %q holds the original: %q", command, out)
		}
	})
}

// FuzzSession reads the files in which Claude Code and Codex keep a session.
func FuzzSession(f *testing.F) {
	home, project, policy := testHome(f)
	name := filepath.Join(home, "session.jsonl")
	for _, text := range []string{
		`{"uuid":"a","parentUuid":null,"message":{"content":[{"type":"tool_use","id":"t1","name":"Bash","input":{"command":"cat a"}}]}}` + "\n" +
			`{"uuid":"b","parentUuid":"a","message":{"content":[{"type":"tool_result","tool_use_id":"t1","is_error":true,"content":[{"type":"text","text":"K=` + secret + `"}]}]}}` + "\n",
		`{"uuid":"a","message":{"content":"<bash-input>env</bash-input>"}}` + "\n" + `{"uuid":"b","parentUuid":"a","message":{"content":"<bash-stdout>K=` + secret + `</bash-stdout><bash-stderr></bash-stderr>"}}` + "\n",
		`{"type":"session_meta","payload":{"id":"s","history_base":{"thread_id":"s","end_ordinal_exclusive":2,"end_byte_offset":10}}}` + "\n" +
			`{"ordinal":1,"type":"response_item","payload":{"type":"message","role":"user","content":[{"type":"input_text","text":"<user_shell_command>\n<command>\nenv\n</command>\n<result>\nK=` + secret + `\n</result>\n</user_shell_command>"}]}}` + "\n",
		`{"type":"response_item","payload":{"type":"function_call","name":"exec_command","call_id":"c1","arguments":"{\"cmd\":\"cat a\",\"workdir\":\"/a\",\"session_id\":1}","turn":"t1"}}` + "\n" +
			`{"type":"response_item","payload":{"type":"function_call_output","call_id":"c1","output":"Process running with session ID 1\nOutput:\nK=` + secret + `","turn":"t1"}}` + "\n",
		`{"type":"event_msg","payload":{"type":"turn_aborted","turn_id":"t1"}}` + "\n", `{"type":"compacted","payload":{"replacement_history":[{"type":"message"}]}}` + "\n",
	} {
		f.Add([]byte(text))
	}
	f.Fuzz(func(t *testing.T, text []byte) {
		if err := os.WriteFile(name, text, 0o600); err != nil {
			t.Fatal(err)
		}
		all := append(claudeUnmasked(name), codexUnmasked(name, -1, 0)...)
		all = append(append(all, codexTurn(name, "t1", 100)...), codexCutOff(name)...)
		callIn(name, "c1", lastPart)
		var ev Event
		watched(&ev, name, "t1")
		for _, ev := range append(all, ev) {
			ev.Cwd = project
			Decide(ev, &fakeVault{}, policy)
		}
	})
}
