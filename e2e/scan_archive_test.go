//go:build e2e

package e2e

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"os"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"
)

func zipOf(t *testing.T, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for i := 0; i < len(files); i += 2 {
		out, err := w.Create(files[i])
		if err == nil {
			_, err = io.WriteString(out, files[i+1])
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func tgzOf(t *testing.T, files ...string) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for i := 0; i < len(files); i += 2 {
		if err := w.WriteHeader(&tar.Header{Name: files[i], Typeflag: tar.TypeReg, Mode: 0o600, Size: int64(len(files[i+1]))}); err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, files[i+1])
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

// wide is s in UTF-16 with its mark, as PowerShell writes a file.
func wide(s string) []byte {
	out := []byte{0xff, 0xfe}
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

// A backup of a project, a Word file with the logins in it and a database are
// committed as easily as a .env file, and nobody sees what is in them.
func TestScanLooksIntoArchives(t *testing.T) {
	w := start(t)
	w.setup()
	repo, git := newRepo(t, w)
	secret := fx.Secrets[0]
	token := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	document := `<w:document xmlns:w="x"><w:body><w:p><w:r><w:t>The key is ` + secret.Value[:9] + `</w:t></w:r><w:r><w:t>` + secret.Value[9:] + `</w:t></w:r></w:p></w:body></w:document>`
	big := strings.Repeat("a line of a log that nobody reads\n", 300000) + "Authorization: token " + token + "\n" // over 8 MiB
	files := map[string][]byte{
		"backup.zip":  zipOf(t, "readme.txt", "nothing\n", "app/.env", "PORT=80\nDB_PASSWORD=qR7vT2nM9kLp4xWz\nKEY="+secret.Value+"\n"),
		"notes.docx":  zipOf(t, "[Content_Types].xml", "<Types/>", "word/document.xml", document),
		"logs.tgz":    tgzOf(t, "logs/app.log", big),
		"app.db":      []byte("SQLite format 3\x00\x10\x00\x01\x01\x00\x00\x00alice" + token + "2026-12-27\x00\x00"),
		"wide.env":    wide("DB_PASSWORD=qR7vT2nM9kLp4xWz\r\n"),
		"old.7z":      []byte("7z\xbc\xaf\x27\x1c\x00\x00 packed in a way that is not opened"),
		"clean.zip":   zipOf(t, "a.txt", "nothing\n", "b/c.txt", "nothing\n"),
		"comment.zip": append(zipOf(t, "a.txt", "nothing\n"), secret.Value...),
	}
	for name, data := range files {
		if err := os.WriteFile(repo+"/"+name, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	type finding struct {
		Path, Kind, What string
		Line             int
	}
	type report struct {
		Files    int
		Findings []finding
		Skipped  []string
		Archives int
		Inside   int      `json:"files_in_archives"`
		Closed   []string `json:"not_opened"`
	}
	want := []finding{
		{"app.db", "key-shape", "GitHub token", 1},
		{"backup.zip!/app/.env", "original", secret.Name, 3},
		{"backup.zip!/app/.env", "secret-name", "DB_PASSWORD", 2},
		{"comment.zip", "original", secret.Name, 0},
		{"logs.tgz!/logs/app.log", "key-shape", "GitHub token", 300001},
		{"notes.docx!/word/document.txt", "original", secret.Name, 1},
		{"wide.env", "secret-name", "DB_PASSWORD", 1},
	}
	git("add", ".")
	for _, how := range []string{"--project", "--staged"} {
		res := w.run("", "", "scan", how, repo, "--json")
		if res.code == 0 {
			t.Errorf("%v passed", how)
		}
		assertNoOriginal(t, "the report", []byte(res.stdout+res.stderr))
		if strings.Contains(res.stdout+res.stderr, token) {
			t.Errorf("%v repeats the token it found", how)
		}
		var got report
		if err := json.Unmarshal([]byte(res.stdout), &got); err != nil {
			t.Fatalf("%v: %v\n%s%s", how, err, res.stdout, res.stderr)
		}
		for i, f := range got.Findings {
			if f.Path == "comment.zip" {
				got.Findings[i].Line = 0 // lines mean nothing between the files of an archive
			}
		}
		slices.SortFunc(got.Findings, func(a, b finding) int {
			return strings.Compare(a.Path+a.Kind, b.Path+b.Kind)
		})
		if !slices.Equal(got.Findings, want) {
			t.Errorf("%v found\n%+v, want\n%+v", how, got.Findings, want)
		}
		if got.Files != len(files) || got.Archives != 5 || got.Inside != 8 || len(got.Skipped) != 0 {
			t.Errorf("%v: %d files, %d archives with %d files in them, skipped %v", how, got.Files, got.Archives, got.Inside, got.Skipped)
		}
		if len(got.Closed) != 1 || got.Closed[0] != "old.7z: a 7z archive" {
			t.Errorf("%v says it did not open %q", how, got.Closed)
		}
	}

	// The report for people, and a file that is named.
	res := w.run("", "", "scan", repo+"/backup.zip")
	if !strings.Contains(res.stdout, "backup.zip!/app/.env: holds 1 original(s): "+secret.Name) || strings.Contains(res.stdout, "clean") ||
		!strings.Contains(res.stderr, "backup.zip!/app/.env:2: warning") || !strings.Contains(res.stderr, "make the archive again without it") {
		t.Errorf("scan backup.zip says\n%s%s", res.stdout, res.stderr)
	}
	if res := w.run("", "", "scan", repo+"/clean.zip"); res.code != 0 || res.stdout != repo+"/clean.zip: clean\n" {
		t.Errorf("scan clean.zip says\n%s%s", res.stdout, res.stderr)
	}
	if res := w.run("", "", "scan", "--project", repo); !strings.Contains(res.stdout, "8 file(s) and 8 in 5 archive(s) checked") || !strings.Contains(res.stderr, "not looked through: old.7z: a 7z archive.") {
		t.Errorf("scan --project says\n%s%s", res.stdout, res.stderr)
	}

	// The ignore list speaks for the archive. What the vault knows is still
	// found in it, and nothing else.
	os.WriteFile(repo+"/.claimtagignore", []byte("*.zip\n"), 0o600)
	res = w.run("", "", "scan", "--project", repo)
	if !strings.Contains(res.stdout, "backup.zip!/app/.env: holds 1 original(s)") || strings.Contains(res.stderr, "backup.zip!/app/.env:2") {
		t.Errorf("with *.zip set aside, scan --project says\n%s%s", res.stdout, res.stderr)
	}
	w.assertClean()
}
