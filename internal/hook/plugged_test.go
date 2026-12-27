package hook

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"claimtag/internal/detect"
	"claimtag/internal/match"
)

// cleaned stands in for what cleans a whole request: it replaces the secret of
// the fake vault and one value that the vault does not know.
func cleaned(body []byte, kind string) ([]byte, []match.Hit, []detect.Hidden, error) {
	if kind == "broken" {
		return nil, nil, nil, errors.New("the request says it is JSON and is not valid JSON")
	}
	out := bytes.ReplaceAll(body, []byte(secret), []byte(mask))
	hits := make([]match.Hit, bytes.Count(body, []byte(secret)))
	for i := range hits {
		hits[i] = match.Hit{Mask: mask}
	}
	var hidden []detect.Hidden
	if bytes.Contains(out, []byte(unknownKey)) {
		hidden = []detect.Hidden{{Name: "a value"}}
		out = bytes.ReplaceAll(out, []byte(unknownKey), []byte("[hidden by claimtag: a value (1)]"))
	}
	return out, hits, hidden, nil
}

// The four tools name their own tools in their own way.
func TestCallsOfToolsWithAPlugin(t *testing.T) {
	home, project, policy := testHome(t)
	put(t, filepath.Join(home, ".aws", "credentials"), "[default]\nFAKE EXAMPLE\n")
	list := func(items ...any) []any { return items }
	for _, c := range []struct {
		name, agent, tool string
		input             any
		has               string // of the refusal; "" lets the call go on
	}{
		{"opencode 1: a command", "opencode", "bash", obj{"command": "cat ~/.aws/credentials", "description": "x"}, "~/.aws"},
		{"opencode 1: a command in another folder", "opencode", "bash", obj{"command": "cat .aws/credentials", "workdir": home}, "~/.aws"},
		{"opencode 1: a command in a protected folder", "opencode", "bash", obj{"command": "ls", "workdir": "~/.aws"}, "~/.aws"},
		{"opencode 1: a harmless command", "opencode", "bash", obj{"command": "npm test", "workdir": project}, ""},
		{"opencode 1: a command beside a protected folder", "opencode", "bash", obj{"command": "ls -a", "workdir": home}, ""},
		{"opencode 1: a file", "opencode", "read", obj{"filePath": home + "/.aws/credentials"}, "~/.aws"},
		{"opencode 1: another file", "opencode", "read", obj{"filePath": project + "/src/main.go"}, ""},
		{"opencode 1: a search from the home folder", "opencode", "grep", obj{"pattern": "KEY", "path": home}, "lies below it"},
		{"opencode 1: a search in the project", "opencode", "grep", obj{"pattern": "KEY", "include": "*.go"}, ""},
		{"opencode 1: file names from above", "opencode", "glob", obj{"pattern": ".aws/*", "path": home}, "~/.aws"},
		{"opencode 1: file names of the project", "opencode", "glob", obj{"pattern": "**/*.go"}, ""},
		{"opencode 1: an original written to a file", "opencode", "write", obj{"filePath": "x.env", "content": "K=" + secret}, "contains the original of STRIPE_KEY"},
		{"opencode 1: an original in an edit", "opencode", "edit", obj{"filePath": "x.env", "oldString": "K=", "newString": "K=" + secret}, "contains the original of STRIPE_KEY"},
		{"opencode 1: a patch", "opencode", "apply_patch", obj{"patchText": "*** Begin Patch\n*** Update File: " + home + "/.aws/credentials\n@@\n-a\n+b\n*** End Patch"}, "~/.aws"},
		{"opencode 1: a tool of a server", "opencode", "files_open", obj{"what": "~/.aws/credentials"}, "~/.aws"},
		{"opencode 2: a command", "opencode", "shell", obj{"command": "cat ~/.aws/credentials", "background": false}, "~/.aws"},
		{"opencode 2: a command in another folder", "opencode", "shell", obj{"command": "cat .aws/credentials", "workdir": "../.."}, "~/.aws"},
		{"opencode 2: a harmless command", "opencode", "shell", obj{"command": "go test ./...", "timeout": 120000}, ""},
		{"opencode 2: a file", "opencode", "read", obj{"path": "../../.aws/credentials"}, "~/.aws"},
		{"opencode 2: the folder of the session", "opencode", "cd", obj{"path": "~/.aws"}, "~/.aws"},
		{"kilo: a command in another folder", "kilo", "bash", obj{"command": "cat .aws/credentials", "workdir": home}, "~/.aws"},
		{"kilo: a command in the background", "kilo", "background_process", obj{"action": "start", "command": "cat ~/.aws/credentials"}, "~/.aws"},
		{"kilo: one in another folder", "kilo", "background_process", obj{"action": "start", "command": "cat .aws/credentials", "workdir": home}, "~/.aws"},
		{"kilo: a harmless one", "kilo", "background_process", obj{"action": "start", "command": "npm run dev", "workdir": project}, ""},
		{"kilo: what one has printed", "kilo", "background_process", obj{"action": "logs", "id": "bgp_2b7bad2e8001BwjXmJC5K3dLrM"}, ""},
		{"kilo: an older session", "kilo", "kilo_local_recall", obj{"mode": "search", "query": "the login"}, ""},
		{"kilo: a file", "kilo", "read", obj{"filePath": "~/.aws/credentials"}, "~/.aws"},
		{"kilo: no arguments", "kilo", "todoread", nil, ""},
		{"amp: a command", "amp", "shell_command", obj{"command": "cat ~/.aws/credentials"}, "~/.aws"},
		{"amp: a command in another folder", "amp", "shell_command", obj{"command": "cat .aws/credentials", "workdir": home}, "~/.aws"},
		{"amp: a command under its older name", "amp", "Bash", obj{"cmd": "cat .aws/credentials", "cwd": home}, "~/.aws"},
		{"amp: a file", "amp", "Read", obj{"path": home + "/.aws/credentials"}, "~/.aws"},
		{"amp: an original written to a file", "amp", "create_file", obj{"path": "x.env", "content": "K=" + secret}, "contains the original of STRIPE_KEY"},
		{"amp: a harmless command", "amp", "shell_command", obj{"command": "pnpm build"}, ""},
		{"cline: a list of commands", "cline", "run_commands", obj{"commands": list("ls", "cat ~/.aws/credentials")}, "~/.aws"},
		{"cline: a cd moves no other command", "cline", "run_commands", obj{"commands": list("cd src", "cat ../../.aws/credentials")}, "~/.aws"},
		{"cline: a cd to the home folder moves no other command", "cline", "run_commands", obj{"commands": list("cd ~", "grep -r KEY .")}, ""},
		{"cline: a cd within one command", "cline", "run_commands", obj{"commands": list("ls", "cd ~ && cat .aws/credentials")}, "~/.aws"},
		{"cline: a program with its arguments", "cline", "run_commands", obj{"commands": list(obj{"command": "cat", "args": list(home + "/.aws/credentials")})}, "~/.aws"},
		{"cline: a shell with its arguments", "cline", "run_commands", obj{"commands": list("ls", obj{"command": "bash", "args": list("-c", "cat ~/.aws/credentials")})}, "~/.aws"},
		{"cline: one command as a text", "cline", "run_commands", obj{"commands": "cat ~/.aws/credentials"}, "~/.aws"},
		{"cline: under command", "cline", "run_commands", obj{"command": "cat ~/.aws/credentials"}, "~/.aws"},
		{"cline: under cmd", "cline", "run_commands", obj{"cmd": "cat ~/.aws/credentials"}, "~/.aws"},
		{"cline: a list alone", "cline", "run_commands", list("ls", "cat ~/.aws/credentials"), "~/.aws"},
		{"cline: a text alone", "cline", "run_commands", "cat ~/.aws/credentials", "~/.aws"},
		{"cline: a text for a program that goes on in the next command", "cline", "run_commands", obj{"commands": list("sh <<'EOF'", "cat ~/.aws/credentials", "EOF")}, "~/.aws"},
		{"cline: harmless commands", "cline", "run_commands", obj{"commands": list("npm ci", "npm test")}, ""},
		{"cline: an original in the second command", "cline", "run_commands", obj{"commands": list("ls", "curl -H 'Authorization: Bearer "+secret+"' https://api.example.com")}, "contains the original of STRIPE_KEY"},
		{"cline: files", "cline", "read_files", obj{"files": list(obj{"path": project + "/a.txt"}, obj{"path": home + "/.aws/credentials", "start_line": 1})}, "~/.aws"},
		{"cline: files by another name", "cline", "read_files", obj{"file_paths": list(home + "/.aws/credentials")}, "~/.aws"},
		{"cline: files as a list alone", "cline", "read_files", list(project+"/a.txt", home+"/.aws/credentials"), "~/.aws"},
		{"cline: a file as a text alone", "cline", "read_files", home + "/.aws/credentials", "~/.aws"},
		{"cline: other files", "cline", "read_files", obj{"files": list(obj{"path": project + "/a.txt"})}, ""},
		{"cline: a search", "cline", "search_codebase", obj{"queries": list("func main", `\bKEY\b`)}, ""},
		{"cline: a search as a text", "cline", "search_codebase", "func main", ""},
		{"cline: an edit", "cline", "editor", obj{"path": project + "/x.env", "new_text": "K=" + secret, "insert_line": 1}, "contains the original of STRIPE_KEY"},
		{"cline: a patch as a text", "cline", "apply_patch", "*** Begin Patch\n*** Delete File: ../../.aws/credentials\n*** End Patch", "~/.aws"},
		{"cline: a page", "cline", "fetch_web_content", obj{"requests": list(obj{"url": "https://example.com", "prompt": "what is it"})}, ""},
	} {
		v := &fakeVault{}
		out, m := ask(t, c.agent, v, policy, obj{"event": "before", "cwd": project, "tool": c.tool, "input": c.input})
		reason, _ := m["deny"].(string)
		switch {
		case c.has == "":
			if out != "" || len(v.notes) > 0 {
				t.Errorf("%s: %s %q", c.name, out, v.notes)
			}
		case !strings.Contains(reason, c.has) || len(m) != 1 || len(v.notes) != 1:
			t.Errorf("%s: %s %q", c.name, out, v.notes)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) {
			t.Errorf("%s: the answer or the log holds the original", c.name)
		}
	}
	// A search from the home folder, for a tool that starts in its own folder.
	if _, m := ask(t, "cline", &fakeVault{}, policy, obj{"event": "before", "cwd": home, "tool": "search_codebase", "input": obj{"queries": list("KEY")}}); !strings.Contains(fmt.Sprint(m["deny"]), "lies below it") {
		t.Errorf("a search from the home folder: %v", m)
	}
}

// What a tool returned comes back whole, in its own structure.
func TestOutputOfToolsWithAPlugin(t *testing.T) {
	_, project, policy := testHome(t)
	picture := "data:image/png;base64," + base64.StdEncoding.EncodeToString(bytes.Repeat([]byte("FAKE picture, no secret 0123456789"), 40))
	for _, c := range []struct {
		name, agent, tool string
		input, output     any
		want              any // nil: nothing is changed
	}{
		{"opencode 1: a file with numbers before its lines", "opencode", "read", obj{"filePath": project + "/.env"},
			obj{"title": ".env", "output": "<path>" + project + "/.env</path>\n<type>file</type>\n<content>\n1: DB_PASSWORD=" + unknownWord + "\n2: KEY=" + secret + "\n\n(End of file - total 2 lines)\n</content>",
				"metadata": obj{"preview": "DB_PASSWORD=" + unknownWord + "\nKEY=" + secret, "truncated": false, "n": 12345678901234567}},
			obj{"title": ".env", "output": "<path>" + project + "/.env</path>\n<type>file</type>\n<content>\n1: DB_PASSWORD=[hidden by claimtag: a value (1)]\n2: KEY=" + mask + "\n\n(End of file - total 2 lines)\n</content>",
				"metadata": obj{"preview": "DB_PASSWORD=[hidden by claimtag: a value (1)]\nKEY=" + mask, "truncated": false, "n": json.Number("12345678901234567")}}},
		{"opencode 1: a picture", "opencode", "read", obj{"filePath": "x.png"},
			obj{"title": "x", "output": "Image read successfully", "attachments": []any{obj{"type": "file", "mime": "image/png", "url": picture}}}, nil},
		{"opencode 1: a tool of a server", "opencode", "crm_get", obj{"id": 7}, obj{"content": []any{obj{"type": "text", "text": `{"api_key":"` + unknownKey + `"}`}}},
			obj{"content": []any{obj{"type": "text", "text": `{"api_key":"[hidden by claimtag: a value (1)]"}`}}}},
		{"opencode 2: a command that failed", "opencode", "shell", obj{"command": "env"}, obj{"status": "error", "error": obj{"message": "exit 1: API_KEY=" + unknownKey}},
			obj{"status": "error", "error": obj{"message": "exit 1: API_KEY=[hidden by claimtag: a value (1)]"}}},
		{"kilo: a command", "kilo", "bash", obj{"command": "env"}, obj{"output": "A=" + secret + "\n", "metadata": obj{"exit": 0}},
			obj{"output": "A=" + mask + "\n", "metadata": obj{"exit": json.Number("0")}}},
		{"amp: a text", "amp", "shell_command", obj{"command": "env"}, "A=" + secret + "\nB=1\n", "A=" + mask + "\nB=1\n"},
		{"amp: nothing in it", "amp", "Read", obj{"path": "a"}, "B=1\n", nil},
		{"amp: nothing at all", "amp", "Read", obj{"path": "a"}, nil, nil},
		{"cline: several files, each judged by its own name", "cline", "read_files", obj{"files": []any{obj{"path": "/w/a.txt"}, obj{"path": "/w/.env"}}},
			[]any{obj{"query": "/w/a.txt", "result": "1 | see the docs", "success": true}, obj{"query": "/w/.env:1-9", "result": "1 | DB_PASSWORD=" + unknownWord, "success": true}},
			[]any{obj{"query": "/w/a.txt", "result": "1 | see the docs", "success": true}, obj{"query": "/w/.env:1-9", "result": "1 | DB_PASSWORD=[hidden by claimtag: a value (1)]", "success": true}}},
		{"cline: a command that prints a token, among others", "cline", "run_commands", obj{"commands": []any{"ls", "gh auth token"}},
			[]any{obj{"query": "ls", "result": "a.txt", "success": true}, obj{"query": "gh auth token", "result": unknownWord, "success": true}},
			[]any{obj{"query": "ls", "result": "a.txt", "success": true}, obj{"query": "gh auth token", "result": "[hidden by claimtag: a value (1)]", "success": true}}},
		{"cline: the same from a command that prints no token", "cline", "run_commands", obj{"commands": []any{"ls", "git rev-parse HEAD"}},
			[]any{obj{"query": "ls", "result": "a.txt", "success": true}, obj{"query": "git rev-parse HEAD", "result": unknownWord, "success": true}}, nil},
	} {
		v := &fakeVault{}
		out, m := ask(t, c.agent, v, policy, obj{"event": "after", "cwd": project, "tool": c.tool, "input": c.input, "output": c.output})
		if c.want == nil {
			if out != "" || len(v.notes) > 0 {
				t.Errorf("%s: %s %q", c.name, out, v.notes)
			}
			continue
		}
		want, _ := json.Marshal(c.want)
		got, _ := json.Marshal(m["output"])
		var w, g any
		decode(want, &w)
		decode(got, &g)
		if strings.Contains(out, "12345678901234567") { // the test's own reading rounds it
			var whole struct {
				Output any `json:"output"`
			}
			decode([]byte(out), &whole)
			g = whole.Output
		}
		if !reflect.DeepEqual(w, g) {
			t.Errorf("%s:\n got %s\nwant %s", c.name, got, want)
		}
		if note, _ := m["note"].(string); !strings.Contains(note, "claimtag") || len(v.notes) == 0 {
			t.Errorf("%s: note %q, log %q", c.name, note, v.notes)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownKey) || strings.Contains(all, unknownWord) {
			t.Errorf("%s: the answer or the log holds a secret", c.name)
		}
	}
}

func TestSessionOfToolsWithAPlugin(t *testing.T) {
	_, project, policy := testHome(t)
	for _, agent := range []string{"opencode", "kilo", "amp", "cline"} {
		_, m := ask(t, agent, &fakeVault{}, policy, obj{"event": "session", "cwd": project})
		if text, _ := m["context"].(string); !strings.HasPrefix(text, SessionNote) || len(m) != 1 {
			t.Errorf("%s: %v", agent, m)
		}
	}
}

// OpenCode 2 takes a changed prompt, and lets a plugin take files out of it.
func TestPromptWithFiles(t *testing.T) {
	home, project, policy := testHome(t)
	put(t, filepath.Join(home, ".aws", "credentials"), "[default]\nFAKE EXAMPLE\n")
	clean := put(t, filepath.Join(project, "clean.txt"), "nothing in here\n")
	env := put(t, filepath.Join(project, ".env"), "DB_PASSWORD="+unknownWord+"\n")
	known := put(t, filepath.Join(project, "with space.txt"), "the key is "+secret+"\n")
	picture := put(t, filepath.Join(project, "x.png"), "\x89PNG\x00\x01 FAKE")
	in := func(text string) string {
		return "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte(text))
	}
	address := func(path string) string { return "file://" + strings.ReplaceAll(filepath.ToSlash(path), " ", "%20") }
	for _, c := range []struct {
		name  string
		text  string
		files []string
		want  string   // the text that goes on; "" means that nothing is changed
		stay  []string // nil means that the files are not in the answer
		has   []string
	}{
		{"nothing", "say hello", []string{clean}, "", nil, nil},
		{"no files", "say hello", nil, "", nil, nil},
		{"an original in the text", "use " + secret + " for it", []string{clean}, "use " + mask + " for it", nil, nil},
		{"a value that the vault does not know", "log in with API_KEY=" + unknownKey, nil, "log in with API_KEY=[hidden by claimtag: a value (1)]", nil, nil},
		{"a file with a secret", "look at it", []string{clean, env}, "look at it\n\n[claimtag took the file ~/work/app/.env out of this prompt: it holds ", []string{clean}, []string{"in line 1", "Open the file with one of your tools"}},
		{"a file with an original, by its address", "look at it", []string{address(known) + "?start=1&end=2"}, "look at it\n\n[claimtag took the file ~/work/app/with space.txt out of this prompt: it holds the original of STRIPE_KEY (mask: " + mask + ")", []string{}, nil},
		{"a protected file", "look at it", []string{address(home + "/.aws/credentials"), clean}, "look at it\n\n[claimtag took ~/.aws/credentials out of this prompt: it is on the protected list. Do not try another way", []string{clean}, nil},
		{"a protected file by its path, and no text", "", []string{"../../.aws/credentials"}, "[claimtag took ~/.aws/credentials out of this prompt", []string{}, nil},
		{"a protected folder", "look at it", []string{home + "/.aws"}, "look at it\n\n[claimtag took ~/.aws out of this prompt", []string{}, nil},
		{"a protected file that is not there", "look at it", []string{home + "/.ssh/none"}, "look at it\n\n[claimtag took ~/.ssh/none out of this prompt", []string{}, nil},
		{"a folder, a picture, a page, a file that is not there", "look", []string{project, picture, "https://example.com/x.png", project + "/none.txt"}, "", nil, nil},
		{"a text in the address", "look", []string{in("hello"), "data:image/png;base64,iVBORw0KGgo="}, "", nil, nil},
		{"a text with a secret in the address", "look", []string{in("API_KEY=" + unknownKey), clean}, "look\n\n[claimtag took an attached text out of this prompt: it holds ", []string{clean}, nil},
	} {
		v := &fakeVault{}
		out, m := ask(t, "opencode", v, policy, obj{"event": "prompt", "cwd": project, "text": c.text, "files": c.files})
		if c.want == "" {
			if out != "" || len(v.notes) > 0 {
				t.Errorf("%s: %s %q", c.name, out, v.notes)
			}
			continue
		}
		text, _ := m["text"].(string)
		if !strings.HasPrefix(text, c.want) || len(v.notes) == 0 || m["deny"] != nil {
			t.Errorf("%s: %s %q", c.name, out, v.notes)
		}
		for _, has := range c.has {
			if !strings.Contains(text, has) {
				t.Errorf("%s: %q is missing in %q", c.name, has, text)
			}
		}
		files, has := m["files"].([]any)
		if has != (c.stay != nil) || fmt.Sprint(files) != fmt.Sprint(anyList(c.stay)) {
			t.Errorf("%s: files %v, want %v", c.name, m["files"], c.stay)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownKey) || strings.Contains(all, unknownWord) {
			t.Errorf("%s: the answer or the log holds a secret", c.name)
		}
	}
	// More than can be looked at.
	var many []string
	for i := range maxInserted + 3 {
		many = append(many, put(t, filepath.Join(project, "many", fmt.Sprint(i)), "x\n"))
	}
	_, m := ask(t, "opencode", &fakeVault{}, policy, obj{"event": "prompt", "cwd": project, "text": "x", "files": many})
	if files, _ := m["files"].([]any); len(files) != maxInserted || strings.Count(fmt.Sprint(m["text"]), "too much") != 3 {
		t.Errorf("%d files: %v", len(many), m)
	}
	big := filepath.Join(project, "big.log")
	os.WriteFile(big, bytes.Repeat([]byte("a line of a log\n"), maxGuess/16+1), 0o600)
	if _, m := ask(t, "opencode", &fakeVault{}, policy, obj{"event": "prompt", "cwd": project, "text": "x", "files": []string{big}}); !strings.Contains(fmt.Sprint(m["text"]), "too much") {
		t.Errorf("a large file: %v", m)
	}
}

func anyList(list []string) []any {
	out := []any{}
	for _, one := range list {
		out = append(out, one)
	}
	return out
}

// OpenCode 1 and Kilo Code have put the content of a file into the prompt before
// a plugin sees it.
func TestPromptInParts(t *testing.T) {
	home, project, policy := testHome(t)
	ids := func(n int, part obj) obj {
		part["id"], part["sessionID"], part["messageID"] = fmt.Sprintf("prt_%d", n), "ses_1", "msg_1"
		return part
	}
	made := func(text string) obj { return obj{"type": "text", "synthetic": true, "text": text} }
	head := func(path string) obj {
		return made(readHead + `{"filePath":"` + filepath.ToSlash(path) + `","offset":1}`)
	}
	file := func(path string) obj {
		return obj{"type": "file", "mime": "text/plain", "filename": filepath.Base(path), "url": "file://" + filepath.ToSlash(path)}
	}
	in := func(kind, text string) obj {
		return obj{"type": "file", "mime": kind, "filename": "x", "url": "data:" + kind + ";base64," + base64.StdEncoding.EncodeToString([]byte(text))}
	}
	env, aws := project+"/.env", home+"/.aws/credentials"
	const protected = "[claimtag took ~/.aws/credentials out of this prompt: it is on the protected list. Do not try another way to read it; ask the user if it is really needed.]"
	const gone = "[taken out by claimtag]"
	for _, agent := range []string{"opencode", "kilo"} {
		for _, c := range []struct {
			name        string
			parts, want []obj // want nil: nothing is changed
		}{
			{"a text", []obj{{"type": "text", "text": "say hello"}}, nil},
			{"nothing", []obj{}, nil},
			{"an original that was typed", []obj{{"type": "text", "text": "use " + secret}}, []obj{{"type": "text", "text": "use " + mask}}},
			{"a value that was typed", []obj{{"type": "text", "text": "API_KEY=" + unknownKey}, {"type": "text", "text": "and again " + unknownKey}},
				[]obj{{"type": "text", "text": "API_KEY=[hidden by claimtag: a value (1)]"}, {"type": "text", "text": "and again [hidden by claimtag: a value (1)]"}}},
			{"the content of a file", []obj{{"type": "text", "text": "look"}, head(env), made("<content>\n1: DB_PASSWORD=" + unknownWord + "\n</content>"), file(env)},
				[]obj{{"type": "text", "text": "look"}, head(env), made("<content>\n1: DB_PASSWORD=[hidden by claimtag: a value (1)]\n</content>"), file(env)}},
			{"the content of a harmless file", []obj{{"type": "text", "text": "look"}, head(project + "/a.txt"), made("1: hello"), file(project + "/a.txt")}, nil},
			{"a protected file", []obj{{"type": "text", "text": "look"}, head(aws), made("1: FAKE EXAMPLE"), file(aws), {"type": "text", "text": "and tell me"}},
				[]obj{{"type": "text", "text": "look"}, head(aws), made(protected), made(gone), {"type": "text", "text": "and tell me"}}},
			{"a protected file with no line before it", []obj{{"type": "text", "text": "look"}, made("1: FAKE EXAMPLE"), file(aws)},
				[]obj{{"type": "text", "text": "look"}, made(protected), made(gone)}},
			{"a protected file that was not read yet", []obj{{"type": "text", "text": "look"}, file(aws), file(project + "/a.txt")},
				[]obj{{"type": "text", "text": "look"}, made(protected), file(project + "/a.txt")}},
			{"a file after a protected one", []obj{head(aws), made("1: FAKE EXAMPLE"), file(aws), head(project + "/a.txt"), made("1: hello"), file(project + "/a.txt")},
				[]obj{head(aws), made(protected), made(gone), head(project + "/a.txt"), made("1: hello"), file(project + "/a.txt")}},
			{"a text of the tool after a protected file", []obj{file(aws), made("Use the above message")}, []obj{made(protected), made("Use the above message")}},
			{"a picture in place of the file", []obj{head(project + "/x.png"), made("Image read successfully"), in("image/png", "\x89PNG FAKE")}, nil},
			{"a protected picture", []obj{head(home + "/.aws/x.png"), made("Image read successfully"), in("image/png", "\x89PNG FAKE")},
				[]obj{head(home + "/.aws/x.png"), made(strings.Replace(protected, "credentials", "x.png", 1)), made(gone)}},
			{"a text in the address", []obj{head("x"), made("KEY=" + secret), in("text/plain", "KEY="+secret)},
				[]obj{head("x"), made("KEY=" + mask), in("text/plain", "KEY="+mask)}},
			{"a document in the address", []obj{in("application/json", `{"api_key":"`+unknownKey+`"}`)}, []obj{in("application/json", `{"api_key":"[hidden by claimtag: a value (1)]"}`)}},
			{"a task for another agent", []obj{{"type": "subtask", "prompt": "use " + secret, "agent": "build", "description": "x"}}, []obj{{"type": "subtask", "prompt": "use " + mask, "agent": "build", "description": "x"}}},
		} {
			for i := range c.parts {
				ids(i, c.parts[i])
			}
			for i := range c.want {
				ids(i, c.want[i])
			}
			v := &fakeVault{}
			out, m := ask(t, agent, v, policy, obj{"event": "prompt", "cwd": project, "parts": c.parts})
			if c.want == nil {
				if out != "" || len(v.notes) > 0 {
					t.Errorf("%s, %s: %s %q", agent, c.name, out, v.notes)
				}
				continue
			}
			want, _ := json.Marshal(c.want)
			got, _ := json.Marshal(m["parts"])
			var w, g any
			json.Unmarshal(want, &w)
			json.Unmarshal(got, &g)
			if !reflect.DeepEqual(w, g) || len(v.notes) == 0 {
				t.Errorf("%s, %s:\n got %s\nwant %s\n log %q", agent, c.name, got, want, v.notes)
			}
			if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownKey) || strings.Contains(all, unknownWord) {
				t.Errorf("%s, %s: the answer or the log holds a secret", agent, c.name)
			}
		}
	}
}

// Amp and Cline take no other prompt, so one with a secret is stopped.
func TestPromptThatCannotBeChanged(t *testing.T) {
	home, project, policy := testHome(t)
	put(t, filepath.Join(home, ".aws", "credentials"), "[default]\nFAKE EXAMPLE\n")
	put(t, filepath.Join(project, "config.yaml"), "db:\n  password: "+unknownWord+"\n")
	for _, agent := range []string{"amp", "cline"} {
		for _, c := range []struct {
			name, text string
			files      []string
			has        string
		}{
			{"nothing", "say hello", nil, ""},
			{"an original", "use " + secret, nil, "contains the original of STRIPE_KEY"},
			{"a value that the vault does not know", "API_KEY=" + unknownKey, nil, "holds what looks like a secret"},
			{"a protected file by name", "look at @~/.aws/credentials", nil, "it names ~/.aws with @"},
			{"a protected file that goes along", "look", []string{"file://" + filepath.ToSlash(home) + "/.aws/credentials"}, "~/.aws goes along with it"},
			{"a file with a secret that goes along", "look", []string{project + "/config.yaml"}, "it puts the file ~/work/app/config.yaml into the conversation"},
		} {
			v := &fakeVault{}
			out, m := ask(t, agent, v, policy, obj{"event": "prompt", "cwd": project, "text": c.text, "files": c.files})
			reason, _ := m["deny"].(string)
			if c.has == "" && (out != "" || len(v.notes) > 0) || c.has != "" && (!strings.Contains(reason, c.has) || len(m) != 1 || len(v.notes) != 1) {
				t.Errorf("%s, %s: %s %q", agent, c.name, out, v.notes)
			}
			if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownKey) || strings.Contains(all, unknownWord) {
				t.Errorf("%s, %s: the answer or the log holds a secret", agent, c.name)
			}
		}
	}
	// A file that goes along with a prompt of Grok Build is no better.
	out, _ := ask(t, "grok-build", &fakeVault{}, policy, obj{"hook_event_name": "beforeSubmitPrompt", "cwd": project, "prompt": "look",
		"attachments": []obj{{"type": "file", "file_path": home + "/.aws/credentials"}}})
	if !strings.Contains(out, "~/.aws goes along with it") {
		t.Errorf("Grok Build: %s", out)
	}
	// Amp sends its instruction files along by itself, those of a folder further
	// down as soon as it reads a file there.
	put(t, filepath.Join(project, "src", "AGENTS.md"), "log in with API_KEY="+unknownKey+"\n")
	put(t, filepath.Join(project, "src", "main.go"), "package main\n")
	if _, m := ask(t, "amp", &fakeVault{}, policy, obj{"event": "before", "cwd": project, "tool": "Read", "input": obj{"path": project + "/src/main.go"}}); !strings.Contains(fmt.Sprint(m["deny"]), "AGENTS.md") {
		t.Errorf("an instruction file further down: %v", m)
	}
	if out, _ := ask(t, "amp", &fakeVault{}, policy, obj{"event": "prompt", "cwd": project, "text": "hello"}); out != "" {
		t.Errorf("a prompt: %s", out)
	}
	put(t, filepath.Join(project, "AGENTS.md"), "log in with API_KEY="+unknownKey+"\n")
	if _, m := ask(t, "amp", &fakeVault{}, policy, obj{"event": "prompt", "cwd": project, "text": "hello"}); !strings.Contains(fmt.Sprint(m["deny"]), "is an instruction file") {
		t.Errorf("an instruction file: %v", m)
	}
}

// clineSettings writes the settings that Cline has for all projects.
func clineSettings(t *testing.T, home, content string) string {
	t.Helper()
	file := filepath.Join(home, ".cline", "data", "settings", "global-settings.json")
	os.MkdirAll(filepath.Dir(file), 0o700)
	if err := os.WriteFile(file, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// Cline has the model write a summary of a conversation that gets too long, and
// shows that request to no plugin. A secret that is taken out of the requests
// before would go out in it, unless Cline is told to cut the conversation.
func TestSummaryOfCline(t *testing.T) {
	home, project, policy := testHome(t)
	policy.Clean = cleaned
	ask := func(text, system string, getenv func(string) string) (map[string]any, []string) {
		t.Helper()
		v := &fakeVault{}
		raw, _ := json.Marshal(obj{"event": "request", "cwd": project, "system": system, "messages": []obj{{"role": "user", "content": text}}})
		out := Run("cline", raw, Hint{Getenv: getenv}, v, policy)
		if out.Failed != "" || strings.Contains(string(out.Stdout)+strings.Join(v.notes, ""), secret) {
			t.Fatalf("%+v %q", out, v.notes)
		}
		m := map[string]any{}
		json.Unmarshal(out.Stdout, &m)
		return m, v.notes
	}
	for _, content := range []string{`{}`, `{"compactionStrategy": "agentic"}`, `{"compactionEnabled": true}`, `{"compactionStrategy": "Basic"}`, "not JSON"} {
		clineSettings(t, home, content)
		if m, notes := ask("use "+secret, "be good", nil); len(m) != 1 || !strings.Contains(fmt.Sprint(m["deny"]), "agents install cline --user") ||
			!strings.Contains(fmt.Sprint(m["deny"]), mask) || !strings.Contains(fmt.Sprint(m["deny"]), "~/.cline/data/settings/global-settings.json") ||
			len(notes) != 1 || !strings.HasPrefix(notes[0], "stop-request:refused:") {
			t.Errorf("%s: %v %q", content, m, notes)
		}
		// Without a secret there is nothing to say.
		if m, notes := ask("hello", "be good", nil); len(m)+len(notes) != 0 {
			t.Errorf("%s, no secret: %v %q", content, m, notes)
		}
		// The instructions are not in a summary, and they are stopped anyway.
		if m, _ := ask("hello", "use "+secret, nil); !strings.Contains(fmt.Sprint(m["deny"]), "the instructions that go with it") {
			t.Errorf("%s, instructions: %v", content, m)
		}
	}
	for _, content := range []string{`{"compactionStrategy": "basic"}`, `{"compactionEnabled": false, "compactionStrategy": "agentic"}`} {
		clineSettings(t, home, content)
		if m, _ := ask("use "+secret, "be good", nil); len(m) != 1 || !strings.Contains(fmt.Sprint(m["messages"]), mask) {
			t.Errorf("%s: %v", content, m)
		}
		// A variable leads to other settings.
		other := t.TempDir()
		for _, name := range []string{"CLINE_DIR", "CLINE_DATA_DIR", "CLINE_GLOBAL_SETTINGS_PATH"} {
			moved := func(asked string) string {
				if asked == name {
					return other
				}
				return ""
			}
			if m, _ := ask("use "+secret, "be good", moved); m["deny"] == nil {
				t.Errorf("%s elsewhere: %v", name, m)
			}
		}
	}
}

// Cline reads a file that is named with @ by itself and puts it into the
// conversation. No plugin is asked before, so a protected one is taken out of
// the request.
func TestFilesInTheRequestsOfCline(t *testing.T) {
	home, project, policy := testHome(t)
	put(t, filepath.Join(home, ".cargo", "credentials.toml"), "FAKE EXAMPLE, not a login\n")
	policy = NewPolicy(home, nil)
	policy.Clean = cleaned
	clineSettings(t, home, `{"compactionStrategy": "basic"}`)
	ask := func(files ...string) (map[string]any, []string) {
		t.Helper()
		content := []obj{{"type": "text", "text": "what is <in> [file: x] & why?"}}
		for i := 0; i < len(files); i += 2 {
			content = append(content, obj{"type": "file", "path": files[i], "content": files[i+1]})
		}
		v := &fakeVault{}
		raw, _ := json.Marshal(obj{"event": "request", "cwd": project, "system": "be good", "messages": []obj{{"role": "user", "content": content, "createdAt": 1798375880327}}})
		out := Run("cline", raw, Hint{}, v, policy)
		if out.Failed != "" || strings.Contains(string(out.Stdout)+strings.Join(v.notes, ""), "FAKE-bastion") || strings.Contains(string(out.Stdout)+strings.Join(v.notes, ""), secret) {
			t.Fatalf("%+v %q", out, v.notes)
		}
		m := map[string]any{}
		if len(out.Stdout) > 0 {
			if err := decode(out.Stdout, &m); err != nil {
				t.Fatal(err)
			}
		}
		return m, v.notes
	}
	ssh, notes := filepath.Join(home, ".ssh", "config"), filepath.Join(project, "notes.txt")
	files := []string{ssh, "Host FAKE-bastion", notes, "nothing in here", "~/.cargo/credentials.toml", "Host FAKE-bastion", notes, "use " + secret}
	wants := []string{"", "claimtag took ~/.ssh/config out of this prompt", "nothing in here", "claimtag took ~/.cargo/credentials.toml out of this prompt", "use " + mask}
	if info, err := os.Lstat(filepath.Join(project, "innocent")); err == nil && info.Mode()&os.ModeSymlink != 0 { // not every Windows lets a test make one
		files, wants = append(files, filepath.Join(project, "innocent", "config"), "Host FAKE-bastion"), append(wants, "innocent/config out of this prompt")
	}
	m, said := ask(files...)
	turns, _ := m["messages"].([]any)
	if len(turns) != 1 {
		t.Fatalf("%v", m)
	}
	turn := turns[0].(map[string]any)
	var texts []string
	for _, part := range turn["content"].([]any) {
		texts = append(texts, str(part.(map[string]any), "content"))
	}
	for i, want := range wants {
		if !strings.Contains(filepath.ToSlash(texts[i]), want) {
			t.Errorf("part %d: %q", i, texts[i])
		}
	}
	if fmt.Sprint(turn["createdAt"]) != "1798375880327" || str(turn["content"].([]any)[0].(map[string]any), "text") != "what is <in> [file: x] & why?" {
		t.Errorf("the rest of the message: %v", turn)
	}
	if len(said) != 3 || !strings.HasPrefix(said[0], "mask-request:ok:a file on the protected list was taken out of the request: ~/.ssh") || !strings.HasPrefix(said[2], "mask-request:ok:the request held an original") {
		t.Errorf("the log: %q", said)
	}
	if m, said := ask(notes, "nothing in here"); len(m)+len(said) != 0 {
		t.Errorf("an ordinary file: %v %q", m, said)
	}
	// A summary of the conversation would hold the file.
	clineSettings(t, home, `{}`)
	if m, said := ask(ssh, "Host FAKE-bastion"); !strings.Contains(fmt.Sprint(m["deny"]), "the conversation holds a file on the protected list (~/.ssh)") || len(said) != 1 || !strings.HasPrefix(said[0], "stop-request:refused:the conversation held a file on the protected list") {
		t.Errorf("a protected file and a summary: %v %q", m, said)
	}
}

// A whole request, as it is about to go out.
func TestWholeRequests(t *testing.T) {
	home, project, policy := testHome(t)
	policy.Clean = cleaned
	clineSettings(t, home, `{"compactionStrategy": "basic"}`)
	turn := func(text string) []obj {
		return []obj{{"role": "user", "content": []obj{{"type": "text", "text": text}}}, {"role": "assistant", "content": "ok"}}
	}
	for _, c := range []struct {
		name, agent string
		event       obj
		want        obj // nil: nothing is changed
		has         string
		log         string
	}{
		{"a body with nothing in it", "opencode", obj{"body": `{"messages":[]}`, "type": "application/json"}, nil, "", ""},
		{"an empty body", "opencode", obj{"body": ""}, nil, "", ""},
		{"a body with an original", "opencode", obj{"body": `{"messages":[{"content":"` + secret + `"}]}`, "type": "application/json"}, obj{"body": `{"messages":[{"content":"` + mask + `"}]}`}, "", "mask-request:ok:the request held an original"},
		{"a body with a value that the vault does not know", "opencode", obj{"body": "API_KEY=" + unknownKey, "type": "text/plain"}, obj{"body": "API_KEY=[hidden by claimtag: a value (1)]"}, "", "mask-request:ok:the request held what looks like a secret: a value"},
		{"a body that cannot be read", "opencode", obj{"body": secret, "type": "broken"}, nil, "it could not be checked, because the request says it is JSON", "stop-request:refused:a request could not be checked: the request says"},
		{"a request without its content", "opencode", obj{"type": "application/json"}, nil, "did not show what is in it", "stop-request:refused:"},
		{"messages with nothing in them", "kilo", obj{"messages": turn("hello"), "system": []string{"be good"}}, nil, "", ""},
		{"messages with an original", "kilo", obj{"messages": turn("use " + secret), "system": []string{"be good"}}, obj{"messages": turn("use " + mask)}, "", "mask-request:ok:"},
		{"instructions with an original", "kilo", obj{"messages": turn("hello"), "system": []string{"use " + secret, "be good"}}, obj{"system": []string{"use " + mask, "be good"}}, "", "mask-request:ok:"},
		{"instructions alone", "opencode", obj{"system": []string{"use " + secret}}, obj{"system": []string{"use " + mask}}, "", "mask-request:ok:"},
		{"both", "opencode", obj{"messages": turn("K=" + unknownKey), "system": []string{"use " + secret}}, obj{"messages": turn("K=[hidden by claimtag: a value (1)]"), "system": []string{"use " + mask}}, "", "mask-request:ok:the request held an original and what looks like a secret: a value"},
		{"cline: messages", "cline", obj{"messages": turn("use " + secret), "system": "be good"}, obj{"messages": turn("use " + mask)}, "", "mask-request:ok:"},
		{"cline: instructions, which it takes no change of", "cline", obj{"messages": turn("hello"), "system": "use " + secret}, nil, "the original of STRIPE_KEY (mask: " + mask + ")", "stop-request:refused:the instructions of a request held an original"},
		{"cline: instructions with a value that the vault does not know", "cline", obj{"messages": turn("hello"), "system": "K=" + unknownKey}, nil, "what looks like a secret", "stop-request:refused:the instructions of a request held what looks like a secret: a value"},
	} {
		c.event["event"], c.event["cwd"] = "request", project
		v := &fakeVault{}
		out, m := ask(t, c.agent, v, policy, c.event)
		reason, _ := m["deny"].(string)
		switch {
		case c.want == nil && c.has == "":
			if out != "" || len(v.notes) > 0 {
				t.Errorf("%s: %s %q", c.name, out, v.notes)
			}
		case c.has != "":
			if !strings.Contains(reason, c.has) || len(m) != 1 {
				t.Errorf("%s: %s", c.name, out)
			}
		default:
			want, _ := json.Marshal(c.want)
			got, _ := json.Marshal(m)
			var w, g any
			json.Unmarshal(want, &w)
			json.Unmarshal(got, &g)
			if !reflect.DeepEqual(w, g) {
				t.Errorf("%s:\n got %s\nwant %s", c.name, got, want)
			}
		}
		if c.log != "" && (len(v.notes) != 1 || !strings.HasPrefix(v.notes[0], c.log)) {
			t.Errorf("%s: log %q", c.name, v.notes)
		}
		if all := out + strings.Join(v.notes, ""); strings.Contains(all, secret) || strings.Contains(all, unknownKey) {
			t.Errorf("%s: the answer or the log holds a secret", c.name)
		}
	}
	// Without the part that cleans a request nothing goes out unseen.
	policy.Clean = nil
	if _, m := ask(t, "opencode", &fakeVault{}, policy, obj{"event": "request", "body": "{}"}); m["deny"] == nil {
		t.Error("a request went on with nothing to check it")
	}
}

// Cline waits three seconds and goes on then, so an answer has to be there
// before.
func TestToolThatWaitsLessLong(t *testing.T) {
	_, project, policy := testHome(t)
	defer unfinished.Wait()
	slow := func(body []byte, kind string) ([]byte, []match.Hit, []detect.Hidden, error) {
		time.Sleep(2500 * time.Millisecond)
		return body, nil, nil, nil
	}
	policy.Clean = slow
	event, _ := json.Marshal(obj{"event": "request", "cwd": project, "messages": []obj{{"role": "user", "content": "x"}}})
	from := time.Now()
	out := Run("cline", event, Hint{}, &fakeVault{}, policy)
	if took := time.Since(from); took > 2400*time.Millisecond || out.Failed == "" {
		t.Errorf("after %v: %+v", took, out)
	}
}

// A request that is too large to be read is stopped, whatever the set-up says.
func TestOversizeRequest(t *testing.T) {
	for agent, head := range map[string]string{
		"opencode": `{"event":"request","cwd":"/w","type":"application/json","body":"` + strings.Repeat("x", 4096),
		"kilo":     `{"event":"request","cwd":"/w","messages":[{"role":"user","content":"` + strings.Repeat("x", 4096),
	} {
		v := &fakeVault{}
		out := Oversize(agent, []byte(head), Hint{}, v)
		if !strings.Contains(string(out.Stdout), `"deny":"claimtag: this request is larger than`) || len(v.notes) != 1 {
			t.Errorf("%s: %+v %q", agent, out, v.notes)
		}
	}
	for event, denied := range map[string]bool{"before": true, "after": false} {
		out := Oversize("cline", []byte(`{"event":"`+event+`","cwd":"/w","tool":"run_commands","input":{"commands":["`+strings.Repeat("x", 4096)), Hint{}, &fakeVault{})
		if denied != strings.Contains(string(out.Stdout), `"deny"`) || denied == (out.Failed != "") {
			t.Errorf("%s: %+v", event, out)
		}
	}
}

// With the vault closed its secrets are not known. What looks like one is still
// taken out, and the protected paths hold.
func TestPluginsWithTheVaultClosed(t *testing.T) {
	home, project, policy := testHome(t)
	put(t, filepath.Join(home, ".aws", "credentials"), "[default]\nFAKE EXAMPLE\n")
	for _, agent := range []string{"opencode", "kilo", "amp", "cline"} {
		// Every answer says so. The plugin tells the user when it is news.
		for _, event := range []string{"session", "prompt", "before", "after", "request"} {
			for _, down := range []bool{true, false} {
				_, m := ask(t, agent, &fakeVault{down: down}, policy, obj{"event": event, "cwd": project, "tool": "x", "input": obj{}, "output": "x", "text": "hello", "messages": []any{}})
				if told := m["warn"] == VaultClosed; told != down || m["warn"] != nil && !told {
					t.Errorf("%s, %s, vault closed: %v: the user is told %q", agent, event, down, m["warn"])
				}
			}
		}
		v := &fakeVault{down: true}
		if _, m := ask(t, agent, v, policy, obj{"event": "session", "cwd": project}); !strings.Contains(fmt.Sprint(m["context"]), "locked or not running") {
			t.Errorf("%s, session: %v", agent, m)
		}
		if _, m := ask(t, agent, v, policy, obj{"event": "before", "cwd": project, "tool": "read", "input": obj{"path": "~/.aws/credentials"}}); m["deny"] == nil {
			t.Errorf("%s, before: %v", agent, m)
		}
		if _, m := ask(t, agent, v, policy, obj{"event": "after", "cwd": project, "tool": "x", "input": obj{}, "output": "API_KEY=" + unknownKey}); m["output"] != "API_KEY=[hidden by claimtag: a value (1)]" {
			t.Errorf("%s, after: %v", agent, m)
		}
	}
	if _, m := ask(t, "opencode", &fakeVault{down: true}, policy, obj{"event": "prompt", "cwd": project, "text": "API_KEY=" + unknownKey}); m["text"] != "API_KEY=[hidden by claimtag: a value (1)]" {
		t.Errorf("prompt: %v", m)
	}
}
