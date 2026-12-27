package hook

import (
	"net/url"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"strings"
)

// physical turns an absolute path into the one the system would open: links
// are followed as far as the path exists, and ".." means the folder above
// the place a link leads to, not the folder above the link. Taking ".."
// out of the text first, as filepath.Clean does, gets that wrong:
// /proc/self/cwd/../x is not /proc/self/x.
//
// On Windows a path has more spellings than links account for: see whole
// and plainWindows. There every part that exists is replaced by the name
// the system has for it.
func physical(abs string) string {
	if backslashes {
		abs = plainWindows(abs)
	}
	vol := filepath.VolumeName(abs)
	cur := vol + string(filepath.Separator)
	for _, part := range splitPath(abs[len(vol):]) {
		if backslashes {
			part = plainPart(part)
		}
		switch part {
		case ".", "":
			continue
		case "..":
			cur = filepath.Dir(cur) // cur holds no link any more: this is the real parent
			continue
		}
		next := filepath.Join(cur, part)
		if r, ok := resolvePart(next); ok {
			next = r
		}
		cur = next
	}
	return cur
}

// plainWindows rewrites the other ways Windows has of writing a path on a
// drive into the plain one. \\?\C:\x and \\.\C:\x are C:\x, and
// \\?\UNC\server\share is \\server\share. The share C$ of this very
// machine, reached as \\localhost\C$ or \\127.0.0.1\C$, is drive C; the
// machine's other names and addresses are not known here.
func plainWindows(path string) string {
	s := strings.ReplaceAll(path, "/", `\`)
	cut := func(prefix string) (rest string, ok bool) {
		if len(s) >= len(prefix) && strings.EqualFold(s[:len(prefix)], prefix) {
			return s[len(prefix):], true
		}
		return "", false
	}
	for _, prefix := range []string{`\\?\UNC\`, `\\.\UNC\`} {
		if rest, ok := cut(prefix); ok {
			s = `\\` + rest
			break
		}
	}
	for _, prefix := range []string{`\\?\`, `\\.\`, `\??\`} {
		if rest, ok := cut(prefix); ok && len(rest) >= 2 && isDriveLetter(rest[0]) && rest[1] == ':' {
			s = rest
			break
		}
	}
	for _, host := range []string{`\\localhost\`, `\\127.0.0.1\`} {
		if rest, ok := cut(host); ok && len(rest) >= 2 && isDriveLetter(rest[0]) && rest[1] == '$' && (len(rest) == 2 || rest[2] == '\\') {
			s = rest[:1] + `:\` + strings.TrimPrefix(rest[2:], `\`)
			break
		}
	}
	return s
}

func isDriveLetter(c byte) bool { return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' }

// plainPart is a part of a Windows path without what does not belong to the
// file's name: after a colon comes the name of a stream inside the file
// (secret.txt::$DATA is the content of secret.txt, and .ssh:$I30 the folder
// .ssh), and dots and spaces at the end are dropped by Windows itself.
func plainPart(part string) string {
	if part == "." || part == ".." {
		return part
	}
	if i := strings.IndexByte(part, ':'); i >= 0 {
		part = part[:i]
	}
	return strings.TrimRight(part, ". ")
}

// splitPath cuts a path into its parts. On Windows either slash separates.
func splitPath(p string) []string {
	return strings.FieldsFunc(p, func(r rune) bool {
		return r == '/' || backslashes && r == '\\' || r == filepath.Separator
	})
}

// hasMeta reports whether a path holds a character that a shell or a search
// tool reads as a pattern.
func hasMeta(s string) bool { return strings.ContainsAny(s, "*?[") }

// selfCwd are the names Linux gives the working folder of the program that
// asks. The hook is not the program that will ask, so the name is replaced
// by the folder the tool call runs in.
var selfCwd = []string{"/proc/self/cwd", "/proc/thread-self/cwd"}

// absolute writes a path as given in a tool call in full, from the top of
// the file system, without changing any of its parts.
func (p Policy) absolute(pathAsWritten, cwd string) string {
	s := fileAddress(pathAsWritten)
	sep := string(filepath.Separator)
	if strings.HasPrefix(s, "~") {
		name, rest := s[1:], ""
		if i := strings.IndexAny(name, "/\\"); i >= 0 && (name[i] == '/' || backslashes) {
			name, rest = name[:i], name[i+1:]
		}
		switch home := p.homeOf(name, cwd); {
		case home != "" && rest != "":
			s = home + sep + rest
		case home != "":
			s = home
		}
	}
	for _, self := range selfCwd {
		if cwd != "" && (s == self || strings.HasPrefix(s, self+"/")) {
			s = cwd + s[len(self):]
		}
	}
	if !filepath.IsAbs(s) {
		if cwd == "" {
			if abs, err := filepath.Abs(s); err == nil {
				return abs
			}
		}
		s = cwd + sep + s
	}
	return s
}

// fileAddress returns the path that an address such as file:///etc/hosts stands
// for, with its %-escapes undone, and any other text as it is.
func fileAddress(s string) string {
	if len(s) < 6 || !strings.EqualFold(s[:5], "file:") {
		return s
	}
	path := s[5:]
	if rest, ok := strings.CutPrefix(path, "//"); ok {
		// The name of a machine may stand before the third slash. A program that
		// only cuts off "file://" takes what stands there for the first folder.
		path = rest
		if i := strings.IndexByte(rest, '/'); i > 0 && strings.EqualFold(rest[:i], "localhost") {
			path = rest[i:]
		}
	} else if !strings.HasPrefix(path, "/") {
		return s
	}
	if i := strings.IndexAny(path, "?#"); i >= 0 {
		path = path[:i]
	}
	if plain, err := url.PathUnescape(path); err == nil {
		path = plain
	}
	if backslashes && len(path) > 2 && path[0] == '/' && path[2] == ':' {
		path = path[1:] // file:///C:/Users
	}
	return path
}

// homeOf returns the folder that "~name" stands for in a shell: "~" is the
// home folder, "~+" the working folder, "~name" the home folder of that user.
func (p Policy) homeOf(name, cwd string) string {
	switch {
	case name == "":
		return p.Home
	case name == "+":
		return cwd
	case p.Home != "" && norm(name) == norm(filepath.Base(p.Home)):
		return p.Home
	}
	if strings.ContainsAny(name, " \t*?[$") {
		return ""
	}
	if u, err := user.Lookup(name); err == nil {
		return u.HomeDir
	}
	return ""
}

// diskReads is how many folders one event may list to follow wildcards
// through links. Past it, a wildcard is only compared with the protected
// list, which needs no reading.
const diskReads = 128

// reach returns the protected entry that a path with wildcards in it can
// name: the entry itself or something inside it. "*" stands for any name,
// also one that starts with a dot, and "**" for any number of folders: a
// pattern is refused when some program would read it that way.
//
// When the pattern starts above the entry and gets into it through a
// wildcard, above is the folder it starts in.
//
// namesOnly is for a search that lists names and opens nothing: a link that
// the last part of the pattern matches is then only named, not followed.
func (p Policy) reach(pattern, cwd string, namesOnly bool) (prot, above string) {
	budget := p.disk
	if budget == nil {
		n := diskReads
		budget = &n
	}
	for _, one := range braces(pattern) {
		abs := p.absolute(one, cwd)
		vol := filepath.VolumeName(abs)
		parts := splitPath(abs[len(vol):])
		// The parts before the first wildcard name a real place.
		n := 0
		for n < len(parts) && !hasMeta(parts[n]) {
			n++
		}
		base := physical(vol + string(filepath.Separator) + strings.Join(parts[:n], string(filepath.Separator)))
		if prot := p.protects(base); prot != "" {
			return prot, "" // the pattern starts inside the entry
		}
		if prot := p.reachFrom(base, tidy(parts[n:]), budget, namesOnly); prot != "" {
			return prot, base
		}
	}
	return "", ""
}

// reachFrom reports whether a pattern, read in the folder dir, can name a
// protected entry: by its text, or through a link that one of its
// wildcards matches on this machine.
func (p Policy) reachFrom(dir string, tail []string, budget *int, namesOnly bool) string {
	if prot := p.protects(dir); prot != "" {
		return prot
	}
	if len(tail) == 0 {
		return ""
	}
	// By its text: the entry lies below dir, and the pattern can spell the way to it.
	for _, prot := range p.Protected {
		if prot != dir && under(prot, dir) && canMatch(tail, splitPath(prot[len(dir):])) {
			return prot
		}
	}
	return p.throughLinks(dir, tail, budget, namesOnly)
}

// throughLinks follows a pattern through the folders that exist and looks
// at the links its wildcards match. What is not a link was already judged
// by its text.
func (p Policy) throughLinks(dir string, tail []string, budget *int, namesOnly bool) string {
	if len(tail) == 0 {
		return ""
	}
	part, rest := tail[0], tail[1:]
	if !hasMeta(part) {
		next := filepath.Join(dir, part)
		if info, err := os.Lstat(next); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return p.reachFrom(physical(next), rest, budget, namesOnly)
		}
		return p.throughLinks(next, rest, budget, namesOnly)
	}
	if *budget <= 0 {
		return ""
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	*budget -= 1 + len(entries)/512 // a very large folder counts as several
	if part == "**" {
		// No folder at all, or any number of real ones. A search that goes
		// through a tree does not follow the links in it.
		if prot := p.throughLinks(dir, rest, budget, namesOnly); prot != "" {
			return prot
		}
		for _, e := range entries {
			if e.IsDir() {
				if prot := p.throughLinks(filepath.Join(dir, e.Name()), tail, budget, namesOnly); prot != "" {
					return prot
				}
			}
		}
		return ""
	}
	if len(rest) == 0 && namesOnly {
		return "" // what the pattern ends on is named, and no more
	}
	// Links first: they are what this is looking for.
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 && partMatches(part, e.Name()) {
			if prot := p.reachFrom(physical(filepath.Join(dir, e.Name())), rest, budget, namesOnly); prot != "" {
				return prot
			}
		}
	}
	if len(rest) == 0 {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() && partMatches(part, e.Name()) {
			if prot := p.throughLinks(filepath.Join(dir, e.Name()), rest, budget, namesOnly); prot != "" {
				return prot
			}
		}
	}
	return ""
}

// tidy takes "." and "name/.." out of the part of a pattern that follows
// its first wildcard.
func tidy(parts []string) []string {
	var out []string
	for _, part := range parts {
		switch {
		case part == ".":
		case part == ".." && len(out) > 0 && out[len(out)-1] != "..":
			out = out[:len(out)-1]
		default:
			out = append(out, part)
		}
	}
	return out
}

// canMatch reports whether a pattern, part by part, can name the path rel
// or something below it.
func canMatch(pattern, rel []string) bool {
	if len(rel) == 0 {
		return true // the pattern is at the protected entry, or goes on inside it
	}
	if len(pattern) == 0 {
		return false // the pattern ends above the entry
	}
	if pattern[0] == "**" {
		return canMatch(pattern[1:], rel) || canMatch(pattern, rel[1:])
	}
	return partMatches(pattern[0], rel[0]) && canMatch(pattern[1:], rel[1:])
}

// partMatches reports whether one part of a pattern can name one part of a
// path. A pattern that cannot be read is taken to match.
func partMatches(pattern, name string) bool {
	pattern, name = goPattern(norm(pattern)), norm(name) // "**" inside a part reads as "*"
	ok, err := path.Match(pattern, name)
	return ok || err != nil
}

// goPattern writes a shell pattern the way path.Match reads one. A shell
// says [!a] where path.Match says [^a]; a set with a class in it, such as
// [[:alpha:]], becomes "?", which matches whatever the set would.
func goPattern(pattern string) string {
	if !strings.Contains(pattern, "[") {
		return pattern
	}
	var b strings.Builder
	for i := 0; i < len(pattern); i++ {
		if pattern[i] != '[' {
			b.WriteByte(pattern[i])
			continue
		}
		// The end of the set: the first "]" that is not its first
		// character and not the end of a class.
		end, class := -1, false
		for j := i + 1; j < len(pattern); j++ {
			if pattern[j] == '[' && j+1 < len(pattern) && strings.IndexByte(":.=", pattern[j+1]) >= 0 {
				class = true
				if k := strings.Index(pattern[j+2:], string(pattern[j+1])+"]"); k >= 0 {
					j += k + 3
				}
				continue
			}
			first := j == i+1 || j == i+2 && (pattern[i+1] == '!' || pattern[i+1] == '^')
			if pattern[j] == ']' && !first {
				end = j
				break
			}
		}
		switch {
		case end < 0:
			b.WriteString(pattern[i:]) // not a set: path.Match will say so
			return b.String()
		case class:
			b.WriteByte('?')
		case pattern[i+1] == '!':
			b.WriteString("[^" + pattern[i+2:end+1])
		default:
			b.WriteString(pattern[i : end+1])
		}
		i = end
	}
	return b.String()
}

// holds returns a protected entry that lies inside dir, or "". A search
// that starts at dir goes through that entry.
func (p Policy) holds(dir string) string {
	for _, prot := range p.Protected {
		if prot != dir && under(prot, dir) {
			return prot
		}
	}
	return ""
}

// fromHome reads a piece of text as a path whose start is not known: what
// follows its last ".." is tried from the home folder. "$X/.ssh/id" and
// "../../.ssh/id" both end in a path that, from the home folder, is
// protected.
func (p Policy) fromHome(piece string) string {
	if p.Home == "" {
		return ""
	}
	parts := splitPath(piece)
	for i := len(parts) - 1; i >= 0; i-- {
		if parts[i] == ".." {
			parts = parts[i+1:]
			break
		}
	}
	if len(parts) == 0 {
		return ""
	}
	rest := strings.Join(parts, string(filepath.Separator))
	if prot := p.protects(filepath.Join(p.Home, rest)); prot != "" {
		return prot
	}
	if hasMeta(rest) {
		prot, _ := p.reach(rest, p.Home, false)
		return prot
	}
	return ""
}
