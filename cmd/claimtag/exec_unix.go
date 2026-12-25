//go:build unix

package main

import "syscall"

// execCommand replaces this process with the command: its exit status and
// signals are its own.
func execCommand(path string, args, env []string) error {
	return syscall.Exec(path, args, env)
}
