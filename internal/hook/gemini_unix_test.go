//go:build unix

package hook

import (
	"os"
	"syscall"
	"testing"
)

// When the disk is full, half a line at the end of a session's file would spoil
// the next one that Gemini CLI writes. A limit for the size of files stands for
// the full disk here.
//
// It holds for the whole process, and Go writes a log of what the tests open,
// some 30 MB for this package. A line of it that came while the limit was on
// ended the run as failed, with all tests passed. So the session is larger than
// such a log, most of it a hole, which takes no room.
func TestHalfALineIsTakenAway(t *testing.T) {
	name := put(t, geminiChat(t.TempDir(), "app"), lines(geminiHead, hello, config))
	const size = 1 << 30
	f, err := os.OpenFile(name, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteAt([]byte("\n"), size-1); err != nil {
		t.Skip(err)
	}
	f.Close()
	now := func() int64 {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Skip(err)
	}
	limit := before
	limit.Cur = size + 10
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Skip(err)
	}
	done := addSummary(name, "hello")
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Fatal(err)
	}
	if done || now() != size {
		t.Errorf("written: %v, and the file has %d bytes more than before", done, now()-size)
	}
	if !addSummary(name, "hello") || now() <= size {
		t.Error("with room on the disk, it is not written")
	}
}
