package pace

import (
	"time"

	"golang.org/x/sys/windows"
)

// Used is the processor time that this process has used until now.
func Used() time.Duration {
	var begun, ended, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &begun, &ended, &kernel, &user); err != nil {
		panic("pace: " + err.Error())
	}
	// Both count in steps of 100 nanoseconds.
	steps := func(t windows.Filetime) int64 { return int64(t.HighDateTime)<<32 | int64(t.LowDateTime) }
	return time.Duration((steps(kernel) + steps(user)) * 100)
}
