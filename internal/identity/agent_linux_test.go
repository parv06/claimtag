package identity

import (
	"os"
	"testing"
	"time"
)

// The command line is read only where it can name the tool: for a runtime,
// and for a process whose program file is not readable.
func TestHintsReadsTheCommandLineOnlyWhenNeeded(t *testing.T) {
	read := 0
	old := readArgv
	readArgv = func(string) []byte { read++; return []byte("node\x00/x/@google/gemini-cli/index.js\x00--flag\x00") }
	defer func() { readArgv = old }()

	if _, args, ok := hints(os.Getpid(), "/usr/bin/cat"); args != nil || !ok || read != 0 {
		t.Errorf("an ordinary program: args %q, ok %v, %d read(s)", args, ok, read)
	}
	for _, exe := range []string{"/usr/bin/node", "/usr/bin/python3.12", ""} {
		read = 0
		_, args, ok := hints(os.Getpid(), exe)
		if !ok || read != 1 || len(args) != 2 || args[1] != "/x/@google/gemini-cli/index.js" {
			t.Errorf("program file %q: args %q, ok %v, %d read(s)", exe, args, ok, read)
		}
	}
	if tool, _, sure := ToolOf(os.Getpid(), nil); tool != "" || !sure {
		t.Errorf("this test, read for real: %q, sure %v", tool, sure) // a test binary is no runtime
	}
}

// A process that keeps the system from answering must not keep the caller:
// the read is given up after a short time, at most a few reads wait at once,
// and everything works again when the reads return.
func TestArgvGivesUp(t *testing.T) {
	release := make(chan struct{})
	old := readArgv
	readArgv = func(string) []byte { <-release; return []byte("x\x00") }
	defer func() { readArgv = old }()

	start := time.Now()
	for i := 0; i < argvReaders; i++ {
		if _, ok := argv("stuck"); ok {
			t.Fatalf("read %d of a process that does not answer came back", i)
		}
	}
	if d := time.Since(start); d < argvReaders*argvWait || d > argvReaders*argvWait+2*time.Second {
		t.Errorf("%d reads that do not answer took %v, wanted about %v", argvReaders, d, argvReaders*argvWait)
	}
	// Every reader is stuck now: the next question is not even waited for.
	start = time.Now()
	if _, ok := argv("one more"); ok || time.Since(start) > argvWait/2 {
		t.Errorf("with every reader stuck: ok %v after %v", ok, time.Since(start))
	}
	// A process that cannot be read counts as a tool, for the moment.
	_, args, ok := hints(os.Getpid(), "/usr/bin/python3")
	if tool, sure := toolOf("/usr/bin/python3", "python3", args, ok, nil); tool != Unidentified || sure {
		t.Errorf("a runtime whose command line cannot be read: %q, sure %v", tool, sure)
	}
	// What the program file or the settings name is still recognised.
	if tool, sure := toolOf("/opt/x/node", "claude", nil, false, nil); tool != "Claude Code" || !sure {
		t.Errorf("a tool known by its short name, command line unreadable: %q, sure %v", tool, sure)
	}
	if tool, sure := toolOf("/usr/bin/python3", "python3", nil, false, map[string]string{"python3": "mine"}); tool != "mine" || !sure {
		t.Errorf("a program the settings name, command line unreadable: %q, sure %v", tool, sure)
	}

	close(release) // the stuck reads return
	deadline := time.Now().Add(5 * time.Second)
	for {
		if args, ok := argv("fine again"); ok {
			if len(args) != 1 || args[0] != "x" {
				t.Errorf("after the reads returned: %q", args)
			}
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the readers did not become free again")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
