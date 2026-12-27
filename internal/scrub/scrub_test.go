package scrub

import (
	"archive/zip"
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"mime/multipart"
	"strings"
	"testing"

	"claimtag/internal/match"
)

// Made up, like everything here. The key is put together, so that no scanner
// takes this file for a leak.
var (
	shaped   = "ghp_" + "FAKEscrub4f8Kq2ZxW7pLm9QrS3tUvXyZ1ab"
	password = "Zq7Lk2FAKEXw9Rt4Vn8Pc3"
	weak     = "supersecret"
)

func both(m *match.Matcher) *Scrubber {
	s := known(m)
	s.KnownOnly = false
	return s
}

func b64(data []byte) string { return base64.StdEncoding.EncodeToString(data) }

type obj = map[string]any
type list = []any

func text1(kind, s string) obj { return obj{"type": kind, "text": s} }

func encode(t testing.TB, v any) []byte {
	t.Helper()
	var b bytes.Buffer
	e := json.NewEncoder(&b)
	e.SetEscapeHTML(false)
	if err := e.Encode(v); err != nil {
		t.Fatal(err)
	}
	return bytes.TrimSpace(b.Bytes())
}

const signature = "EqQBCkgIBRABGAIiQL8mQh7Tz3kLmN5pQ7rS9tUvWxYzAbCdEfGhIjKlMnOpQrStUvWxYz0123456789FAKE=="

// The same conversation in the forms of the services: a user asks, the model
// reads .env with a tool, runs a command and calls a tool with a login.
func conversations() map[string]obj {
	env := "PORT=80\nDB_PASSWORD=" + weak + "\n"
	return map[string]obj{
		"anthropic": {
			"model": "m", "max_tokens": 1024, "stream": true,
			"system":   list{text1("text", "You are a tool. The deploy token is "+shaped+".")},
			"metadata": obj{"user_id": "user_0123456789abcdef0123456789abcdef_account__session_7d3f"},
			"tools":    list{obj{"name": "Bash", "description": "runs a command, for example with password=" + password, "input_schema": obj{"type": "object"}}},
			"messages": list{
				obj{"role": "user", "content": "log in with " + password + " please"},
				obj{"role": "assistant", "content": list{
					obj{"type": "thinking", "thinking": "I read the file.", "signature": signature},
					obj{"type": "tool_use", "id": "toolu_1", "name": "Read", "input": obj{"file_path": "/work/.env"}},
					obj{"type": "tool_use", "id": "toolu_2", "name": "Bash", "input": obj{"command": "op read op://shop/db/password"}},
					obj{"type": "tool_use", "id": "toolu_3", "name": "login", "input": obj{"user": "app", "password": password}}}},
				obj{"role": "user", "content": list{
					obj{"tool_use_id": "toolu_1", "type": "tool_result", "content": env},
					obj{"tool_use_id": "toolu_2", "type": "tool_result", "content": list{text1("text", "harbor-lantern-nutmeg-47")}},
					obj{"type": "image", "source": obj{"type": "base64", "media_type": "image/png", "data": "iVBORw0KGgoAAAANSUhEUgAAAAEAAAAB"}},
					text1("text", "and "+jsonSecret)}},
			},
		},
		"responses": {
			"model": "m", "stream": true, "store": false, "prompt_cache_key": "7d3f9a4e-0000-4000-8000-0123456789ab",
			"instructions": "You are a tool. The deploy token is " + shaped + ".",
			"input": list{
				obj{"type": "message", "role": "user", "content": list{text1("input_text", "log in with "+password+" please")}},
				obj{"type": "reasoning", "summary": list{}, "encrypted_content": signature},
				obj{"type": "function_call", "name": "shell", "call_id": "call_1", "arguments": `{"command":["cat",".env"]}`},
				obj{"type": "function_call_output", "call_id": "call_1", "output": env},
				obj{"type": "function_call", "name": "shell", "call_id": "call_2", "arguments": `{"command":["bash","-lc","op read op://shop/db/password"]}`},
				obj{"type": "function_call_output", "call_id": "call_2", "output": "harbor-lantern-nutmeg-47"},
				obj{"type": "function_call", "name": "login", "call_id": "call_3", "arguments": `{"user":"app","password":"` + password + `"}`},
				obj{"type": "message", "role": "user", "content": list{text1("input_text", "and "+jsonSecret)}},
			},
		},
		"chat": {
			"model": "m",
			"messages": list{
				obj{"role": "system", "content": "You are a tool. The deploy token is " + shaped + "."},
				obj{"role": "user", "content": "log in with " + password + " please"},
				obj{"role": "assistant", "tool_calls": list{
					obj{"id": "call_1", "type": "function", "function": obj{"name": "read_file", "arguments": `{"path":".env"}`}},
					obj{"id": "call_2", "type": "function", "function": obj{"name": "run", "arguments": `{"command":"op read op://shop/db/password"}`}},
					obj{"id": "call_3", "type": "function", "function": obj{"name": "login", "arguments": `{"user":"app","password":"` + password + `"}`}}}},
				obj{"role": "tool", "tool_call_id": "call_1", "content": env},
				obj{"role": "tool", "tool_call_id": "call_2", "content": "harbor-lantern-nutmeg-47"},
				obj{"role": "user", "content": "and " + jsonSecret},
			},
		},
		"gemini": {
			"systemInstruction": obj{"parts": list{obj{"text": "You are a tool. The deploy token is " + shaped + "."}}},
			"contents": list{
				obj{"role": "user", "parts": list{obj{"text": "log in with " + password + " please"}}},
				obj{"role": "model", "parts": list{
					obj{"functionCall": obj{"name": "read_file", "args": obj{"absolute_path": "/work/.env"}}, "thoughtSignature": signature},
					obj{"functionCall": obj{"name": "run_shell_command", "args": obj{"command": "op read op://shop/db/password"}}},
					obj{"functionCall": obj{"name": "login", "args": obj{"user": "app", "password": password}}}}},
				obj{"role": "user", "parts": list{
					obj{"functionResponse": obj{"name": "read_file", "response": obj{"output": env}}},
					obj{"functionResponse": obj{"name": "run_shell_command", "response": obj{"output": "harbor-lantern-nutmeg-47"}}},
					obj{"text": "and " + jsonSecret}}},
			},
		},
	}
}

func TestConversations(t *testing.T) {
	m := testMatcher(t)
	for name, conversation := range conversations() {
		t.Run(name, func(t *testing.T) {
			s := both(m)
			doc := encode(t, conversation)
			res, err := s.Body(doc, "application/json; charset=utf-8")
			if err != nil {
				t.Fatal(err)
			}
			out := string(res.Body)
			if !json.Valid(res.Body) {
				t.Fatalf("not JSON: %s", out)
			}
			for what, secret := range map[string]string{"a key with a known shape": shaped, "a value in a prompt and under a name": password,
				"a weak password in .env": weak, "what a password manager printed": "lantern", "an original of the vault": jsonSecret} {
				if strings.Contains(out, secret) {
					t.Errorf("%s went out: %s", what, out)
				}
			}
			if !strings.Contains(out, jsonMask) || len(res.Known) != 1 || len(res.Hidden) != 4 {
				t.Errorf("%d original(s) and %+v", len(res.Known), res.Hidden)
			}
			for _, stays := range []string{signature, "PORT=80", "DB_PASSWORD=[hidden by claimtag: a value (", "op://shop/db/password", `log in with [hidden by claimtag: a value (`} {
				if strings.Contains(string(doc), stays) != strings.Contains(out, stays) && !strings.HasPrefix(stays, "DB_") && !strings.HasPrefix(stays, "log") || strings.HasPrefix(stays, "DB_") && !strings.Contains(out, stays) {
					t.Errorf("%q is not in what went out: %s", stays, out)
				}
			}

			// The next request holds the same and one message more, with a new
			// secret in it. What was sent before is sent in the same bytes.
			const more, hidden = "and the password is Kx3Rm8FAKEVt5Wq1Bn", "and the password is [hidden by claimtag: a value (5)]"
			turn := func(text string) any {
				switch {
				case conversation["contents"] != nil:
					return obj{"role": "user", "parts": list{obj{"text": text}}}
				case conversation["input"] != nil:
					return obj{"role": "user", "content": list{text1("input_text", text)}}
				}
				return obj{"role": "user", "content": text}
			}
			for _, key := range []string{"messages", "input", "contents"} {
				if turns, ok := conversation[key].(list); ok {
					conversation[key] = append(turns, turn(more))
				}
			}
			next, err := s.Body(encode(t, conversation), "application/json")
			if err != nil {
				t.Fatal(err)
			}
			if before := strings.Replace(string(next.Body), ","+string(encode(t, turn(hidden))), "", 1); before != out {
				t.Errorf("what was sent before is not sent in the same bytes:\n%s\n%s", out, next.Body)
			}
			// What went out once holds nothing any more.
			if again, err := both(m).Body(res.Body, "application/json"); err != nil || again.Changed() != 0 || !bytes.Equal(again.Body, res.Body) {
				t.Errorf("a second pass still finds %+v (%v)", again.Hidden, err)
			}
		})
	}
}

// A password that the model made up is no news to the service. It stays, until
// it comes back out of a file that a tool read.
func TestWordsOfTheModel(t *testing.T) {
	m := testMatcher(t)
	const made = "Hq4Wn8FAKEZt2Lm6Xc"
	turns := list{
		obj{"role": "user", "content": "make a .env for the tests"},
		obj{"role": "assistant", "content": list{
			obj{"type": "thinking", "thinking": "JWT_SECRET=" + made + " will do", "signature": signature},
			obj{"type": "tool_use", "id": "t1", "name": "Write", "input": obj{"file_path": ".env", "content": "JWT_SECRET=" + made + "\n"}}}},
		obj{"role": "user", "content": list{obj{"type": "tool_result", "tool_use_id": "t1", "content": "written"}}},
	}
	s := both(m)
	doc := encode(t, obj{"messages": turns})
	res, err := s.Body(doc, "application/json")
	if err != nil || res.Changed() != 0 {
		t.Errorf("%v, %+v", err, res.Hidden)
	}
	turns = append(turns, obj{"role": "assistant", "content": list{obj{"type": "tool_use", "id": "t2", "name": "Read", "input": obj{"file_path": ".env"}}}},
		obj{"role": "user", "content": list{obj{"type": "tool_result", "tool_use_id": "t2", "content": "     1\tJWT_SECRET=" + made}}})
	res, err = s.Body(encode(t, obj{"messages": turns}), "application/json")
	if out := string(res.Body); err != nil || len(res.Hidden) != 1 || strings.Count(out, "[hidden by claimtag: a value (1)]") != 2 ||
		!strings.Contains(out, "JWT_SECRET="+made+" will do") { // what is signed cannot be changed
		t.Errorf("%v, %+v\n%s", err, res.Hidden, out)
	}
}

// Claude Code gives the model what a watched command prints in messages of
// their own. They are judged by what the command reads, like any output.
func TestWhatAWatchedCommandPrints(t *testing.T) {
	m := testMatcher(t)
	for _, c := range []struct {
		command, printed string
		hidden           int
	}{
		{"tail -f .env", "DB_PASSWORD=" + weak, 1},
		{"tail -f .env", "PORT=80\nDB_PASSWORD=" + weak + "\nHOST=a", 1},
		{"tail -f app.log", "password: " + password, 1},
		{"tail -f app.log", "GET / 200", 0},
		{"tail -f README.md", "DB_PASSWORD=" + weak, 0}, // an example
	} {
		started := func(call, task string) obj {
			return obj{"type": "tool_result", "tool_use_id": call, "content": "Monitor started (task " + task + ", expires in 20s unless the source ends first). You will be notified on each event."}
		}
		event := func(task, printed string) string {
			return "[SYSTEM NOTIFICATION - NOT USER INPUT]\n<task-notification>\n<task-id>" + task + "</task-id>\n<summary>Monitor event: \"look\"</summary>\n<event>" + printed + "</event>\n</task-notification>\n"
		}
		one, other := event("b1x", c.printed), event("b2y", "ready")
		ended := "<task-notification>\n<task-id>b2y</task-id>\n<status>completed</status>\n<summary>Monitor \"look\" stream ended</summary>\n</task-notification>\n"
		for _, last := range []obj{
			{"role": "user", "content": list{text1("text", "<system-reminder>\n"+one+"</system-reminder>")}},
			{"role": "user", "content": "<system-reminder>\n" + one + "</system-reminder>"},
			// How it goes out to the models that take such a message.
			{"role": "system", "content": list{text1("text", one+"\n"+other+"\n"+ended)}},
			{"role": "system", "content": other + "\n" + one},
		} {
			doc := encode(t, obj{"messages": list{
				obj{"role": "user", "content": "look"},
				obj{"role": "assistant", "content": list{obj{"type": "tool_use", "id": "t1", "name": "Monitor", "input": obj{"command": c.command, "description": "look"}},
					obj{"type": "tool_use", "id": "t2", "name": "Monitor", "input": obj{"command": "npm run dev", "description": "look"}}}},
				obj{"role": "user", "content": list{started("t1", "b1x"), started("t2", "b2y")}},
				last,
			}})
			res, err := both(m).Body(doc, "application/json")
			if err != nil || len(res.Hidden) != c.hidden || (c.hidden == 0) != bytes.Equal(res.Body, doc) ||
				c.hidden > 0 && (strings.Contains(string(res.Body), weak) || strings.Contains(string(res.Body), password)) {
				t.Errorf("%s printed %q, sent as %v: %v, %+v\n%s", c.command, c.printed, last["role"], err, res.Hidden, res.Body)
			}
		}
	}
}

// The fields that the services need to get back unchanged, and an ordinary
// conversation: not one byte is different.
func TestNothingElseIsChanged(t *testing.T) {
	m := testMatcher(t)
	doc := encode(t, obj{
		"model": "m", "temperature": 0.7, "max_tokens": 32000,
		"mcp_servers": list{obj{"type": "url", "url": "https://mcp.shop.test", "authorization_token": password}},
		"tools": list{obj{"type": "mcp", "server_url": "https://mcp.shop.test", "headers": obj{"Authorization": "Bearer " + password}},
			obj{"name": "x", "input_schema": obj{"properties": obj{"password": obj{"type": "string", "description": "the password"}}}}},
		"messages": list{
			obj{"role": "user", "content": list{text1("text", "Rename the function in src/login.go. The password is wrong, what now?\n\ttab \"quoted\" \\ é 😀")}},
			obj{"role": "assistant", "content": list{obj{"type": "redacted_thinking", "data": signature}, obj{"type": "thinking", "thinking": "Hm.", "signature": signature},
				obj{"type": "tool_use", "id": "toolu_01FAKE9x8y7z6w5v4u3t2s1r0q", "name": "Bash", "input": obj{"command": "git log -1", "timeout": 120000}}}},
			obj{"role": "user", "content": list{obj{"type": "tool_result", "tool_use_id": "toolu_01FAKE9x8y7z6w5v4u3t2s1r0q", "is_error": false,
				"content": "commit da39a3ee5e6b4b0d3255bfef95601890afd80709\nAuthor: A <a@shop.test>\n\n    login: read the password from $DB_PASSWORD\n"}}},
		},
	})
	res, err := both(m).Body(doc, "application/json")
	if err != nil || res.Changed() != 0 || &res.Body[0] != &doc[0] {
		t.Errorf("%v, changed: %+v\n%s", err, res.Hidden, res.Body)
	}
}

func TestOtherBodies(t *testing.T) {
	m := testMatcher(t)
	s := both(m)
	form := func(name string, data []byte) ([]byte, string) {
		var b bytes.Buffer
		w := multipart.NewWriter(&b)
		w.WriteField("purpose", "assistants")
		part, _ := w.CreateFormFile("file", name)
		part.Write(data)
		w.Close()
		return b.Bytes(), w.FormDataContentType()
	}
	zipped := func(text string) []byte {
		var b bytes.Buffer
		w := zip.NewWriter(&b)
		out, _ := w.Create("config/.env")
		out.Write([]byte(text))
		w.Close()
		return b.Bytes()
	}
	for _, c := range []struct {
		name string
		data []byte
		stop string
	}{
		{"notes.txt", []byte("nothing to see"), ""},
		{"notes.txt", []byte("it is " + jsonSecret), "an original of the vault"},
		{".env", []byte("DB_PASSWORD=" + weak), "a value under a name"},
		{"backup.zip", zipped("PORT=80 and nothing else"), ""},
		{"backup.zip", zipped("KEY=" + jsonSecret), "an original of the vault"},
		{"backup.zip", zipped("DB_PASSWORD=" + weak), "a value under a name"},
		{"tool", []byte("\x7fELF\x00\x00" + shaped + "\x00"), "GitHub token"},
	} {
		body, kind := form(c.name, c.data)
		res, err := s.Body(body, kind)
		var in *InFile
		switch {
		case c.stop == "" && (err != nil || !bytes.Equal(res.Body, body)):
			t.Errorf("%s: %v", c.name, err)
		case c.stop != "" && (!errors.As(err, &in) || !strings.Contains(in.What, c.stop)):
			t.Errorf("%s: %v, want %s", c.name, err, c.stop)
		case err != nil && (strings.Contains(err.Error(), jsonSecret) || strings.Contains(err.Error(), weak) || strings.Contains(err.Error(), shaped)):
			t.Errorf("%s: the error holds the secret", c.name)
		}
	}
	// The same files in a field of a JSON document.
	for _, c := range []struct {
		file any
		stop string
	}{
		{obj{"type": "input_file", "filename": "a.zip", "file_data": "data:application/zip;base64," + b64(zipped("DB_PASSWORD="+weak))}, "a value under a name"},
		{obj{"type": "input_file", "filename": "a.zip", "file_data": "data:application/zip;base64," + b64(zipped("PORT=80 and nothing else"))}, ""},
		{obj{"type": "input_file", "filename": ".env", "file_data": "data:text/plain;base64," + b64([]byte("DB_PASSWORD="+weak))}, "a value under a name"},
		{obj{"type": "document", "source": obj{"type": "base64", "media_type": "application/zip", "data": b64(zipped("KEY=" + jsonSecret))}}, "an original of the vault"},
		{obj{"inlineData": obj{"mimeType": "application/zip", "data": b64(zipped("KEY=" + shaped))}}, "GitHub token"},
		{obj{"type": "image", "source": obj{"type": "base64", "media_type": "image/png", "data": b64([]byte("\x89PNG\r\n\x1a\n" + shaped))}}, ""},
		{obj{"type": "input_file", "filename": "a.pdf", "file_data": "not base64 at all, whatever it says"}, ""},
	} {
		doc := encode(t, obj{"messages": list{obj{"role": "user", "content": list{c.file}}}})
		res, err := s.Body(doc, "application/json")
		var in *InFile
		if c.stop == "" && (err != nil || !bytes.Equal(res.Body, doc)) || c.stop != "" && (!errors.As(err, &in) || !strings.Contains(in.What, c.stop)) {
			t.Errorf("%.120s: %v, want %q", doc, err, c.stop)
		}
	}
	lines := `{"custom_id":"1","body":{"messages":[{"role":"user","content":"` + jsonSecret + `, password=` + password + `"}]}}` + "\n"
	res, err := s.Body([]byte(lines+lines), "application/x-ndjson")
	if err != nil || strings.Contains(string(res.Body), jsonSecret) || strings.Contains(string(res.Body), password) || len(res.Known) != 2 || len(res.Hidden) != 1 {
		t.Errorf("lines of JSON: %v, %+v\n%s", err, res.Hidden, res.Body)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(res.Body)), "\n") {
		if !json.Valid([]byte(line)) {
			t.Errorf("not JSON any more: %s", line)
		}
	}
	// One secret in two halves of a list cannot be told; one that is itself a
	// piece of JSON can, and has no mask.
	var b match.Builder
	b.Add("id", jsonMask, []byte(`"user":"app","pin":"77"`))
	odd := b.Build()
	defer odd.Close()
	if _, err := both(odd).Body([]byte(`{"a":{"user":"app","pin":"77"}}`), "application/json"); err != ErrAcross {
		t.Errorf("an original across two values: %v", err)
	}
	if _, err := s.Body([]byte(`{"a":`), "application/json"); err != ErrNotJSON {
		t.Errorf("half a document: %v", err)
	}
	closed := both(m)
	closed.Known = func([]byte) ([]byte, []match.Hit, bool) { return nil, nil, false }
	for _, kind := range []string{"application/json", "text/plain", "application/octet-stream"} {
		if _, err := closed.Body([]byte(`{"a":"some longer text"}`), kind); err != ErrLocked {
			t.Errorf("%s with a locked vault: %v", kind, err)
		}
	}
}

// long is a conversation of about n bytes, as an AI tool sends it.
func long(t testing.TB, n int) obj {
	var turns list
	for size, i := 0, 0; size < n; i++ {
		id := fmt.Sprintf("toolu_%d", i)
		var file strings.Builder
		for line := range 120 {
			fmt.Fprintf(&file, "%5d→\tif err := store.Save(ctx, order%d, options...); err != nil {\n", line+1, (line*i)%977)
		}
		turns = append(turns,
			obj{"role": "assistant", "content": list{text1("text", "I look at the next file."), obj{"type": "tool_use", "id": id, "name": "Read", "input": obj{"file_path": fmt.Sprintf("/work/src/file%d.go", i)}}}},
			obj{"role": "user", "content": list{obj{"type": "tool_result", "tool_use_id": id, "content": file.String()}}})
		size += file.Len() + 300
	}
	return obj{"model": "m", "messages": turns}
}

func BenchmarkFirstRequest(b *testing.B)  { benchmark(b, true) }
func BenchmarkSecondRequest(b *testing.B) { benchmark(b, false) }

func benchmark(b *testing.B, first bool) {
	m := testMatcher(b)
	doc := encode(b, long(b, 2<<20))
	s := both(m)
	s.JSON(doc)
	b.SetBytes(int64(len(doc)))
	for b.Loop() {
		if first {
			s = both(m)
		}
		if _, err := s.JSON(doc); err != nil {
			b.Fatal(err)
		}
	}
}
