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

// closedToOthers names the program itself or the folder above it that keeps the
// other users of the machine from starting it.
func closedToOthers(program string) string {
	for p := program; ; p = filepath.Dir(p) {
		if info, err := os.Stat(p); err == nil && info.Mode().Perm()&0o001 == 0 {
			return p
		}
		if p == filepath.Dir(p) {
			return ""
		}
	}
}

// keepOwner gives a file that is about to take the place of another one the
// same owner and group. Only root can pass on an owner. A user can pass on a
// group that the user is in; with any other one the file still gets its new
// content.
func keepOwner(file *os.File, old os.FileInfo) {
	if st, ok := old.Sys().(*syscall.Stat_t); ok {
		uid := -1
		if os.Geteuid() == 0 {
			uid = int(st.Uid)
		}
		file.Chown(uid, int(st.Gid))
	}
}

// foreignHome reports a home folder of somebody else, for root. With sudo that is
// the folder of the user on some systems, and what root writes there the AI
// tools of that user cannot read.
func foreignHome(home string) error {
	info, err := os.Stat(home)
	if err != nil || os.Geteuid() != 0 {
		return nil
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok && st.Uid != 0 {
		return fmt.Errorf("%s belongs to another user, and the files that root writes there would be root's. Run this command as that user, without sudo", home)
	}
	return nil
}

func writable(path string) bool { return unix.Access(path, unix.W_OK) == nil }
