package engine

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func zipped(t *testing.T, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		out, err := w.Create(files[i])
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(out, files[i+1])
	}
	w.Close()
	return b.Bytes()
}

var token = "ghp_" + "FAKEinAFile4f8Kq2ZxW7pLm9QrS3tUvXyZ1"

// at returns what the finds of a file stand for, counted as JavaScript does.
func at(f File) []string {
	units := utf16.Encode([]rune(f.Text))
	var out []string
	for _, e := range f.Finds {
		out = append(out, string(utf16.Decode(units[e.Start:e.End])))
	}
	return out
}

func TestOpen(t *testing.T) {
	data := zipped(t,
		"config/.env", "NAME=shop 😀\nDB_PASSWORD=qR7vT2nM9kLp4xWz\n",
		"notes.txt", "nothing to see here\n",
		"small", "x",
		"app.db", "SQLite format 3\x00\x00\x00alice"+token+"\x00password=qR7vT2nM9kLp4xWz\x00",
		"latin.txt", "caf\xe9 token "+token+"\n",
		"old.rar", "Rar!\x1a\x07\x00 closed",
	)
	got := Open(data, "backup.zip", false)
	want := map[string][]string{"config/.env": {"qR7vT2nM9kLp4xWz"}, "notes.txt": nil, "app.db": {token}, "latin.txt": {token}}
	for _, f := range got.Files {
		w, ok := want[f.Path]
		if !ok || !slices.Equal(at(f), w) {
			t.Errorf("%s: found %q, want %q", f.Path, at(f), w)
		}
		delete(want, f.Path)
	}
	if len(want) != 0 {
		t.Errorf("not among the files: %v", want)
	}
	if !slices.Equal(got.Left, []string{"old.rar: a rar archive"}) {
		t.Errorf("left: %q", got.Left)
	}
}

func TestOpenWhatIsNoArchive(t *testing.T) {
	got := Open([]byte("\x7fELF\x00\x00\x00"+token+"\x00\x00"), "tool", false)
	if len(got.Files) != 1 || got.Files[0].Path != "tool" || !slices.Equal(at(got.Files[0]), []string{token}) || len(got.Left) != 0 {
		t.Errorf("a program: %+v", got)
	}
	got = Open([]byte("%PDF-1.7\n%\x00\xe2\xe3\n"), "letter.pdf", false)
	if !slices.Equal(got.Left, []string{"letter.pdf: a PDF"}) {
		t.Errorf("a PDF: %+v", got)
	}
	// Nothing at all is an answer with two empty lists.
	raw, _ := json.Marshal(Open([]byte{0, 1, 2}, "x", false))
	if string(raw) != `{"files":[],"left":[]}` {
		t.Errorf("nothing in it: %s", raw)
	}
}

func TestOpenStopsAtItsLimit(t *testing.T) {
	defer func(n int) { maxText = n }(maxText)
	maxText = 1000
	got := Open(zipped(t, "a.txt", strings.Repeat("a text ", 100), "b.txt", strings.Repeat("b text ", 100), "c.txt", "a short one"), "x.zip", false)
	if len(got.Files) != 2 || !slices.Equal(got.Left, []string{"b.txt: more text than is looked at in one file"}) {
		t.Errorf("%d files, left %q", len(got.Files), got.Left)
	}
}
