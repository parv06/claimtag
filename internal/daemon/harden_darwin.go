package daemon

import (
	"fmt"
	"sync/atomic"

	"golang.org/x/sys/unix"
)

var hardened atomic.Bool

// Harden switches core dumps off and refuses debuggers. The service calls it
// before it touches any secret.
//
// PT_DENY_ATTACH stops a debugger, and so the usual way for another program
// of the same user to read this process's memory. A program with admin
// rights is not stopped by it.
func Harden() error {
	if err := unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0}); err != nil {
		return fmt.Errorf("could not switch core dumps off: %w", err)
	}
	if err := unix.PtraceDenyAttach(); err != nil {
		return fmt.Errorf("could not refuse debuggers: %w", err)
	}
	hardened.Store(true)
	return nil
}

// dumpable reports whether another program of the same user can read this
// process's memory. The status command shows it.
func dumpable() bool { return !hardened.Load() }
