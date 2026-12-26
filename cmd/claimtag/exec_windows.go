package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// execCommand runs the command and exits with its exit status. Windows
// cannot replace a running process with another, so this process waits.
// Ctrl+C reaches the command directly, because both share the console.
func execCommand(path string, args, env []string) error {
	cmd := exec.Command(path, args[1:]...)
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	signal.Ignore(os.Interrupt)
	err := cmd.Run()
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		os.Exit(exit.ExitCode())
	}
	if err != nil {
		return err
	}
	os.Exit(0)
	return nil
}

// Windows sends a program no signals.
var passedOn = []os.Signal{os.Kill}

func exitStatus(e *exec.ExitError) int { return e.ExitCode() }
