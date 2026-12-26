//go:build unix

package main

import (
	"os"
	"os/exec"
	"syscall"
)

// execCommand replaces this process with the command: its exit status and
// signals are its own.
func execCommand(path string, args, env []string) error {
	return syscall.Exec(path, args, env)
}

// passedOn are the signals that end a program and are sent to it alone.
var passedOn = []os.Signal{syscall.SIGTERM, syscall.SIGHUP}

// exitStatus is what a shell would say: 128 and the signal, for a command that
// a signal has ended.
func exitStatus(e *exec.ExitError) int {
	if ws, ok := e.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return 128 + int(ws.Signal())
	}
	return e.ExitCode()
}
