//go:build !windows

package paths

import (
	"fmt"
	"os"
	"syscall"
)

// restrictNew has nothing to add here: the folder was created with mode 0700.
func restrictNew(string) error { return nil }

// PrivateProblem returns "" when only this user can open the file or folder,
// and otherwise one sentence that says what is wrong.
func PrivateProblem(path string) string {
	info, err := os.Stat(path)
	if err != nil {
		return "it cannot be read: " + err.Error()
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && int(st.Uid) != os.Getuid() {
		return fmt.Sprintf("it belongs to another user (uid %d)", st.Uid)
	}
	if perm := info.Mode().Perm(); perm&0o077 != 0 {
		return fmt.Sprintf("its mode is %04o, so other users of this machine can open it; mode 0700 keeps them out", perm)
	}
	return ""
}
