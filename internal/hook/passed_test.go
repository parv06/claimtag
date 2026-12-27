package hook

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// What is typed into a terminal later passes no hook in Codex.
func TestTerminalInCodex(t *testing.T) {
	_, project, policy := testHome(t)
	for _, c := range []struct {
		arguments obj
		refused   bool
	}{
		{obj{"cmd": "bash", "tty": true}, true},
		{obj{"cmd": "npm create vite", "tty": true, "yield_time_ms": 1000}, true},
		{obj{"cmd": "bash", "tty": false}, false},
		{obj{"cmd": "npm test"}, false},
		{obj{"cmd": `echo '"tty": true'`}, false},
	} {
		v := &fakeVault{}
		out, _ := ask(t, "codex", v, policy, codexEvent(t, project, c.arguments["cmd"].(string), c.arguments))
		if strings.Contains(out, `"permissionDecision":"deny"`) != c.refused || strings.Contains(out, "without tty") != c.refused || (len(v.notes) > 0) != c.refused {
			t.Errorf("%v: %s, %q", c.arguments, out, v.notes)
		}
	}
}

// codexTurns writes the file of a session as Codex 0.164.0 does. Each step is
// a call with its output, or an event such as "turn_aborted".
type codexTurns struct{ lines []string }

func (c *codexTurns) add(v obj) { b, _ := json.Marshal(v); c.lines = append(c.lines, string(b)) }

func (c *codexTurns) event(name, turn string) {
	c.add(obj{"type": "event_msg", "payload": obj{"type": name, "turn_id": turn}})
}

func (c *codexTurns) call(turn, tool string, args obj, output any) {
	id := fmt.Sprintf("call_%d", len(c.lines))
	text, _ := json.Marshal(args)
	of := obj{"turn_id": turn}
	c.add(obj{"type": "response_item", "payload": obj{"type": "function_call", "name": tool, "arguments": string(text), "call_id": id, "internal_chat_message_metadata_passthrough": of}})
	if output != nil {
		c.add(obj{"type": "response_item", "payload": obj{"type": "function_call_output", "call_id": id, "output": output, "internal_chat_message_metadata_passthrough": of}})
	}
}

func (c *codexTurns) file(t *testing.T) string {
	return put(t, filepath.Join(t.TempDir(), "rollout.jsonl"), strings.Join(c.lines, "\n")+"\n")
}

const (
	stillRunning = "Chunk ID: bf4126\nWall time: 0.5 seconds\nProcess running with session ID 69359\nOriginal token count: 40\nOutput:\n"
	hasExited    = "Chunk ID: bf4127\nWall time: 0.5 seconds\nProcess exited with code 0\nOriginal token count: 40\nOutput:\n"
)

// Codex shows no hook what a command prints before it has ended. The owner is
// told when a secret went out that way: once, and without the secret.
func TestWhatWentOutWhileACommandRan(t *testing.T) {
	home, project, policy := testHome(t)
	fillLogins(t, home)
	policy = NewPolicy(home, nil)
	run := func(cmd string) obj { return obj{"cmd": cmd, "yield_time_ms": 500} }
	poll := obj{"session_id": 69359, "chars": ""}
	for _, c := range []struct {
		what string
		turn func(c *codexTurns)
		has  []string // of the warning; none: there is none
	}{
		{"a stored secret", func(c *codexTurns) { c.call("t1", "exec_command", run("npm run dev"), stillRunning+"key "+secret+"\n") }, []string{"STRIPE_KEY", runningOut, "--system"}},
		{"an unknown secret", func(c *codexTurns) {
			c.call("t1", "exec_command", run("npm run dev"), stillRunning+"db:\n  password: "+unknownWord+"\n")
		}, []string{"not in the vault", runningOut}},
		{"in a later part", func(c *codexTurns) {
			c.call("t1", "exec_command", run("npm run dev"), stillRunning)
			c.call("t1", "write_stdin", poll, stillRunning+"API_KEY="+unknownKey+"\n")
		}, []string{"not in the vault", runningOut}},
		{"the line of a login file in a later part", func(c *codexTurns) {
			c.call("t1", "exec_command", run("grep -rn . ~"), stillRunning)
			c.call("t1", "write_stdin", poll, stillRunning+filepath.Join(home, ".cargo", "credentials.toml")+":2:harborlantern\n")
		}, []string{"credentials.toml", runningOut}},
		{"the hook for output did not run", func(c *codexTurns) { c.call("t1", "exec_command", run("cat a.txt"), hasExited+secret) }, []string{"STRIPE_KEY", "a call of exec_command", "had no say"}},
		{"a tool of an MCP server", func(c *codexTurns) {
			c.call("t1", "config", obj{}, []any{obj{"type": "input_text", "text": "key " + secret}})
		}, []string{"STRIPE_KEY", "a call of config"}},
		{"nothing", func(c *codexTurns) {
			c.call("t1", "exec_command", run("npm run dev"), stillRunning+"ready on port 3000\n")
		}, nil},
		{"masks and notes", func(c *codexTurns) {
			c.call("t1", "exec_command", run("cat config.yaml"), "claimtag took 1 value(s) out of this tool output that look like secrets.\nThe output, with masks in place:\npassword: [hidden by claimtag: a value (1)]\nkey "+mask+"\n")
			c.call("t1", "exec_command", run("grep -rn . ~/.cargo"), "The output, with masks in place:\n"+filepath.Join(home, ".cargo", "credentials.toml")+":2:[hidden by claimtag: a line of a protected file (1)]\n")
		}, nil},
		{"in the turn before", func(c *codexTurns) {
			c.lines = nil
			c.call("t0", "exec_command", run("npm run dev"), stillRunning+secret)
			c.call("t1", "exec_command", run("ls"), hasExited+"a.txt\n")
		}, nil},
		{"what the model wrote", func(c *codexTurns) { c.call("t1", "exec_command", run("echo API_KEY="+unknownKey+" > a"), hasExited) }, nil},
	} {
		s := &codexTurns{}
		s.call("t0", "exec_command", run("ls"), hasExited)
		c.turn(s)
		file := s.file(t)
		for _, event := range []obj{
			{"hook_event_name": "Stop", "cwd": project, "turn_id": "t1", "transcript_path": file},
			{"hook_event_name": "SubagentStop", "cwd": project, "turn_id": "t1", "transcript_path": "/no/such/file", "agent_transcript_path": file},
		} {
			v := &fakeVault{}
			out, m := ask(t, "codex", v, policy, event)
			warning, _ := m["systemMessage"].(string)
			if (warning != "") != (len(c.has) > 0) || len(m) != min(1, len(c.has)) || (len(v.notes) > 0) != (len(c.has) > 0) {
				t.Errorf("%s, %s: %s, %q", c.what, event["hook_event_name"], out, v.notes)
				continue
			}
			for _, has := range c.has {
				if !strings.Contains(warning, has) {
					t.Errorf("%s: the warning does not say %q: %s", c.what, has, warning)
				}
			}
			for _, value := range []string{secret, unknownWord, unknownKey, "harborlantern"} {
				if strings.Contains(out+strings.Join(v.notes, ""), value) {
					t.Errorf("%s: the secret is in the warning or in the log: %s, %q", c.what, out, v.notes)
				}
			}
			if len(v.notes) > 0 && !strings.HasPrefix(v.notes[0], "see-output:error:went to the model past the hooks: ") {
				t.Errorf("%s: the log says %q", c.what, v.notes)
			}
		}
	}
	for _, event := range []obj{{}, {"transcript_path": "/no/such/file", "turn_id": "t1"}, {"transcript_path": project, "turn_id": "t1"}} {
		event["hook_event_name"] = "Stop"
		if out, _ := ask(t, "codex", &fakeVault{}, policy, event); out != "" {
			t.Errorf("a turn without a file: %s", out)
		}
	}
}

// The hook for the end of a turn does not run when the user ends it. The next
// prompt then brings what there is to say, and goes on.
func TestTurnThatWasCutOff(t *testing.T) {
	_, project, policy := testHome(t)
	leak := func(c *codexTurns, turn string) {
		c.call(turn, "exec_command", obj{"cmd": "npm run dev"}, stillRunning+secret)
	}
	for _, c := range []struct {
		what string
		turn func(c *codexTurns)
		told bool
	}{
		{"cut off", func(c *codexTurns) { leak(c, "t1"); c.event("turn_aborted", "t1") }, true},
		{"cut off, and nothing in it", func(c *codexTurns) { leak(c, "t0"); c.event("task_complete", "t0"); c.event("turn_aborted", "t1") }, false},
		{"ended by itself", func(c *codexTurns) { leak(c, "t1"); c.event("task_complete", "t1") }, false},
		{"cut off long ago", func(c *codexTurns) { leak(c, "t1"); c.event("turn_aborted", "t1"); c.event("task_complete", "t2") }, false},
	} {
		s := &codexTurns{}
		c.turn(s)
		out, m := ask(t, "codex", &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "go on", "transcript_path": s.file(t)})
		if warning, _ := m["systemMessage"].(string); strings.Contains(warning, "STRIPE_KEY") != c.told || len(m) != map[bool]int{true: 1}[c.told] {
			t.Errorf("%s: %s", c.what, out)
		}
	}
	// A prompt that is stopped says why, and nothing else.
	s := &codexTurns{}
	leak(s, "t1")
	s.event("turn_aborted", "t1")
	if out, m := ask(t, "codex", &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "key " + secret, "transcript_path": s.file(t)}); m["decision"] != "block" || m["systemMessage"] != nil {
		t.Errorf("a stopped prompt: %s", out)
	}
}

func TestStartOfACodexSession(t *testing.T) {
	_, project, policy := testHome(t)
	event := obj{"hook_event_name": "SessionStart", "cwd": project, "transcript_path": "/x.jsonl"}
	if out, m := ask(t, "codex", &fakeVault{}, policy, event); !strings.Contains(out, "to a file, and read the file") || m["systemMessage"] != nil {
		t.Errorf("%s", out)
	}
	event["transcript_path"] = nil
	v := &fakeVault{}
	if out, m := ask(t, "codex", v, policy, event); !strings.Contains(strings.Join(v.notes, " "), "--ephemeral") || !strings.Contains(fmt.Sprint(m["systemMessage"]), "--ephemeral") || !strings.Contains(out, "additionalContext") {
		t.Errorf("a session without a file: %s", out)
	}
	if out, _ := ask(t, "claude-code", &fakeVault{}, policy, event); strings.Contains(out, "still running") {
		t.Errorf("Claude Code is told of Codex's ways: %s", out)
	}
}

// Claude Code gives the model what a watched command prints in messages that
// look like prompts to a hook. They are judged as what they are: output.
func TestMessagesFromTheBackground(t *testing.T) {
	home, project, _ := testHome(t)
	fillLogins(t, home)
	policy := NewPolicy(home, nil)
	session := func(command string) string {
		input, _ := json.Marshal(obj{"command": command, "description": "look", "timeout_ms": 20000})
		return put(t, filepath.Join(t.TempDir(), "session.jsonl"),
			`{"uuid":"u1","parentUuid":null,"isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_1","name":"Monitor","input":`+string(input)+`}]}}`+"\n"+
				`{"uuid":"u2","parentUuid":"u1","isSidechain":false,"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_1","type":"tool_result","content":"Monitor started (task b1x, expires in 20s unless the source ends first)."}]},"toolUseResult":{"taskId":"b1x"}}`+"\n"+
				`{"uuid":"u3","parentUuid":"u2","isSidechain":false,"type":"assistant","message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_2","name":"Bash","input":{"command":"echo '(task b1x'"}}]}}`+"\n"+
				`{"uuid":"u4","parentUuid":"u3","isSidechain":false,"type":"user","message":{"role":"user","content":[{"tool_use_id":"toolu_2","type":"tool_result","content":"Monitor started (task b1x, of another call"}]}}`+"\n")
	}
	event := func(text string) string {
		return "<task-notification>\n<task-id>b1x</task-id>\n<summary>Monitor event: \"look\"</summary>\n<event>" + text + "</event>\n</task-notification>"
	}
	report := func(text string) string {
		return "<task-notification>\n<task-id>a1</task-id>\n<status>completed</status>\n<summary>Agent \"look\" completed</summary>\n<result>" + text + "</result>\n</task-notification>"
	}
	login := filepath.Join(home, ".cargo", "credentials.toml")
	for _, c := range []struct {
		what, command, prompt, has string // has: "" for a message that goes through
	}{
		{"a stored secret", "tail -f app.log", event("key " + secret), "STRIPE_KEY"},
		{"an unknown one", "tail -f app.log", event("db:\nuser: app\npassword: " + unknownWord), "not in the vault"},
		{"a word in a file made for logins", "tail -f .env.local", event("DB_PASSWORD=supersecret"), "not in the vault"},
		{"a line of a login file", "grep -rn . ~", event(login + ":2:harborlantern"), "credentials.toml"},
		{"the same as a later line", "grep -rn . ~", event("README.md:1:hello\n" + login + ":2:harborlantern"), "credentials.toml"},
		{"the second of two messages", "tail -f .env.local", strings.Replace(event("ready"), "b1x", "b2y", 1) + "\n" + event("DB_PASSWORD=supersecret"), "not in the vault"},
		{"a message behind something typed", "tail -f .env.local", "and this? " + event("DB_PASSWORD=supersecret"), "not in the vault"},
		{"nothing", "tail -f app.log", event("GET / 200\nGET /favicon.ico 404"), ""},
		{"masks", "tail -f app.log", event("key " + mask + "\npassword: [hidden by claimtag: a value (1)]"), ""},
		{"the end of a task", "", "<task-notification>\n<task-id>b1x</task-id>\n<status>completed</status>\n<summary>Monitor \"look\" stream ended</summary>\n</task-notification>", ""},
		{"a subagent's report", "", report("The client sends API_KEY=" + unknownKey + " as an example. See @~/.ssh/config."), ""},
		{"a subagent's report with a stored secret", "", report("The key is " + secret), "STRIPE_KEY"},
		{"no call is known", "", event("API_KEY=" + unknownKey), "not in the vault"},
	} {
		file := "/no/such/file"
		if c.command != "" {
			file = session(c.command)
		}
		v := &fakeVault{}
		out, m := ask(t, "claude-code", v, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": c.prompt, "transcript_path": file})
		if (m["decision"] == "block") != (c.has != "") || (len(v.notes) > 0) != (c.has != "") || !strings.Contains(out, c.has) || c.has == "" && out != "" {
			t.Errorf("%s: %s, %q", c.what, out, v.notes)
		}
		for _, value := range []string{secret, unknownWord, unknownKey, "harborlantern", "supersecret"} {
			if strings.Contains(out+strings.Join(v.notes, ""), value) {
				t.Errorf("%s: the secret is in the answer or in the log: %s, %q", c.what, out, v.notes)
			}
		}
	}
	// What waits for the next prompt would go out with such a message, too.
	held := put(t, filepath.Join(t.TempDir(), "session.jsonl"), `{"uuid":"u1","parentUuid":null,"isSidechain":false,"type":"user","message":{"role":"user","content":"<bash-input>cat a</bash-input>"}}`+"\n"+
		`{"uuid":"u2","parentUuid":"u1","isSidechain":false,"type":"user","message":{"role":"user","content":"<bash-stdout>`+secret+`</bash-stdout><bash-stderr></bash-stderr>"}}`+"\n")
	if out, m := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": event("hello"), "transcript_path": held}); m["decision"] != "block" {
		t.Errorf("a harmless message, and a typed command before it: %q", out)
	}
}

// The lines of a watch come in portions. A name that stands above them alone
// may be in another message.
func TestHeadingsInAWatch(t *testing.T) {
	if backslashes {
		t.Skip("written for a POSIX shell")
	}
	home, project, _ := testHome(t)
	fillLogins(t, home)
	policy := NewPolicy(home, nil)
	for command, deny := range map[string]bool{
		"rg --heading token ~/.cargo":                     true,
		"rg --heading token ~/.cargo/registry":            false,
		"rg -n token ~/.cargo":                            false,
		"tail -F app.log | grep --line-buffered -i error": false,
	} {
		for tool, refused := range map[string]bool{"Monitor": deny, "Bash": false} {
			out, _ := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": tool,
				"tool_input": obj{"command": command, "description": "look", "timeout_ms": 20000}})
			if strings.Contains(out, "without saying which file it is from") != refused || !refused && out != "" {
				t.Errorf("%s, %s: %s", tool, command, out)
			}
		}
	}
}

// Of a turn that is too long to look at all of it, the last part is taken.
func TestTheLastPartOfALongTurn(t *testing.T) {
	s := &codexTurns{}
	for n := range 100 {
		s.call("t1", "exec_command", obj{"cmd": "make"}, fmt.Sprint(n)+strings.Repeat("\n", 100))
	}
	name := s.file(t)
	most := 10 * (len(s.lines[len(s.lines)-1]) + 1) // room for ten of the outputs
	got := codexTurn(name, "t1", most)
	if len(got) != 10 || !strings.HasPrefix(flatten(got[0].Output), "90\n") {
		t.Errorf("%d outputs, want the last 10", len(got))
	}
}

// The end of a long turn is not held up.
func TestTimeOfALongTurn(t *testing.T) {
	_, project, policy := testHome(t)
	s := &codexTurns{}
	line := strings.Repeat("2026-12-27T10:00:00Z GET /api/items/4711 200 12ms served from cache\n", 500) // 34 KB
	for range 300 {
		s.call("t1", "exec_command", obj{"cmd": "npm test"}, hasExited+line)
	}
	s.call("t1", "exec_command", obj{"cmd": "npm run dev"}, stillRunning+secret)
	noClock(t)
	event, out := obj{"hook_event_name": "Stop", "cwd": project, "turn_id": "t1", "transcript_path": s.file(t)}, ""
	took, ok := pace.Took(patience(8*time.Second), func() { out, _ = ask(t, "codex", &fakeVault{}, policy, event) })
	if !ok {
		t.Fatalf("10 MB in 301 calls: no answer after %v of work", took)
	}
	if t.Logf("10 MB in 301 calls: %v", took); !strings.Contains(out, "STRIPE_KEY") {
		t.Errorf("%.300s", out)
	}
}
