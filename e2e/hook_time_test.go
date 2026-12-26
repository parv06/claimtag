//go:build e2e && !windows

package e2e

import (
	"bytes"
	"encoding/json"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A refusal does not wait for the vault. An AI tool gives a hook about ten
// seconds, and some let the call through when the hook takes longer: a
// vault service that hangs must not turn a refusal into a yes.
func TestHookRefusesAtOnceWhileTheVaultHangs(t *testing.T) {
	home, err := os.MkdirTemp("", "ct")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(home)
	os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)

	// A service that takes every connection and never answers.
	ln, err := net.Listen("unix", filepath.Join(home, "claimtagd.sock"))
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var held []net.Conn
	defer func() {
		for _, c := range held {
			c.Close()
		}
	}()
	taken := make(chan net.Conn, 16)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			taken <- c
		}
	}()

	cmd := exec.Command(filepath.Join(binDir, "claimtag"), "hook", "--agent", "claude-code")
	cmd.Env = []string{"CLAIMTAG_HOME=" + home, "HOME=" + home, "PATH=" + os.Getenv("PATH"), "LANG=C.UTF-8"}
	ev, _ := json.Marshal(map[string]any{"hook_event_name": "PreToolUse", "cwd": home, "tool_name": "Bash",
		"tool_input": map[string]any{"command": "cat ~/.ssh/id_ed25519"}})
	cmd.Stdin = bytes.NewReader(ev)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}

	// The answer is on standard output long before the hook is done with the vault.
	answer := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		buf.ReadFrom(out)
		answer <- buf.String()
	}()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()

	select {
	case c := <-taken:
		held = append(held, c) // the note for the audit log, which nobody answers
	case <-time.After(5 * time.Second):
		t.Fatal("the hook did not try to write its note to the vault")
	}
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("the hook failed: %v", err)
		}
	case <-time.After(8 * time.Second):
		cmd.Process.Kill()
		t.Fatal("the hook was still waiting for the vault after 8 seconds")
	}
	took := time.Since(start)
	got := <-answer
	if !strings.Contains(got, `"permissionDecision":"deny"`) {
		t.Errorf("no refusal: %q", got)
	}
	if took > 5*time.Second {
		t.Errorf("the hook took %v; it gives its notes 2 seconds", took)
	}
	if took < time.Second {
		t.Errorf("the hook was done after %v: it did not wait for the vault at all, so the test shows nothing", took)
	}
}
