package detect

import (
	"bytes"
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf16"
)

// noise is n bytes that are not text.
func noise(r *rand.Rand, n int) []byte {
	b := make([]byte, n)
	for i := range b {
		b[i] = byte(r.Uint32())
	}
	return b
}

func wide(s string, bigEndian bool) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		if bigEndian {
			out = append(out, byte(u>>8), byte(u))
		} else {
			out = append(out, byte(u), byte(u>>8))
		}
	}
	return out
}

// A key that was compiled into a program, or stands in a database, is found
// where it stands.
func TestSearchBinary(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	token := "ghp_" + "FAKEinAProgram4f8Kq2ZxW7pLm9QrS3tUvX"
	key := "-----BEGIN PRIVATE" + " KEY-----\n" + strings.Repeat("MIIEvQIBADANBgkqhkiG9w0BAQEFAASCFAKE4f8Kq2ZxW7pLm9QrS3tUvXyZ12\n", 6) + "AbCd\n-----END PRIVATE" + " KEY-----\n"
	for name, c := range map[string]struct {
		data []byte
		rule string
	}{
		"plain":                   {[]byte(token), "format/"},
		"between other strings":   {[]byte("usage: tool\x00" + token + "\x00%s: not found\x00"), "format/"},
		"UTF-16":                  {wide(token, false), "format/"},
		"UTF-16, big end first":   {wide(token, true), "format/"},
		"UTF-16 after its length": {append([]byte{'P', 0}, wide(token, false)...), "format/"},
		"after another value":     {[]byte("alice" + token), "format/"},
		"before another value":    {[]byte("AKIA" + "FAKEEXAMPLE00000" + "wJalr"), "format/"},
		"after its length":        {[]byte("P" + token), "format/"},
		"a private key":           {[]byte(key), "format/"},
		"an address":              {[]byte("postgres://app:qR7vT2nM9kLp4@db.shop.example/main"), "url-password"},
	} {
		before, after := append(noise(r, 5000), 1, 0), append([]byte{0}, noise(r, 5000)...)
		data := append(append(bytes.Clone(before), c.data...), after...)
		finds := SearchBinary(data, Options{Name: "bin/tool", Depth: DefaultDepth})
		if len(finds) != 1 || !strings.HasPrefix(finds[0].Rule, c.rule) {
			t.Errorf("%s: found %+v, want one %s", name, finds, c.rule)
			continue
		}
		f := finds[0]
		if f.Start < len(before) || f.End > len(before)+len(c.data)+1 || f.End <= f.Start {
			t.Errorf("%s: at %d..%d, and it stands at %d..%d", name, f.Start, f.End, len(before), len(before)+len(c.data))
		}
		if want := 1 + bytes.Count(data[:f.Start], []byte{'\n'}); f.Line != want {
			t.Errorf("%s: line %d, want %d", name, f.Line, want)
		}
	}
}

// A name beside a value is a scrap of a program there, and random data holds
// nothing.
func TestSearchBinaryIsQuiet(t *testing.T) {
	scraps := []byte("risk-assessment-of-the-quarter-and-other-words\x00\x7fELF\x00password=qR7vT2nM9kLp4xWz\x00client_secret\x00aB3dE5fG7hJ9kL1mN3pQ5rS7\x00Authorization: Bearer \x00")
	if finds := SearchBinary(scraps, Options{Depth: DefaultDepth}); len(finds) != 0 {
		t.Errorf("found %+v in the strings of a program", finds)
	}
	r := rand.New(rand.NewPCG(3, 4))
	for range 4 {
		if finds := SearchBinary(noise(r, 1<<20), Options{Depth: DefaultDepth}); len(finds) != 0 {
			t.Errorf("found %+v in random data", finds)
		}
	}
	if finds := SearchBinary(nil, Options{}); finds != nil {
		t.Errorf("found %+v in nothing", finds)
	}
}

// The file of a database holds the values of a row one after the other. The
// bytes are those of a real one, made by SQLite.
func TestSearchDatabase(t *testing.T) {
	row := []byte("\x55\x01\x05\x17\x5d\x3dalice" + "ghp_" + "FAKEinADatabase4f8Kq2ZxW7pLm9QrS3tUv" + "2026-12-27 10:00")
	data := append(append([]byte("SQLite format 3\x00\x10\x00\x01\x01\x00"), make([]byte, 400)...), row...)
	finds := SearchBinary(data, Options{Name: "app.db", Depth: DefaultDepth})
	if len(finds) != 1 || finds[0].Rule != "format/github-token" || !bytes.HasPrefix(data[finds[0].Start:], []byte("ghp_FAKE")) {
		t.Fatalf("found %+v", finds)
	}
}

func TestReadable(t *testing.T) {
	data := []byte("\x00\x01short\x00a longer run\xff\xfew\x00i\x00d\x00e\x00 \x00t\x00e\x00x\x00t\x00\x00\x01two\nlines here")
	text, runs := readable(data)
	if want := "a longer run\nwide text\ntwo\nlines here\n"; string(text) != want {
		t.Fatalf("read %q, want %q", text, want)
	}
	for _, r := range runs {
		if data[r.data] != text[r.text] {
			t.Errorf("the run at %d of the text begins with %q, and the data at %d with %q", r.text, text[r.text], r.data, data[r.data])
		}
	}
}
