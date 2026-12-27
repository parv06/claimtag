package hook

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// The numbers that a tool puts before the lines of a file change nothing: not
// for a file with a token and nothing else, not for a value with a space in it,
// and a note in such a line is not hidden once more.
func TestNumberedLinesInOutput(t *testing.T) {
	_, project, policy := testHome(t)
	const word, note = "harborlantern", "[hidden by claimtag: a value (1)]"
	bash := func(command, out string) obj {
		return obj{"tool_name": "Bash", "tool_input": obj{"command": command}, "tool_response": obj{"stdout": out, "stderr": "", "interrupted": false, "isImage": false}}
	}
	read := func(file, out string) obj {
		return obj{"tool_name": "read_file", "tool_input": obj{"file_path": filepath.Join(project, file)}, "tool_response": out}
	}
	for _, c := range []struct {
		what  string
		event obj
		want  string // must be in the new output, "" for an answer that stays away
	}{
		{"a token", read(".vault-token", word+"\n"), note + "\n"},
		{"a token behind a number", read(".vault-token", "     1→"+word+"\n"), "     1→" + note + "\n"},
		{"in the form of another tool", read(".vault-token", "1 | "+word+"\n"), "1 | " + note + "\n"},
		{"a password manager", bash("pass show shop/db | cat -n", "     1\t"+word+"\n     2\tuser: app\n"), "     1\t" + note + "\n     2\tuser: app\n"},
		{"two words", bash("cat -n .env", "     1\tPORT=80\n     2\tDB_PASSWORD=harbor lantern\n"), "     1\tPORT=80\n     2\tDB_PASSWORD=" + note + "\n"},
		{"a search", obj{"tool_name": "search_codebase", "tool_input": obj{"queries": []string{"PASS"}}, "tool_response": "Found 1 result for pattern: PASS\n\n.env:2:4\n  1: PORT=80\n> 2: DB_PASSWORD=" + word + "\n"}, "> 2: DB_PASSWORD=" + note + "\n"},

		{"a note", bash("cat -n .env", "     1\tPORT=80\n     2\tDB_PASSWORD="+note+"\n"), ""},
		{"a note and a comment", bash("grep -n PASS .env", "2:DB_PASSWORD="+note+" # rotate in May\n"), ""},
		{"a note in the place of a token", read(".vault-token", "     1→"+note+"\n"), ""},
		{"a word in another file", read("VERSION", "     1→"+word+"\n"), ""},
	} {
		event := obj{"hook_event_name": "PostToolUse", "cwd": project}
		for k, x := range c.event {
			event[k] = x
		}
		out, m := ask(t, "claude-code", &fakeVault{}, policy, event)
		if c.want == "" {
			if out != "" {
				t.Errorf("%s: want no answer, got %s", c.what, out)
			}
			continue
		}
		h, _ := m["hookSpecificOutput"].(map[string]any)
		updated, _ := json.Marshal(h["updatedToolOutput"])
		if !strings.Contains(string(updated), jsonInner(c.want)) {
			t.Errorf("%s: the new output is %s, want %q in it", c.what, updated, c.want)
		}
	}
}

// Cline's search writes the place of a find on a line of its own. The lines of a
// protected file go whole there too.
func TestProtectedLinesInTheSearchOfCline(t *testing.T) {
	home, project, _ := testHome(t)
	login := filepath.Join(home, ".cargo", "credentials.toml")
	put(t, login, "[registry]\ntoken = \"harborlantern\"\n")
	const note = "[hidden by claimtag: a line of a protected file (1)]"
	head := "Found 2 results for pattern: token\n\n" + login + ":2:1\n"
	tail := "\n" + filepath.Join(project, "a.go") + ":1:4\n> 1: // token\n"
	_, m := ask(t, "claude-code", &fakeVault{}, NewPolicy(home, nil), obj{"hook_event_name": "PostToolUse", "cwd": project,
		"tool_name": "search_codebase", "tool_input": obj{"queries": []string{"token"}},
		"tool_response": head + "  1: [registry]\n> 2: token = \"harborlantern\"\n" + tail})
	h, _ := m["hookSpecificOutput"].(map[string]any)
	updated, _ := json.Marshal(h["updatedToolOutput"])
	if want := head + "  1: " + note + "\n> 2: " + note + "\n" + tail; string(updated) != `"`+jsonInner(want)+`"` {
		t.Errorf("the new output is %s, want %q", updated, want)
	}
}
