package daemon

import (
	"fmt"

	"golang.org/x/sys/unix"
)

// Harden makes this process's memory unreadable to other programs of the
// same user and keeps it out of core dumps. The service calls it before it
// touches any secret.
func Harden() error {
	if err := unix.Prctl(unix.PR_SET_DUMPABLE, 0, 0, 0, 0); err != nil {
		return fmt.Errorf("could not mark the process non-dumpable: %w", err)
	}
	return unix.Setrlimit(unix.RLIMIT_CORE, &unix.Rlimit{Cur: 0, Max: 0})
}

// dumpable reports whether another program of the same user can read this
// process's memory. The status command shows it.
func dumpable() bool {
	v, err := unix.PrctlRetInt(unix.PR_GET_DUMPABLE, 0, 0, 0, 0)
	return err != nil || v != 0
}
