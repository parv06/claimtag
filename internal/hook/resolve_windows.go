package hook

import (
	"os"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// whole returns the path that Windows has for one that exists.
//
// Windows has more than one name for a file. C:\Users\PRAVEE~1\SSH~1 is
// C:\Users\Praveen Dhakad\.ssh under the short names that exist beside the
// long ones; ".ssh." and ".ssh " are ".ssh"; a junction or a link leads
// elsewhere; a letter made with subst is a folder on another drive. A
// comparison of texts sees none of that. So the system is asked: the path
// is opened, without the right to read or write anything, and the handle is
// asked for the name of what it holds. Both sides of every comparison come
// through here, the protected list and the path a tool wrote.
//
// Only a path on a drive is opened. A path on another machine
// (\\server\share) is left as written: opening it would log this user in
// there, which a command that merely names a server must not cause. The
// same goes for devices and pipes.
func whole(path string) (string, bool) {
	if !onDrive(path) || namesDevice(path) {
		return "", false
	}
	if r, ok := finalPath(path); ok {
		return r, true
	}
	// What cannot be opened that way may still be a link that Go can read.
	if info, err := os.Lstat(path); err == nil && info.Mode()&os.ModeSymlink != 0 {
		if r, err := filepath.EvalSymlinks(path); err == nil {
			return r, true
		}
	}
	return "", false
}

// resolvePart is asked by physical for each part of a path, with everything
// before that part resolved already. On Windows every part that exists can
// be written in another way, so every one is asked about.
func resolvePart(next string) (string, bool) { return whole(next) }

func finalPath(path string) (string, bool) {
	if len(path) >= 248 {
		// Longer than Windows takes in the plain form. With this prefix it
		// reads the path as it stands, with nothing simplified, which is
		// what the callers hand over: a path that was cleaned already.
		path = `\\?\` + strings.ReplaceAll(path, "/", `\`)
	}
	name, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return "", false
	}
	// No access is asked for, and nobody else's use of the file is in the
	// way. The flag is what lets a folder be opened.
	h, err := windows.CreateFile(name, 0,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", false
	}
	defer windows.CloseHandle(h)
	buf := make([]uint16, 512)
	for range 3 {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), 0)
		if err != nil || n == 0 {
			return "", false
		}
		if int(n) < len(buf) {
			r := plainWindows(windows.UTF16ToString(buf[:n]))
			return r, onDrive(r) || strings.HasPrefix(r, `\\`)
		}
		buf = make([]uint16, n+1)
	}
	return "", false
}

// onDrive says whether a path begins with a drive's letter.
func onDrive(path string) bool {
	return len(path) >= 3 && isDriveLetter(path[0]) && path[1] == ':' && (path[2] == '\\' || path[2] == '/')
}

// namesDevice says whether a part of the path is one of the names that
// Windows reads as a device wherever they stand: C:\x\NUL, C:\x\COM1.txt.
func namesDevice(path string) bool {
	for _, part := range splitPath(path[2:]) {
		if i := strings.IndexAny(part, ".:"); i >= 0 {
			part = part[:i]
		}
		switch p := strings.ToUpper(strings.TrimRight(part, " ")); {
		case p == "CON", p == "PRN", p == "AUX", p == "NUL", p == "CONIN$", p == "CONOUT$":
			return true
		case len(p) == 4 && (strings.HasPrefix(p, "COM") || strings.HasPrefix(p, "LPT")) && p[3] >= '0' && p[3] <= '9':
			return true
		}
	}
	return false
}
