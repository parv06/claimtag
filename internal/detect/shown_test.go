package detect

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"claimtag/internal/literal"
)

// The lines of files, in the forms in which programs show them.
func TestShownIn(t *testing.T) {
	marks := literal.New([]string{".env", ".netrc"}, true)
	want := func(name string) bool { return strings.Contains(name, ".env") || strings.HasSuffix(name, ".netrc") }
	for _, c := range []struct{ what, text, lines string }{ // the lines as name|line
		{"grep -r", "config/.env:A=1\nsrc/a.go:x\nconfig/.env:B=2\n", "config/.env|A=1 config/.env|B=2"},
		{"grep -rn", "config/.env:3:A=1\n", "config/.env|A=1"},
		{"the lines around a find", "config/.env-2-# x\nconfig/.env:3:A=1\n--\nsrc/a.go-1-y\n", "config/.env|# x config/.env|A=1"},
		{"a name that goes on", "config/.env.production.local:3:A=1\n", "config/.env.production.local|A=1"},
		{"the full path", "/home/a/my things/.env:3:A=1\n", "/home/a/my things/.env|A=1"},
		{"the full path, no number", "/home/a/my things/.env:A=1\n", "/home/a/my things/.env|A=1"},
		{"a path of Windows", `C:\Users\a b\.env:3:A=1` + "\r\n", `C:\Users\a b\.env|A=1`},
		{"spaces in a path that starts here", "my things/.env:3:A=1\n", "my things/.env|A=1"},
		{"in colors", "\x1b[35m\x1b[K.env\x1b[m\x1b[K\x1b[36m\x1b[K:\x1b[m\x1b[K\x1b[32m\x1b[K3\x1b[m\x1b[K\x1b[36m\x1b[K:\x1b[m\x1b[KA=1\n", ".env|A=1"},
		{"in other colors", "\x1b[0m\x1b[35m.env\x1b[0m:\x1b[0m\x1b[32m3\x1b[0m:A=1\n", ".env|A=1"},
		{"tail", "==> a.txt <==\nx\n\n==> config/.env <==\nA=1\n\nB=2\n\n==> b.txt <==\ny\n", "config/.env|A=1 config/.env|B=2"},
		{"rg --heading -n", "src/a.go\n1:x\n\nconfig/.env\n2-# x\n3:A=1\n--\n9:B=2\n\nsrc/b.go\n1:y\n", "config/.env|# x config/.env|A=1 config/.env|B=2"},
		{"rg --heading", "config/.env\nA=1\nB=2\n\nsrc/b.go\ny\n", "config/.env|A=1 config/.env|B=2"},
		{"a search tool", "Found 2 matches\n/w/config/.env:\n  Line 3: A=1\n  Line 4, Char 2: B=2\n\n/w/a.go:\n  Line 1: x\n", "/w/config/.env|A=1 /w/config/.env|B=2"},
		{"another search tool", "Found 1 match\n---\nFile: config/.env\nL3: A=1\nL4: B=2\n---\nFile: a.go\nL1: x\n", "config/.env|A=1 config/.env|B=2"},
		{"Cline", "Found 2 results for pattern: A\n\nsrc/a.go:4:6\n  3: \n> 4: x\n  5: y\n\nconfig/.env:3:1\n  2: # x\n> 3: A=1\n  4: B=2\n\nsrc/b.go:1:1\n> 1: z\n", "config/.env|# x config/.env|A=1 config/.env|B=2"},
		{"Cline, two finds in one file", ".env:1:1\n> 1: A=1\n  2: B=2\n\n.env:2:1\n  1: A=1\n> 2: B=2\n", ".env|A=1 .env|B=2 .env|A=1 .env|B=2"},
		{"Cline, without the spaces at the end of a line", ".env:2:1\n  1:\n> 2: A=1\n  3:\n  4: B=2\n", ".env|A=1 .env|B=2"},
		{"no find of Cline", ".env:2:1\nx\n  3: A=1\n", ".env|1"},
		{"Cline on Windows", `C:\Users\a b\.env:1:1` + "\r\n> 1: A=1\r\n  2: B=2\r\n", `C:\Users\a b\.env|A=1 C:\Users\a b\.env|B=2`},
		// The lines before a find stand under the name of the file before.
		{"Cline with ripgrep", "Found 3 results for pattern: A\n\nsrc/a.go:9:6\n  10: x\n\n  2: # x\n\n  3: A=1\n\n\nconfig/.env:4:1\n  5: B=2\n\n  6: C=3\n\n  1: y\n\n\nsrc/b.go:2:1\n  3: z\n\n\n", "config/.env|# x config/.env|A=1 config/.env|B=2 config/.env|C=3"},
		{"Cline with ripgrep, nothing before the find", "src/a.go:9:6\n  10: x\n\n  11: y\n\n\nconfig/.env:1:1\n  2: B=2\n\n\n", "config/.env|B=2"},
		{"a diff", "diff --git a/.env b/.env\nindex 1..2 100644\n--- a/.env\n+++ b/.env\n@@ -1,2 +1,2 @@ C=3\n A=1\n-B=1\n+B=2\n\\ No newline at end of file\ndiff --git a/x b/x\n--- a/x\n+++ b/x\n+y\n", ".env|A=1 .env|B=1 .env|B=2"},
		{"a file that is taken away", "--- a/.env\n+++ /dev/null\n@@ -1 +0,0 @@\n-A=1\n", ".env|A=1"},
		{"a diff without git", "--- old/.env\t2026-12-27 10:00:00\n+++ new/.env\t2026-12-27 10:00:00\n@@ -1 +1 @@\n-A=1\n+A=2\n", "old/.env|A=1 old/.env|A=2"},
		{"two files after each other in a diff", "--- a/.env\n+++ b/.env\n@@ -1 +1 @@\n-A=1\n+A=2\n--- a/x\n+++ b/x\n@@ -1 +1 @@\n+y\n", ".env|A=1 .env|A=2"},
		{"a patch", "*** Begin Patch\n*** Update File: config/.env\n@@\n-A=1\n+A=2\n*** Update File: x\n+y\n*** End Patch\n", "config/.env|A=1 config/.env|A=2"},

		// Lines that name such a file and show nothing of it.
		{"an address in a comment", "\t// https://a.test/docs/.env\n\tx := y\nhttps://a.test/.env\nx\n", ""},
		{"a search over the output of another", "/tmp/out/a.txt:5:/home/a/.netrc:3:x\nout.txt:7:config/.env:3:A=1\nout.txt:/home/a/.env:B=2\n", "/home/a/.netrc|x config/.env|A=1 /home/a/.env|B=2"},
		{"the same on Windows", `C:\out\a.txt:5:C:\Users\a\.env:3:A=1` + "\n" + `C:/Users/a/.env:3:B=2` + "\n", `C:\Users\a\.env|A=1 C:/Users/a/.env|B=2`},
		{"a list of files", ".env\nREADME.md\nsrc\n", ""},
		{"a list of paths", "/home/a/.netrc\n/home/a/x\n./config/.env\n./src/a.go\nconfig/.env\nconfig/b\n", ""},
		{"a sentence", "see config/.env: it is not read\n", ""},
		{"a message of a program", "grep: /home/a/.netrc: Permission denied\n", ""},
		{"a longer list", "-rw------- 1 a a 12 Dec 27 10:00 /home/a/.netrc\n", ""},
		{"code", "const x = process.env: string\nload(\".env\"): void\n", ""},
		{"a name with a heading and nothing below", "config/.env\n\nA=1\n", ""},
		{"a banner that is no diff", "--- .env\nA=1\n", ""},
		{"far into a long line", strings.Repeat("x", 2000) + "/.env:3:A=1\n", ""},
	} {
		var got []string
		for _, f := range ShownIn([]byte(c.text), marks, want) {
			for _, l := range f.Lines {
				if line := c.text[l.Start:l.End]; strings.TrimSpace(line) != "" {
					got = append(got, f.Name+"|"+line)
				}
			}
		}
		if s := strings.Join(got, " "); s != c.lines {
			t.Errorf("%s: got %q, want %q", c.what, s, c.lines)
		}
	}
}

// FuzzListing reads texts as what a search, a diff or a person's message shows.
func FuzzListing(f *testing.F) {
	for _, text := range []string{
		"config/.env:3:DB_PASSWORD=harborlantern\nconfig/.env-4-A=1\n--\ntests/a_test.go:9:\tpassword := \"Test1234!\"\n",
		"==> config/.env <==\nA=1\n\nDB_PASSWORD=harborlantern\n\n==> b.txt <==\ny\n",
		"src/a.go\n1:x\n\nconfig/.env\n2-# x\n3:DB_PASSWORD=harborlantern\n--\n9:B=2\n",
		"Found 1 match\n---\nFile: /w/.netrc\nL3: machine a login b password harborlantern\n---\n",
		"diff --git a/.env b/.env\n--- a/.env\n+++ b/.env\n@@ -1,2 +1,2 @@ C=3\n A=1\n-DB_PASSWORD=harborlantern\n+DB_PASSWORD=a\n\\ No newline at end of file\n",
		"*** Begin Patch\n*** Update File: config/.env.example\n@@\n-A=1\n+DB_PASSWORD=harborlantern\n*** End Patch\n",
		"\x1b[35m.env\x1b[0m:\x1b[32m3\x1b[0m:DB_PASSWORD=harborlantern\r\nC:\\Users\\a b\\.env:3:A=1\r\n",
		"please use Xk29dLmQ81zPqR7vTb, the public key is `AAAAC3NzaC1lZDI1NTE5AAAAI` and export A=1 B=2",
		"  1  export DB_PASSWORD=harborlantern\n  2  ls\n: 1766829600:0;curl -u a:harborlantern x\n",
	} {
		f.Add([]byte(text))
	}
	marks := literal.New([]string{".env", "rc", "test", "example"}, true)
	f.Fuzz(func(t *testing.T, text []byte) {
		for _, is := range []Extent{Piece, Whole, Message, Secret} {
			checkAs(t, text, Options{Depth: DefaultDepth, Is: is})
			checkAs(t, text, Options{Depth: DefaultDepth, Is: is, Listed: true, Personal: true})
		}
		for _, file := range ShownIn(text, marks, func(string) bool { return true }) {
			for _, l := range file.Lines {
				if l.Start < 0 || l.Start > l.End || l.End > len(text) || strings.Contains(string(text[l.Start:l.End]), "\n") {
					t.Fatalf("%q: bad line %v of %q", text, l, file.Name)
				}
			}
		}
	})
}

// A bad password in a file that is made for logins counts as much in the output
// of a search as it does in the file.
func TestLoginFilesInAListing(t *testing.T) {
	const w = "harborlantern"
	for _, c := range []struct{ name, text, want string }{
		{"grep", "src/a.py:3:password = " + w + "\nconfig/.env:3:DB_PASSWORD=" + w + "2\n", w + "2"},
		{"grep, nothing around it", "/home/a/.npmrc:_password=" + w + "\n", w},
		{"a name in settings", "credentials: " + w + "\ncredentials:\n  type: " + w + "\n", ""},
		{"the file of that name", "/home/a/.aws/credentials:3:aws_secret_access_key = " + w + "\n", w},
		{"an example", "config/.env.example:3:DB_PASSWORD=" + w + "\ntests/fixtures/.npmrc:_password=" + w + "\n", ""},
		{"tail", "==> /home/a/.pypirc <==\npassword = " + w + "\n", w},
		{"a space behind the number", "src/a.py:3: password = " + w + "\nconfig/.env:12: DB_PASSWORD=" + w + "2\n", w + "2"},
		{"Cline", "src/a.py:3:1\n> 3: password = " + w + "\n\nconfig/.env:12:4\n  11: # the shop\n> 12: DB_PASSWORD=" + w + "2\n", w + "2"},
		{"Cline, a file with one secret", "/home/a/.vault-token:1:1\n> 1: " + w + "\n", w},
		{"a heading", "config/secrets.yml\n3:  password: " + w + "\n", w},
		{"a diff", "+++ b/.env\n@@ -1 +1 @@\n+DB_PASSWORD=" + w + "\n", w},
		{"a file with one secret", "/home/a/.vault-token:1:" + w + "\n", w},
		{"the same under a heading", "==> /home/a/.vault-token <==\n" + w + "\n", w},
		{".netrc", "/home/a/.netrc:3:  password " + w + "\n", w},
		{".pgpass", "/home/a/.pgpass:3:localhost:5432:shop:app:" + w + "\n", w},
		{"a file that says what it is with its folder", "/home/a/.config/gh/hosts.yml:3:    oauth_token: " + w + "\n", w},
		{"on Windows", `C:\Users\a\AppData\Roaming\GitHub CLI\hosts.yml:3:    oauth_token: ` + w + "\r\n", w},
		{"what was typed", "/home/a/.zsh_history:3:: 1766800000:0;DB_PASSWORD=" + w + " npm start\n", w},
	} {
		if got := strings.Join(likely(c.text, Options{Is: Whole, Depth: DefaultDepth}), " "); got != c.want {
			t.Errorf("%s: found %q, want %q", c.name, got, c.want)
		}
	}
	// The place of a find is the one in the whole text.
	text := "a\nconfig/.env:3:DB_PASSWORD=" + w + "\n"
	for _, f := range Search([]byte(text), Options{Is: Whole}) {
		if text[f.Start:f.End] != w || f.Line != 2 {
			t.Errorf("%q on line %d", text[f.Start:f.End], f.Line)
		}
	}
}

// Files with a form of their own.
func TestFormsOfLoginFiles(t *testing.T) {
	const w, key = "harborlantern", "Zq8vT3nKp5Wd9LxR2b7H"
	for _, c := range []struct{ name, file, text, want string }{
		{"on several lines", ".netrc", "machine a.test\n  login app\n  password " + w + "\n\nmachine b.test\n\tpassword \"two words\"\n\tlogin x\n", w + " two words"},
		{"on one line", "_netrc", "default login anonymous password " + w + "\r\n", w},
		{"a mask", ".netrc", "machine a.test login app password ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa\n", ""},
		{"in a message", "", "machine a.test account 7 password " + key + " login app", key},
		{"with an account", "", "machine a.test login app account 7 password " + key, key},
		{"a sentence", "", "the machine learning login page password reset does not work", ""},
		{"s3fs", ".passwd-s3fs", "EXAMPLEKEY:" + key + "\nshop:EXAMPLEKEY:" + w + "\n", key + " " + w},
		{"tokens by host", "auth.json", `{"github-oauth": {"github.com": "` + key + `"}, "gitlab-domains": ["gitlab.example.com"]}`, key},
		{"tokens by address", "auth.json", `{"https://a.test:8443/": "` + key + `", "a.test": "https://b.test/some/long/path"}`, key},
		{"a name for a key that says little", "kaggle.json", `{"username":"app","key":"` + key + `"}`, key},
		{"typed", ".bash_history", "ls\nexport STRIPE_KEY=" + key + "\nPORT=80 DB_PASSWORD=" + w + " npm start\ngit commit -m \"PASSWORD=x\"\n", key + " " + w},
		{"typed as options", ".zsh_history", ": 1:0;mysql -uroot -p" + w + " shop\n: 2:0;curl -u app:" + w + "2 https://a.test/\n: 3:0;ssh -p 2222 a.test\n: 4:0;mysql -u root -p shop\n: 5:0;mysql -p$DB_PASSWORD\n", w + " " + w + "2"},
		{"typed into fish", "fish_history", "- cmd: export DB_PASSWORD=" + w + "\n  when: 1766800000\n", w},
		{"typed into PowerShell", "ConsoleHost_history.txt", "$env:DB_PASSWORD = \"" + key + "\"\n", key},
		{"typed, and nothing secret", ".zsh_history", ": 1766800000:0;NODE_ENV=production npm run build\n: 1766800001:0;FOO=bar make\n", ""},
	} {
		if got := strings.Join(likely(c.text, Options{Name: c.file, Is: Message, Depth: DefaultDepth}), " "); got != c.want {
			t.Errorf("%s: found %q, want %q", c.name, got, c.want)
		}
	}
}

// Texts made to be slow take no longer than others.
func TestTimeOfListings(t *testing.T) {
	if raced {
		t.Skip("the race detector changes the times")
	}
	const n = 1 << 20
	for name, unit := range map[string]string{
		"lines of one file": ".env:1:A_B=1\n", "names": ".env\n", "names in a line": ".env:", "headings": "==> .env <==\n", "headings with a line": "a/.env\n1:x\n",
		"diffs": "--- a/.env\n+++ b/.env\n", "half diffs": "--- a/.env\n", "colors": "\x1b[0m", "colored names": "\x1b[0m.env\x1b[0m:", "dashes": ".env-1", "folders": "a/.env/", "history": "/a/x_history:A_B=1\n",
		"machines": "machine ", "hosts": `"a.b":`, "passwords": "password ",
	} {
		for _, file := range []string{"", ".netrc", "auth.json", ".bash_history"} {
			text := strings.Repeat(unit, n/len(unit))
			if took, long := tooLong(3*time.Second, func() { Search([]byte(text), Options{Name: file, Is: Message}) }); long {
				t.Errorf("%s in %q: %v for 1 MiB", name, file, took)
			} else if testing.Verbose() && took > 200*time.Millisecond {
				fmt.Printf("%-22s %-14q %v\n", name, file, took.Round(time.Millisecond))
			}
		}
	}
	// Many different files.
	var b strings.Builder
	for i := 0; b.Len() < n; i++ {
		fmt.Fprintf(&b, "packages/p%d/.env:1:A_B=1\n", i)
	}
	if took, long := tooLong(3*time.Second, func() { Search([]byte(b.String()), Options{Is: Whole}) }); long {
		t.Errorf("many files: %v for 1 MiB", took)
	}
}

// The notes of a text that was looked at before are no lines to be hidden once
// more, and a long output may be cut in the middle of one.
func TestTakeLeavesNotesAlone(t *testing.T) {
	const what = "a line of a file"
	for text, taken := range map[string]bool{
		"[hidden by claimtag: a line of a file (1)]":          false,
		"  [hidden by claimtag: a line of a file (12)] ":      false,
		"[hidden by claimtag: a value (3)]":                   false,
		"[hidden by claimtag: a li":                           false,
		"[hidden by claimtag: a li...":                        false,
		"[hidden by claimtag: a line of a file (1)] and more": true,
		"token = [hidden by claimtag: a value (3)]":           true,
		"[hidden":                      true,
		"[hidden by claimtag: x marks": true,
		"token = \"harborlantern\"":    true,
	} {
		h := &Hider{}
		h.Take(text, what, what, []Line{{0, len(text)}})
		if got := h.Hide(text) != text; got != taken {
			t.Errorf("%q: taken %v, want %v", text, got, taken)
		}
	}
}
