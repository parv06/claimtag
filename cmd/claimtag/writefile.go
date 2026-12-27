package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Every file that claimtag writes for the owner outside the vault goes
// through here: settings of AI tools, ignore files, a git hook, service
// units. Two things can go wrong with such a file.
//
// The file can be a link. In the owner's own configuration that is how
// people keep their dotfiles in one folder, and the file the link leads to
// is the one to change. Inside a project it may be a trap: the project's
// content can come from somebody else, and a link there can lead to any
// file of the owner. No link is followed inside a project.
//
// And the writing itself can be led astray, by a file or a link that
// already stands where a temporary file would go. The temporary file
// therefore gets a random name and is made only if nothing has that name.

// writeTarget says which file a change would write, before anything is
// written. note is for the owner: it says when that file is not the one
// named. An error says why the change will not be made.
func writeTarget(c change) (target, note string, err error) {
	if c.within != "" {
		link, err := linkBelow(c.within, c.path)
		switch {
		case err != nil:
			return "", "", err
		case link != "":
			to, _ := os.Readlink(link)
			return "", "", fmt.Errorf("%s is a link (to %s). Inside a project claimtag writes no file through a link, because a project's content may come from somebody else. Make the change shown above in the file yourself, or put a plain file there", link, to)
		}
	}
	info, err := os.Lstat(c.path)
	switch {
	case os.IsNotExist(err):
		return c.path, "", nil
	case err != nil:
		return "", "", err
	case info.Mode()&os.ModeSymlink != 0:
		real, err := filepath.EvalSymlinks(c.path)
		if err != nil {
			return "", "", fmt.Errorf("%s is a link that leads to no file: %w", c.path, err)
		}
		if st, err := os.Stat(real); err != nil || !st.Mode().IsRegular() {
			return "", "", fmt.Errorf("%s is a link to %s, which is not a regular file", c.path, real)
		}
		return real, "this is a link to " + real + ": that file is the one that changes", nil
	case !info.Mode().IsRegular():
		return "", "", fmt.Errorf("%s is not a regular file", c.path)
	}
	return c.path, "", nil
}

// linkBelow returns the first part of path below root that is a link, or
// "" when there is none. Parts that do not exist yet are no links.
func linkBelow(root, path string) (string, error) {
	rel, err := filepath.Rel(root, path)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("%s is not inside %s", path, root)
	}
	at := root
	for _, part := range strings.Split(rel, string(filepath.Separator)) {
		at = filepath.Join(at, part)
		info, err := os.Lstat(at)
		if os.IsNotExist(err) {
			return "", nil
		}
		if err != nil {
			return "", err
		}
		// ModeIrregular covers what Windows has besides symbolic links:
		// junctions and other reparse points.
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return at, nil
		}
	}
	return "", nil
}

// writeFile puts content in target, in one step. A file that is there keeps
// the permissions its owner gave it: mode is for a new file, and of an
// existing one only what the change needs is added (a hook has to be
// runnable by whoever may read it).
func writeFile(target string, content []byte, mode os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	if info, err := os.Stat(target); err == nil {
		perm := info.Mode().Perm()
		mode = perm | (perm&0o444)>>2&mode
	}
	return replaceFile(target, mode, content)
}

// writeChanges writes what the owner agreed to. It returns how many
// changes were made.
func writeChanges(changes []change, targets []string) (int, error) {
	done := 0
	for i, c := range changes {
		if targets[i] == "" {
			continue
		}
		var made []string
		if c.public {
			for dir := filepath.Dir(targets[i]); ; dir = filepath.Dir(dir) {
				if _, err := os.Lstat(dir); err == nil || dir == filepath.Dir(dir) {
					break
				}
				made = append(made, dir)
			}
		}
		if c.gone {
			if err := os.Remove(targets[i]); err != nil {
				return done, err
			}
			dropEmpty(filepath.Dir(targets[i]))
			done++
			fmt.Println("deleted " + c.path)
			continue
		}
		if err := writeFile(targets[i], c.content, c.mode); err != nil {
			return done, err
		}
		// The caller's umask may keep others out.
		if c.public {
			for _, dir := range made {
				if err := os.Chmod(dir, 0o755); err != nil {
					return done, err
				}
			}
			if err := os.Chmod(targets[i], 0o644); err != nil {
				return done, err
			}
		}
		done++
		fmt.Println("wrote " + c.path)
	}
	return done, nil
}

// dropEmpty deletes the folders of a plugin that claimtag made, when they are
// empty: .../plugins/claimtag/hooks, and the one above it.
func dropEmpty(dir string) {
	if filepath.Base(dir) == "hooks" && filepath.Base(filepath.Dir(dir)) == "claimtag" {
		if filepath.Base(filepath.Dir(filepath.Dir(dir))) != "plugins" || os.Remove(dir) != nil {
			return
		}
		dir = filepath.Dir(dir)
	}
	if filepath.Base(dir) == "claimtag" && filepath.Base(filepath.Dir(dir)) == "plugins" {
		os.Remove(dir)
	}
}

var errNotWritten = errors.New("not every file was written")
