package main

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestParseEnv(t *testing.T) {
	in := "# a comment\n\nAPP_NAME=demo\nexport API_TOKEN = \"FAKE-token-value\"\nDB_PASSWORD='FAKE pass with spaces'\r\nEMPTY=\nnot a line\n  SPACED_KEY=FAKE=with=equals  \n"
	file := parseEnv([]byte(in))
	got := file.Entries
	want := []struct {
		Name  string
		Value []byte
	}{
		{"APP_NAME", []byte("demo")},
		{"API_TOKEN", []byte("FAKE-token-value")},
		{"DB_PASSWORD", []byte("FAKE pass with spaces")},
		{"EMPTY", nil},
		{"SPACED_KEY", []byte("FAKE=with=equals")},
	}
	if len(got) != len(want) {
		t.Fatalf("%d entries, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i].Name != want[i].Name || string(got[i].Value) != string(want[i].Value) {
			t.Errorf("entry %d: %s=%q, want %s=%q", i, got[i].Name, got[i].Value, want[i].Name, want[i].Value)
		}
		if got[i].Doubt != "" {
			t.Errorf("entry %d (%s) is doubted: %s", i, got[i].Name, got[i].Doubt)
		}
	}
	// The line that is no assignment is named, not passed over.
	if len(file.Unread) != 1 || file.Unread[0] != 7 {
		t.Errorf("lines not read: %v, want [7]", file.Unread)
	}
	if got[0].Line != 3 || got[1].Line != 4 || got[2].Line != 5 || got[4].Line != 8 {
		t.Errorf("line numbers: %d %d %d %d", got[0].Line, got[1].Line, got[2].Line, got[4].Line)
	}
}

func TestLooksSecret(t *testing.T) {
	for name, want := range map[string]bool{
		"STRIPE_API_KEY": true, "DB_PASSWORD": true, "GITHUB_TOKEN": true, "client_secret": true,
		"APP_NAME": false, "PORT": false, "LOG_LEVEL": false,
	} {
		if got := looksSecret(envEntry{Name: name, Value: []byte("x")}); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
	// A plain name with a value in a well-known key format is still offered.
	if !looksSecret(envEntry{Name: "THING", Value: []byte("gh" + "p_FAKEEXAMPLEFAKEEXAMPLEFAKEEXAMPLE0000")}) {
		t.Error("a value in a known key format was not offered")
	}
	// Names that sound like a secret and hold something else, as 'scan' has them.
	for _, name := range []string{"AUTH_URL", "TOKEN_TTL", "PUBLIC_KEY", "PASSWORD_MIN_LENGTH", "SECRET_KEY_ID"} {
		if looksSecret(envEntry{Name: name, Value: []byte("FAKE-plain-setting-value")}) {
			t.Errorf("%s was offered", name)
		}
	}
	// An address is offered for the password in it, whatever its name is.
	if !looksSecret(envEntry{Name: "DATABASE_URL", Value: []byte("postgres://app:FAKE-db-pass-0001@db.example/shop")}) {
		t.Error("an address with a password was not offered")
	}
	if looksSecret(envEntry{Name: "DATABASE_URL", Value: []byte("postgres://postgres:postgres@localhost/shop")}) {
		t.Error("an address with the password of every example was offered")
	}
}

// The values below are read the same way by Node's dotenv, python-dotenv and
// godotenv, or they are doubted.
func TestParseEnvValues(t *testing.T) {
	for _, c := range []struct {
		what, in, value string
		doubt           string // a part of the reason, or "" for none
		lines           int
	}{
		{"plain", "A=plain-value", "plain-value", "", 1},
		{"a comment after white space", "A=value # note", "value", "", 1},
		{"a comment after a quoted value", `A="quoted value" # note`, "quoted value", "", 1},
		{"a # inside quotes", `A='single # not a comment'`, "single # not a comment", "", 1},
		{"a # inside double quotes", `A="x#y"`, "x#y", "", 1},
		{"an escaped line feed", `A="two\nlines"`, "two\nlines", "", 1},
		{"an escaped carriage return", `A="a\rb"`, "a\rb", "", 1},
		{"double quotes over three lines", "A=\"l1\nl2\nl3\"", "l1\nl2\nl3", "", 3},
		{"single quotes over two lines", "A='l1\nl2'", "l1\nl2", "", 2},
		{"Windows line ends inside quotes", "A=\"l1\r\nl2\"\r", "l1\nl2", "", 2},
		{"quotes inside an unquoted value", `A={"k":"v"}`, `{"k":"v"}`, "", 1},
		{"a backslash in an unquoted value", `A=C:\dir\file`, `C:\dir\file`, "", 1},
		{"a backslash in single quotes", `A='C:\dir'`, `C:\dir`, "", 1},
		{"a $ in single quotes", `A='pa$$word'`, "pa$$word", "", 1},
		{"a tab inside quotes", "A=\"a\tb\"", "a\tb", "", 1},
		{"an empty quoted value", `A=""`, "", "", 1},
		{"white space around the sign", "A = spaced", "spaced", "", 1},

		{"a # without white space", "A=abc#def", "abc#def", "Node's dotenv", 1},
		{"two comments", "A=v #one #two", "v", "twice", 1},
		{"a $ unquoted", "A=abc$def", "abc$def", "$", 1},
		{"a $ in double quotes", `A="abc$def"`, "abc$def", "$", 1},
		{"${ in single quotes", `A='abc${def}'`, "abc${def}", "python-dotenv", 1},
		{"an escaped tab", `A="a\tb"`, `a\tb`, "backslash escape", 1},
		{"an escaped quote", `A="a\"b"`, `a\"b`, "backslash escape", 1},
		{"an escaped backslash", `A="a\\nb"`, `a\\nb`, "backslash escape", 1},
		{"two backslashes in single quotes", `A='a\\b'`, `a\\b`, "one character", 1},
		{"a backslash before the closing quote", `A='abc\'`, `abc\`, "one character", 1},
		{"text after the closing quote", `A="v"x`, "v", "follows", 1},
		{"a quote that is never closed", `A="open`, `"open`, "not closed", 1},
		{"a backtick", "A=`cmd`", "`cmd`", "backtick", 1},
		{"a control character", "A=ab\x01cd", "ab\x01cd", "cannot be shown", 1},
		{"a control character in quotes", "A=\"ab\x00cd\"", "ab\x00cd", "cannot be shown", 1},
	} {
		file := parseEnv([]byte(c.in + "\nNEXT=after\n"))
		if len(file.Entries) != 2 || file.Entries[1].Name != "NEXT" || string(file.Entries[1].Value) != "after" {
			t.Errorf("%s: the line after it was not read: %+v", c.what, file.Entries)
			continue
		}
		e := file.Entries[0]
		if string(e.Value) != c.value {
			t.Errorf("%s: value %q, want %q", c.what, e.Value, c.value)
		}
		if (c.doubt == "") != (e.Doubt == "") || !strings.Contains(e.Doubt, c.doubt) {
			t.Errorf("%s: doubt %q, want one that holds %q", c.what, e.Doubt, c.doubt)
		}
		if e.Lines != c.lines || file.Entries[1].Line != 1+c.lines {
			t.Errorf("%s: %d lines and the next entry on line %d, want %d and %d", c.what, e.Lines, file.Entries[1].Line, c.lines, 1+c.lines)
		}
		if len(file.Unread) != 0 {
			t.Errorf("%s: lines not read: %v", c.what, file.Unread)
		}
	}
}

// What stands between Start and End is the text a mask replaces: the whole
// value as it is written, and none of its quotes or of the comment after it.
func TestParseEnvPlaces(t *testing.T) {
	in := "\xef\xbb\xbfA=one # note\r\nexport B = \"two\\nlines\" # note\nC='three\nlines'\n  D=four  \nE=\"open\nF=six"
	want := map[string]string{"A": "one", "B": `two\nlines`, "C": "three\nlines", "D": "four", "E": `"open`, "F": "six"}
	file := parseEnv([]byte(in))
	if len(file.Entries) != len(want) {
		t.Fatalf("%d entries: %+v", len(file.Entries), file.Entries)
	}
	for _, e := range file.Entries {
		if got := in[e.Start:e.End]; got != want[e.Name] {
			t.Errorf("%s stands at %q, want %q", e.Name, got, want[e.Name])
		}
	}
}

// A quote that is left open must not swallow the lines after it: a secret
// among them would be passed over without a word.
func TestAnOpenQuoteDoesNotHideTheLinesAfterIt(t *testing.T) {
	file := parseEnv([]byte("NOTE=\"begun and never ended\nDB_PASSWORD=FAKE-hidden-pass-0001\nLAST=\"closed\"\n"))
	var names []string
	for _, e := range file.Entries {
		names = append(names, e.Name)
	}
	if strings.Join(names, ",") != "NOTE,DB_PASSWORD,LAST" {
		t.Fatalf("entries: %v", names)
	}
	if file.Entries[0].Doubt == "" || file.Entries[1].Doubt != "" || string(file.Entries[1].Value) != "FAKE-hidden-pass-0001" || file.Entries[1].Line != 2 {
		t.Errorf("entries: %+v", file.Entries)
	}
	// A value that is closed properly on a later line is one value, as every program reads it.
	file = parseEnv([]byte("KEY=\"first\nSECOND=inside\"\nTHIRD=3\n"))
	if len(file.Entries) != 2 || string(file.Entries[0].Value) != "first\nSECOND=inside" || file.Entries[1].Name != "THIRD" || file.Entries[1].Line != 3 {
		t.Errorf("entries: %+v", file.Entries)
	}
}

func TestParseEnvLinesThatAreNoAssignment(t *testing.T) {
	file := parseEnv([]byte("export ONLY_A_NAME\nKEY: yaml-style\n1BAD=starts-with-a-digit\n  # a comment\n\t\nGOOD=1\njust words\n"))
	if len(file.Entries) != 1 || file.Entries[0].Name != "GOOD" || file.Entries[0].Line != 6 {
		t.Errorf("entries: %+v", file.Entries)
	}
	if got := joinInts(file.Unread); got != "2, 3, 7" {
		t.Errorf("lines not read: %s, want 2, 3, 7", got)
	}
}

func TestAddressPassword(t *testing.T) {
	for _, c := range []struct{ in, pass, doubt string }{
		{"postgres://app:FAKE-pass-1@db.example:5432/shop", "FAKE-pass-1", ""},
		{"redis://:FAKE-pass-2@cache.example:6379/0", "FAKE-pass-2", ""},
		{"https://user:FAKE%40pass@host.example/path?x=1", "FAKE%40pass", ""},
		{"postgres://u:FAKE-pass-3@[::1]:5432/db", "FAKE-pass-3", ""},
		{"amqps://svc:FAKE-pass-4@mq.example", "FAKE-pass-4", ""},
		{"postgres://u:FAKE@pass@db.example/shop", "", "%40"},
		{"postgres://u:FAKE/pass@db.example/shop", "", "%2F"},
	} {
		from, to, ok, doubt := addressPassword([]byte(c.in))
		if !ok {
			t.Errorf("%s: not seen as an address with a password", c.in)
			continue
		}
		if c.doubt != "" {
			if !strings.Contains(doubt, c.doubt) {
				t.Errorf("%s: doubt %q, want one that holds %q", c.in, doubt, c.doubt)
			}
			continue
		}
		if doubt != "" || c.in[from:to] != c.pass {
			t.Errorf("%s: password %q (doubt %q), want %q", c.in, c.in[from:to], doubt, c.pass)
		}
	}
	for _, in := range []string{
		"https://example.org/path?x=1", "postgres://user@db.example/shop", "postgres://user:@db.example/shop",
		"http://localhost:3000/callback?mail=a@b.example", "mailto:someone@example.org", "not an address at all",
		"jdbc:postgresql://db.example/shop?user=a&password=b", "://nothing", "post gres://u:p@h/d",
	} {
		if _, _, ok, _ := addressPassword([]byte(in)); ok {
			t.Errorf("%s: seen as an address with a password", in)
		}
	}
}

func TestPercent(t *testing.T) {
	for in, want := range map[string]string{
		"plain": "plain", "a%40b": "a@b", "%2F%3f%23": "/?#", "100%25": "100%", "": "",
	} {
		if got, ok := unpercent([]byte(in)); !ok || string(got) != want {
			t.Errorf("unpercent(%q) = %q, %v; want %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"50%", "a%4", "a%zzb", "%"} {
		if got, ok := unpercent([]byte(in)); ok {
			t.Errorf("unpercent(%q) = %q; want a refusal", in, got)
		}
	}
	// A standard mask may stand in an address as it is. A same-shape mask
	// keeps the punctuation of its original, which may not.
	std := "ctag_abcdefghijklmnopqrstuvwxyz"
	if got := percent(std); got != std {
		t.Errorf("percent changed a standard mask: %q", got)
	}
	if got, want := percent("aB3@x/y:z?#% +"), "aB3%40x%2Fy%3Az%3F%23%25%20%2B"; got != want {
		t.Errorf("percent = %q, want %q", got, want)
	}
	if back, ok := unpercent([]byte(percent("aB3@x/y:z?#% +"))); !ok || string(back) != "aB3@x/y:z?#% +" {
		t.Errorf("percent and unpercent do not agree: %q", back)
	}
}

func TestEnvItem(t *testing.T) {
	one := func(line string) (item, string, string) {
		t.Helper()
		file := parseEnv([]byte(line + "\n"))
		if len(file.Entries) != 1 {
			t.Fatalf("%q: %d entries", line, len(file.Entries))
		}
		e := file.Entries[0]
		it, doubt, _ := envItem(e, []byte(line)[e.Start:e.End])
		return it, doubt, line[it.start:it.end]
	}
	// A plain value is stored whole, under the line's name.
	if it, doubt, at := one("API_TOKEN=FAKE-token-0001"); doubt != "" || it.name != "API_TOKEN" || string(it.value) != "FAKE-token-0001" || at != "FAKE-token-0001" || it.inAddress {
		t.Errorf("plain: %+v, doubt %q, at %q", it, doubt, at)
	}
	// Of an address the password is stored, as the database reads it, and its place is the password's.
	it, doubt, at := one(`DATABASE_URL="postgres://app:FAKE%40pass-01@db.example/shop"`)
	if doubt != "" || it.name != "DATABASE_URL_PASSWORD" || string(it.value) != "FAKE@pass-01" || at != "FAKE%40pass-01" || !it.inAddress {
		t.Errorf("address: %+v, doubt %q, at %q", it, doubt, at)
	}
	// What the reader doubts stays doubted.
	if _, doubt, _ := one("API_TOKEN=FAKE#token"); doubt == "" {
		t.Error("a doubted value was taken")
	}
	for _, line := range []string{
		"DATABASE_URL=postgres://app:FAKE@pass@db.example/shop",
		"DATABASE_URL=postgres://app:FAKE%4pass@db.example/shop",
		"DATABASE_URL=postgres://app:FAKE/pass@db.example/shop",
	} {
		if it, doubt, _ := one(line); doubt == "" {
			t.Errorf("%s: taken as %+v", line, it)
		}
	}
	// An address written with an escape holds a line break: no program
	// reads a password out of that, so the whole value is one secret.
	line := "DATABASE_URL=\"postgres://app:FAKE-pass\\n@db.example/shop\""
	if it, doubt, at := one(line); doubt != "" || it.inAddress || it.name != "DATABASE_URL" || at != line[len("DATABASE_URL=\""):len(line)-1] {
		t.Errorf("an address with an escape: %+v, doubt %q, at %q", it, doubt, at)
	}
}

// asIs stands for a vault that finds nothing more to mask.
func asIs(text []byte) ([]byte, int, error) { return append([]byte(nil), text...), 0, nil }

func TestMaskImported(t *testing.T) {
	const m1, m2, m3 = "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa", "ctag_bbbbbbbbbbbbbbbbbbbbbbbbbb", "aB3@x/y"
	body := "A=\"FAKE-first\nvalue\" # note\r\nB=FAKE-second\nURL=postgres://u:FAKE%40third@h/d\nC=FAKE-not-stored\n"
	at := func(part string) (int, int) {
		i := strings.Index(body, part)
		if i < 0 {
			t.Fatalf("%q is not in the body", part)
		}
		return i, i + len(part)
	}
	items := make([]item, 4)
	items[0].start, items[0].end = at("FAKE-second") // not in the order of the file: the places must still hold
	items[0].mask = m2
	items[1].start, items[1].end = at("FAKE-first\nvalue")
	items[1].mask = m1
	items[2].start, items[2].end = at("FAKE%40third")
	items[2].mask, items[2].inAddress = m3, true
	items[3].start, items[3].end = at("FAKE-not-stored") // the vault refused it: no mask
	want := "A=\"" + m1 + "\" # note\r\nB=" + m2 + "\nURL=postgres://u:aB3%40x%2Fy@h/d\nC=FAKE-not-stored\n"

	path := filepath.Join(t.TempDir(), ".env")
	write := func(content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
			t.Fatal(err)
		}
	}
	read := func() string {
		t.Helper()
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	write(body)
	var given string
	err := maskImported(path, path, 0o640, []byte(body), items, func(text []byte) ([]byte, int, error) {
		given = string(text)
		return []byte(strings.Replace(string(text), "# note", "# masked-by-the-vault", 1)), 1, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if given != want {
		t.Errorf("the text that went through the vault:\n%q\nwant\n%q", given, want)
	}
	// What the vault gave back is what is written.
	if got := read(); got != strings.Replace(want, "# note", "# masked-by-the-vault", 1) {
		t.Errorf("the file:\n%q", got)
	}
	// Windows keeps no such modes: every file that can be written reads as 0666 there.
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o640 && runtime.GOOS != "windows" {
		t.Errorf("the mode of the file changed: %v", info.Mode().Perm())
	}

	// Something else writes to the file while the import is at work: its
	// writing is kept, and the import says that it wrote nothing.
	write(body)
	err = maskImported(path, path, 0o640, []byte(body), items, func(text []byte) ([]byte, int, error) {
		write(body + "ADDED=by-an-editor\n")
		return asIs(text)
	})
	if err == nil || !strings.Contains(err.Error(), "changed by something else") {
		t.Errorf("a file that changed in the meantime: %v", err)
	}
	if got := read(); got != body+"ADDED=by-an-editor\n" {
		t.Errorf("the other writer's text was lost:\n%q", got)
	}

	// The vault cannot be asked: nothing is written.
	write(body)
	if err := maskImported(path, path, 0o640, []byte(body), items, func([]byte) ([]byte, int, error) { return nil, 0, errors.New("locked") }); err == nil || read() != body {
		t.Errorf("after a refusal by the vault: %v, file %q", err, read())
	}
	if left, _ := filepath.Glob(filepath.Join(filepath.Dir(path), ".claimtag-*")); len(left) != 0 {
		t.Errorf("temporary files were left behind: %v", left)
	}
}
