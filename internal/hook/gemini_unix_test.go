//go:build unix

package hook

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// When the disk is full, half a line at the end of a session's file would spoil
// the next one that Gemini CLI writes. A limit for the size of files stands for
// the full disk here.
func TestHalfALineIsTakenAway(t *testing.T) {
	content := lines(geminiHead, hello, config)
	name := put(t, geminiChat(t.TempDir(), "app"), content)
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Skip(err)
	}
	limit := before
	limit.Cur = uint64(len(content) + 10)
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Skip(err)
	}
	done := addSummary(name, "hello")
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(name); done || string(raw) != content {
		t.Errorf("written: %v, and this stands in %s now: %q", done, filepath.Base(name), raw[len(content):])
	}
	if !addSummary(name, "hello") {
		t.Error("with room on the disk, it is not written")
	}
}
