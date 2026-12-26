package main

// Files that Git LFS keeps. git holds a few lines in place of such a file, a
// pointer, and LFS sends the file itself on its own way. A scan of what git
// holds would call the file clean without having seen it.

import (
	"io"
	"os"
	"path/filepath"
	"strings"
)

// lfsPointerSize is more than any pointer has.
const lfsPointerSize = 1024

// lfsPointer reads a content as a pointer of Git LFS and returns the id of
// the file it stands for. The form is set in docs/spec.md of Git LFS: the
// first line names the version, and one of the others the id.
func lfsPointer(data []byte) (string, bool) {
	if len(data) >= lfsPointerSize {
		return "", false
	}
	lines := strings.Split(string(data), "\n")
	if lines[0] != "version https://git-lfs.github.com/spec/v1" && lines[0] != "version https://hawser.github.com/spec/v1" {
		return "", false
	}
	for _, line := range lines[1:] {
		if id, ok := strings.CutPrefix(line, "oid sha256:"); ok && len(id) == 64 && objectID(id) {
			return id, true
		}
	}
	return "", false
}

// lfsStore finds the folder in which this copy of the repository keeps the
// files of LFS: lfs/objects in git's own folder, which all working trees of
// one repository share, or where the setting lfs.storage says.
func lfsStore(dir string) string {
	line := func(args ...string) string {
		out, err := git(dir, 1<<14, args...)
		if err != nil {
			return ""
		}
		return strings.TrimRight(string(out), "\r\n")
	}
	common := line("rev-parse", "--git-common-dir")
	if common == "" {
		return ""
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	storage := line("config", "--type=path", "--get", "lfs.storage")
	switch {
	case storage == "":
		storage = filepath.Join(common, "lfs")
	case !filepath.IsAbs(storage):
		storage = filepath.Join(common, storage)
	}
	return filepath.Join(storage, "objects")
}

// lfs opens the file that a pointer stands for. When it is not on this
// machine, nothing of it can leave from here: it is counted, the report says
// so, and nil is returned.
func (s *scanner) lfs(dir, id string) (io.ReadCloser, int64) {
	if s.lfsObjects == nil {
		at := lfsStore(dir)
		s.lfsObjects = &at
	}
	if *s.lfsObjects != "" {
		f, err := os.Open(filepath.Join(*s.lfsObjects, id[:2], id[2:4], id))
		if err == nil {
			if info, err := f.Stat(); err == nil && info.Mode().IsRegular() {
				return f, info.Size()
			}
			f.Close()
		}
	}
	s.lfsAway++
	return nil, 0
}
