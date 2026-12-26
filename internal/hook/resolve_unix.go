//go:build !windows

package hook

import (
	"os"
	"path/filepath"
)

// whole returns the path that the system has for one that exists, with
// every link in it followed.
func whole(path string) (string, bool) {
	r, err := filepath.EvalSymlinks(path)
	return r, err == nil
}

// resolvePart is asked by physical for each part of a path, with everything
// before that part resolved already. Here only a link changes anything.
func resolvePart(next string) (string, bool) {
	if info, err := os.Lstat(next); err == nil && info.Mode()&os.ModeSymlink != 0 {
		return whole(next)
	}
	return "", false
}
