package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A file over 8 MiB is read in pieces of 4 MiB that overlap by 256 KiB. The
// test file has lines of 100 bytes, so the first piece ends inside line
// 41,944 and the second inside line 83,886.
func largeText(t *testing.T, plant map[int]string) []byte {
	t.Helper()
	const lines = 95000
	var b bytes.Buffer
	for n := 1; n <= lines; n++ {
		line := plant[n]
		if line == "" {
			line = "nothing on this line"
		}
		if len(line) > 99 && !strings.HasSuffix(line, "\n") {
			b.WriteString(line + "\n") // a longer line, written as it is
			continue
		}
		b.WriteString(line + strings.Repeat(".", 99-len(line)) + "\n")
	}
	if b.Len() <= maxFileSize {
		t.Fatalf("the test file has %d bytes, which fits in one request", b.Len())
	}
	return b.Bytes()
}

func TestLargeFilesAreReadInPieces(t *testing.T) {
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000" // the shape of a token
	if pieceSize != 4<<20 || pieceOverlap != 256<<10 {
		t.Fatal("the lines below are chosen for pieces of 4 MiB that overlap by 256 KiB")
	}
	// Line 83,886 begins 108 bytes before the second piece ends: the token
	// is in that piece and the allow word only in the next.
	cut := "token=" + token + strings.Repeat(" ", 100) + "# claimtag:allow" + strings.Repeat(" ", 40)
	data := largeText(t, map[int]string{
		11:    "token=" + token,                     // in the first piece only
		40001: "token=" + token,                     // in the first piece and in the overlap of the second
		40002: "token=" + token + " claimtag:allow", // the same, allowed
		41944: "tok=" + token,                       // cut by the end of the first piece after four bytes
		83886: cut,                                  // allowed, and the piece ends between the token and the word
		94999: "token=" + token,                     // in the last piece
	})
	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.large("big.txt", "", bytes.NewReader(data), full); err != nil {
		t.Fatal(err)
	}
	var got []int
	for _, f := range s.sorted() {
		if f.Path != "big.txt" || f.Kind != "key-shape" || f.What != "GitHub token" {
			t.Errorf("an unexpected finding: %+v", f)
		}
		got = append(got, f.Line)
	}
	want := []int{11, 40001, 41944, 94999}
	if len(got) != len(want) {
		t.Fatalf("findings on lines %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("findings on lines %v, want %v", got, want)
		}
	}
	if s.files != 1 || len(s.scanned) != 1 || len(s.skipped) != 0 {
		t.Errorf("files %d, scanned %v, skipped %v", s.files, s.scanned, s.skipped)
	}
}

// One line of 9 MiB, as a minified file is: no piece holds a whole line.
func TestLargeFileOfOneLine(t *testing.T) {
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	var b bytes.Buffer
	for b.Len() < pieceSize-20 {
		b.WriteString(`{"a":1},`)
	}
	b.WriteString(`{"t":"` + token + `"},`) // across the end of the first piece
	for b.Len() < 9<<20 {
		b.WriteString(`{"a":1},`)
	}
	b.WriteString(`{"t":"` + token + `"}`)
	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.large("app.min.js", "", bytes.NewReader(b.Bytes()), full); err != nil {
		t.Fatal(err)
	}
	// Both stand on line 1, and a line is reported once for a kind of key.
	if f := s.sorted(); len(f) != 1 || f[0].Line != 1 || f[0].Kind != "key-shape" {
		t.Fatalf("findings: %+v", f)
	}
}

func TestLargeFilesThatAreNotCheckedInFull(t *testing.T) {
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	// Not text: a key with a shape of its own is found in it, and a value
	// that only its name gives away is not.
	raw := append([]byte("\x89PNG\x00\x00"), largeText(t, map[int]string{50: "token=" + token, 60: "DB_PASSWORD=aB3dE6gH9jK2mN5p"})...)
	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.large("picture.png", "", bytes.NewReader(raw), full); err != nil {
		t.Fatal(err)
	}
	if f := s.sorted(); len(f) != 1 || f[0].Line != 50 || f[0].Rule != "format/github-token" || s.files != 1 || len(s.skipped) != 0 {
		t.Errorf("a file that is not text: findings %v, files %d, skipped %v", f, s.files, s.skipped)
	}
	// A .env file of that size: names and shapes are checked, and the report
	// says that a value over several lines was not put together.
	s = &scanner{vault: "absent", names: map[string]string{}}
	env := largeText(t, map[int]string{7: "DB_PASSWORD=aB3dE6gH9jK2mN5p # ", 9: "TOKEN=" + token})
	if err := s.large("deploy/.env", "", bytes.NewReader(env), full); err != nil {
		t.Fatal(err)
	}
	if f := s.sorted(); len(f) != 2 || f[0].Line != 7 || f[0].Kind != "secret-name" || f[0].What != "DB_PASSWORD" || f[1].Line != 9 || f[1].Kind != "key-shape" {
		t.Errorf("a large .env file: findings %+v", f)
	}
	if len(s.skipped) != 1 || !strings.Contains(s.skipped[0], "deploy/.env") || !strings.Contains(s.skipped[0], "over several lines in it were not checked") {
		t.Errorf("a large .env file: skipped %v", s.skipped)
	}
	// Set aside by the ignore list, and no vault: nothing is looked for.
	s = &scanner{vault: "absent", names: map[string]string{}}
	if err := s.large("big.txt", "", bytes.NewReader(env), knownOnly); err != nil {
		t.Fatal(err)
	}
	if len(s.findings) != 0 || s.files != 0 {
		t.Errorf("a file that is set aside: findings %v, files %d", s.findings, s.files)
	}
}

// A walk through a folder lists a large file that is not text. A commit waits
// for the answer, so there the file is read to its end.
func TestLargeFileThatACommitWaitsFor(t *testing.T) {
	dir := t.TempDir()
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	film := append(bytes.Repeat([]byte{0, 0xfe, 0x10, 0x7f}, 9<<18), "\x00"+token+"\x00"...)
	if err := os.WriteFile(filepath.Join(dir, "film.bin"), film, 0o600); err != nil {
		t.Fatal(err)
	}
	s := &scanner{vault: "absent", names: map[string]string{}}
	if n, err := s.onDisk(dir, []string{"film.bin"}, nil); n != 1 || err != nil {
		t.Fatal(n, err)
	}
	if f := s.sorted(); len(f) != 1 || f[0].Rule != "format/github-token" || s.files != 1 || len(s.skipped)+len(s.unopened) != 0 {
		t.Errorf("for a commit: findings %v, files %d, skipped %v, not opened %v", f, s.files, s.skipped, s.unopened)
	}
	s = &scanner{vault: "absent", names: map[string]string{}}
	if err := s.project(dir, nil); err != nil {
		t.Fatal(err)
	}
	if len(s.findings) != 0 || s.files != 0 || len(s.unopened) != 1 {
		t.Errorf("in a folder: findings %v, files %d, not opened %v", s.findings, s.files, s.unopened)
	}
}

// A reader that fails: the file is listed, and what was found before the
// failure is kept.
type failingReader struct {
	data []byte
	at   int
}

func (r *failingReader) Read(p []byte) (int, error) {
	if r.at >= len(r.data) {
		return 0, errFailing
	}
	n := copy(p, r.data[r.at:])
	r.at += n
	return n, nil
}

var errFailing = &failingError{}

type failingError struct{}

func (*failingError) Error() string { return "the disk gave up" }

func TestLargeFileThatCannotBeReadToItsEnd(t *testing.T) {
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	data := largeText(t, map[int]string{11: "token=" + token})
	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.large("big.txt", "", &failingReader{data: data[:5<<20]}, full); err != nil {
		t.Fatal(err)
	}
	if len(s.skipped) != 1 || !strings.Contains(s.skipped[0], "big.txt: the disk gave up") {
		t.Errorf("skipped: %v", s.skipped)
	}
	if s.files != 0 {
		t.Errorf("a file that was not read to its end counts as checked")
	}
	if len(s.findings) != 1 || s.findings[0].Line != 11 {
		t.Errorf("what was found before the failure: %+v", s.findings)
	}
}
