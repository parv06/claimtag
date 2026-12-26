package main

import (
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestReadyTellsSystemd(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("there is no systemd on Windows, and no socket of this kind")
	}
	dir, err := os.MkdirTemp("", "rdy") // a short path: a socket's name has a limit
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(dir)
	names := []string{filepath.Join(dir, "notify")}
	if runtime.GOOS == "linux" {
		names = append(names, fmt.Sprintf("@claimtag-test-ready-%d", os.Getpid())) // a name that is no file
	}
	for _, name := range names {
		ln, err := net.ListenUnixgram("unixgram", &net.UnixAddr{Name: name, Net: "unixgram"})
		if err != nil {
			t.Fatal(err)
		}
		t.Setenv("NOTIFY_SOCKET", name)
		ready()
		ln.SetReadDeadline(time.Now().Add(5 * time.Second))
		buf := make([]byte, 64)
		n, err := ln.Read(buf)
		ln.Close()
		if err != nil || string(buf[:n]) != "READY=1" {
			t.Errorf("%s: systemd was told %q (%v), want READY=1", name, buf[:n], err)
		}
		if left := os.Getenv("NOTIFY_SOCKET"); left != "" {
			t.Errorf("%s: the variable was left for programs started later: %q", name, left)
		}
	}
	// Not started by systemd, or told about a socket that is not there:
	// nothing happens, and the service goes on.
	ready()
	t.Setenv("NOTIFY_SOCKET", filepath.Join(dir, "none"))
	ready()
}
