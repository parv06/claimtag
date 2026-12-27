package hook

import (
	"net/url"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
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
func physical(abs string) string { return physicalWith(abs, nil) }

// Physical is the path that a full path leads to, with every link followed.
func Physical(abs string) string { return physical(abs) }

// physical is the function of that name that asks the system only once in an
// event where a name leads: a command can hold thousands of words.
func (p Policy) physical(abs string) string { return physicalWith(abs, p.places) }

func physicalWith(abs string, known map[string]string) string {
	if backslashes {
		abs = plainWindows(abs)
	}
	if abs = shorter(abs); len(abs) > maxPath {
		return abs // it names nothing on any disk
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
		to, seen := known[next]
		if !seen {
			to = next
			if r, ok := resolvePart(next); ok {
				to = r
			}
			if known != nil {
				known[next] = to
			}
		}
		cur = to
	}
	return cur
}

// maxPath is the longest path that a system opens: 4096 bytes on Linux, less
// on macOS, 32767 characters on Windows.
var maxPath = map[bool]int{false: 4096, true: 32768}[backslashes]

// shorter takes out of a path that is too long to be opened what changes
// nothing in it: "a/./b", "a/x/../b". Many programs do that before they open a
// file, so what counts is the path that is left.
func shorter(path string) string {
	if len(path) > maxPath {
		return filepath.Clean(path)
	}
	return path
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
	return p.others.home(name)
}

// accounts remembers where the home folders of other users are. The system may
// have to ask a directory service in a network for a name, so one event asks
// for a few names only: a text can hold thousands of words such as "~5".
type accounts struct {
	mu   sync.Mutex
	dirs map[string]string
}

// maxAccounts is how many names are looked up.
const maxAccounts = 8

var accountName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.@-]{0,63}$`)

func (a *accounts) home(name string) string {
	if a == nil || !accountName.MatchString(name) {
		return ""
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	dir, known := a.dirs[name]
	if known || len(a.dirs) >= maxAccounts {
		return dir
	}
	if u, err := user.Lookup(name); err == nil {
		dir = u.HomeDir
	}
	if a.dirs == nil {
		a.dirs = map[string]string{}
	}
	a.dirs[name] = dir
	return dir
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
	return p.reaches(pattern, cwd, reading{namesOnly: namesOnly})
}

// reading says how the wildcards of a pattern are taken.
type reading struct {
	namesOnly bool
	// shell is set for a pattern in a command line or in a program. A "*"
	// there is a product, a regular expression or the end of a comment far
	// more often than a wildcard. So it is read by a shell's own rules: a
	// "[" without its "]" is an ordinary character, and a wildcard at the
	// start of a name does not stand for a dot.
	shell bool
	// hidden is for a shell or a program that was told otherwise, or whose
	// rules are not known.
	hidden bool

	// The rest says how sure it is that the text names a path at all, and in
	// which folder: see enough and here.

	// text is set for what no shell expands: a word in quotes, or a piece cut
	// out of a longer text.
	text bool
	// home is set while a path is tried in the home folder, because the folder
	// it is meant for may be another one than the command runs in.
	home bool
	// lost is set when the command went to a folder that is not known: cd "$X".
	lost bool
	// away is set when the text speaks of another folder than the one it runs
	// in: see elsewhere.
	away bool
	// code is set when the text asks for the home folder as a program does.
	code bool
}

// elsewhere reports whether a text shows that it is about another folder than
// the one it runs in: the home folder, a variable, the output of a command, a
// folder given as an option.
func (p Policy) elsewhere(text string) bool {
	if strings.ContainsAny(text, "~$`%") || p.Home != "" && strings.Contains(text, p.Home) {
		return true
	}
	lower := strings.ToLower(text)
	for _, sign := range []string{"..", "home", "user", "root", "passwd", "getpw", "chdir", "cwd", "set-location", "--dir", "--prefix"} {
		if strings.Contains(lower, sign) {
			return true
		}
	}
	for _, before := range []string{" ", "\t", "\n", `"`, "'"} { // git -C DIR, ["git", "-C", "DIR"]
		if strings.Contains(text, before+"-C") {
			return true
		}
	}
	return false
}

// dotGlob reports whether something in a command lets "*" stand for a hidden
// name as well: a setting of bash, zsh or ksh, or zsh's *(D). In the shells of
// Windows it always does.
func dotGlob(text string) bool {
	plain := strings.ReplaceAll(strings.ToLower(text), "_", "") // zsh reads GLOB_DOTS like globdots
	return strings.Contains(plain, "dotglob") || strings.Contains(plain, "globdots") || strings.Contains(plain, "globignore") || dotFlag.MatchString(text)
}

var dotFlag = regexp.MustCompile(`\*[^\s()]*\([^\s()]*D[^\s()]*\)`)

// matches reports whether one part of a pattern can name one part of a path.
func (how reading) matches(pattern, name string) bool {
	if !how.shell {
		return partMatches(pattern, name)
	}
	if !how.hidden && strings.HasPrefix(name, ".") && !strings.HasPrefix(strings.TrimPrefix(pattern, `\`), ".") {
		return false
	}
	return wild(norm(pattern), norm(name))
}

// inside are the names of files that hardly any folder has but the protected
// ones.
var inside = regexp.MustCompile(`(?i)^(id_(rsa|dsa|ecdsa|ed25519|\*).*|authorized_keys|known_hosts|credentials|credentials\.db|access_tokens\.db|application_default_credentials\.json)$`)

// enough reports whether a pattern that begins with a wildcard says enough to
// be tried. An unquoted one always does in the folder that the command runs in:
// the shell writes it out there. Anywhere else it has to spell a part of the
// first name (".ss*/x") or to end on a file that a protected folder holds
// ("*/id_rsa"), which "*", ".*" and "**/*.py" do not.
func (how reading) enough(parts []string) bool {
	deep := len(parts) > 1
	names := spells(parts[0]) || inside.MatchString(parts[len(parts)-1])
	switch {
	case !how.home && !how.text:
		return true
	case how.home && how.text && !how.away && !how.lost:
		return false
	case how.home && how.lost && !how.text:
		return names || deep && strings.HasPrefix(parts[0], ".")
	}
	return deep && names
}

// spells reports whether a part of a pattern has a letter or a digit in it that
// stands for itself: not one of a set, and not \s or \w of a regular expression.
func spells(part string) bool {
	set, escaped := false, false
	for _, c := range part {
		switch {
		case escaped:
			escaped = false
			continue
		case c == '\\':
			escaped = true
		case c == '[' || c == ']':
			set = c == '['
		}
		if !set && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return true
		}
	}
	return false
}

// startsWild reports whether the first name in a path as it is written holds a
// wildcard.
func startsWild(path string) bool {
	parts := splitPath(path)
	return !inFull(path) && len(parts) > 0 && hasMeta(parts[0])
}

// wild reports whether a shell pattern without a slash matches a name: "*",
// "?", "[a-z]", "[!a-z]", and a backslash before a character that is meant as
// it is. A set with a class in it, such as [[:alpha:]], stands for any
// character.
func wild(pattern, name string) bool {
	p, n := []rune(pattern), []rune(name)
	i, j := 0, 0
	star, from := -1, 0 // the last "*", and where in the name it began to match
	for j < len(n) {
		if i < len(p) && p[i] == '*' {
			star, from = i, j
			i++
			continue
		}
		if i < len(p) {
			if next, ok := oneOf(p, i, n[j]); ok {
				i = next
				j++
				continue
			}
		}
		if star < 0 {
			return false
		}
		from++
		i, j = star+1, from
	}
	for i < len(p) && p[i] == '*' {
		i++
	}
	return i == len(p)
}

// oneOf matches one character with what stands at p[i], and returns the
// place after it.
func oneOf(p []rune, i int, c rune) (next int, ok bool) {
	switch p[i] {
	case '?':
		return i + 1, true
	case '\\':
		if i+1 < len(p) {
			return i + 2, p[i+1] == c
		}
	case '[':
		j, not := i+1, false
		if j < len(p) && (p[j] == '!' || p[j] == '^') {
			not = true
			j++
		}
		hit := false
		for first := j; j < len(p); j++ {
			if p[j] == ']' && j > first {
				return j + 1, hit != not
			}
			if p[j] == '[' && j+1 < len(p) && strings.ContainsRune(":.=", p[j+1]) {
				for k := j + 2; k+1 < len(p); k++ {
					if p[k] == p[j+1] && p[k+1] == ']' {
						hit, not, j = true, false, k+1
						break
					}
				}
				continue
			}
			lo := p[j]
			if j+2 < len(p) && p[j+1] == '-' && p[j+2] != ']' {
				j += 2
			}
			hit = hit || lo <= c && c <= p[j]
		}
		// No end: the bracket is an ordinary character.
	}
	return i + 1, p[i] == c
}

// prose says whether a text with braces in it is a sentence or a line of a
// program, and no path: "docs: what {name} in ~/.ssh/config is". It has spaces,
// and no shell would write the braces out.
func prose(text string) bool {
	_, list := oneBrace(text)
	return !list && strings.ContainsAny(text, " \t") && text[0] != '{' && !strings.Contains(text, "..")
}

func (p Policy) reaches(pattern, cwd string, how reading) (prot, above string) {
	budget := p.disk
	if budget == nil {
		n := diskReads
		budget = &n
	}
	pattern = shorter(pattern)
	all := braces(pattern)
	if len(all) == 1 && strings.Contains(pattern, "{") && (how.shell || !prose(pattern)) {
		// Not written out: no comma in it, or too many. The names in it are
		// read one by one then.
		if prot := p.textNames(pattern, cwd, &reader{p: p, left: maxWords}); prot != "" {
			return prot, ""
		}
	}
	for _, one := range all {
		abs := p.absolute(one, cwd)
		vol := filepath.VolumeName(abs)
		parts := splitPath(abs[len(vol):])
		// The parts before the first wildcard name a real place.
		n := 0
		for n < len(parts) && !hasMeta(parts[n]) {
			n++
		}
		base := p.physical(vol + string(filepath.Separator) + strings.Join(parts[:n], string(filepath.Separator)))
		if prot := p.protects(base); prot != "" {
			return prot, "" // the pattern starts inside the entry
		}
		how, tail := how, tidy(parts[n:])
		if how.shell && len(tail) > 0 {
			switch {
			case startsWild(one) && !how.enough(tail):
				continue
			case inside.MatchString(tail[len(tail)-1]):
				how.hidden = true
			case isRoot(base):
				how.hidden = false // "/**" begins a comment
			}
		}
		if prot := p.reachFrom(base, tail, budget, how); prot != "" {
			return prot, base
		}
	}
	return "", ""
}

// reachFrom reports whether a pattern, read in the folder dir, can name a
// protected entry: by its text, or through a link that one of its
// wildcards matches on this machine.
func (p Policy) reachFrom(dir string, tail []string, budget *int, how reading) string {
	if prot := p.protects(dir); prot != "" {
		return prot
	}
	if len(tail) == 0 {
		return ""
	}
	// By its text: the entry lies below dir, and the pattern can spell the way to it.
	for _, prot := range p.Protected {
		if prot != dir && under(prot, dir) && how.canMatch(tail, splitPath(prot[len(dir):])) {
			return prot
		}
	}
	if !how.namesOnly {
		if prot := p.loginAt(dir, tail, how); prot != "" {
			return prot
		}
	}
	return p.throughLinks(dir, tail, budget, how)
}

// throughLinks follows a pattern through the folders that exist and looks
// at the links its wildcards match. What is not a link was already judged
// by its text.
func (p Policy) throughLinks(dir string, tail []string, budget *int, how reading) string {
	if len(tail) == 0 || len(dir) > maxPath {
		return ""
	}
	part, rest := tail[0], tail[1:]
	if !hasMeta(part) {
		next := filepath.Join(dir, part)
		if info, err := os.Lstat(next); err == nil && info.Mode()&os.ModeSymlink != 0 {
			return p.reachFrom(p.physical(next), rest, budget, how)
		}
		return p.throughLinks(next, rest, budget, how)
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
		if prot := p.throughLinks(dir, rest, budget, how); prot != "" {
			return prot
		}
		for _, e := range entries {
			if e.IsDir() {
				if prot := p.throughLinks(filepath.Join(dir, e.Name()), tail, budget, how); prot != "" {
					return prot
				}
			}
		}
		return ""
	}
	if len(rest) == 0 && how.namesOnly {
		return "" // what the pattern ends on is named, and no more
	}
	// Links first: they are what this is looking for.
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 && how.matches(part, e.Name()) {
			if prot := p.reachFrom(p.physical(filepath.Join(dir, e.Name())), rest, budget, how); prot != "" {
				return prot
			}
		}
	}
	if len(rest) == 0 {
		return ""
	}
	for _, e := range entries {
		if e.IsDir() && how.matches(part, e.Name()) {
			if prot := p.throughLinks(filepath.Join(dir, e.Name()), rest, budget, how); prot != "" {
				return prot
			}
		}
	}
	return ""
}

// tidy takes "." and "name/.." out of the part of a pattern that follows
// its first wildcard, and makes one "**" of several.
func tidy(parts []string) []string {
	var out []string
	for _, part := range parts {
		switch {
		case part == ".", part == "**" && len(out) > 0 && out[len(out)-1] == "**":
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
func canMatch(pattern, rel []string) bool { return reading{}.canMatch(pattern, rel) }

func (how reading) canMatch(pattern, rel []string) bool {
	if len(rel) == 0 {
		return true // the pattern is at the protected entry, or goes on inside it
	}
	if len(pattern) == 0 {
		return false // the pattern ends above the entry
	}
	if pattern[0] == "**" {
		return how.canMatch(pattern[1:], rel) || how.matches("*", rel[0]) && how.canMatch(pattern, rel[1:])
	}
	return how.matches(pattern[0], rel[0]) && how.canMatch(pattern[1:], rel[1:])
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
func (p Policy) fromHome(piece string, how reading) string {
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
	if prot := p.guess(rest, how); prot != "" {
		return prot
	}
	if hasMeta(rest) {
		how.home = true
		prot, _ := p.reaches(rest, p.Home, how)
		return prot
	}
	return ""
}
