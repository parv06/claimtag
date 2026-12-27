package hook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// written is a line of a session file. Both tools write "<" as it is.
func written(v any) string {
	var b strings.Builder
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	e.Encode(v)
	return b.String()
}

// typedIntoCodex is the line that Codex 0.164.0 writes for a command typed with "!".
func typedIntoCodex(out string) string {
	return "<user_shell_command>\n<command>\ncat config.yaml\n</command>\n<result>\nExit code: 0\nOutput:\n" + out + "\n\n</result>\n</user_shell_command>"
}

// A side chat of Codex takes along what stands in the chat that it was opened
// from. The hook is not told which one that is.
func TestSideChatsOfCodex(t *testing.T) {
	home, project, policy := testHome(t)
	other := filepath.Join(home, "work", "other")
	os.MkdirAll(other, 0o700)
	now := time.Now().Truncate(time.Second)
	type session struct {
		cwd         string
		began, last time.Duration // how long ago
		texts       []string      // "cwd: ..." is a turn in another folder
	}
	leak, fine := typedIntoCodex("password: "+unknownWord), typedIntoCodex("notes.txt")
	for _, c := range []struct {
		what     string
		sessions []session
		has      string // of the refusal; "" for a prompt that goes out
	}{
		{"no sessions at all", nil, ""},
		{"nothing typed", []session{{project, time.Hour, 0, []string{"hello"}}}, ""},
		{"a harmless command", []session{{project, time.Hour, 0, []string{fine}}}, ""},
		{"an unknown secret", []session{{project, time.Hour, 0, []string{"hello", leak}}}, "a value"},
		{"a stored secret", []session{{project, time.Hour, 0, []string{typedIntoCodex(secret), "go on"}}}, "STRIPE_KEY"},
		{"it was masked", []session{{project, time.Hour, 0, []string{typedIntoCodex("password: " + mask)}}}, ""},
		{"a session of another folder", []session{{other, time.Hour, 0, []string{leak}}}, ""},
		{"a session of another folder was written later", []session{{other, time.Minute, 0, []string{fine}}, {project, 2 * time.Hour, time.Hour, []string{leak}}}, "a value"},
		{"it was left with /new", []session{{project, 2 * time.Hour, time.Hour, []string{leak}}, {project, time.Minute, 0, []string{"hello"}}}, ""},
		{"two windows, and this is the one used last", []session{{project, 2 * time.Hour, 0, []string{leak}}, {project, time.Hour, time.Minute, []string{"hello"}}}, "a value"},
		{"two windows, and the other one was used last", []session{{project, 2 * time.Hour, time.Minute, []string{leak}}, {project, time.Hour, 0, []string{"hello"}}}, "a value"},
		{"three windows", []session{{project, 3 * time.Hour, 2 * time.Minute, []string{leak}}, {project, 2 * time.Hour, time.Minute, []string{"hello"}}, {project, time.Hour, 0, []string{"hello"}}}, "a value"},
		{"three sessions, and the first was left before the others began", []session{{project, 3 * time.Hour, 150 * time.Minute, []string{leak}}, {project, 2 * time.Hour, time.Minute, []string{"hello"}}, {project, time.Hour, 0, []string{"hello"}}}, ""},
		{"taken up again in this folder", []session{{other, time.Hour, 0, []string{"hello", "cwd: " + project, leak}}}, "a value"},
		{"taken up again in this folder, and later in another", []session{{other, time.Hour, 0, []string{"cwd: " + project, leak, "cwd: " + other}}}, ""},
	} {
		for _, moved := range []bool{false, true} {
			hint, p := Hint{}, policy
			p.Home = t.TempDir()
			dir := filepath.Join(p.Home, ".codex")
			if moved {
				dir = filepath.Join(t.TempDir(), "codex")
				hint.Getenv = func(name string) string { return map[string]string{"CODEX_HOME": dir}[name] }
			}
			for i, s := range c.sessions {
				at := now.Add(-s.began)
				lines := []obj{{"type": "session_meta", "payload": obj{"id": fmt.Sprint(i), "cwd": s.cwd}}}
				for _, text := range s.texts {
					if folder, ok := strings.CutPrefix(text, "cwd: "); ok {
						lines = append(lines, obj{"type": "turn_context", "payload": obj{"cwd": folder}})
						continue
					}
					lines = append(lines, obj{"type": "response_item", "payload": obj{"type": "message", "role": "user", "content": []any{obj{"type": "input_text", "text": text}}}})
				}
				content := ""
				for _, l := range lines {
					l["timestamp"] = at.UTC().Format("2006-01-02T15:04:05.000Z")
					content += written(l)
				}
				name := put(t, filepath.Join(dir, "sessions", at.Format("2006/01/02"), fmt.Sprintf("rollout-%s-%d.jsonl", at.Format("2006-01-02T15-04-05"), i)), content)
				os.Chtimes(name, now.Add(-s.last), now.Add(-s.last))
			}
			put(t, filepath.Join(dir, "sessions", "notes.txt"), leak)
			put(t, filepath.Join(dir, "sessions", "rollout-broken.jsonl"), "{"+leak)
			for _, event := range []obj{
				{"hook_event_name": "UserPromptSubmit", "prompt": "what does this do", "transcript_path": nil},
				{"hook_event_name": "PreCompact", "trigger": "manual", "transcript_path": nil},
			} {
				event["cwd"] = project
				raw, _ := json.Marshal(event)
				v := &fakeVault{}
				out := string(Run("codex", raw, hint, v, p).Stdout)
				if (out != "") != (c.has != "") || !strings.Contains(out, c.has) || c.has != "" && !strings.Contains(out, "side chat") {
					t.Errorf("%s, %s, moved %v: %q", c.what, event["hook_event_name"], moved, out)
				}
				if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownWord) || len(v.notes) > 0 != (c.has != "") {
					t.Errorf("%s: the answer or the log holds the secret, or there is no note: %s %q", c.what, out, v.notes)
				}
			}
		}
	}
}

// "codex exec --ephemeral" keeps no file, and it has no side chats. What stands
// in another session of the folder is not its business.
func TestRunsWithoutAFile(t *testing.T) {
	_, project, policy := testHome(t)
	policy.Home = t.TempDir()
	put(t, filepath.Join(policy.Home, ".codex", "sessions", "2026", "12", "27", "rollout-1.jsonl"),
		written(obj{"timestamp": "2026-12-27T01:02:03.000Z", "type": "session_meta", "payload": obj{"cwd": project}})+
			written(obj{"type": "response_item", "payload": obj{"type": "message", "role": "user", "content": []any{obj{"type": "input_text", "text": typedIntoCodex(secret)}}}}))
	raw, _ := json.Marshal(obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "go on", "transcript_path": nil})
	for _, c := range []struct {
		words []string
		stop  bool
	}{
		{[]string{"codex", "exec"}, false},
		{[]string{"codex", "e"}, false},
		{[]string{"codex"}, true},
		{[]string{"codex", "resume"}, true},
		{nil, true}, // the system does not tell
	} {
		hint := Hint{StartedAs: func(program string) []string {
			if program != "codex" {
				t.Errorf("asked for %q", program)
			}
			return c.words
		}}
		if out := string(Run("codex", raw, hint, &fakeVault{}, policy).Stdout); (out != "") != c.stop {
			t.Errorf("%q: %s", c.words, out)
		}
	}
}

// What is said at the start of a chat without a file: a side chat has none, and
// a session with --ephemeral has none.
func TestStartOfASideChat(t *testing.T) {
	_, project, policy := testHome(t)
	for _, c := range []struct {
		source string
		path   any
		has    string
	}{
		{"fork", nil, "side chat"},
		{"startup", nil, "--ephemeral"},
		{"fork", "/some/rollout.jsonl", ""}, // /fork: a session of its own, with a file
		{"startup", "/some/rollout.jsonl", ""},
	} {
		_, m := ask(t, "codex", &fakeVault{}, policy, obj{"hook_event_name": "SessionStart", "source": c.source, "cwd": project, "transcript_path": c.path})
		warning, _ := m["systemMessage"].(string)
		if (warning != "") != (c.has != "") || !strings.Contains(warning, c.has) {
			t.Errorf("%s, %v: %q", c.source, c.path, warning)
		}
	}
}

// A session of Claude Code that is taken up again may hold output as it came.
// The user is told at the start: /recap would send it and asks no hook.
func TestSessionsTakenUpAgain(t *testing.T) {
	_, project, policy := testHome(t)
	line := func(id, parent, kind string, content any) string {
		return written(obj{"uuid": id, "parentUuid": parent, "isSidechain": false, "type": kind, "message": obj{"role": kind, "content": content}})
	}
	hello := line("u1", "", "user", "hello")
	typed := func(out string) string {
		return hello + line("u2", "u1", "user", "<bash-input>cat config.yaml</bash-input>") + line("u3", "u2", "user", "<bash-stdout>"+out+"</bash-stdout><bash-stderr></bash-stderr>")
	}
	failed := hello + line("u2", "u1", "assistant", []any{obj{"type": "tool_use", "id": "t1", "name": "Bash", "input": obj{"command": "cat config.yaml; false"}}}) +
		line("u3", "u2", "user", []any{obj{"type": "tool_result", "tool_use_id": "t1", "is_error": true, "content": "Exit code 1\npassword: " + unknownWord}})
	for _, c := range []struct {
		what, transcript string
		has              []string // of the message; none: there is none
	}{
		{"a new session", "", nil},
		{"nothing in it", hello, nil},
		{"a harmless command", typed("config.yaml"), nil},
		{"a mask", typed("password: " + mask), nil},
		{"an unknown secret", typed("password: " + unknownWord), []string{typedCommand, "a value", "/recap", "/clear"}},
		{"a stored secret", typed("key: " + secret), []string{typedCommand, "STRIPE_KEY", "/recap", "/clear"}},
		{"a failed call", failed, []string{"a Bash call that failed", "/subtask", "/clear"}},
	} {
		name := filepath.Join(t.TempDir(), "session.jsonl")
		if c.transcript != "" {
			put(t, name, c.transcript)
		}
		for _, source := range []string{"startup", "resume"} {
			v := &fakeVault{}
			out, m := ask(t, "claude-code", v, policy, obj{"hook_event_name": "SessionStart", "source": source, "cwd": project, "transcript_path": name})
			message, _ := m["systemMessage"].(string)
			if (message != "") != (len(c.has) > 0) {
				t.Errorf("%s: %q", c.what, message)
			}
			for _, has := range c.has {
				if !strings.Contains(message, has) {
					t.Errorf("%s: the message does not say %q: %s", c.what, has, message)
				}
			}
			// The model is told about masks as always, and nothing of the warning.
			text, _ := m["hookSpecificOutput"].(map[string]any)["additionalContext"].(string)
			if !strings.HasPrefix(text, SessionNote[:20]) || strings.Contains(text, "/recap") {
				t.Errorf("%s: the model is told %q", c.what, text)
			}
			if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownWord) {
				t.Errorf("%s: the secret is in the answer or in the log: %s %q", c.what, out, v.notes)
			}
		}
	}
}

// Codex keeps the text of a refused prompt in its window, and a recap is made
// of what stands there. Claude Code takes the text out.
func TestWhatBecomesOfARefusedPrompt(t *testing.T) {
	_, project, policy := testHome(t)
	for agent, stays := range map[string]bool{"codex": true, "claude-code": false} {
		for _, prompt := range []string{"the key is " + secret, "the password: " + unknownWord + " is mine"} {
			out, _ := ask(t, agent, &fakeVault{}, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": prompt, "transcript_path": "/no/such/file"})
			if !strings.Contains(out, "claimtag stopped this prompt") || strings.Contains(out, "/recap") != stays {
				t.Errorf("%s: %s", agent, out)
			}
		}
	}
}

// Codex puts the output of a command typed with "!" into the running turn when
// the model is at work, and it starts a turn by itself for a goal. No hook is
// asked, so the owner is told at the end of that turn.
func TestTypedOutputThatWentOut(t *testing.T) {
	_, project, policy := testHome(t)
	of := func(turn string) obj { return obj{"turn_id": turn} }
	user := func(c *codexTurns, turn, text string) {
		c.add(obj{"type": "response_item", "payload": obj{"type": "message", "role": "user", "content": []any{obj{"type": "input_text", "text": text}}, "internal_chat_message_metadata_passthrough": of(turn)}})
	}
	model := func(c *codexTurns, turn, text string) {
		c.add(obj{"type": "response_item", "payload": obj{"type": "message", "role": "assistant", "content": []any{obj{"type": "output_text", "text": text}}, "internal_chat_message_metadata_passthrough": of(turn)}})
	}
	const goal = "<codex_internal_context source=\"goal\">\nContinue working\n</codex_internal_context>"
	leak := typedIntoCodex("password: " + unknownWord)
	for _, c := range []struct {
		what string
		turn func(c *codexTurns)
		told bool
	}{
		{"typed while the model worked", func(c *codexTurns) {
			user(c, "t1", "hello")
			c.call("t1", "exec_command", obj{"cmd": "sleep 9"}, hasExited)
			user(c, "t1", leak)
			model(c, "t1", "done")
		}, true},
		{"typed before a goal", func(c *codexTurns) {
			user(c, "t0", "hello")
			model(c, "t0", "hi")
			user(c, "t0b", leak)
			user(c, "auto", goal)
			user(c, "t1", goal)
			model(c, "t1", "done")
		}, true},
		{"typed in an earlier turn, which was told then", func(c *codexTurns) {
			user(c, "t0", leak)
			model(c, "t0", "done")
			user(c, "t1", "go on")
			model(c, "t1", "done")
		}, false},
		{"typed after the answer", func(c *codexTurns) {
			user(c, "t1", "hello")
			model(c, "t1", "done")
			user(c, "t1b", leak)
		}, false},
		{"gone back before it", func(c *codexTurns) {
			user(c, "t0", leak)
			c.add(obj{"type": "event_msg", "payload": obj{"type": "thread_rolled_back", "num_turns": 1}})
			user(c, "t1", "hello")
			model(c, "t1", "done")
		}, false},
		{"a harmless command", func(c *codexTurns) {
			user(c, "t1", typedIntoCodex("notes.txt"))
			model(c, "t1", "done")
		}, false},
	} {
		s := &codexTurns{}
		c.turn(s)
		v := &fakeVault{}
		out, m := ask(t, "codex", v, policy, obj{"hook_event_name": "Stop", "cwd": project, "turn_id": "t1", "transcript_path": s.file(t)})
		warning, _ := m["systemMessage"].(string)
		if (warning != "") != c.told || c.told && (!strings.Contains(warning, typedCommand) || !strings.Contains(warning, "/goal") || !strings.Contains(warning, "--gate")) {
			t.Errorf("%s: %q", c.what, warning)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, unknownWord) || len(v.notes) > 0 != c.told {
			t.Errorf("%s: the secret is in the answer or in the log, or there is no note: %s %q", c.what, out, v.notes)
		}
	}
}
