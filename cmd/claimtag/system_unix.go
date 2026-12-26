//go:build unix

package main

import (
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"golang.org/x/sys/unix"
)

// notRoots says who besides root can replace a program, or "".
func notRoots(program string) string {
	for _, p := range []string{program, filepath.Dir(program)} {
		info, err := os.Stat(p)
		if err != nil {
			continue
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != 0 {
			name := strconv.Itoa(int(st.Uid))
			if u, err := user.LookupId(name); err == nil {
				name = u.Username
			}
			return fmt.Sprintf("%s belongs to the user %s", p, name)
		}
		if info.Mode().Perm()&0o002 != 0 {
			return p + " can be written to by every user"
		}
	}
	return ""
}

func writable(path string) bool { return unix.Access(path, unix.W_OK) == nil }
