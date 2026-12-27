package hook

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// The lines below have the form that Gemini CLI 0.65.0 writes, taken from a run
// of the program in a container.
const geminiHead = `{"sessionId":"a55d28ba-70c3-4a96-ba16-54cf1d0c781e","projectHash":"e828acfc792e3bbcd2a6c6c35323cb44","startTime":"2026-12-27T08:58:35.426Z","lastUpdated":"2026-12-27T08:58:35.426Z","kind":"main"}`

func said(id, kind, text string) string {
	content := string(marshal([]obj{{"text": text}}))
	if kind != "user" {
		content = string(marshal(text))
	}
	return fmt.Sprintf(`{"id":%q,"timestamp":"2026-12-27T08:58:38.241Z","type":%q,"content":%s}`, id, kind, content)
}

// typed is the message that a command typed with "!" leaves.
func typed(id, command, printed string) string {
	escape := strings.NewReplacer(`\`, `\\`, "`", "\\`").Replace
	return said(id, "user", "I ran the following shell command:\n```sh\n"+escape(command)+"\n```\n\nThis produced the following result:\n```\n"+escape(printed)+"\n```")
}

func geminiChat(home, project string) string {
	return filepath.Join(home, ".gemini", "tmp", project, "chats", "session-2026-12-27T08-58-a55d28ba.jsonl")
}

func lines(l ...string) string { return strings.Join(l, "\n") + "\n" }

var (
	opening = said("c", "user", "<session_context>\nThis is the Gemini CLI.\n</session_context>")
	hello   = said("1", "user", "hello")
	answer  = said("2", "gemini", "All steps are done.")
	config  = typed("3", "cat config.yaml", "db:\n  password: "+unknownWord+"\n  port: 5432")
	goOn    = said("4", "user", "go on")
)

// The file of a session is read as Gemini CLI reads it.
func TestReadGemini(t *testing.T) {
	all := func(s string) string { return strings.ReplaceAll(s, "\n", " ") }
	for _, c := range []struct {
		what string
		file string
		want string // the numbers of the messages that are left, in their order
	}{
		{"messages", lines(geminiHead, opening, `{"$set":{"lastUpdated":"x"}}`, hello, answer, goOn), "c 1 2 4"},
		{"a step back", lines(geminiHead, hello, answer, config, goOn, `{"$rewindTo":"3"}`), "1 2"},
		{"a step back to an answer", lines(geminiHead, hello, answer, config, `{"$rewindTo":"2"}`, goOn), "1 4"},
		{"a step back to nowhere", lines(geminiHead, hello, answer, config, `{"$rewindTo":"9"}`, goOn), "4"},
		{"a message once more", lines(geminiHead, hello, answer, said("1", "user", "good day")), "1 2"},
		{"some are taken out", lines(geminiHead, hello, answer, config, goOn, `{"$patch":{"removeIds":["3","9"]}}`), "1 2 4"},
		{"some are put in another order", lines(geminiHead, hello, answer, config, goOn, `{"$patch":{"orderIds":["3","9","1","3"]}}`), "2 4 3 1"},
		{"all are new", lines(geminiHead, hello, config, `{"$set":{"messages":[`+answer+`,`+goOn+`]}}`), "2 4"},
		{"a line that is not whole", lines(geminiHead, hello, answer) + config[:60], "1 2"},
		{"lines of another kind", lines(geminiHead, "", "null", "[]", "7", `"x"`, "{", `{"id":7}`, `{"$rewindTo":7}`, hello), "1"},
		{"a field of another form", lines(geminiHead, strings.Replace(hello, "{", `{"$set":7,"messages":"x",`, 1), answer), "1 2"},
		{"an older version, on one line", `{"sessionId":"a","projectHash":"b","messages":[` + all(hello+","+config) + `]}`, "1 3"},
		{"an older version", "{\n  \"sessionId\": \"a\",\n  \"projectHash\": \"b\",\n  \"messages\": [\n" + hello + ",\n" + config + "\n  ]\n}", "1 3"},
		{"nothing", "", ""},
	} {
		var got []string
		for _, s := range readGemini(put(t, filepath.Join(t.TempDir(), "a.jsonl"), c.file)).said {
			got = append(got, s.id)
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %q is left, want %q", c.what, got, c.want)
		}
	}
	if r := readGemini(filepath.Join(t.TempDir(), "none.jsonl")); r == nil || len(r.events()) > 0 {
		t.Error("a file that is not there")
	}

	// A new content of a message counts, and what is no message of either side
	// is not sent.
	name := put(t, filepath.Join(t.TempDir(), "a.jsonl"), lines(geminiHead, config, said("5", "info", "password: "+unknownWord), answer,
		`{"$patch":{"id":"3","content":"one","updates":[{"id":"2","content":[{"text":"t"},{"functionCall":{}},"wo"]},{"id":"9","content":"x"},{"id":"3"}]}}`))
	if got := fmt.Sprint(readGemini(name).events()); !strings.Contains(got, "one") || !strings.Contains(got, "two") || strings.Contains(got, unknownWord) {
		t.Errorf("after a patch: %s", got)
	}
	put(t, name, lines(geminiHead, hello, `{"$patch":{"id":"1","content":"first","updates":[{"id":"1","content":"last"}]}}`))
	if got := readGemini(name).said[0].text; got != "last" {
		t.Errorf("a message that a patch names twice is %q", got)
	}
}

// What a command printed that was typed with "!" is told apart from the text
// around it, also where a hook is shown several messages as one.
func TestTextsOfGemini(t *testing.T) {
	inner := func(line string) string {
		var l geminiLine
		if err := json.Unmarshal([]byte(line), &l); err != nil {
			t.Fatal(err)
		}
		return geminiText(l.Content)
	}
	text := "first" + inner(typed("1", `echo "a\b" `+"`date`", "x\\y\n```\nz")) + inner(typed("2", "cat .env", "A=1")) + "go on"
	var got []string
	for _, ev := range geminiTexts(text) {
		got = append(got, fmt.Sprintf("%v|%s|%s|%v", ev.Kind == PostTool, ev.Tool, ev.Command, ev.Output))
	}
	want := []string{
		"false|" + aMessage + "||first",
		"false|" + aMessage + "||" + `echo "a\b" ` + "`date`",
		"true|" + typedCommand + "|" + `echo "a\b" ` + "`date`" + "|x\\y\n```\nz",
		"false|" + aMessage + "||cat .env",
		"true|" + typedCommand + "|cat .env|A=1",
		"false|" + aMessage + "||go on",
	}
	if !slices.Equal(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
	for _, text := range []string{"", " \n", "I ran the following shell command:\n```sh\nls"} {
		if n := len(geminiTexts(text)); n > 1 || n == 1 != (strings.TrimSpace(text) != "") {
			t.Errorf("%q gives %d texts", text, n)
		}
	}
}

// A prompt is stopped before Gemini CLI asks a small model which model it
// should go to, because that one is sent the conversation, too.
func TestPromptsOfGeminiCLI(t *testing.T) {
	home, project, policy := testHome(t)
	name := geminiChat(home, "app")
	for _, c := range []struct {
		what string
		file string
		has  string // "" for a prompt that goes on
		off  bool   // the owner switched the guessing off
	}{
		{"a new session", lines(geminiHead, opening), "", false},
		{"no secret", lines(geminiHead, opening, hello, answer, typed("3", "ls", "a.txt\nb.txt")), "", false},
		{"a typed command printed one", lines(geminiHead, hello, answer, config), "a value", false},
		{"and the owner says that it is none", lines(geminiHead, hello, answer, config), "", true},
		{"a known one", lines(geminiHead, hello, typed("3", "env", "KEY="+secret)), "STRIPE_KEY", true},
		{"a weak password in a .env", lines(geminiHead, typed("3", "cat .env", "DB_PASSWORD=supersecret")), "a value", false},
		{"it stands in the command itself", lines(geminiHead, typed("3", `mysql --password="`+unknownKey+`"`, "ok")), "a value", false},
		{"a step back before it", lines(geminiHead, hello, answer, config, goOn, answer, `{"$rewindTo":"3"}`), "", false},
		{"an example that the model made up", lines(geminiHead, hello, said("2", "gemini", "password: "+unknownWord)), "", false},
		{"a known one in an answer", lines(geminiHead, hello, said("2", "gemini", secret)), "STRIPE_KEY", false},
		{"a note of claimtag", lines(geminiHead, typed("3", "cat a", "password: [hidden by claimtag: a value (1)]")), "", false},
		{"a mask", lines(geminiHead, typed("3", "cat a", "password: "+mask)), "", false},
	} {
		for _, down := range []bool{false, true} {
			if down && strings.Contains(c.what, "known one") {
				continue
			}
			put(t, name, c.file)
			v := &fakeVault{down: down}
			p := policy
			p.KnownOnly = c.off
			event := promptOf("gemini-cli", project, "go on")
			event["transcript_path"] = name
			out, m := ask(t, "gemini-cli", v, p, event)
			if goesOn("gemini-cli", out) != (c.has == "") || !strings.Contains(out, c.has) || out != "" && m["decision"] != "deny" {
				t.Errorf("%s (vault down: %v): %s", c.what, down, out)
			}
			if c.has != "" && !strings.Contains(out, "/rewind") {
				t.Errorf("%s: the answer does not say how to go on: %s", c.what, out)
			}
			after, _ := os.ReadFile(name)
			added := strings.TrimPrefix(string(after), c.file)
			if len(added) == len(after) || strings.Contains(added, `{"$set":{"summary":`) != (c.has != "") || strings.Count(added, "\n") > 1 {
				t.Errorf("%s (vault down: %v): this was added to the file: %q", c.what, down, added)
			}
			if all := out + strings.Join(v.notes, "") + added; strings.Contains(all, secret) || strings.Contains(all, unknownWord) || strings.Contains(all, unknownKey) || strings.Contains(all, "supersecret") {
				t.Errorf("%s: a secret stands in the answer, the log or the summary: %s %q %q", c.what, out, v.notes, added)
			}
		}
	}
	// Without a file, as with a session that is not kept.
	event := promptOf("gemini-cli", project, "go on")
	event["transcript_path"] = ""
	if out, _ := ask(t, "gemini-cli", &fakeVault{}, policy, event); out != "" {
		t.Errorf("a session without a file: %s", out)
	}
	// The request itself is stopped as well, for a turn with a fixed model.
	put(t, name, lines(geminiHead, hello, config))
	v := &fakeVault{}
	out, _ := ask(t, "gemini-cli", v, policy, obj{"hook_event_name": "BeforeModel", "cwd": project, "transcript_path": name,
		"llm_request": obj{"messages": []obj{{"role": "user", "content": "hello"}, {"role": "user", "content": "I ran the following shell command:\n```sh\ncat .env\n```\n\nThis produced the following result:\n```\nDB_PASSWORD=supersecret\n```go on"}}}})
	if raw, _ := os.ReadFile(name); !strings.Contains(out, `"deny"`) || !strings.Contains(out, "gemini --resume latest") || strings.Contains(out, "llm_response") || !strings.HasSuffix(string(raw), "\n"+`{"$set":{"summary":"hello"}}`+"\n") {
		t.Errorf("a request: %s\n%s\n%q", out, raw, v.notes)
	}
}

// called is a message of the model with a call in it, and what came back.
func called(id, tool string, input obj, response any) string {
	return string(marshal(obj{"id": id, "timestamp": "2026-12-27T08:58:38.241Z", "type": "gemini", "content": "", "toolCalls": []obj{{
		"id": tool + "_1", "name": tool, "args": input, "status": "success", "resultDisplay": "a.txt",
		"result": []obj{{"functionResponse": obj{"id": tool + "_1", "name": tool, "response": response}}}}}}))
}

// geminiAsks are the two hooks that Gemini CLI runs before a request, wherever
// it was started.
func geminiAsks(project, name string) []obj {
	prompt := promptOf("gemini-cli", project, "go on")
	prompt["transcript_path"] = name
	return []obj{prompt, {"hook_event_name": "BeforeModel", "cwd": project, "transcript_path": name, "llm_request": obj{"messages": []obj{{"role": "user", "content": "hello"}}}}}
}

// Where an editor starts Gemini CLI, it runs no hook for tools. What a tool
// returned stands in the file of the session before it is sent.
func TestGeminiCLIInAnEditor(t *testing.T) {
	home, project, policy := testHome(t)
	name := geminiChat(home, "app")
	shell := func(command, printed string) string {
		return called("2", "run_shell_command", obj{"command": command}, obj{"output": printed})
	}
	held := shell("cat config.yaml", "db:\n  password: "+unknownWord)
	two := strings.Replace(shell("ls", "a.txt"), `"toolCalls":[`, `"toolCalls":[{"id":"x","name":"read_file","args":{"file_path":"config.yaml"},"result":[{"functionResponse":{"response":{"output":"password: `+unknownWord+`"}}}]},`, 1)
	for _, c := range []struct {
		what string
		file string
		has  string // "" for a request that goes on
	}{
		{"no call", lines(geminiHead, hello, answer), ""},
		{"a clean output", lines(geminiHead, hello, shell("ls", "a.txt")), ""},
		{"a command printed a secret", lines(geminiHead, hello, held), "a value"},
		{"a known one", lines(geminiHead, hello, shell("env", "KEY="+secret)), "STRIPE_KEY"},
		{"a weak password in a .env", lines(geminiHead, hello, called("2", "read_file", obj{"file_path": ".env"}, obj{"output": "DB_PASSWORD=supersecret"})), "a value"},
		{"a tool of a server", lines(geminiHead, hello, called("2", "mcp_cloud_env", obj{}, obj{"output": `{"password": "` + unknownWord + `"}`})), "a value"},
		{"it stands in an error", lines(geminiHead, hello, called("2", "run_shell_command", obj{"command": "x"}, obj{"error": "no login with password=" + unknownWord})), "a value"},
		{"in the first of two calls", lines(geminiHead, hello, two), "a value"},
		{"the message is written once more", lines(geminiHead, hello, said("2", "gemini", ""), held), "a value"},
		{"it stands in parts beside the answer", lines(geminiHead, hello, strings.Replace(shell("ls", "a"), `"response":{`, `"parts":[{"text":"password: `+unknownWord+`"}],"response":{`, 1)), "a value"},
		{"a typed command came after it", lines(geminiHead, hello, held, typed("3", "ls", "a.txt")), "a value"},
		{"the model has answered", lines(geminiHead, hello, held, said("3", "gemini", "It is a file."), goOn), ""},
		{"a step back before it", lines(geminiHead, hello, held, `{"$rewindTo":"2"}`), ""},
		{"a step back to it", lines(geminiHead, hello, held, goOn, `{"$rewindTo":"4"}`), "a value"},
		{"the call has not come back", lines(geminiHead, hello, `{"id":"2","type":"gemini","content":"","toolCalls":[{"id":"x","name":"ls","args":{},"result":null}]}`), ""},
		{"a picture", lines(geminiHead, hello, strings.Replace(shell("ls", "a"), `"response":{`, `"parts":[{"inlineData":{"mimeType":"image/png","data":"`+unknownKey+`"}}],"response":{`, 1)), ""},
		{"calls of another form", lines(geminiHead, hello, `{"id":"2","type":"gemini","content":"","toolCalls":{"a":1}}`, `{"id":"3","type":"gemini","content":"","toolCalls":[7,{"name":7,"args":"x","result":"y"}]}`), ""},
		{"it stands behind much else", lines(geminiHead, hello) + strings.Repeat(lines(shell("ls", strings.Repeat("a line of text\n", 1000)), goOn), 600) + lines(held), "a value"},
	} {
		put(t, name, c.file)
		for _, event := range geminiAsks(project, name) {
			v := &fakeVault{}
			out, m := ask(t, "gemini-cli", v, policy, event)
			if (out == "") != (c.has == "") || !strings.Contains(out, c.has) || out != "" && m["decision"] != "deny" {
				t.Errorf("%s (%s): %s", c.what, event["hook_event_name"], out)
			}
			// An editor shows the reason only when it comes as an answer.
			if out != "" && event["hook_event_name"] == "BeforeModel" && strings.Count(out, "claimtag run --gate -- gemini --acp") != 2 {
				t.Errorf("%s: the answer does not name the gate, or not to an editor: %s", c.what, out)
			}
			if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownWord) || strings.Contains(all, "supersecret") {
				t.Errorf("%s: a secret stands in the answer or the log: %s %q", c.what, out, v.notes)
			}
		}
	}
}

// In its window and with -p, Gemini CLI has asked the hook for tools before.
// What that one has masked does not stop the request.
func TestMaskedOutputGoesOn(t *testing.T) {
	home, project, policy := testHome(t)
	name := geminiChat(home, "app")
	shell := func(command string) (string, obj) { return "run_shell_command", obj{"command": command} }
	file := func(tool, path string) (string, obj) { return tool, obj{"file_path": path} }
	type output struct {
		tool  string
		input obj
		text  string
	}
	of := func(tool string, input obj) func(text string) output {
		return func(text string) output { return output{tool, input, text} }
	}
	for _, c := range []output{
		of(shell("env"))("PATH=/bin\nKEY=" + secret + "\nAPI_KEY=" + unknownKey + "\n"),
		of(shell("cat config.yaml notes.txt"))("db:\n  password: " + unknownWord + "\nkey " + secret + "\n"),
		of(shell("cat .env"))("DB_PASSWORD=supersecret\nPORT=80\n"),
		of(shell("cat ~/.netrc"))("machine a.example\n  login me\n  password supersecret\n"),
		of(shell("cat ~/.aws/credentials"))("[default]\naws_access_key_id = " + "AKIA" + "FAKEFAKEFAKEFAKE" + "\naws_secret_access_key = " + unknownKey + "\n"),
		of(shell("grep -rn . ~/.cargo"))("/home/me/.cargo/credentials.toml:2:token = \"" + unknownKey + "\"\n"),
		of(shell("gh auth token"))(unknownKey + "\n"),
		of(shell("kubectl config view --raw"))("users:\n- user:\n    token: " + unknownKey + "\n"),
		of(file("read_file", ".env"))("DB_PASSWORD=supersecret\n"),
		of(file("read_file", "id_rsa"))("-----BEGIN " + "RSA PRIVATE KEY-----\n" + strings.Repeat("FAKEq7Zp2Kx9Vb4Nw8Rt6Ym3Lc5Hd1SgMIIEow+/IBAAKCAQEAx8Vb4Nw8Rt6Y\n", 4) + "-----END " + "RSA PRIVATE KEY-----\n"),
		of("search_file_content", obj{"pattern": "PASS"})("config/.env:2:DB_PASSWORD=supersecret\nsrc/a.go:3:var pass string\n"),
		of("mcp_cloud_env", obj{})(`{"password": "` + unknownWord + `", "url": "postgres://app:` + unknownKey + `@db.shop.test/shop"}`),
	} {
		_, m := ask(t, "gemini-cli", &fakeVault{}, policy, obj{"hook_event_name": "AfterTool", "cwd": project, "tool_name": c.tool, "tool_input": c.input, "tool_response": obj{"llmContent": c.text}})
		reason, _ := m["reason"].(string)
		if m["decision"] != "deny" || reason == "" {
			t.Errorf("%s %v: the output was not masked: %v", c.tool, c.input, m)
			continue
		}
		put(t, name, lines(geminiHead, hello, called("2", c.tool, c.input, obj{"output": reason})))
		for _, event := range geminiAsks(project, name) {
			if out, _ := ask(t, "gemini-cli", &fakeVault{}, policy, event); out != "" {
				t.Errorf("%s %v: %s stops at what was masked already: %s\n%s", c.tool, c.input, event["hook_event_name"], out, reason)
			}
		}
		// The same output, not masked, does stop it: the rows above mean something.
		put(t, name, lines(geminiHead, hello, called("2", c.tool, c.input, obj{"output": c.text})))
		for _, event := range geminiAsks(project, name) {
			if out, _ := ask(t, "gemini-cli", &fakeVault{}, policy, event); out == "" {
				t.Errorf("%s %v: %s lets the output go on as it came", c.tool, c.input, event["hook_event_name"])
			}
		}
	}
}

// Gemini CLI sums up an old session by sending it to a model, and asks no hook.
// A session that holds a secret gets a summary before that.
func TestSummariesOfGeminiCLI(t *testing.T) {
	home, project, policy := testHome(t)
	name := geminiChat(home, "app")
	next := filepath.Join(filepath.Dir(name), "session-2026-12-27T09-10-45966ea3.jsonl")
	long := strings.Repeat("Zażółć gęślą jaźń. ", 20)
	for _, c := range []struct {
		what string
		file string
		want string // the summary, "" for a file that stays as it is
		down bool
	}{
		{"no secret", lines(geminiHead, opening, hello, answer), "", false},
		{"nothing said", lines(geminiHead), "", false},
		{"a secret", lines(geminiHead, opening, hello, answer, config), "hello", false},
		{"a secret and no prompt", lines(geminiHead, opening, config), noTitle, false},
		{"commands of Gemini CLI are no prompt", lines(geminiHead, said("0", "user", "/stats"), said("1", "user", "?"), config, goOn), "go on", false},
		{"a prompt with a secret", lines(geminiHead, said("1", "user", "log in with password: "+unknownWord+"\n\tand "+secret+"\x1b[31m")), "log in with password: [hidden by claimtag: a value (1)] and " + mask[:20], false},
		{"a long prompt", lines(geminiHead, said("1", "user", long), config), string([]rune(strings.Repeat("Zażółć gęślą jaźń. ", 5))[:80]), false},
		{"the vault is locked", lines(geminiHead, said("1", "user", "use "+secret), config), noTitle, true},
		{"it has a summary", lines(geminiHead, hello, config, `{"$set":{"summary":"ok"}}`, answer), "", false},
		{"it has one in its first line", lines(strings.Replace(geminiHead, "{", `{"summary":"ok",`, 1), hello, config), "", false},
		{"Gemini CLI has looked at it", lines(geminiHead, hello, config, `{"$set":{"memoryScratchpad":{"version":1}}}`, `{"$set":{"lastUpdated":"x"}}`), "", false},
		{"and it went on after that", lines(geminiHead, hello, config, `{"$set":{"memoryScratchpad":{"version":1}}}`, goOn), "hello", false},
		{"the step back is in the file", lines(geminiHead, hello, config, `{"$rewindTo":"3"}`), "", false},
	} {
		for _, event := range []obj{
			{"hook_event_name": "SessionEnd", "reason": "exit", "cwd": project, "transcript_path": name},
			{"hook_event_name": "SessionStart", "source": "startup", "cwd": project, "transcript_path": next},
		} {
			put(t, name, c.file)
			put(t, next, lines(geminiHead, opening, hello, config)) // the new session is not touched
			v := &fakeVault{down: c.down}
			out, _ := ask(t, "gemini-cli", v, policy, event)
			raw, _ := os.ReadFile(name)
			added, kept := strings.CutPrefix(string(raw), c.file)
			want := ""
			if c.want != "" {
				want = string(marshal(obj{"$set": obj{"summary": c.want}})) + "\n"
			}
			if !kept || added != want {
				t.Errorf("%s (%s): this was added: %q, want %q", c.what, event["hook_event_name"], added, want)
			}
			noted := slices.ContainsFunc(v.notes, func(n string) bool { return strings.HasPrefix(n, "mark-session:ok:") })
			if all := out + strings.Join(v.notes, ""); noted != (want != "") || strings.Contains(all, secret) || strings.Contains(all, unknownWord) {
				t.Errorf("%s: the log says %q, the answer is %s", c.what, v.notes, out)
			}
			if raw, _ := os.ReadFile(next); event["hook_event_name"] == "SessionStart" && string(raw) != lines(geminiHead, opening, hello, config) {
				t.Errorf("%s: the session that begins was changed", c.what)
			}
			// Once is enough.
			ask(t, "gemini-cli", v, policy, event)
			if again, _ := os.ReadFile(name); string(again) != string(raw) {
				t.Errorf("%s: a second time added %q", c.what, strings.TrimPrefix(string(again), string(raw)))
			}
		}
	}
}

// Nothing is written into a file that is not a session of this project, or that
// somebody is writing.
func TestFilesOfGeminiCLIStayWhole(t *testing.T) {
	home, project, policy := testHome(t)
	name := geminiChat(home, "app")
	chats := filepath.Dir(name)
	held := lines(geminiHead, hello, config)
	outside := put(t, filepath.Join(home, "work", "notes.jsonl"), held)
	files := map[string]string{
		filepath.Join(chats, "session-2026-01-01T08-58-00000001.json"):                         `{"sessionId":"a","projectHash":"b","messages":[` + hello + "," + config + "]}\n",
		filepath.Join(chats, "session-2026-12-27T08-58-00000002.jsonl"):                        strings.TrimSuffix(held, "\n"),
		filepath.Join(chats, "session-2026-12-27T08-58-00000003.jsonl"):                        lines(hello, config),
		filepath.Join(chats, "session-2026-12-27T08-58-00000004.jsonl"):                        lines(`{"sessionId":7,"projectHash":"b"}`, hello, config),
		filepath.Join(chats, "session-2026-12-27T08-58-00000005.jsonl"):                        "",
		filepath.Join(chats, "notes.jsonl"):                                                    held,
		filepath.Join(chats, "a55d28ba-70c3-4a96-ba16-54cf1d0c781e", "0c781e.jsonl"):           held, // a subagent's
		filepath.Join(chats, "session-2026-12-27T08-58-00000006.jsonl.bak"):                    held,
		filepath.Join(home, ".gemini", "tmp", "other", "chats", "session-2026-12-27T1.jsonl"):  held,
		filepath.Join(home, ".gemini", "tmp", "app", "session-2026-12-27T08-58-000007.jsonl"):  held,
		filepath.Join(home, ".gemini", "tmp", "app", "logs", "session-2026-12-27T08-58.jsonl"): held,
	}
	for path, content := range files {
		put(t, path, content)
	}
	linked := filepath.Join(chats, "session-2026-12-27T08-58-00000008.jsonl")
	if err := os.Symlink(outside, linked); err != nil && runtime.GOOS != "windows" {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(chats, "session-2026-12-27T08-58-00000009.jsonl"), 0o700)
	files[outside] = held

	v := &fakeVault{}
	ask(t, "gemini-cli", v, policy, obj{"hook_event_name": "SessionStart", "cwd": project, "transcript_path": name})
	for path := range files {
		ask(t, "gemini-cli", v, policy, obj{"hook_event_name": "SessionEnd", "cwd": project, "transcript_path": path})
	}
	ask(t, "gemini-cli", v, policy, obj{"hook_event_name": "SessionEnd", "cwd": project, "transcript_path": linked})
	for path, content := range files {
		raw, _ := os.ReadFile(path)
		if path == filepath.Join(home, ".gemini", "tmp", "other", "chats", "session-2026-12-27T1.jsonl") {
			if string(raw) != content+`{"$set":{"summary":"hello"}}`+"\n" {
				t.Errorf("the end of another project's own session: %q", raw)
			}
			continue
		}
		if string(raw) != content {
			t.Errorf("%s was changed: %q", path, strings.TrimPrefix(string(raw), content))
		}
	}
	// The owner is told that such a session may still be sent.
	if n := strings.Count(strings.Join(v.notes, "\n"), "mark-session:error:"); n == 0 {
		t.Errorf("the log says nothing about it: %q", v.notes)
	}

	// The start of a session does not look into another project.
	other := filepath.Join(home, ".gemini", "tmp", "third", "chats", "session-2026-12-27T08-58-0000000a.jsonl")
	put(t, other, held)
	ask(t, "gemini-cli", v, policy, obj{"hook_event_name": "SessionStart", "cwd": project, "transcript_path": name})
	if raw, _ := os.ReadFile(other); string(raw) != held {
		t.Error("the session of another project was changed")
	}
}

// The newest sessions come first: Gemini CLI takes the newest one that has no
// summary. One that cannot be looked at in time counts as one with a secret.
func TestManySessionsOfGeminiCLI(t *testing.T) {
	home, project, policy := testHome(t)
	name := geminiChat(home, "app")
	now := time.Now()
	path := func(i int) string {
		return filepath.Join(filepath.Dir(name), fmt.Sprintf("session-2026-12-01T00-00-%08d.jsonl", i))
	}
	for i := range maxEarlier + 5 {
		put(t, path(i), lines(geminiHead, hello, config))
		os.Chtimes(path(i), now, now.Add(-time.Duration(i)*time.Hour))
	}
	// Newer ones that it does not take, with a summary or with a single message
	// of the user, do not keep these from being looked at.
	long := said("0", "gemini", strings.Repeat("a line of an answer. ", 2*lastLines/20))
	others := []string{lines(geminiHead, hello, config, `{"$set":{"summary":"ok"}}`), lines(geminiHead, config), lines(geminiHead, config, long)}
	for i := range 6 * maxEarlier {
		put(t, path(100+i), others[i%3])
		os.Chtimes(path(100+i), now, now.Add(time.Duration(i+1)*time.Minute))
	}
	ask(t, "gemini-cli", &fakeVault{}, policy, obj{"hook_event_name": "SessionStart", "cwd": project, "transcript_path": name})
	for i := range 6 * maxEarlier {
		raw, _ := os.ReadFile(path(100 + i))
		// Of those with a single message, the newest are looked at.
		if string(raw) == others[i%3] != (i%3 == 0 || i < 3*maxEarlier*3/2) {
			t.Errorf("session %d: %q", 100+i, raw[len(raw)-40:])
		}
	}
	for i := range maxEarlier + 5 {
		raw, _ := os.ReadFile(path(i))
		if strings.Contains(string(raw), `"summary"`) != (i < maxEarlier) {
			t.Errorf("session %d: %q", i, raw[len(raw)-40:])
		}
	}

	put(t, path(0), lines(geminiHead, hello, answer))
	v := &fakeVault{}
	readGemini(path(0)).quiet(Decision{}, v, policy, time.Now().Add(-time.Second))
	if raw, _ := os.ReadFile(path(0)); !strings.HasSuffix(string(raw), `{"$set":{"summary":"hello"}}`+"\n") || !strings.Contains(strings.Join(v.notes, ""), "in time") {
		t.Errorf("a session that was not looked at in time: %q %q", raw, v.notes)
	}
}

// A long session does not hold a prompt up.
func TestTimeOfALongGeminiSession(t *testing.T) {
	if testing.Short() || raced {
		t.Skip("measures the time")
	}
	noClock(t)
	home, project, policy := testHome(t)
	name := geminiChat(home, "app")
	output := strings.Repeat("a line of a program's output, with 12345 and some words in it\n", 2000)
	call := fmt.Sprintf(`{"id":%%q,"timestamp":"x","type":"gemini","content":"I look at it.","toolCalls":[{"id":"1","name":"run_shell_command","result":[{"functionResponse":{"response":{"output":%s}}}]}]}`, marshal(output))
	var b strings.Builder
	b.WriteString(lines(geminiHead, hello))
	for i := 0; b.Len() < 100<<20; i++ {
		b.WriteString(lines(fmt.Sprintf(call, fmt.Sprint("a", i)), said(fmt.Sprint("u", i), "user", "go on with step "+fmt.Sprint(i))))
	}
	b.WriteString(lines(config))
	put(t, name, b.String())
	for _, event := range []string{"BeforeAgent", "SessionEnd", "SessionStart"} {
		at := name
		if event == "SessionStart" {
			at = filepath.Join(filepath.Dir(name), "session-2026-12-27T09-10-45966ea3.jsonl")
		}
		put(t, name, b.String())
		took, ok := pace.Took(5*time.Second, func() {
			ask(t, "gemini-cli", &fakeVault{}, policy, obj{"hook_event_name": event, "cwd": project, "prompt": "go on", "transcript_path": at})
		})
		if !ok {
			t.Fatalf("%s: no answer after %v of work", event, took)
		}
		t.Logf("%s: %v for %d MiB", event, took, b.Len()>>20)
		if raw, _ := os.ReadFile(name); !strings.HasSuffix(string(raw), `{"$set":{"summary":"hello"}}`+"\n") {
			t.Errorf("%s: the session was not marked", event)
		}
	}
}

// Two settings make Gemini CLI send something to a model before any hook has
// seen it.
func TestSettingsThatSendOnTheSide(t *testing.T) {
	with := func(env map[string]string, name, value string) map[string]string {
		env = maps.Clone(env)
		env[name] = value
		return env
	}
	home, project, policy := testHome(t)
	put(t, filepath.Join(project, "config.yaml"), "db:\n  password: "+unknownWord+"\n")
	put(t, filepath.Join(project, "known.txt"), "key "+secret+"\n")
	put(t, filepath.Join(project, "main.go"), "package main\n")
	settings := filepath.Join(home, ".gemini", "settings.json")
	var on string
	policy.Setting = func(name, cwd string) string {
		if name == on && cwd == project {
			return settings
		}
		return ""
	}
	edit := func(file string) obj {
		return obj{"tool_name": "replace", "tool_input": obj{"file_path": filepath.Join(project, file), "old_string": "a", "new_string": "b"}}
	}
	shell := obj{"tool_name": "run_shell_command", "tool_input": obj{"command": "make"}}
	const gate = "http://127.0.0.1:18555/gate/"
	through := map[string]string{"GOOGLE_GEMINI_BASE_URL": gate + "gemini", "CODE_ASSIST_ENDPOINT": gate + "codeassist"}
	for _, c := range []struct {
		what  string
		set   string
		event obj
		env   map[string]string
		has   []string // nil for a call that goes on
	}{
		{"a command, nothing set", "", shell, nil, nil},
		{"a command", SumsUpOutput, shell, nil, []string{SumsUpOutput, "~/.gemini/settings.json", "claimtag run --gate -- gemini"}},
		{"a command, with the gate", SumsUpOutput, shell, through, nil},
		{"a command, with half a gate", SumsUpOutput, shell, map[string]string{"GOOGLE_GEMINI_BASE_URL": gate + "gemini"}, []string{SumsUpOutput}},
		{"a command, with another address", SumsUpOutput, shell, map[string]string{"GOOGLE_GEMINI_BASE_URL": "https://a.example/gate/x", "CODE_ASSIST_ENDPOINT": gate + "codeassist"}, []string{SumsUpOutput}},
		{"a command, with Google Cloud beside the gate", SumsUpOutput, shell, with(through, "GOOGLE_GENAI_USE_VERTEXAI", "true"), []string{SumsUpOutput}},
		{"a command, with a gate for Google Cloud", SumsUpOutput, shell, with(with(through, "GOOGLE_GENAI_USE_VERTEXAI", "true"), "GOOGLE_VERTEX_BASE_URL", gate+"vertex"), nil},
		{"a command and the setting for edits", MendsEdits, shell, nil, nil},
		{"an edit, nothing set", "", edit("config.yaml"), nil, nil},
		{"an edit", MendsEdits, edit("config.yaml"), nil, []string{MendsEdits, "config.yaml", "in line 2", "claimtag run --gate -- gemini"}},
		{"an edit of a file with a known secret", MendsEdits, edit("known.txt"), nil, []string{"STRIPE_KEY"}},
		{"an edit of a clean file", MendsEdits, edit("main.go"), nil, nil},
		{"an edit of no file", MendsEdits, edit("none.txt"), nil, nil},
		{"an edit, with the gate", MendsEdits, edit("config.yaml"), through, nil},
		{"an edit and the setting for commands", SumsUpOutput, edit("config.yaml"), nil, nil},
	} {
		on = c.set
		event := obj{"hook_event_name": "BeforeTool", "cwd": project}
		for k, v := range c.event {
			event[k] = v
		}
		v := &fakeVault{}
		out := Run("gemini-cli", marshal(event), Hint{Getenv: func(name string) string { return c.env[name] }}, v, policy)
		answer := string(out.Stdout)
		if (answer == "") != (c.has == nil) || out.Failed != "" {
			t.Errorf("%s: %s %s", c.what, answer, out.Failed)
		}
		for _, part := range c.has {
			if !strings.Contains(answer, part) {
				t.Errorf("%s: the answer does not name %q: %s", c.what, part, answer)
			}
		}
		if all := answer + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownWord) || len(v.notes) > 0 != (c.has != nil) {
			t.Errorf("%s: %s %q", c.what, answer, v.notes)
		}
	}
}
