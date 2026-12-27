package scrub

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"math/rand"
	"strings"
	"testing"

	"claimtag/internal/detect"
	"claimtag/internal/hook"
)

// The plugins of OpenCode, Kilo Code and Cline see a conversation before the
// tool turns it into a request, in the tool's own form. These tests are about
// what stands in no request of a service.

const (
	session  = "ses_5c3f1e2a9ffeXk3LmPq9RtYvWz"
	snapshot = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"
	picture  = "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk"
)

// part is one part of a message in OpenCode 1 and Kilo Code.
func part(kind string, more obj) obj {
	p := obj{"id": "prt_f3a2b1c4d001XyZaBcDeFgHiJk", "sessionID": session, "messageID": "msg_f3a2b1c4d001AbCdEfGhIjKlMn", "type": kind}
	for k, v := range more {
		p[k] = v
	}
	return p
}

// turn is one message there.
func turn(role string, parts ...any) obj {
	info := obj{"id": "msg_f3a2b1c4d001AbCdEfGhIjKlMn", "sessionID": session, "role": role, "agent": "build", "time": obj{"created": 1798300000000}}
	if role == "assistant" {
		info["path"] = obj{"cwd": "/work", "root": "/work"}
		info["cost"], info["modelID"], info["providerID"] = 0.0123, "m", "p"
		info["tokens"] = obj{"input": 12345678, "output": 512, "reasoning": 0, "cache": obj{"read": 0, "write": 0}}
	}
	return obj{"info": info, "parts": parts}
}

// ran is a call that came to an end, with its answer.
func ran(tool string, input obj, output string, metadata obj) obj {
	if metadata == nil {
		metadata = obj{}
	}
	return part("tool", obj{"tool": tool, "callID": "toolu_01FAKE9x8y7z6w5v4u3t2s1r0q", "state": obj{"status": "completed", "input": input, "output": output,
		"title": "done", "metadata": metadata, "time": obj{"start": 1798300000000, "end": 1798300000100}}})
}

// readBy is how the read tool of OpenCode 1 and Kilo Code gives a file back.
func readBy(path, text string) string {
	return "<path>" + path + "</path>\n<type>file</type>\n<content>\n" + text + "\n</content>"
}

// said is one message in Cline.
func said(role string, content ...any) obj {
	return obj{"id": "msg_1798300000000_7k3m9x", "role": role, "content": content, "createdAt": 1798300000000}
}

func called(id, tool string, input any) obj {
	return obj{"type": "tool-call", "toolCallId": id, "toolName": tool, "input": input}
}

// result is one of the results that a tool of Cline gives back for one call.
func result(query string, text any) obj {
	return obj{"query": query, "result": text, "success": true}
}

func returned(id, tool string, output any) obj {
	return obj{"type": "tool-result", "toolCallId": id, "toolName": tool, "output": output, "isError": false}
}

// converse is a call and its answer in the form of Amazon Bedrock, which
// OpenCode 2 hands over as it is.
func converse(input obj, output obj) list {
	return list{obj{"role": "assistant", "content": list{obj{"toolUse": obj{"toolUseId": "tooluse_1", "name": "x", "input": input}}}},
		obj{"role": "user", "content": list{obj{"toolResult": obj{"toolUseId": "tooluse_1", "status": "success", "content": list{output}}}}}}
}

// The conversation of TestConversations, in the forms of the tools.
func TestConversationsOfTools(t *testing.T) {
	const lantern = "harbor-lantern-nutmeg-47"
	env := "1: PORT=80\n2: DB_PASSWORD=" + weak + "\n\n(End of file - total 2 lines)"
	m := testMatcher(t)
	for name, c := range map[string]struct {
		conversation obj
		more         func(text string) any
		known        int
		stays        []string
	}{
		"OpenCode 1 and Kilo Code": {
			obj{"system": list{"You are a tool.", "The deploy token is " + shaped + "."}, "messages": list{
				turn("user", part("text", obj{"text": "log in with " + password + " please"})),
				turn("assistant", part("step-start", obj{"snapshot": snapshot}),
					part("reasoning", obj{"text": "I read the file.", "metadata": obj{"anthropic": obj{"signature": signature}}, "time": obj{"start": 1798300000000}}),
					ran("read", obj{"filePath": "/work/.env"}, readBy("/work/.env", env), obj{"preview": env, "truncated": false, "loaded": list{}}),
					ran("bash", obj{"command": "op read op://shop/db/password"}, lantern, obj{"output": lantern, "exit": 0, "truncated": false}),
					ran("login", obj{"user": "app", "password": password}, "welcome", nil),
					part("step-finish", obj{"reason": "tool-calls", "snapshot": snapshot, "cost": 0.0123, "tokens": obj{"input": 1, "output": 1}})),
				turn("user", part("file", obj{"mime": "image/png", "filename": "a.png", "url": "data:image/png;base64," + picture}), part("text", obj{"text": "and " + jsonSecret})),
			}},
			func(text string) any { return turn("user", part("text", obj{"text": text})) },
			1, []string{signature, "PORT=80", snapshot, session, picture, "op://shop/db/password", "12345678"},
		},
		"Cline": {
			obj{"system": "You are a tool. The deploy token is " + shaped + ".", "messages": list{
				said("user", text1("text", "log in with "+password+" please")),
				said("assistant", obj{"type": "reasoning", "text": "I read the file.", "metadata": obj{"signature": signature}},
					called("c1", "read_files", obj{"files": list{obj{"path": "/work/.env"}, obj{"path": "/work/README.md"}}}),
					called("c2", "run_commands", obj{"commands": list{"op read op://shop/db/password", "ls"}}),
					called("c3", "login", obj{"user": "app", "password": password})),
				said("tool", returned("c1", "read_files", list{result("/work/.env", "1 | PORT=80\n2 | DB_PASSWORD="+weak), result("/work/README.md", "1 | # Shop")})),
				said("tool", returned("c2", "run_commands", list{result("op read op://shop/db/password", lantern), result("ls", "README.md")})),
				said("tool", returned("c3", "login", obj{"message": "welcome"})),
				said("user", obj{"type": "image", "image": picture, "mediaType": "image/png"}, text1("text", "and "+jsonSecret)),
			}},
			func(text string) any { return said("user", text1("text", text)) },
			1, []string{signature, "PORT=80", picture, "op://shop/db/password", "/work/README.md", "# Shop"},
		},
		// What its plugin asks about where no request can be looked at. The
		// instructions are the first message, and stand beside it once more.
		"OpenCode 2, by its messages": {
			obj{"messages": list{
				obj{"role": "system", "content": list{obj{"type": "text", "text": "You are a tool. The deploy token is " + shaped + ".",
					"metadata": obj{"experimental": obj{"instructions": list{obj{"text": "The deploy token is " + shaped + "."}}}}}}, "options": obj{}},
				obj{"role": "user", "content": list{text1("text", "log in with "+password+" please")}},
				obj{"role": "assistant", "content": list{
					obj{"type": "reasoning", "text": "I read the file.", "metadata": obj{"anthropic": obj{"signature": signature}}},
					obj{"type": "tool-call", "id": "c1", "name": "read", "input": obj{"path": "/work/.env"}},
					obj{"type": "tool-call", "id": "c2", "name": "shell", "input": obj{"command": "op read op://shop/db/password"}},
					obj{"type": "tool-call", "id": "c3", "name": "login", "input": obj{"user": "app", "password": password}}}},
				obj{"role": "tool", "content": list{
					obj{"type": "tool-result", "id": "c1", "name": "read", "result": obj{"type": "text", "value": env}},
					obj{"type": "tool-result", "id": "c2", "name": "shell", "result": obj{"type": "content", "value": list{text1("text", lantern)}}},
					obj{"type": "tool-result", "id": "c3", "name": "login", "result": obj{"type": "json", "value": obj{"message": "welcome"}}}}},
				obj{"role": "user", "content": list{obj{"type": "media", "mediaType": "image/png", "data": picture}, text1("text", "and "+jsonSecret)}},
			}},
			func(text string) any { return obj{"role": "user", "content": list{text1("text", text)}} },
			1, []string{signature, "PORT=80", picture, "op://shop/db/password"},
		},
	} {
		t.Run(name, func(t *testing.T) {
			s := both(m)
			doc := encode(t, c.conversation)
			res, err := s.Body(doc, "application/json")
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
			if !strings.Contains(out, jsonMask) || len(res.Known) != c.known || len(res.Hidden) != 4 {
				t.Errorf("%d original(s) and %+v", len(res.Known), res.Hidden)
			}
			for _, stays := range append(c.stays, "log in with [hidden by claimtag: a value (", "DB_PASSWORD=[hidden by claimtag: a value (") {
				if !strings.Contains(out, stays) {
					t.Errorf("%q is not in what went out: %s", stays, out)
				}
			}
			// One message more, with a new secret: what was sent before is sent
			// in the same bytes.
			const more, hidden = "and the password is Kx3Rm8FAKEVt5Wq1Bn", "and the password is [hidden by claimtag: a value (5)]"
			c.conversation["messages"] = append(c.conversation["messages"].(list), c.more(more))
			next, err := s.Body(encode(t, c.conversation), "application/json")
			if err != nil {
				t.Fatal(err)
			}
			if before := strings.Replace(string(next.Body), ","+string(encode(t, c.more(hidden))), "", 1); before != out {
				t.Errorf("what was sent before is not sent in the same bytes:\n%s\n%s", out, next.Body)
			}
			if again, err := both(m).Body(res.Body, "application/json"); err != nil || again.Changed() != 0 || !bytes.Equal(again.Body, res.Body) {
				t.Errorf("a second pass still finds %+v (%v)", again.Hidden, err)
			}
		})
	}
}

// What a user types with ! stands in the conversation as a call of the model, and
// so does the order for a subagent. OpenCode and Kilo Code number these calls
// themselves. A call that the service numbered is the model's own.
func TestCallsThatTheUserWrote(t *testing.T) {
	const byTool = "01MAVVAYT6R7DZ156BTD5M8JEQ"
	forms := map[string]func(id, tool string, input obj) any{
		"OpenCode": func(id, tool string, input obj) any {
			one := ran(tool, input, "done", obj{"output": "done", "description": ""})
			one["callID"] = id
			return turn("assistant", part("step-start", obj{}), one)
		},
		"Anthropic": func(id, tool string, input obj) any {
			return obj{"role": "assistant", "content": list{obj{"type": "tool_use", "id": id, "name": tool, "input": input}}}
		},
		"OpenAI, Chat Completions": func(id, tool string, input obj) any {
			return obj{"role": "assistant", "content": "", "tool_calls": list{obj{"id": id, "type": "function", "function": obj{"name": tool, "arguments": string(encode(t, input))}}}}
		},
		"OpenAI, Responses": func(id, tool string, input obj) any {
			return obj{"type": "function_call", "call_id": id, "name": tool, "arguments": string(encode(t, input))}
		},
		"Bedrock": func(id, tool string, input obj) any {
			return obj{"role": "assistant", "content": list{obj{"toolUse": obj{"toolUseId": id, "name": tool, "input": input}}}}
		},
	}
	for name, form := range forms {
		for _, c := range []struct {
			tool  string
			input obj
			stays string
		}{
			{"bash", obj{"command": "DB_PASSWORD=" + password + " ./deploy.sh"}, "./deploy.sh"},
			{"bash", obj{"command": "mysql --password=" + password + " shop"}, " shop"},
			{"task", obj{"prompt": "log in with password: " + password, "description": "look", "subagent_type": "general"}, "log in with"},
			{"bash", obj{"command": "git log --oneline -3; ls /home/dev/shop", "workdir": "/home/dev/shop"}, "git log --oneline -3; ls /home/dev/shop"},
		} {
			for _, id := range []string{byTool, "toolu_01FAKE9x8y7z6w5v4u3t2s1r0q", "call_FAKE8Jk2Lm4Np6Qr8St0Uv2W"} {
				doc := encode(t, obj{"messages": list{form(id, c.tool, c.input), obj{"role": "user", "content": "go on"}}})
				res, err := both(testMatcher(t)).Body(doc, "application/json")
				if err != nil {
					t.Fatal(err)
				}
				out, hidden := string(res.Body), 0
				if id == byTool && strings.Contains(string(doc), password) {
					hidden = 1
				}
				if len(res.Hidden) != hidden || hidden == 1 && strings.Contains(out, password) || hidden == 0 && out != string(doc) {
					t.Errorf("%s, %s, %v: %d value(s) taken out: %s", name, id, c.input, len(res.Hidden), out)
				}
				for _, stays := range []string{id, c.tool, c.stays} {
					if !strings.Contains(out, stays) {
						t.Errorf("%s, %s, %v: %q is gone: %s", name, id, c.input, stays, out)
					}
				}
			}
		}
	}
}

// What came back from a tool is judged by what the tool was asked for. Each
// line is one text of a conversation, and what has to become of it.
func TestAnswersAreJudgedByTheirCall(t *testing.T) {
	const lantern = "harbor-lantern-nutmeg-47"
	line := "DB_PASSWORD=" + weak
	const attached = `Called the Read tool with the following input: {"filePath":"/work/`
	typed := func(text string) obj { return part("text", obj{"text": text}) }
	itself := func(text string) obj { return part("text", obj{"text": text, "synthetic": true}) }
	failed := func(tool string, input obj, text string, metadata obj) obj {
		return part("tool", obj{"tool": tool, "callID": "c", "state": obj{"status": "error", "input": input, "error": text, "metadata": metadata, "time": obj{"start": 1, "end": 2}}})
	}
	// Two files read, or two commands run, with one call.
	two := func(tool string, input any, results ...any) list {
		return list{said("assistant", called("c1", tool, input)), said("tool", returned("c1", tool, list(results)))}
	}
	long := "cat " + strings.Repeat("a", 190) + " ... [command truncated: 40 more chars; full command is in the tool call input]"
	for _, c := range []struct {
		what     string
		messages list
		hidden   int
	}{
		// OpenCode 1 and Kilo Code.
		{"a file with logins", list{turn("assistant", ran("read", obj{"filePath": "/work/.env"}, readBy("/work/.env", "1: "+line), nil))}, 1},
		{"a command that shows one", list{turn("assistant", ran("bash", obj{"command": "cat /work/.env"}, line, nil))}, 1},
		{"a command that prints a secret", list{turn("assistant", ran("bash", obj{"command": "op read op://shop/db/password"}, lantern, nil))}, 1},
		{"a command that prints none", list{turn("assistant", ran("bash", obj{"command": "hostname"}, lantern, nil))}, 0},
		{"an example in a README", list{turn("assistant", ran("read", obj{"filePath": "/work/README.md"}, readBy("/work/README.md", "1: "+line), nil))}, 0},
		{"what is kept beside the output", list{turn("assistant", ran("bash", obj{"command": "cat .env"}, "", obj{"output": line, "exit": 0}))}, 1},
		{"what is kept of an edit", list{turn("assistant", ran("edit", obj{"filePath": "/work/.env", "oldString": "PORT=80", "newString": "PORT=81"}, "Edit applied successfully.",
			obj{"filediff": obj{"file": "/work/.env", "before": "PORT=80\n" + line + "\n", "after": "PORT=81\n" + line + "\n"}}))}, 1},
		{"a field of an answer", list{turn("assistant", ran("shop_login", obj{"user": "app"}, "ok", obj{"password": password}))}, 1},
		{"a call that failed", list{turn("assistant", failed("bash", obj{"command": "cat .env"}, "exit 1: "+line, nil))}, 1},
		{"a call that failed, alone", list{turn("assistant", failed("bash", obj{"command": "vault read secret/db"}, lantern, nil))}, 1},
		{"a call that was cut off", list{turn("assistant", failed("bash", obj{"command": "op read op://shop/db/password"}, "Tool execution aborted", obj{"interrupted": true, "output": lantern}))}, 1},
		{"a file that a prompt names", list{turn("user", typed("look at @.env"), itself(attached+`.env"}`), itself("1: "+lantern+"\n2: "+line), part("file", obj{"mime": "text/plain", "filename": ".env", "url": "file:///work/.env"}))}, 1},
		{"a README that a prompt names", list{turn("user", typed("look at @README.md"), itself(attached+`README.md","offset":1}`), itself(line))}, 0},
		{"a text after a file", list{turn("user", itself(attached+`README.md"}`), itself("# Shop"), typed(line))}, 1},
		{"a text after a file, by the tool", list{turn("user", itself(attached+`README.md"}`), itself("# Shop"), itself(line))}, 1},
		{"a text after what was typed", list{turn("user", itself(attached+`README.md"}`), typed("and now"), itself(line))}, 1},
		{"a text after a picture", list{turn("user", itself(attached+`README.md"}`), part("file", obj{"mime": "image/png", "url": "data:image/png;base64," + picture}), itself(line))}, 1},
		{"a text in the next message", list{turn("user", itself(attached+`README.md"}`)), turn("user", itself(line))}, 1},
		{"a task for an agent", list{turn("user", part("subtask", obj{"prompt": "log in with " + password + " please", "description": "log in", "agent": "general"}))}, 1},
		{"a file as an address", list{turn("user", part("file", obj{"mime": "text/plain", "filename": ".env", "url": "data:text/plain;base64," + b64([]byte("PORT=80\nDB_PASSWORD="+password+"\n"))}))}, 1},
		{"what the model wrote", list{turn("assistant", part("text", obj{"text": "Put DB_PASSWORD=" + password + " into .env"}))}, 0},
		{"what the model asked for", list{turn("assistant", ran("write", obj{"filePath": "/work/.env", "content": "DB_PASSWORD=" + password}, "Wrote file successfully.", nil))}, 0},

		// Cline.
		{"cline: one of two files", two("read_files", obj{"files": list{obj{"path": "/work/README.md"}, obj{"path": "/work/.env", "start_line": 1, "end_line": 9}}},
			result("/work/README.md", "1 | "+line), result("/work/.env:1-9", "1 | DB_PASSWORD="+weak+"9")), 1},
		{"cline: to the end of a file", two("read_files", obj{"files": list{obj{"path": "/work/.env", "start_line": 3}}}, result("/work/.env:3-EOF", "3 | "+line)), 1},
		{"cline: paths", two("read_files", obj{"paths": list{"/work/a.go", "/work/.env"}}, result("/work/a.go", "1 | package a"), result("/work/.env", "1 | "+line)), 1},
		{"cline: one path", two("read_files", obj{"file_paths": "/work/.env"}, result("/work/.env", "1 | "+line)), 1},
		{"cline: a path alone", two("read_files", "/work/.env", result("/work/.env", "1 | "+line)), 1},
		{"cline: a README", two("read_files", obj{"files": list{obj{"path": "/work/README.md"}}}, result("/work/README.md", "1 | "+line)), 0},
		{"cline: a file with an image", two("read_files", obj{"files": list{obj{"path": "/work/.env"}}}, result("/work/.env", list{text1("text", line), obj{"type": "image", "data": picture, "mediaType": "image/png"}})), 1},
		{"cline: one of two commands", two("run_commands", obj{"commands": list{"hostname", "op read op://shop/db/password"}}, result("hostname", lantern+"1"), result("op read op://shop/db/password", lantern)), 1},
		{"cline: a program and its arguments", two("run_commands", obj{"commands": list{obj{"command": "cat", "args": list{"/work/.env"}}}}, result("cat /work/.env", line)), 1},
		{"cline: a program and its arguments, alone", two("run_commands", obj{"command": "vault", "args": list{"read", "secret/db"}}, result("vault read secret/db", lantern)), 1},
		{"cline: a command alone", two("run_commands", "op read op://shop/db/password", result("op read op://shop/db/password", lantern)), 1},
		{"cline: commands in a list", two("run_commands", list{"ls", "op read op://shop/db/password"}, result("ls", "a"), result("op read op://shop/db/password", lantern)), 1},
		{"cline: a command that is cut in the answer", two("run_commands", obj{"commands": list{"cat " + strings.Repeat("a", 220) + " .env", "ls"}}, result(long, line)), 1},
		{"cline: a list of texts as the answer", two("run_commands", obj{"cmd": "op read op://shop/db/password"}, lantern), 1},
		{"cline: a text as the answer", list{said("assistant", called("c1", "run_commands", obj{"cmd": "op read op://shop/db/password"})), said("tool", returned("c1", "run_commands", lantern))}, 1},
		{"cline: a command that failed", two("run_commands", obj{"commands": list{"cat .env"}}, obj{"query": "cat .env", "result": line, "error": "exit code 1", "success": false}), 1},
		{"cline: a field of an answer", list{said("assistant", called("c1", "shop", obj{})), said("tool", returned("c1", "shop", obj{"password": password, "note": "keep it"}))}, 1},
		{"cline: a file in a message", list{said("user", obj{"type": "file", "path": "/work/.env", "content": line})}, 1},
		{"cline: a README in a message", list{said("user", obj{"type": "file", "path": "/work/README.md", "content": line})}, 0},
		{"bedrock: a file with logins", converse(obj{"filePath": "/work/.env"}, obj{"text": "1: " + line}), 1},
		{"bedrock: a README", converse(obj{"filePath": "/work/README.md"}, obj{"text": "1: " + line}), 0},
		{"bedrock: a command that prints a secret", converse(obj{"command": "op read op://shop/db/password"}, obj{"text": lantern}), 1},
		{"bedrock: a field of an answer", converse(obj{"user": "app"}, obj{"json": obj{"password": password}}), 1},
		{"bedrock: what the model asked for", converse(obj{"password": password}, obj{"text": "welcome"}), 0},

		{"cline: what the model wrote", list{said("assistant", text1("text", "Put DB_PASSWORD="+password+" into .env"))}, 0},
		{"cline: what the model asked for", list{said("assistant", called("c1", "editor", obj{"path": "/work/.env", "new_text": "DB_PASSWORD=" + password}))}, 0},
	} {
		doc := encode(t, obj{"messages": c.messages})
		m := testMatcher(t)
		res, err := both(m).Body(doc, "application/json")
		if err != nil || len(res.Hidden) != c.hidden || (c.hidden == 0) != bytes.Equal(res.Body, doc) {
			t.Errorf("%s: %v, %+v\n%s", c.what, err, res.Hidden, res.Body)
		}
	}
}

// A secret that was found is taken out of the words of the model as well, but
// not where the service signed them: it refuses them when a letter is
// different. What it wants back unchanged stands beside them.
func TestSignedWordsInTools(t *testing.T) {
	m := testMatcher(t)
	says := "the password is " + password
	for _, c := range []struct {
		what   string
		words  any
		stands bool
	}{
		{"opencode, signed", turn("assistant", part("reasoning", obj{"text": says, "metadata": obj{"anthropic": obj{"signature": signature}}})), true},
		{"opencode, encrypted", turn("assistant", part("reasoning", obj{"text": says, "metadata": obj{"openai": obj{"itemId": "rs_1", "reasoningEncryptedContent": signature}}})), true},
		{"opencode, not signed", turn("assistant", part("reasoning", obj{"text": says})), false},
		{"opencode, nothing about it", turn("assistant", part("reasoning", obj{"text": says, "metadata": obj{}})), false},
		{"opencode, what the service said of a text", turn("assistant", part("text", obj{"text": "done", "metadata": obj{"x": obj{"note": says}}})), true},
		{"bedrock, signed", obj{"role": "assistant", "content": list{obj{"reasoningContent": obj{"reasoningText": obj{"text": says, "signature": signature}}}}}, true},
		{"cline, signed", said("assistant", obj{"type": "reasoning", "text": says, "metadata": obj{"signature": signature}}), true},
		{"cline, not signed", said("assistant", obj{"type": "reasoning", "text": says}), false},
		{"cline, a call", said("assistant", obj{"type": "tool-call", "toolCallId": "c", "toolName": "x", "input": obj{"note": says}}), false},
	} {
		doc := encode(t, obj{"messages": list{turn("user", part("text", obj{"text": "password=" + password})), c.words}})
		res, err := both(m).Body(doc, "application/json")
		words := string(encode(t, c.words))
		if err != nil || len(res.Hidden) != 1 || strings.Contains(string(res.Body), words) != c.stands || strings.Contains(string(res.Body), says) != c.stands {
			t.Errorf("%s: %v, %+v\n%s", c.what, err, res.Hidden, res.Body)
		}
		// An original of the vault does not stay there either.
		known := strings.ReplaceAll(string(doc), password, jsonSecret)
		if res, err := both(m).Body([]byte(known), "application/json"); err != nil || strings.Contains(string(res.Body), jsonSecret) || len(res.Known) != 2 {
			t.Errorf("%s, with an original: %v\n%s", c.what, err, res.Body)
		}
	}
}

// Files that stand in a message: a picture is no text, and an archive is
// looked into. What only says that it is a picture is read all the same.
func TestFilesInTheMessagesOfTools(t *testing.T) {
	m := testMatcher(t)
	noise := strings.Repeat("Zk3LmPq9RtYvWz7AbCdEfGhIjKlMn+/5", 40) + "ghp_" + "FAKEscrub4f8Kq2ZxW7pLm9QrS3tUvXyZ1ab" + strings.Repeat("Q", 24)
	for _, c := range []struct {
		what   string
		part   obj
		hidden int
		stop   string
	}{
		{"a picture", part("file", obj{"mime": "image/png", "filename": "a.png", "url": "data:image/png;base64,iVBORw0KGgo" + noise}), 0, ""},
		{"a picture in a call", ran("read", obj{"filePath": "a.png"}, "Image read successfully", nil), 0, ""},
		{"an archive", part("file", obj{"mime": "application/zip", "filename": "a.zip", "url": "data:application/zip;base64," + b64(zipOf(t, "config/.env", "DB_PASSWORD="+weak))}), 0, "a value under a name"},
		{"an archive with an original", part("file", obj{"mime": "application/zip", "filename": "a.zip", "url": "data:application/zip;base64," + b64(zipOf(t, "a", jsonSecret))}), 0, "an original of the vault"},
		{"an archive with nothing", part("file", obj{"mime": "application/zip", "filename": "a.zip", "url": "data:application/zip;base64," + b64(zipOf(t, "a", "PORT=80 and nothing else"))}), 0, ""},
		{"bedrock: a picture", obj{"image": obj{"format": "png", "source": obj{"bytes": "iVBORw0KGgo" + noise}}}, 0, ""},
		{"bedrock: a document", obj{"document": obj{"format": "docx", "name": "a", "source": obj{"bytes": b64(zipOf(t, "word/document.xml", "<w:t>"+jsonSecret+"</w:t>"))}}}, 0, "an original of the vault"},
		{"an address with a login", part("file", obj{"mime": "image/png", "url": "https://app:" + password + "@shop.test/a.png"}), 1, ""},
		{"a text that says it is a picture", obj{"type": "media", "media": obj{"mediaType": "image/png", "note": "password=" + password}}, 1, ""},
		{"cline: what the model painted", obj{"type": "media", "media": obj{"id": "m1", "modality": "image", "mediaType": "image/png", "source": obj{"type": "base64", "data": "iVBORw0KGgo" + noise}}}, 0, ""},
	} {
		p := c.part
		if c.what == "a picture in a call" {
			p["state"].(obj)["attachments"] = list{part("file", obj{"mime": "image/png", "url": "data:image/png;base64,iVBORw0KGgo" + noise})}
		}
		doc := encode(t, obj{"messages": list{turn("user", p)}})
		res, err := both(m).Body(doc, "application/json")
		var in *InFile
		if c.stop != "" {
			if !errors.As(err, &in) || !strings.Contains(in.What, c.stop) || strings.Contains(err.Error(), weak) || strings.Contains(err.Error(), jsonSecret) {
				t.Errorf("%s: %v, want %s", c.what, err, c.stop)
			}
			continue
		}
		if err != nil || len(res.Hidden) != c.hidden || (c.hidden == 0) != bytes.Equal(res.Body, doc) {
			t.Errorf("%s: %v, %+v\n%.300s", c.what, err, res.Hidden, res.Body)
		}
	}
}

// A hook has hidden a value in what a tool printed, and the request holds its
// note. The note is no value, also where each line has its number in front.
// This holds for the forms of the services as well.
func TestNotesOfHooksStay(t *testing.T) {
	m := testMatcher(t)
	line := "DB_PASSWORD=[hidden by claimtag: a value (3)]"
	for _, text := range []string{line, "PORT=80\n" + line + "\nA=b", "     1\tPORT=80\n     2\t" + line, "1: PORT=80\n2: " + line, "1 | PORT=80\n2 | " + line, ".env:2:" + line, "2: DB_PASSWORD=\"[hidden by claimtag: a value (3)]\""} {
		for _, messages := range []list{{turn("assistant", ran("bash", obj{"command": "cat -n .env"}, text, nil))},
			{obj{"role": "assistant", "content": list{obj{"type": "tool_use", "id": "t1", "name": "Read", "input": obj{"file_path": "/work/.env"}}}},
				obj{"role": "user", "content": list{obj{"type": "tool_result", "tool_use_id": "t1", "content": text}}}}} {
			doc := encode(t, obj{"messages": messages})
			if res, err := both(m).Body(doc, "application/json"); err != nil || res.Changed() != 0 || !bytes.Equal(res.Body, doc) {
				t.Errorf("%q: %v, %+v\n%s", text, err, res.Hidden, res.Body)
			}
		}
	}
}

// OpenCode writes a summary of what was changed into a message that was sent
// long ago. That is not sent, and must not change the numbers of the notes in
// what is.
func TestWhatIsKeptBesideAMessageComesLast(t *testing.T) {
	m := testMatcher(t)
	doc := func(info obj) []byte {
		first := turn("user", part("text", obj{"text": "log in with " + password + " please"}))
		for k, v := range info {
			first["info"].(obj)[k] = v
		}
		return encode(t, obj{"messages": list{first, turn("assistant", ran("read", obj{"filePath": "/work/.env"}, readBy("/work/.env", "1: DB_PASSWORD="+weak), nil))}})
	}
	before, err := both(m).Body(doc(nil), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	after, err := both(m).Body(doc(obj{"summary": obj{"title": "login", "diffs": list{obj{"file": "a.sh", "before": "", "after": "export API_TOKEN=Kx3Rm8FAKEVt5Wq1BnTz\n"}}}}), "application/json")
	if err != nil {
		t.Fatal(err)
	}
	parts := func(body []byte) string {
		var d struct {
			Messages []struct{ Parts json.RawMessage }
		}
		if err := json.Unmarshal(body, &d); err != nil {
			t.Fatal(err)
		}
		return string(d.Messages[0].Parts) + string(d.Messages[1].Parts)
	}
	if len(before.Hidden) != 2 || len(after.Hidden) != 3 || strings.Contains(string(after.Body), "Kx3Rm8FAKE") || parts(before.Body) != parts(after.Body) {
		t.Errorf("%+v\n%+v\n%s\n%s", before.Hidden, after.Hidden, before.Body, after.Body)
	}
}

// What a call was, in every way that its arguments can be written.
func TestReadCall(t *testing.T) {
	for _, c := range []struct{ tool, args, file string }{
		{"", `{"file_path":"/w/.env"}`, "/w/.env"},
		{"", `{"filePath":"/w/.env","offset":1}`, "/w/.env"},
		{"", `{"command":["cat","/w/.env"]}`, "/w/.env"},
		{"", `{"command":"cat","args":["/w/.env"]}`, "/w/.env"},
		{"", `{"command":"cat","args":"/w/.env"}`, "/w/.env"},
		{"", `{"commands":["ls",{"command":"cat","args":["/w/.env"]}]}`, "/w/.env"},
		{"", `{"commands":"cat /w/.env"}`, "/w/.env"},
		{"", `{"commands":{"command":"cat","args":["/w/.env"]}}`, "/w/.env"},
		{"", `{"files":["/w/a.go","/w/.env"]}`, "/w/.env"},
		{"", `{"files":[{"path":"/w/a.go"},{"filePath":"/w/.env"}]}`, "/w/.env"},
		{"", `{"files":{"file_path":"/w/.env"}}`, "/w/.env"},
		{"", `{"paths":["/w/.env"]}`, "/w/.env"},
		{"", `{"files":["/w/a.go"]}`, "/w/a.go"},
		{"", `{"files":["/w/a.go","/w/b.go"]}`, ""},
		{"", `{"files":[1,null,{"path":2}],"commands":[3,null,{"args":4}]}`, ""},
		{"", `"{\"path\":\"/w/.env\"}"`, "/w/.env"},
		{"", `"cat /w/.env"`, "/w/.env"},
		{"read_files", `"/w/.env"`, "/w/.env"},
		{"read_files", `["/w/a.go","/w/.env"]`, "/w/.env"},
		{"read_files", `[{"path":"/w/.env"}]`, "/w/.env"},
		{"run_commands", `["ls","cat /w/.env"]`, "/w/.env"},
		{"search_codebase", `["DB_",".env"]`, ""},
		{"search_codebase", `".env"`, ""},
		{"other", `[".env"]`, ""},
		{"", `12`, ""},
		{"", `null`, ""},
	} {
		if got := readCall([]byte(c.args), c.tool); got.file != c.file || got.is != detect.Whole {
			t.Errorf("%s %s: %+v, want the file %q", c.tool, c.args, got, c.file)
		}
	}
	if file, is := hook.Source("op read op://a/b/c", nil, false); file != "" || is != detect.Secret {
		t.Fatalf("the test's own idea of a command that prints a secret is wrong: %q, %v", file, is)
	}
	for _, args := range []string{`{"commands":["ls","op read op://a/b/c"]}`, `{"command":"op","args":["read","op://a/b/c"]}`, `{"command":["kubectl","get","secret"]}`} {
		if got := readCall([]byte(args), ""); got.is != detect.Secret {
			t.Errorf("%s: %+v, want a secret", args, got)
		}
	}
}

// A long conversation of ordinary work, in both forms: nothing in it is
// changed.
func TestNothingElseIsChangedForTools(t *testing.T) {
	m := testMatcher(t)
	source := "1: package shop\n2: \n3: // Password checks the password.\n4: func Password(p string) error { return check(p, os.Getenv(\"DB_PASSWORD\")) }"
	log := "commit da39a3ee5e6b4b0d3255bfef95601890afd80709\nAuthor: A <a@shop.test>\n\n    login: read the password from $DB_PASSWORD\n"
	for name, doc := range map[string][]byte{
		"OpenCode 1 and Kilo Code": encode(t, obj{"system": list{"You are a tool."}, "messages": list{
			turn("user", part("text", obj{"text": "Rename the function in src/login.go. The password is wrong, what now?"})),
			turn("assistant", part("step-start", obj{"snapshot": snapshot}), part("reasoning", obj{"text": "Hm.", "metadata": obj{"openai": obj{"itemId": "rs_0a1b2c3d4e5f6a7b8c9d", "reasoningEncryptedContent": signature}}}),
				ran("read", obj{"filePath": "/work/src/login.go"}, readBy("/work/src/login.go", source), obj{"preview": source, "display": obj{"type": "file", "path": "/work/src/login.go", "text": source}}),
				ran("bash", obj{"command": "git log -1", "description": "Shows the last commit"}, log, obj{"output": log, "exit": 0}),
				ran("task", obj{"description": "look", "prompt": "look at it", "subagent_type": "general"}, "task_id: "+session+"\n\n<task_result>\ndone\n</task_result>", obj{"sessionId": session}),
				part("patch", obj{"hash": snapshot, "files": list{"/work/src/login.go"}}),
				part("step-finish", obj{"reason": "stop", "snapshot": snapshot, "cost": 0.0123, "tokens": obj{"input": 1, "output": 1}})),
		}}),
		"Cline": encode(t, obj{"system": "You are a tool.", "messages": list{
			said("user", text1("text", "Rename the function in src/login.go. The password is wrong, what now?")),
			said("assistant", obj{"type": "reasoning", "text": "Hm.", "metadata": obj{"signature": signature}}, called("toolu_01FAKE9x8y7z6w5v4u3t2s1r0q", "read_files", obj{"files": list{obj{"path": "/work/src/login.go"}}}),
				called("c2", "run_commands", obj{"commands": list{"git log -1"}}), called("c3", "search_codebase", obj{"queries": list{"password"}})),
			said("tool", returned("toolu_01FAKE9x8y7z6w5v4u3t2s1r0q", "read_files", list{result("/work/src/login.go", source)})),
			said("tool", returned("c2", "run_commands", list{result("git log -1", log)})),
			said("tool", returned("c3", "search_codebase", list{result("password", "Found 1 result for pattern: password\n\nsrc/login.go:4:6\n> 4: func Password(p string) error {\n")})),
		}}),
	} {
		res, err := both(m).Body(doc, "application/json")
		if err != nil || res.Changed() != 0 || &res.Body[0] != &doc[0] {
			t.Errorf("%s: %v, changed: %+v\n%s", name, err, res.Hidden, res.Body)
		}
	}
}

// The names of the tools' forms in any order, with any value, also ones that no
// tool writes. The document stays one, and no original is left in it. A second
// look at what came out finds nothing.
func TestManyMessagesOfTools(t *testing.T) {
	m := testMatcher(t)
	rng := rand.New(rand.NewSource(11))
	keys := []string{"info", "parts", "role", "type", "state", "input", "output", "error", "metadata", "raw", "tool", "toolName", "toolCallId", "callID", "toolUseId", "toolUse", "toolResult",
		"query", "path", "content", "result", "synthetic", "mime", "mediaType", "url", "json", "bytes", "prompt", "command", "commands", "args", "files", "attachments", "text", "id", "name", "value"}
	values := []any{"", "tool", "tool-call", "tool-result", "tool_result", "reasoning", "file", "text", "subtask", "assistant", "user", "read_files", "run_commands", "image/png", "text/plain", "completed", "error", "c1",
		"/work/.env", "/work/.env:1-EOF", "cat .env", "op read op://a/b/c", "Called the Read tool with the following input: {\"filePath\":\".env\"}", "Called the x tool with the following input: [", "data:image/png;base64," + picture,
		true, false, nil, 7, 1798300000000, []any{}, obj{}, "log in with " + password + " please", jsonSecret, "x " + jsonSecret + " y", "data:text/plain;base64," + b64([]byte("x "+jsonSecret))}
	var build func(depth int) any
	build = func(depth int) any {
		switch n := rng.Intn(10); {
		case depth > 6 || n < 3:
			return values[rng.Intn(len(values))]
		case n < 5:
			l := list{}
			for range rng.Intn(4) {
				l = append(l, build(depth+1))
			}
			return l
		}
		o := obj{}
		for range rng.Intn(7) {
			o[keys[rng.Intn(len(keys))]] = build(depth + 1)
		}
		return o
	}
	changed := 0
	for range 1000 {
		messages := list{}
		for range 1 + rng.Intn(5) {
			messages = append(messages, build(1))
		}
		doc := encode(t, obj{"messages": messages, "system": build(1)})
		res, err := both(m).Body(doc, "application/json")
		if in := (*InFile)(nil); errors.As(err, &in) {
			continue // the address of a text, where a file is expected
		}
		if err != nil {
			t.Fatalf("%v: %s", err, doc)
		}
		if _, hits, _ := m.TryMask(res.Body); !json.Valid(res.Body) || len(hits) > 0 || res.Changed() == 0 && &res.Body[0] != &doc[0] {
			t.Fatalf("%d left:\n in  %s\n out %s", len(hits), doc, res.Body)
		}
		if again, err := both(m).Body(res.Body, "application/json"); err != nil || !bytes.Equal(again.Body, res.Body) {
			t.Fatalf("a second look finds %+v (%v):\n in  %s\n out %s", again.Hidden, err, res.Body, again.Body)
		}
		if res.Changed() > 0 {
			changed++
		}
	}
	if changed < 300 {
		t.Errorf("only %d of the documents had something in them", changed)
	}
}

// zipOf is an archive with one file in it.
func zipOf(t testing.TB, name, text string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	out, err := w.Create(name)
	if err != nil {
		t.Fatal(err)
	}
	out.Write([]byte(text))
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}
