package main

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
)

// runBehind runs a command while this program stays, calls after, and ends with
// the command's exit status. The keys that interrupt a program reach the command
// by themselves, because both belong to the same terminal; what is sent to this
// program alone is passed on.
func runBehind(path string, args, env []string, after func()) error {
	cmd := exec.Command(path, args[1:]...)
	cmd.Args[0] = args[0]
	cmd.Env = env
	cmd.Stdin, cmd.Stdout, cmd.Stderr = os.Stdin, os.Stdout, os.Stderr
	signal.Ignore(os.Interrupt)
	passed := make(chan os.Signal, 4)
	signal.Notify(passed, passedOn...)
	if err := cmd.Start(); err != nil {
		return err
	}
	go func() {
		for s := range passed {
			cmd.Process.Signal(s)
		}
	}()
	err := cmd.Wait()
	after()
	var exit *exec.ExitError
	switch {
	case errors.As(err, &exit):
		os.Exit(exitStatus(exit))
	case err != nil:
		return err
	}
	os.Exit(0)
	return nil
}
