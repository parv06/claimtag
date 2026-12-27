package hook

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// What a search prints from a file with the logins of another program is
// hidden, whatever it looks like: a word is enough of a password there.
func TestLinesOfProtectedFiles(t *testing.T) {
	home, project, _ := testHome(t)
	const w = "harborlantern"
	put(t, filepath.Join(home, ".cargo", "credentials.toml"), "[registry]\ntoken = \""+w+"\"\n")
	put(t, filepath.Join(home, ".cargo", "config.toml"), "[net]\n")
	put(t, filepath.Join(home, ".azure", "tokens.json"), "{}\n")
	put(t, filepath.Join(home, "dot", "netrc"), "machine a.test\n")
	os.Symlink(filepath.Join(home, "dot", "netrc"), filepath.Join(home, ".netrc"))
	_, err := os.ReadFile(filepath.Join(home, ".netrc"))
	linked := err == nil // not where making a link needs a right, or where it is not followed (Wine)
	policy := NewPolicy(home, nil)
	cargo, login := filepath.Join(home, ".cargo"), filepath.Join(home, ".cargo", "credentials.toml")
	const note = "[hidden by claimtag: a line of a protected file (1)]"

	bash := func(command string) (string, obj) { return "Bash", obj{"command": command} }
	for _, c := range []struct {
		what string
		call func() (string, obj)
		out  string
		want string // "" when the output stays as it is
	}{
		{"grep -rn", func() (string, obj) { return bash("grep -rn . ~/.cargo") }, login + ":2:token = \"" + w + "\"\n" + cargo + "/config.toml:1:[net]\n", login + ":2:" + note + "\n" + cargo + "/config.toml:1:[net]\n"},
		{"grep -r", func() (string, obj) { return bash("grep -r . ~/.cargo") }, login + ":token = \"" + w + "\"\n", login + ":" + note + "\n"},
		{"rg with a heading", func() (string, obj) { return bash("rg --heading -n . ~/.cargo") }, login + "\n1:[registry]\n2:token = \"" + w + "\"\n\n" + cargo + "/config.toml\n1:[net]\n", login + "\n1:" + note + "\n2:" + note + "\n\n" + cargo + "/config.toml\n1:[net]\n"},
		{"names from the folder it runs in", func() (string, obj) { return bash("cd ~/.cargo && rg -n token") }, "credentials.toml:2:token = \"" + w + "\"\n", "credentials.toml:2:" + note + "\n"},
		{"names from a folder in two steps", func() (string, obj) { return bash("cd ~ && cd .cargo && rg -n token") }, "credentials.toml:2:token = \"" + w + "\"\n", "credentials.toml:2:" + note + "\n"},
		{"the same name in the project", func() (string, obj) { return bash("rg -n token") }, "credentials.toml:2:see " + w + "\n", ""},
		{"a folder with logins", func() (string, obj) { return bash("rg -n token ~") }, filepath.Join(home, ".azure", "tokens.json") + ":2:  \"x\": \"" + w + "\"\n", filepath.Join(home, ".azure", "tokens.json") + ":2:" + note + "\n"},
		{"how often", func() (string, obj) { return bash("rg -c token ~/.cargo") }, login + ":2\n", ""},
		{"names alone", func() (string, obj) { return bash("rg -l token ~/.cargo") }, login + "\n" + cargo + "/config.toml\n", ""},
		{"a message of another program", func() (string, obj) { return bash("git push") }, home + "/.ssh/config: line 3: Bad configuration option: x\n" + login + ":2: expected a value\n", ""},
		{"a search inside a script", func() (string, obj) { return bash("make check") }, "checking\n" + login + ":2:token = \"" + w + "\"\n" + login + ":2:  " + w + "\n", "checking\n" + login + ":2:" + note + "\n" + login + ":2:" + note + "\n"},
		{"an output that was saved", func() (string, obj) { return bash("cat /tmp/tool-results/a.txt") }, login + ":token = \"" + w + "\"\n", login + ":" + note + "\n"},
		{"a search over saved outputs", func() (string, obj) { return bash("grep -rn token /tmp/tool-results") }, "/tmp/tool-results/a.txt:5:" + login + ":2:token = \"" + w + "\"\n", "/tmp/tool-results/a.txt:5:" + login + ":2:" + note + "\n"},
		{"one that a tool reads", func() (string, obj) { return "Read", obj{"file_path": "/tmp/tool-results/a.txt"} }, login + ":2:token = \"" + w + "\"\n", login + ":2:" + note + "\n"},
		{"a text that names the file", func() (string, obj) { return "Read", obj{"file_path": filepath.Join(project, "README.md")} }, "The file is\n\n" + login + "\nand it is written by cargo login.\n", ""},
		{"a diff", func() (string, obj) { return bash("git -C ~ diff") }, "diff --git a/.cargo/credentials.toml b/.cargo/credentials.toml\n--- a/.cargo/credentials.toml\n+++ b/.cargo/credentials.toml\n@@ -1,2 +1,2 @@\n [registry]\n-token = \"" + w + "\"\n+token = \"" + w + "2\"\n",
			"diff --git a/.cargo/credentials.toml b/.cargo/credentials.toml\n--- a/.cargo/credentials.toml\n+++ b/.cargo/credentials.toml\n@@ -1,2 +1,2 @@\n " + note + "\n-" + note + "\n+" + note + "\n"},
		{"the tool for searches", func() (string, obj) {
			return "Grep", obj{"pattern": "token", "path": cargo, "output_mode": "content"}
		}, login + ":2:token = \"" + w + "\"", login + ":2:" + note},
		{"a tool that is not known", func() (string, obj) { return "mcp__files__search_text", obj{"query": "token", "path": cargo} }, "File: " + login + "\nL2: token = \"" + w + "\"\n", "File: " + login + "\nL2: " + note + "\n"},
	} {
		if backslashes && (strings.Contains(c.out, cargo+"/") || c.what == "a message of another program") {
			continue // written with the other slash
		}
		tool, input := c.call()
		for _, how := range []string{"", "vault down", "known only"} {
			p := policy
			p.KnownOnly = how == "known only"
			v := &fakeVault{down: how == "vault down"}
			output := any(c.out)
			if tool == "Bash" {
				output = obj{"stdout": c.out, "stderr": "", "interrupted": false, "isImage": false}
			}
			var got string
			ev := Event{Kind: PostTool, Cwd: project, Output: output}
			toolEvent(&ev, tool, input)
			d := Decide(ev, v, p)
			if d.Replaced {
				got = d.OutputText
			}
			if got != c.want {
				t.Errorf("%s (%s): got %q, want %q", c.what, how, got, c.want)
			}
			// The output goes past a second check together with those of the
			// other calls. There the notes are no lines to be hidden again,
			// and an output that could not be changed ends the turn.
			after := func(text string) Decision {
				call := ev
				if call.Output = any(text); tool == "Bash" {
					call.Output = obj{"stdout": text, "stderr": ""}
				}
				return Decide(Event{Kind: Batch, Cwd: project, Calls: []Event{call}}, &fakeVault{down: v.down}, p)
			}
			if c.want != "" {
				if d := after(c.want); d.Deny {
					t.Errorf("%s (%s): stopped after the notes were put in: %s", c.what, how, d.Reason)
				}
			}
			if d := after(c.out); d.Deny != (c.want != "") {
				t.Errorf("%s (%s): the output of a failed call: %v %s", c.what, how, d.Deny, d.Reason)
			}
			if c.want == "" {
				continue
			}
			// The log says whose lines they were, for the owner.
			of := "~/.cargo/credentials.toml"
			if c.what == "a folder with logins" {
				of = "~/.azure"
			}
			if !strings.Contains(d.Context, "on the protected list") || strings.Contains(d.Context, "look like secrets") || len(v.notes) != 1 ||
				!strings.HasSuffix(filepath.ToSlash(v.notes[0]), " output held lines of files on the protected list ("+of+")") {
				t.Errorf("%s (%s): the model is told %q, the log says %q", c.what, how, d.Context, v.notes)
			}
		}
	}

	if linked { // under its own name and under the one of the link
		for _, name := range []string{filepath.Join(home, ".netrc"), filepath.Join(home, "dot", "netrc")} {
			ev := Event{Kind: PostTool, Cwd: project, Output: name + ":1:machine a.test\n"}
			toolEvent(&ev, "Bash", obj{"command": "grep -Rn . ~/dot ~/x"})
			if d := Decide(ev, &fakeVault{}, policy); d.OutputText != name+":1:"+note+"\n" {
				t.Errorf("%s: %q", name, d.OutputText)
			}
		}
	}
}

// A search that does not say which file a line is from, and programs that are
// handed the names of files, are refused where a login lies below.
func TestSearchesWithoutNames(t *testing.T) {
	home, project, _ := testHome(t)
	put(t, filepath.Join(home, ".cargo", "credentials.toml"), "x\n")
	put(t, filepath.Join(home, ".cargo", "registry", "a.rs"), "x\n")
	put(t, filepath.Join(home, ".azure", "tokens.json"), "x\n")
	policy := NewPolicy(home, nil)
	for command, deny := range map[string]bool{
		// Options that leave the names out, or give a form that is not read.
		"grep -rh token ~/.cargo":                   true,
		"grep -rn --no-filename token ~/.cargo":     true,
		"grep -r --no-file token ~/.cargo":          true,
		"grep -rnZ token ~/.cargo":                  true,
		"grep -rz token ~/.cargo":                   true,
		"rg -I token ~/.cargo":                      true,
		"rg -LI token ~/.cargo":                     true,
		"rg --json token ~/.cargo":                  true,
		"rg --field-match-separator ' ' x ~/.cargo": true,
		"rg -0 token ~/.cargo":                      true,
		"cd ~/.cargo && rg --no-filename token":     true,
		"cd ~/.cargo && git grep -h token":          true,
		"diff -r ~/.cargo /tmp/x":                   true,
		"grep -rh token ~/.cargo/registry":          false,
		"grep -rhl token ~/.cargo":                  false,
		"grep -rhc token ~/.cargo":                  false,
		"grep -r -e h token ~/.cargo":               false,
		"grep -reh ~/.cargo":                        false,
		"rg -h":                                     false,
		"rg token ~/.cargo":                         false,
		"rg -z token ~/.cargo":                      false,
		"rg --heading -n token ~/.cargo":            false,
		"diff -rq ~/.cargo /tmp/x":                  false,
		"grep -rh --include='*.md' x ~/.cargo":      false,
		"grep -rh --include '*.md' x ~/.cargo":      false,
		"grep -rh --include='*.toml' x ~/.cargo":    true,
		"grep -rh -e --include=x.md ~/.cargo":       true,
		"rg -I -g '*.md' x ~/.cargo":                false,
		"rg -I -g'*.{rs,md}' x ~/.cargo":            false,
		"rg -I --glob='*.{rs,toml}' x ~/.cargo":     true,
		"rg -I -g '!*.md' x ~/.cargo":               true,
		// Programs that take the names away.
		"grep -rn token ~/.cargo | cut -d: -f3-":                         true,
		"grep -rn token ~/.cargo | sed 's/.*://'":                        true,
		"grep -rn token ~/.cargo | awk -F: '{print $3}'":                 true,
		"grep -rn token ~/.cargo | head -5 | tr -d x":                    true,
		"grep -rn token ~/.cargo | grep -o 'token.*'":                    true,
		"grep -rn token ~/.cargo | rg -r '' '^[^:]*:'":                   true,
		"grep -rn token ~/.cargo | tail -c 40":                           true,
		"rg --heading token ~/.cargo | sort":                             true,
		"rg -p token ~/.cargo | tail -3":                                 true,
		"{ grep -rn token ~/.cargo; } | cut -d: -f3-":                    true,
		"cut -d: -f3- <(grep -rn token ~/.cargo)":                        true,
		"grep -rn token ~/.cargo | while read l; do echo ${l##*:}; done": true,
		"grep -rn token ~/.cargo | head -5":                              false,
		"grep -rn token ~/.cargo | sort -u | uniq -c | tail -20":         false,
		"grep -rn token ~/.cargo | grep -v test | wc -l":                 false,
		"grep -rn token ~/.cargo | cut -c1-200":                          false,
		"grep -rn token ~/.cargo 2>/dev/null | cat -n":                   false,
		"rg --heading token ~/.cargo | head -20":                         false,
		"echo \"$(grep -rn token ~/.cargo | head)\"":                     false,
		"grep -rl token ~/.cargo | awk '{print $1}'":                     false,
		"rg token ~/.cargo/registry | awk '{print $2}'":                  false,
		// Programs that open the files whose names a search gives them.
		"find ~/.cargo -type f | xargs cat":                                   true,
		"find ~/.cargo -type f -print0 | xargs -0 head -5":                    true,
		"find ~/.cargo -name '*.toml' | xargs cat":                            true,
		"find ~/.cargo -name '*.rs' -o -type f | xargs cat":                   true,
		"find ~/.cargo ! -name '*.rs' -exec cat {} +":                         true,
		"find ~/.cargo -exec cat {} + -name '*.rs'":                           true,
		"find ~/.azure -name '*.md' -exec cat {} +":                           true, // what it would find in there is not known
		"rg --files ~/.cargo | xargs -n1 base64":                              true,
		"rg -l token ~/.cargo | sort | xargs sed -n 1,5p":                     true,
		"cat $(find ~/.cargo -type f)":                                        true,
		"cat `grep -rl token ~/.cargo`":                                       true,
		"find ~/.cargo -type f | while read f; do cat \"$f\"; done":           true,
		"for f in $(find ~/.cargo -type f); do head -3 $f; done":              true,
		"find ~/.cargo -type f | while read f; do sort < \"$f\"; done":        true,
		"ls ~/.cargo | while read f; do cat ~/.cargo/$f; done":                true,
		"{ ls ~/.cargo; echo ~/x; } | while read f; do cat ~/.cargo/$f; done": true,
		"{ find ~/.cargo -type f; } | while read f; do cat \"$f\"; done":      true,
		"find ~/.cargo -type f | xargs grep token":                            true, // with one file grep leaves the name out
		"grep token $(find ~/.cargo -type f)":                                 true,
		"find ~/.cargo -type f | xargs grep -Hn token":                        false,
		"find ~/.cargo -type f | xargs grep -l token":                         false,
		"find ~/.cargo -name '*.rs' | xargs cat":                              false,
		"cat $(find ~/.cargo -name '*.rs')":                                   false,
		"find ~/.cargo -name '*.rs' | while read f; do cat \"$f\"; done":      false,
		"find ~/.cargo -name '*.rs' -exec head -5 {} +":                       false,
		"find ~/.cargo -iname '*.RS' -type f -exec cat {} \\;":                false,
		"find ~/.cargo -type f | xargs wc -l":                                 false,
		"find ~/.cargo -type f | head -5":                                     false,
		"find ~/.cargo -type f | while read f; do echo \"$f\"; done":          false,
		"ls ~/.cargo/registry | xargs echo":                                   false,
		"find ~/.cargo/registry -type f | xargs cat":                          false,
	} {
		if backslashes {
			break // written for a POSIX shell
		}
		ev := Event{Kind: PreTool, Cwd: project}
		toolEvent(&ev, "Bash", obj{"command": command})
		d := Decide(ev, &fakeVault{}, policy)
		if d.Deny != deny {
			t.Errorf("%s: refused %v %s", command, d.Deny, d.Reason)
		}
	}
}

// An output may be megabytes of lines that all name a protected file, or
// folders of that name.
func TestTimeOfProtectedLines(t *testing.T) {
	home, project, _ := testHome(t)
	fillLogins(t, home)
	policy := NewPolicy(home, nil)
	size := 4 << 20
	if raced || backslashes {
		size /= 8
	}
	login := filepath.Join(home, ".cargo", "credentials.toml")
	for name, line := range map[string]string{
		"one file": login + ":2:token\n", "headings": login + "\n2:token\n\n", "names of folders": "%/.netrc:2:x\n", "names without a folder": "credentials:2:x\n",
		"a file in a file": "a.txt:5:" + login + ":2:x\n", "no lines": strings.Repeat(login+" ", 20) + "\n", "one line": login + ":",
	} {
		var b strings.Builder
		for n := 0; b.Len() < size; n++ {
			b.WriteString(strings.ReplaceAll(line, "%", strings.Repeat("a", n%50)+strings.Repeat("b", n/50%50)))
		}
		ev := Event{Kind: PostTool, Cwd: project, Output: b.String()}
		toolEvent(&ev, "Bash", obj{"command": "rg x ~/.cargo"})
		took, ok := pace.Took(patience(5*time.Second), func() {
			m := newMasking(ev, &fakeVault{}, policy)
			m.off = true // the search for secrets has its own test
			m.all(ev.Output)
		})
		if !ok {
			t.Fatalf("%s: not done after %v of work", name, took)
		} else if took > time.Second/2 {
			t.Logf("%s: %v", name, took.Round(time.Millisecond))
		}
	}
}
