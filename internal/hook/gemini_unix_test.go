//go:build unix

package hook

import (
	"bytes"
	"os"
	"os/exec"
	"strings"
	"syscall"
	"testing"
)

// When the disk is full, half a line at the end of a session's file would spoil
// the next one that Gemini CLI writes. A limit for the size of files stands for
// the full disk here.
//
// It holds for a whole process, and Go writes a log of what the tests open. A
// line of it that came while the limit was on ended the run as failed, with all
// tests passed. So the test is played by a process of its own, which has no
// such log.
func TestHalfALineIsTakenAway(t *testing.T) {
	const own = "CLAIMTAG_TEST_FULL_DISK"
	if os.Getenv(own) == "" {
		cmd := exec.Command(os.Args[0], "-test.run=^TestHalfALineIsTakenAway$", "-test.v")
		cmd.Env = append(os.Environ(), own+"=1")
		out, err := cmd.CombinedOutput()
		switch {
		case err != nil || !bytes.Contains(out, []byte("--- ")):
			t.Errorf("%v\n%s", err, out)
		case bytes.Contains(out, []byte("--- SKIP")):
			t.Skipf("%s", out)
		}
		return
	}

	name := put(t, geminiChat(t.TempDir(), "app"), lines(geminiHead, hello, config))
	now := func() int64 {
		info, err := os.Stat(name)
		if err != nil {
			t.Fatal(err)
		}
		return info.Size()
	}
	size := now()
	var before syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &before); err != nil {
		t.Skip(err)
	}
	limit := before
	limit.Cur = uint64(size) + 10
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &limit); err != nil {
		t.Skip(err)
	}
	// macOS counts from where the program stands in the file, which is its
	// beginning, also when it writes at the end. Others count from the end. With a
	// line that is longer than the file, both stop in the middle of it. And macOS
	// cuts no file to a length above the limit, so that has to be the larger one.
	done := addSummary(name, strings.Repeat("hello ", int(size)))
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
