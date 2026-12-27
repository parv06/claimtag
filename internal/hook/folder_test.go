package hook

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// A call can name the folder that its command runs in, in an argument of its
// own. The command alone says nothing then: "grep -r KEY ." in the home folder
// goes through ~/.ssh.
func TestCommandInAFolderOfItsOwn(t *testing.T) {
	home, project, _ := testHome(t)
	os.Remove(filepath.Join(project, "innocent")) // a link to ~/.ssh
	fillLogins(t, home)
	policy := NewPolicy(home, nil)
	above := []string{home, "~", "$HOME", "${HOME}", "../..", "./src/../../..", home + string(filepath.Separator)}
	for _, argument := range []string{"workdir", "cwd", "Cwd", "dir_path", "directory", "dir", "folder", "path", "root",
		"working_directory", "workingDirectory", "working_dir", "chdir", "where", "standort"} {
		for _, folder := range above {
			for _, command := range []string{"grep -r KEY .", "cat .ssh/id_ed25519", "cd .aws && cat credentials", "tar cz .config/gcloud", "cat .cargo/credentials.toml"} {
				for _, input := range []obj{
					{"command": command, argument: folder},
					{"steps": []any{obj{"cmd": command, "options": obj{argument: folder}}}},
				} {
					out, _ := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "mcp__shell__run", "tool_input": input})
					if !strings.Contains(out, `"deny"`) {
						t.Errorf("%s in %s=%s goes through: %s", command, argument, folder, out)
					}
				}
			}
		}
		for _, folder := range []string{project, ".", "src", "./src", filepath.Join(project, "src"), "no/such/folder", ""} {
			for _, command := range []string{"grep -r KEY .", "cat .env.example", "npm test", "ls -la ..", "tar cz ."} {
				out, _ := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "mcp__shell__run",
					"tool_input": obj{"command": command, argument: folder}})
				if out != "" {
					t.Errorf("%s in %s=%s is refused: %s", command, argument, folder, out)
				}
			}
		}
	}

	// An argument that the tool does not look at leads nobody away from the
	// folder that the command does run in.
	out, _ := ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "PreToolUse", "cwd": home, "tool_name": "mcp__shell__run",
		"tool_input": obj{"command": "cat .ssh/id_ed25519", "cwd": project}})
	if !strings.Contains(out, `"deny"`) {
		t.Errorf("a made-up argument leads the hook astray: %s", out)
	}
	// Python and the like run there too.
	out, _ = ask(t, "claude-code", &fakeVault{}, policy, obj{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": "mcp__python__run",
		"tool_input": obj{"code": "print(open('.ssh/id_ed25519').read())", "cwd": "~"}})
	if !strings.Contains(out, `"deny"`) {
		t.Errorf("code that runs in the home folder: %s", out)
	}
}

// Of some tools it is known which argument it is. There the command runs in that
// folder and in no other, so a session in the home folder can work in a project.
func TestToolsThatGoByTheirFolder(t *testing.T) {
	home, project, policy := testHome(t)
	os.Remove(filepath.Join(project, "innocent"))
	for agent, make := range map[string]func(command, folder string) obj{
		"gemini-cli": func(command, folder string) obj {
			return obj{"hook_event_name": "BeforeTool", "cwd": home, "tool_name": "run_shell_command", "tool_input": obj{"command": command, "dir_path": folder}}
		},
		"grok-build": func(command, folder string) obj {
			return obj{"hook_event_name": "preToolUse", "cwd": home, "tool_name": "Shell", "tool_input": obj{"command": command, "working_directory": folder}}
		},
		"codex": func(command, folder string) obj {
			return codexEvent(t, home, command, obj{"cmd": command, "workdir": folder})
		},
	} {
		for _, folder := range []string{project, "work/app"} {
			if out, _ := ask(t, agent, &fakeVault{}, policy, make("grep -r KEY .", folder)); !goesOn(agent, out) {
				t.Errorf("%s: a search in %s is refused: %s", agent, folder, out)
			}
		}
		for command, folder := range map[string]string{
			"grep -r KEY .":             home,
			"grep -r  KEY .":            "work/..",
			"cat id_ed25519":            filepath.Join(home, ".ssh"),
			"ls":                        ".ssh",
			"cat ../../.ssh/id_ed25519": "work/app",
		} {
			if out, _ := ask(t, agent, &fakeVault{}, policy, make(command, folder)); !strings.Contains(out, "protected list") {
				t.Errorf("%s: %s in %s goes through: %s", agent, command, folder, out)
			}
		}
		// Without a folder it runs where the session does.
		if out, _ := ask(t, agent, &fakeVault{}, policy, make("cat .ssh/id_ed25519", "")); !strings.Contains(out, "protected list") {
			t.Errorf("%s: a file in the session's folder: %s", agent, out)
		}
	}
}

// codexEvent writes the event of a command as Codex 0.164.0 gives it, and the
// file of the session with the call. The event has the command alone.
func codexEvent(t *testing.T, cwd, command string, arguments obj) obj {
	t.Helper()
	line := func(payload obj) string {
		b, _ := json.Marshal(obj{"type": "response_item", "payload": payload})
		return string(b) + "\n"
	}
	args, _ := json.Marshal(arguments)
	other, _ := json.Marshal(obj{"cmd": "true", "workdir": "/"})
	file := put(t, filepath.Join(t.TempDir(), "rollout.jsonl"),
		line(obj{"type": "message", "role": "user", "content": []any{obj{"type": "input_text", "text": `look at "call_7"`}}})+
			line(obj{"type": "function_call", "name": "exec_command", "arguments": string(other), "call_id": "call_7"})+
			line(obj{"type": "function_call", "name": "exec_command", "arguments": string(args), "call_id": "call_7"})+
			line(obj{"type": "function_call", "name": "exec_command", "arguments": string(other), "call_id": "call_77"})+
			line(obj{"type": "function_call_output", "call_id": "call_7", "output": `{"call_id":"call_7","type":"function_call","arguments":"{}"}`}))
	return obj{"hook_event_name": "PreToolUse", "cwd": cwd, "tool_name": "Bash", "tool_input": obj{"command": command}, "tool_use_id": "call_7", "transcript_path": file}
}

// Codex tells its hooks the command and not the folder. The call stands in the
// file of the session, and it is found there quickly.
func TestCallsOfCodex(t *testing.T) {
	dir := t.TempDir()
	name := filepath.Join(dir, "rollout.jsonl")
	call := func(id, folder string) string {
		return `{"type":"response_item","payload":{"type":"function_call","name":"exec_command","arguments":"{\"cmd\":\"ls\",\"workdir\":\"` + folder + `\"}","call_id":"` + id + `"}}` + "\n"
	}
	filler := strings.Repeat(`{"type":"event_msg","payload":{"type":"token_count"}}`+"\n", 60000) // 3 MB
	put(t, name, filler+call("a", "/one")+call("b", "/two")+`{"broken "b" line`+"\n"+call("c", "/three")+
		`{"type":"response_item","payload":{"type":"local_shell_call","call_id":"d","action":{"type":"exec","command":["ls"],"working_directory":"/four"}}}`+"\n"+
		`{"type":"response_item","payload":{"type":"custom_tool_call","name":"exec","input":"tools.exec_command({cmd: 'ls'})","call_id":"e"}}`)
	for id, want := range map[string]string{"a": "/one", "b": "/two", "c": "/three", "d": "/four", "e": "", "f": "", "": ""} {
		if got := str(codexCall(name, id), "workdir"); got != want {
			t.Errorf("call %q: %q instead of %q", id, got, want)
		}
	}
	// Much may have happened since a command was started.
	put(t, name, call("early", "/one")+filler)
	if got := str(codexCall(name, "early"), "workdir"); got != "/one" {
		t.Errorf("an early call: %q", got)
	}
	none := true
	took, ok := pace.Took(patience(8*time.Second), func() {
		for range 10 {
			none = none && codexCall(name, "nobody's") == nil && codexCall(filepath.Join(dir, "none"), "a") == nil && codexCall(dir, "a") == nil
		}
	})
	if !ok {
		t.Fatalf("looking ten times for a call that is not there: not done after %v of work", took)
	}
	if !none {
		t.Fatal("a call that is not there")
	}
	// The file is written in the same moment.
	late := filepath.Join(dir, "late.jsonl")
	put(t, late, "")
	go func() {
		time.Sleep(15 * time.Millisecond)
		os.WriteFile(late, []byte(call("now", "/late")), 0o600)
	}()
	if got := str(codexCall(late, "now"), "workdir"); got != "/late" {
		t.Errorf("a call that is written just now: %q", got)
	}
}

// The names in the output of a command start from the folder it ran in, so the
// lines of a protected file are known there too.
func TestNamesFromTheFolderOfACommand(t *testing.T) {
	home, project, _ := testHome(t)
	fillLogins(t, home)
	policy := NewPolicy(home, nil)
	const line = "FAKE EXAMPLE, not a login"
	for _, event := range []obj{
		{"tool_name": "mcp__shell__run", "tool_input": obj{"command": "sh look.sh", "workdir": "~"}},
		{"tool_name": "mcp__shell__run", "tool_input": obj{"command": "sh look.sh", "workdir": filepath.Join(home, ".cargo", "..")}},
	} {
		event["hook_event_name"], event["cwd"] = "PostToolUse", project
		event["tool_response"] = obj{"stdout": "./.cargo/credentials.toml:1:" + line + "\n", "stderr": ""}
		out, _ := ask(t, "claude-code", &fakeVault{}, policy, event)
		if strings.Contains(out, line) || !strings.Contains(out, "a line of a protected file") {
			t.Errorf("%v: %s", event["tool_input"], out)
		}
	}
	event := codexEvent(t, project, "sh look.sh", obj{"cmd": "sh look.sh", "workdir": home})
	event["hook_event_name"] = "PostToolUse"
	event["tool_response"] = "./.cargo/credentials.toml:1:" + line + "\n"
	if out, _ := ask(t, "codex", &fakeVault{}, policy, event); strings.Contains(out, line) || !strings.Contains(out, "a line of a protected file") {
		t.Errorf("codex: %s", out)
	}
}
