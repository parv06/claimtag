//go:build unix

package pace

import (
	"syscall"
	"time"
)

// Used is the processor time that this process has used until now.
func Used() time.Duration {
	var u syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &u); err != nil {
		panic("pace: " + err.Error())
	}
	return time.Duration(u.Utime.Nano() + u.Stime.Nano())
}
