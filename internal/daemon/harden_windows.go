package daemon

import "golang.org/x/sys/windows"

// Harden keeps Windows from showing a crash dialog for this process, which
// is where a crash dump is offered.
//
// It does not stop another program of the same user from reading this
// process's memory: Windows allows that between programs of one user, and
// this version does not change the process's access list. dumpable therefore
// reports true, and the status command says so.
func Harden() error {
	const semFailCriticalErrors, semNoGPFaultErrorBox = 0x0001, 0x0002
	windows.SetErrorMode(semFailCriticalErrors | semNoGPFaultErrorBox)
	return nil
}

func dumpable() bool { return true }
