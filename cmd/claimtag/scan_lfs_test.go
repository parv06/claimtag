package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLfsPointer(t *testing.T) {
	id := strings.Repeat("4d7a2146", 8)
	good := "version https://git-lfs.github.com/spec/v1\noid sha256:" + id + "\nsize 12345\n"
	for _, text := range []string{
		good,
		strings.Replace(good, "git-lfs.github.com", "hawser.github.com", 1),
		"version https://git-lfs.github.com/spec/v1\next-0-foo sha256:" + id + "\noid sha256:" + id + "\nsize 1\n",
	} {
		if got, ok := lfsPointer([]byte(text)); !ok || got != id {
			t.Errorf("%q: %q %v", text, got, ok)
		}
	}
	for _, text := range []string{
		"",
		"version 1\noid sha256:" + id + "\n",
		"a line\n" + good, // a text about LFS is not a pointer
		strings.Replace(good, id, id[:63], 1),
		strings.Replace(good, id, "../../"+id[6:], 1), // it becomes the name of a file
		strings.Replace(good, id, strings.ToUpper(id), 1),
		good + strings.Repeat("x", 1024),
	} {
		if _, ok := lfsPointer([]byte(text)); ok {
			t.Errorf("%q was read as a pointer", text)
		}
	}
}

// putLFS stores content the way Git LFS does and returns its pointer.
func putLFS(t *testing.T, objects, content string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(content))
	id := hex.EncodeToString(sum[:])
	dir := filepath.Join(objects, id[:2], id[2:4])
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return fmt.Sprintf("version https://git-lfs.github.com/spec/v1\noid sha256:%s\nsize %d\n", id, len(content))
}

// git holds a pointer, and the scan looks at the file: when it is staged,
// and in the commits of a push. A file that is not here is counted.
func TestScanReadsTheFileBehindAnLfsPointer(t *testing.T) {
	dir, git := testRepo(t)
	bad := putLFS(t, filepath.Join(dir, ".git", "lfs", "objects"), "weights "+fakeToken+"\n")
	away := "version https://git-lfs.github.com/spec/v1\noid sha256:" + strings.Repeat("ab", 32) + "\nsize 5\n"
	write(t, dir, "model.txt", bad)
	write(t, dir, "away.txt", away)
	git("add", ".")

	s := &scanner{vault: "absent", names: map[string]string{}}
	if err := s.staged(dir, nil); err != nil {
		t.Fatal(err)
	}
	if len(s.findings) != 1 || s.findings[0].Path != "model.txt" || s.findings[0].Kind != "key-shape" || s.lfsAway != 1 {
		t.Errorf("staged: %+v, %d not here", s.findings, s.lfsAway)
	}

	git("commit", "-q", "-m", "a model")
	s = &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, []string{"--all"}, nil, true); err != nil {
		t.Fatal(err)
	}
	if len(s.findings) != 1 || s.findings[0].Path != "model.txt" || s.findings[0].Commit == "" || s.lfsAway != 1 || s.files != 2 {
		t.Errorf("commits: %+v, %d not here, %d files", s.findings, s.lfsAway, s.files)
	}

	// The files count towards the limit of a push, not their pointers.
	old := maxPushBytes
	maxPushBytes = 20
	defer func() { maxPushBytes = old }()
	s = &scanner{vault: "absent", names: map[string]string{}}
	if err := s.commits(dir, []string{"--all"}, nil, true); err != nil || s.stopped == "" {
		t.Errorf("no limit for files of LFS: %v %q", err, s.stopped)
	}
}

func TestLfsStore(t *testing.T) {
	dir, git := testRepo(t)
	same := func(got, want string) bool {
		a, errA := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(got)))
		b, errB := filepath.EvalSymlinks(filepath.Dir(filepath.Dir(want)))
		return errA == nil && errB == nil && a == b && filepath.Base(got) == "objects"
	}
	if got, want := lfsStore(dir), filepath.Join(dir, ".git", "lfs", "objects"); !same(got, want) {
		t.Errorf("by default: %s, want %s", got, want)
	}
	sub := filepath.Join(dir, "sub")
	if err := os.Mkdir(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	if got, want := lfsStore(sub), filepath.Join(dir, ".git", "lfs", "objects"); !same(got, want) {
		t.Errorf("from a folder below: %s, want %s", got, want)
	}
	other := t.TempDir()
	git("config", "lfs.storage", filepath.ToSlash(other))
	if got, want := lfsStore(dir), filepath.Join(other, "objects"); filepath.Clean(got) != filepath.Clean(want) {
		t.Errorf("with lfs.storage: %s, want %s", got, want)
	}
	if got := lfsStore(t.TempDir()); got != "" {
		t.Errorf("outside a repository: %q", got)
	}
}
