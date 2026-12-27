package hook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// Values nobody told the vault about. All are made up, and put together here
// so that no scanner takes this file for a leak.
var (
	unknownKey  = "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
	unknownWord = "Nutmeg" + "84!FAKE"
)

func ask(t *testing.T, agent string, v Vault, p Policy, event any) (string, map[string]any) {
	t.Helper()
	raw, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}
	out := Run(agent, raw, Hint{}, v, p)
	var m map[string]any
	if len(out.Stdout) > 0 {
		if err := json.Unmarshal(out.Stdout, &m); err != nil {
			t.Fatalf("the answer is not JSON: %s", out.Stdout)
		}
	}
	return string(out.Stdout) + out.Stderr, m
}

type obj = map[string]any

// Codex and Gemini CLI take a text in the place of an output. What a tool has
// answered in parts or in fields has to be read as easily there.
func TestAnOutputInPartsAsText(t *testing.T) {
	_, project, policy := testHome(t)
	text := func(s string) obj { return obj{"type": "text", "text": s} }
	picture := obj{"type": "image", "data": strings.Repeat("iVBORw0KGgo", 50), "mimeType": "image/png"}
	const left = "[a picture or a sound, which claimtag had to leave out]"
	for _, c := range []struct {
		what   string
		output any
		want   string
	}{
		{"the text of an MCP tool", obj{"content": []any{text("user: app\nK=" + secret)}, "structuredContent": obj{"rows": 1}, "isError": false}, "user: app\nK=" + mask},
		{"a text and a picture", obj{"content": []any{text("K=" + secret), picture}}, "K=" + mask + "\n" + left},
		{"parts as Gemini CLI has them", []any{obj{"text": "a"}, obj{"text": "K=" + secret}, obj{"inlineData": obj{"mimeType": "image/png", "data": "iVBORw0KGgo"}}}, "a\nK=" + mask + "\n" + left},
		{"one part", obj{"text": "K=" + secret}, "K=" + mask},
		{"a file of an MCP server", obj{"content": []any{text("found"), obj{"type": "resource", "resource": obj{"uri": "db://a", "text": "K=" + secret}}}},
			"found\n" + `{"resource":{"text":"K=` + mask + `","uri":"db://a"},"type":"resource"}`},
		{"fields", obj{"status": 500, "ok": false, "body": "<b>K=" + secret + "</b>"}, `{"body":"<b>K=` + mask + `</b>","ok":false,"status":500}`},
		{"rows", []any{obj{"id": 1, "text": "K=" + secret}, obj{"id": 2, "text": "b"}}, `[{"id":1,"text":"K=` + mask + `"},{"id":2,"text":"b"}]`},
		{"a list of texts", []any{"a", "K=" + secret}, "a\nK=" + mask},
	} {
		for agent, event := range map[string]obj{
			"codex":      {"hook_event_name": "PostToolUse", "cwd": project, "tool_name": "mcp__db__query", "tool_input": obj{}, "tool_response": c.output},
			"gemini-cli": {"hook_event_name": "AfterTool", "cwd": project, "tool_name": "mcp_db_query", "tool_input": obj{}, "tool_response": obj{"llmContent": c.output}},
		} {
			_, answer := ask(t, agent, &fakeVault{}, policy, event)
			reason, _ := answer["reason"].(string)
			if _, got, _ := strings.Cut(reason, "with masks in place:\n"); got != c.want {
				t.Errorf("%s: %s: got %q, want %q", agent, c.what, got, c.want)
			}
		}
	}
}

// What looks like a secret and is not in the vault does not reach the model
// in tool output.
func TestUnknownSecretsInOutput(t *testing.T) {
	_, project, policy := testHome(t)
	os.WriteFile(filepath.Join(project, ".claimtagignore"), []byte("keys/\n.env*\n*/.env\n"), 0o600)
	bash := func(command, out string) obj {
		return obj{"tool_name": "Bash", "tool_input": obj{"command": command}, "tool_response": obj{"stdout": out, "stderr": "", "interrupted": false, "isImage": false}}
	}
	read := func(file, content string) obj {
		return obj{"tool_name": "Read", "tool_input": obj{"file_path": filepath.Join(project, file)},
			"tool_response": obj{"type": "text", "file": obj{"filePath": filepath.Join(project, file), "content": content, "numLines": 3}}}
	}
	for _, c := range []struct {
		what  string
		event obj
		value string // must not be in the answer
		has   string // must be in the answer, "" for an answer that stays away
	}{
		{"a YAML file", read("config.yaml", "db:\n  password: "+unknownWord+"\n  port: 80\n"), unknownWord, "db:\n  password: [hidden by claimtag: a value (1)]\n  port: 80\n"},
		{"a weak password in a real .env", read(".env", "DB_PASSWORD=supersecret\nPORT=80\n"), "supersecret", "DB_PASSWORD=[hidden by claimtag: a value (1)]\nPORT=80\n"},
		{"an example of a .env", read(".env.example", "DB_PASSWORD=supersecret\n"), "", ""},
		{"a test", read("src/login_test.go", "var password = \""+unknownWord+"\"\n"), "", ""},
		{"a test, printed", bash("cat src/login_test.go", "var password = \""+unknownWord+"\"\n"), "", ""},
		{"a part of a test", bash("cd web && nl -ba tests/login.py | sed -n '1,80p'", "     3\tPASSWORD = \""+unknownWord+"\"\n"), "", ""},
		{"an example, printed", bash("cat .env.example", "DB_PASSWORD=supersecret\nPORT=80\n"), "", ""},
		{"an example in PowerShell", bash("Get-Content -Path .env.example -Encoding utf8 | Select-Object -First 20", "DB_PASSWORD=supersecret\nPORT=80\n"), "", ""},
		{"an example as it was", bash("git show HEAD~2:config/.env.example", "DB_PASSWORD=supersecret\nPORT=80\n"), "", ""},
		{"a test and more", bash("cat src/login_test.go; env", "DB_PASSWORD="+unknownWord+"\n"), unknownWord, "DB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
		{"a test and another file", bash("cat src/login_test.go src/config.go", "var password = \""+unknownWord+"\"\n"), unknownWord, `var password = \"[hidden by claimtag: a value (1)]\"`},
		{"a test that runs", bash("go test ./tests/...", "password: "+unknownWord+"\n"), unknownWord, "password: [hidden by claimtag: a value (1)]\n"},
		{"a commit", bash("git show HEAD tests", "password: "+unknownWord+"\n"), unknownWord, "password: [hidden by claimtag: a value (1)]\n"},
		{"a folder the owner set aside", read("keys/a.yaml", "password: "+unknownWord+"\n"), "", ""},
		{"a .env that the project's list names", read(".env.local", "DB_PASSWORD="+unknownWord+"\n"), unknownWord, "DB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
		{"a search in a folder that is set aside", obj{"tool_name": "Grep", "tool_input": obj{"pattern": "pass", "path": filepath.Join(project, "keys")}, "tool_response": obj{"content": "keys/a.yaml:1:password: " + unknownWord + "\n"}}, "", ""},
		{"the same, and a .env is in it", obj{"tool_name": "Grep", "tool_input": obj{"pattern": "PASS", "path": filepath.Join(project, "keys")}, "tool_response": obj{"content": "keys/.env:1:DB_PASSWORD=" + unknownWord + "\n"}},
			unknownWord, "keys/.env:1:DB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
		{"a line with the allow word", read("a.yaml", "password: "+unknownWord+" # claimtag:allow\n"), "", ""},
		{"a command that prints the environment", bash("printenv", "PATH=/bin\nAPI_KEY="+unknownKey+"\nCOPY="+unknownKey+"\n"), unknownKey, "PATH=/bin\nAPI_KEY=[hidden by claimtag: a value (1)]\n"},
		{"cat .env", bash("cd app && cat .env | head", "DB_PASSWORD=supersecret\n"), "supersecret", "DB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
		{"grep over files", bash("grep -rn PASS .", "./src/a.go:3:var pass string\n./config/.env:2:DB_PASSWORD=supersecret\n"), "supersecret", "./config/.env:2:DB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
		{"a diff", bash("git diff HEAD~1", "diff --git a/.env b/.env\n--- a/.env\n+++ b/.env\n@@ -1 +1 @@\n-DB_PASSWORD=ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa\n+DB_PASSWORD=supersecret\n"), "supersecret", "+DB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
		{"a mask in the shape of a key", bash("cat a.txt", "KEY="+shapeMask+"\n"), "", ""},
		{"a commit id", bash("git log -1", "commit da39a3ee5e6b4b0d3255bfef95601890afd80709\n"), "", ""},
		{"a structure with a name and a value apart", obj{"tool_name": "mcp__cloud__env", "tool_input": obj{}, "tool_response": []any{obj{"name": "DB_PASSWORD", "value": unknownWord}, obj{"name": "PORT", "value": "80"}}},
			unknownWord, `[{"name":"DB_PASSWORD","value":"[hidden by claimtag: a value (1)]"},{"name":"PORT","value":"80"}]`},
		{"a field with a telling name", obj{"tool_name": "mcp__cloud__get", "tool_input": obj{}, "tool_response": obj{"user": "app", "password": unknownWord}}, unknownWord, `"password":"[hidden by claimtag: a value (1)]"`},
		{"JSON as text", obj{"tool_name": "mcp__cloud__get", "tool_input": obj{}, "tool_response": []any{obj{"type": "text", "text": `{"clientSecret": "` + unknownKey + `"}`}}}, unknownKey, `{\"clientSecret\": \"[hidden by claimtag: a value (1)]\"}`},
		{"a picture", obj{"tool_name": "Read", "tool_input": obj{"file_path": "a.png"}, "tool_response": obj{"type": "image", "file": obj{"base64": "cGFzc3dvcmQ6IE51dG1lZzg0IUZBS0UKcGFzc3dvcmQ6IE51dG1lZzg0IUZBS0UK", "type": "image/png"}}}, "", ""},
		{"a password manager", bash("pass show shop/db", unknownWord+"\nuser: app\n"), unknownWord, "[hidden by claimtag: a value (1)]\nuser: app\n"},
		{"a new key", bash("openssl rand -hex 16", "5f1d7a84e1b2c3d49a6f7b8c0d1e2f3a\n"), "5f1d7a84e1b2c3d49a6f7b8c0d1e2f3a", "[hidden by claimtag: a value (1)]\n"},
		{"a file with a key and nothing else", read("config/master.key", "5f1d7a84e1b2c3d49a6f7b8c0d1e2f3a\n"), "5f1d7a84e1b2c3d49a6f7b8c0d1e2f3a", "[hidden by claimtag: a value (1)]\n"},
		{"a script that prints a key", bash("./show.sh", unknownKey+"\n"), unknownKey, "[hidden by claimtag: a value (1)]\n"},
		{"the id of a container", bash("docker run -d nginx", "5f1d7a84e1b2c3d49a6f7b8c0d1e2f3a5f1d7a84e1b2c3d49a6f7b8c0d1e2f3a\n"), "", ""},
		{"an id in an answer", obj{"tool_name": "mcp__store__get", "tool_input": obj{}, "tool_response": obj{"id": unknownKey, "state": "done"}}, "", ""},
		{"known and unknown at once", bash("env", "A="+secret+"\nDB_PASSWORD="+unknownWord+"\n"), unknownWord, "A=" + mask + "\nDB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
	} {
		for _, down := range []bool{false, true} {
			if down && c.what == "known and unknown at once" {
				continue // the known one looks like a key too, and is hidden as one
			}
			v := &fakeVault{down: down}
			event := obj{"hook_event_name": "PostToolUse", "cwd": project}
			for k, x := range c.event {
				event[k] = x
			}
			out, m := ask(t, "claude-code", v, policy, event)
			if c.has == "" {
				if out != "" {
					t.Errorf("%s (vault down: %v): want no answer, got %s", c.what, down, out)
				}
				continue
			}
			h, _ := m["hookSpecificOutput"].(map[string]any)
			updated, _ := json.Marshal(h["updatedToolOutput"])
			if !strings.Contains(string(updated), c.has) && !strings.Contains(string(updated), jsonInner(c.has)) {
				t.Errorf("%s (vault down: %v): the new output is %s", c.what, down, updated)
			}
			if strings.Contains(out, c.value) || strings.Contains(strings.Join(v.notes, "\n"), c.value) {
				t.Errorf("%s: the answer or the log holds the value: %s %q", c.what, out, v.notes)
			}
			if len(v.notes) == 0 {
				t.Errorf("%s: nothing was noted for the log", c.what)
			}
		}
	}
	// The same holds for every other tool whose output a hook can see.
	for agent, event := range map[string]obj{
		"codex":      {"hook_event_name": "PostToolUse", "tool_name": "Bash", "tool_input": obj{"command": "env"}, "tool_response": "API_KEY=" + unknownKey + "\n"},
		"copilot":    {"hookName": "postToolUse", "toolName": "bash", "toolArgs": obj{"command": "env"}, "toolResult": obj{"textResultForLlm": "API_KEY=" + unknownKey + "\n"}},
		"grok-build": {"hook_event_name": "postToolUse", "tool_name": "Shell", "tool_input": obj{"command": "env"}, "tool_output": "API_KEY=" + unknownKey + "\n"},
		"gemini-cli": {"hook_event_name": "AfterTool", "tool_name": "run_shell_command", "tool_input": obj{"command": "env"}, "tool_response": obj{"llmContent": "API_KEY=" + unknownKey + "\n"}},
		"windsurf":   {"hook_event_name": "PostToolUse", "tool_name": "exec", "tool_input": obj{"command": "env"}, "tool_response": "API_KEY=" + unknownKey + "\n"},
		"kiro":       {"hook_event_name": "PostToolUse", "tool_name": "execute_bash", "tool_input": obj{"command": "env"}, "tool_response": "API_KEY=" + unknownKey + "\n"},
	} {
		raw, _ := json.Marshal(event)
		hint := Hint{Event: "postToolUse"}
		if agent != "copilot" {
			hint.Event = ""
		}
		v := &fakeVault{}
		out := Run(agent, raw, hint, v, policy)
		if text := string(out.Stdout) + out.Stderr; text == "" || strings.Contains(text, unknownKey) || len(v.notes) == 0 {
			t.Errorf("%s: %q, notes %q", agent, text, v.notes)
		}
	}
}

func TestUnknownSecretsInPrompts(t *testing.T) {
	_, project, policy := testHome(t)
	for _, c := range []struct {
		prompt string
		stop   string // the answer names this
	}{
		{"please rename the function", ""},
		{"why does this fail?\nDATABASE_URL=postgres://app:" + unknownKey + "@db.shop.test/shop\n", "line 2: a password inside an address"},
		{"my password is " + unknownWord + ", log in for me", "line 1: a value under a name that says secret"},
		{"the password is wrong, what now?", ""},
		{"is " + shapeMask + " a good mask?", ""},
		{"use " + mask + " here", ""},
		{"test it with password=" + unknownWord + " claimtag:allow", ""},
		{"set DB_PASSWORD to $DB_PASSWORD and API_KEY to <your key>", ""},
		{unknownKey, "line 1: a value that looks made by a program"},
		{"log in with\n" + unknownKey + " please", "line 2: a value that looks made by a program"},
		{"what is in commit da39a3ee5e6b4b0d3255bfef95601890afd80709 ?", ""},
		{"why is Float64UpDownCounter not in V8jsGcDurationName ?", ""},
	} {
		v := &fakeVault{}
		out, m := ask(t, "claude-code", v, policy, obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": c.prompt})
		if c.stop == "" {
			if out != "" {
				t.Errorf("%q was stopped: %s", c.prompt, out)
			}
			continue
		}
		reason, _ := m["reason"].(string)
		if m["decision"] != "block" || !strings.Contains(reason, c.stop) || !strings.Contains(reason, "claimtag:allow") || !strings.Contains(reason, "claimtag add") {
			t.Errorf("%q: %s", c.prompt, out)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, unknownKey) || strings.Contains(all, unknownWord) || len(v.notes) == 0 {
			t.Errorf("%q: the answer or the log holds the value, or there is no note: %s %q", c.prompt, out, v.notes)
		}
	}
}

// The number of a payment card is no secret of a program. It is left alone
// until the owner asks for it.
func TestNumbersOfPeople(t *testing.T) {
	_, project, policy := testHome(t)
	const card = "4532 0198 7654 3215" // made up; its check digit is right
	prompt := obj{"hook_event_name": "UserPromptSubmit", "cwd": project, "prompt": "pay with my card " + card}
	output := obj{"hook_event_name": "PostToolUse", "cwd": project, "tool_name": "Bash", "tool_input": obj{"command": "cat order.txt"},
		"tool_response": obj{"stdout": "card: " + card + "\n", "stderr": "", "interrupted": false, "isImage": false}}
	for _, ev := range []obj{prompt, output} {
		if out, _ := ask(t, "claude-code", &fakeVault{}, policy, ev); out != "" {
			t.Errorf("not asked for, and still: %s", out)
		}
	}
	policy.Personal = true
	if out, m := ask(t, "claude-code", &fakeVault{}, policy, prompt); m["decision"] != "block" || !strings.Contains(out, "a payment card number") || strings.Contains(out, "7654") {
		t.Errorf("a prompt with a card number: %s", out)
	}
	if out, _ := ask(t, "claude-code", &fakeVault{}, policy, output); !strings.Contains(out, "card: [hidden by claimtag: a payment card number (1)]") || strings.Contains(out, "7654") {
		t.Errorf("tool output with a card number: %s", out)
	}
}

// A note that stands for a hidden value must not take the value's place in a
// file.
func TestStandInsAreNotWritten(t *testing.T) {
	_, project, policy := testHome(t)
	note := "[hidden by claimtag: a value (1)]"
	for _, c := range []struct {
		what, tool string
		input      obj
		deny       bool
	}{
		{"a whole file", "Write", obj{"file_path": "a.yaml", "content": "password: " + note + "\n"}, true},
		{"an edit", "Edit", obj{"file_path": "a.yaml", "old_string": "port: 80", "new_string": "port: 81\npassword: " + note}, true},
		{"an edit of the lines around it", "Edit", obj{"file_path": "a.yaml", "old_string": "port: 80", "new_string": "port: 81"}, false},
		{"a command", "Bash", obj{"command": "cat > a.yaml <<E\npassword: " + note + "\nE"}, true},
		{"a tool of another program that writes files", "mcp__fs__write_file", obj{"path": "a.yaml", "content": note}, true},
		{"a comment that quotes a log", "mcp__tracker__comment", obj{"issue": 7, "body": "it printed API_KEY=" + note}, false},
		{"text about claimtag", "Write", obj{"file_path": "a.md", "content": "claimtag hides values: [hidden by claimtag: ...]"}, false},
	} {
		v := &fakeVault{}
		out, m := ask(t, "claude-code", v, policy, obj{"hook_event_name": "PreToolUse", "cwd": project, "tool_name": c.tool, "tool_input": c.input})
		h, _ := m["hookSpecificOutput"].(map[string]any)
		if got := h["permissionDecision"] == "deny"; got != c.deny {
			t.Errorf("%s: refused %v, want %v: %s", c.what, got, c.deny, out)
		}
		if c.deny && len(v.notes) == 0 {
			t.Errorf("%s: no note for the log", c.what)
		}
	}
}

// The output of a call that failed cannot be changed by a hook. The turn ends
// before it is sent to the model.
func TestFailedCallsAreNotSent(t *testing.T) {
	_, project, policy := testHome(t)
	batchOf := func(outputs ...any) obj {
		var calls []any
		for _, o := range outputs {
			calls = append(calls, obj{"tool_name": "Bash", "tool_input": obj{"command": "make deploy"}, "tool_use_id": "t", "tool_response": o})
		}
		return obj{"hook_event_name": "PostToolBatch", "cwd": project, "tool_calls": calls}
	}
	for _, c := range []struct {
		what  string
		event obj
		stop  string
	}{
		{"nothing", batchOf("ok", "Exit code 1\nmake: *** [deploy] Error 1"), ""},
		{"masked output", batchOf("KEY=" + mask + " and [hidden by claimtag: a value (1)]"), ""},
		{"masked output that was cut", batchOf("password: [hidden by clai\n\n... [400 characters truncated] ...\n\npassword: ctag_aaaaaa\n\n... [9 characters truncated] ...\n"), ""},
		{"a file with line numbers", obj{"hook_event_name": "PostToolBatch", "cwd": project, "tool_calls": []any{obj{"tool_name": "Read", "tool_input": obj{"file_path": "a.yaml"},
			"tool_response": "1\tdb:\n2\t  user: app\n3\t  password: [hidden by claimtag: a value (1)]\n4\t  port: 5432\n"}}}, ""},
		{"a known secret", batchOf("ok", "Exit code 1\ncurl: (22) Authorization: "+secret), "STRIPE_KEY"},
		{"an unknown secret", batchOf([]any{obj{"type": "text", "text": "Exit code 2\nlogin failed for postgres://app:" + unknownKey + "@db.shop.test/shop"}}), "a password inside an address"},
	} {
		v := &fakeVault{}
		out, m := ask(t, "claude-code", v, policy, c.event)
		if c.stop == "" {
			if out != "" {
				t.Errorf("%s: want no answer, got %s", c.what, out)
			}
			continue
		}
		reason, _ := m["reason"].(string)
		if m["decision"] != "block" || !strings.Contains(reason, c.stop) || !strings.Contains(reason, "has not been sent") {
			t.Errorf("%s: %s", c.what, out)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownKey) || len(v.notes) != 1 {
			t.Errorf("%s: the answer or the log holds the secret, or there is no note: %s %q", c.what, out, v.notes)
		}
	}
}

// A very large output is searched up to a limit, and the log says where that
// ended.
func TestGuessingHasALimit(t *testing.T) {
	_, project, policy := testHome(t)
	v := &fakeVault{}
	filler := strings.Repeat("nothing to see in this line of output\n", 60000)
	out, _ := ask(t, "claude-code", v, policy, obj{"hook_event_name": "PostToolUse", "cwd": project, "tool_name": "mcp__x__y", "tool_input": obj{},
		"tool_response": []any{"API_KEY=" + unknownKey, filler, filler, filler, filler}})
	if strings.Contains(out, unknownKey) || !strings.Contains(strings.Join(v.notes, "\n"), "not searched for secrets it does not know") || !strings.Contains(out, "were not searched") {
		t.Errorf("notes: %q", v.notes)
	}
	// A list with more secrets than are taken out one by one goes as a whole:
	// none of them is left, and it takes no time.
	var list strings.Builder
	list.WriteString("name,password\n")
	for i := 0; i < 30000; i++ {
		fmt.Fprintf(&list, "user%d,FAKE%dxQ!%d\n", i, i*7919, i)
	}
	noClock(t)
	v = &fakeVault{}
	event := obj{"hook_event_name": "PostToolUse", "cwd": project, "tool_name": "mcp__x__y", "tool_input": obj{}, "tool_response": list.String()}
	took, ok := pace.Took(patience(5*time.Second), func() { out, _ = ask(t, "claude-code", v, policy, event) })
	if !ok {
		t.Fatalf("a long list of passwords: no answer after %v of work", took)
	}
	if strings.Contains(out, "xQ!") || !strings.Contains(out, "a list of many secrets (1)") {
		t.Errorf("a long list of passwords: %.300s", out)
	}
}
