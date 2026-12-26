package detect

import (
	"os"
	"path"
	"path/filepath"
	"strings"
)

// IgnoreFile, at the top of a project, lists the paths in which nothing is
// to be guessed at.
const IgnoreFile = ".claimtagignore"

// Ignore is a list of paths and patterns that the owner has set aside: one
// glob for each, and a name that ends in / for a folder.
type Ignore []string

// ReadIgnore reads the list in dir, and returns nil when there is none.
func ReadIgnore(dir string) Ignore {
	raw, err := os.ReadFile(filepath.Join(dir, IgnoreFile))
	if err != nil {
		return nil
	}
	out := Ignore{}
	for _, line := range strings.Split(string(raw), "\n") {
		if line = strings.TrimSpace(line); line != "" && !strings.HasPrefix(line, "#") {
			out = append(out, line)
		}
	}
	return out
}

// Match reports whether rel, a path with forward slashes below the folder of
// the list, is set aside.
func (ig Ignore) Match(rel string) bool {
	for _, p := range ig {
		p = strings.TrimPrefix(filepath.ToSlash(p), "./")
		if dir := strings.TrimSuffix(p, "/"); dir != p {
			if rel == dir || strings.HasPrefix(rel, dir+"/") || strings.Contains("/"+rel+"/", "/"+dir+"/") && !strings.Contains(dir, "/") {
				return true
			}
			continue
		}
		if ok, _ := path.Match(p, rel); ok {
			return true
		}
		if ok, _ := path.Match(p, path.Base(rel)); ok && !strings.Contains(p, "/") {
			return true
		}
		if strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}
