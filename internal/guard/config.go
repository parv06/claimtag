// Package guard is the file-open guard: a root service that the kernel asks
// before a protected file is opened or read. A program that an AI tool
// started is refused; every other program is let through. Each attempt is
// logged with the program and what started it.
//
// The file's contents are never read by the guard and never logged.
package guard

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"claimtag/internal/paths"
)

// Config is the guard's settings file, read once at start.
type Config struct {
	// Observe makes the guard refuse nothing: it logs what it would refuse.
	Observe bool
	// Owners are the users whose home folder "~" stands for.
	Owners []string
	// Include and Exclude are patterns of absolute paths, after Resolve.
	// A pattern covers what it matches and, for a folder, everything below.
	Include []string
	Exclude []string
	// Agents are further programs to treat as AI tools, by the name of the
	// program file in lower case.
	Agents map[string]string
	// Rescan is how often the folders are looked through again. What
	// appears in them is noticed at once; the look is the second line.
	Rescan time.Duration

	include, exclude []string // as written, before ~ is replaced
}

// Parse reads the settings. The syntax, one item per line:
//
//	# a comment
//	mode enforce          or: mode observe
//	owner NAME            whose home folder ~ stands for; may be repeated
//	agent NAME            a further program to treat as an AI tool
//	rescan SECONDS
//	~/.aws/credentials    a file, a folder, or a pattern with * and ?
//	!~/.ssh/*.pub         not this, although a line above covers it
func Parse(text string) (*Config, error) {
	c := &Config{Agents: map[string]string{}, Rescan: 30 * time.Second}
	sc := bufio.NewScanner(strings.NewReader(text))
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fail := func(format string, a ...any) error {
			return fmt.Errorf("line %d: %s", n, fmt.Sprintf(format, a...))
		}
		switch first := line[0]; {
		case first == '/' || first == '~':
			if err := checkPattern(line); err != nil {
				return nil, fail("%v", err)
			}
			c.include = append(c.include, line)
		case first == '!':
			pat := strings.TrimSpace(line[1:])
			if err := checkPattern(pat); err != nil {
				return nil, fail("%v", err)
			}
			c.exclude = append(c.exclude, pat)
		default:
			word, rest, _ := strings.Cut(line, " ")
			rest = strings.TrimSpace(rest)
			switch word {
			case "mode":
				switch rest {
				case "enforce":
					c.Observe = false
				case "observe":
					c.Observe = true
				default:
					return nil, fail("the mode is %q; it must be enforce or observe", rest)
				}
			case "owner":
				if rest == "" || strings.ContainsAny(rest, " /") {
					return nil, fail("owner needs one user name")
				}
				c.Owners = append(c.Owners, rest)
			case "agent":
				if rest == "" || strings.ContainsAny(rest, " /") {
					return nil, fail("agent needs the name of one program file, without its folder")
				}
				c.Agents[strings.ToLower(rest)] = rest
			case "rescan":
				secs, err := strconv.Atoi(rest)
				if err != nil || secs < 1 || secs > 3600 {
					return nil, fail("rescan needs a number of seconds from 1 to 3600")
				}
				c.Rescan = time.Duration(secs) * time.Second
			default:
				return nil, fail("%q is not understood: a path starts with / or ~", line)
			}
		}
	}
	if len(c.include) == 0 {
		return nil, errors.New("no path is listed, so nothing would be protected")
	}
	return c, nil
}

func checkPattern(p string) error {
	switch {
	case p == "":
		return errors.New("a path is missing")
	case p != "~" && !strings.HasPrefix(p, "~/") && !strings.HasPrefix(p, "/"):
		return fmt.Errorf("%q is not a full path: it must start with / or ~/", p)
	case strings.Contains(p, "**"):
		return fmt.Errorf("%q: ** is not known here; a folder already covers everything below it", p)
	}
	if _, err := filepath.Match(p, "x"); err != nil {
		return fmt.Errorf("%q is not a valid pattern", p)
	}
	return nil
}

// Resolve replaces ~ by the home folder of each owner and checks the result.
// With no owner line the owner is read from ownerFile, the file that names
// the owner of the packaged vault; home gives a user's home folder.
func (c *Config) Resolve(home func(user string) (string, error), ownerFile string) error {
	needsHome := false
	for _, p := range append(append([]string{}, c.include...), c.exclude...) {
		needsHome = needsHome || strings.HasPrefix(p, "~")
	}
	if len(c.Owners) == 0 && ownerFile != "" {
		switch name, err := paths.OwnerInFile(ownerFile); {
		case err != nil && !errors.Is(err, os.ErrNotExist):
			return err // unreadable, or it names two owners
		case name != "":
			c.Owners = []string{name}
		}
	}
	if needsHome && len(c.Owners) == 0 {
		return fmt.Errorf("a path starts with ~ but no owner is named: add a line 'owner NAME', or write the name into %s", ownerFile)
	}
	// The home folders are also what a path is checked against below, so
	// they are looked up even when no path uses ~.
	var homes []string
	for _, o := range c.Owners {
		h, err := home(o)
		if err != nil || !filepath.IsAbs(h) {
			return fmt.Errorf("the owner %q is not a user with a home folder on this machine", o)
		}
		homes = append(homes, filepath.Clean(h))
	}
	expand := func(patterns []string) ([]string, error) {
		var out []string
		for _, p := range patterns {
			var full []string
			if strings.HasPrefix(p, "~") {
				for _, h := range homes {
					full = append(full, filepath.Join(h, p[1:]))
				}
			} else {
				full = []string{filepath.Clean(p)}
			}
			for _, f := range full {
				if f == "/" {
					return nil, errors.New("the path / is the whole machine")
				}
				for _, h := range homes {
					if f == h {
						return nil, fmt.Errorf("%s is a whole home folder: nothing that an AI tool starts would work any more. List the folders and files that hold secrets", p)
					}
				}
				out = append(out, f)
			}
		}
		return out, nil
	}
	var err error
	if c.Include, err = expand(c.include); err != nil {
		return err
	}
	c.Exclude, err = expand(c.exclude)
	return err
}

// covered says whether one of the patterns matches the path or a folder
// above it.
func covered(patterns []string, path string) bool {
	for p := path; ; {
		for _, pat := range patterns {
			if ok, _ := filepath.Match(pat, p); ok {
				return true
			}
		}
		// The top is the folder that is its own parent: "/" here. Asking
		// for that, and not for the name, ends the walk on every system.
		up := filepath.Dir(p)
		if up == p || p == "." || p == "" {
			return false
		}
		p = up
	}
}

// Protects says whether the settings cover a path.
func (c *Config) Protects(path string) bool {
	return covered(c.Include, path) && !covered(c.Exclude, path)
}

// LeadsTo says whether a folder is on the way to something the settings
// list: when it appears, what is listed may appear inside it next.
func (c *Config) LeadsTo(path string) bool {
	for _, pat := range c.Include {
		for p := filepath.Dir(pat); p != "/" && p != "." && p != ""; {
			if ok, _ := filepath.Match(p, path); ok {
				return true
			}
			up := filepath.Dir(p)
			if up == p {
				break
			}
			p = up
		}
	}
	return false
}

// A Place is a file or folder to be marked for the kernel: where it is, and
// the name under which the settings cover it. The two differ when a link
// leads there, and the settings are written for the second.
type Place struct{ Path, As string }

// Each calls visit for every folder and file that the settings cover now,
// and for every folder that holds a listed file or may come to hold one. A
// folder comes before what is in it, and is listed only after visit
// returned: so a caller that marks each folder as it is visited misses no
// file, whenever the file is made. visit returns false to stop.
func (c *Config) Each(visit func(p Place, dir bool) bool) {
	for _, pat := range c.Include {
		// The folders that hold a match, or may come to hold one.
		parents, _ := filepath.Glob(filepath.Dir(pat))
		for _, dir := range parents {
			if info, err := os.Stat(dir); err != nil || !info.IsDir() || covered(c.Exclude, dir) {
				continue
			}
			if real, err := filepath.EvalSymlinks(dir); err == nil && !visit(Place{real, dir}, true) {
				return
			}
		}
		matches, _ := filepath.Glob(pat)
		for _, m := range matches {
			if covered(c.Exclude, m) {
				continue
			}
			info, err := os.Stat(m)
			if err != nil {
				continue
			}
			switch {
			case info.IsDir():
				// The settings named it, so a link is followed here.
				if real, err := filepath.EvalSymlinks(m); err == nil && !c.Under(Place{real, m}, visit) {
					return
				}
			case info.Mode().IsRegular():
				if !visit(Place{m, m}, false) {
					return
				}
			}
		}
	}
}

// Under calls visit for a covered folder and everything below it, the
// folder first. It reports whether visit never returned false.
func (c *Config) Under(root Place, visit func(p Place, dir bool) bool) bool {
	more := true
	filepath.WalkDir(root.Path, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable or gone meanwhile: carry on with the rest
		}
		// What the settings take out is written for the name they know.
		as := root.As + strings.TrimPrefix(p, root.Path)
		if covered(c.Exclude, as) || covered(c.Exclude, p) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		switch {
		case d.IsDir():
			more = visit(Place{p, as}, true)
		case d.Type().IsRegular():
			more = visit(Place{p, as}, false)
		case d.Type()&os.ModeSymlink != 0:
			// A link to a file protects the file. A link to a folder is
			// not followed: it may lead anywhere.
			if info, err := os.Stat(p); err == nil && info.Mode().IsRegular() {
				more = visit(Place{p, as}, false)
			}
		}
		if !more {
			return filepath.SkipAll
		}
		return nil
	})
	return more
}

// OnTheWay lists, for each listed path whose folder does not exist yet, the
// nearest folder above it that does. Nothing in them is protected; when
// something is made in one of them it is time to look again.
func (c *Config) OnTheWay() []string {
	var out []string
	seen := map[string]bool{}
	for _, pat := range c.Include {
		if parents, _ := filepath.Glob(filepath.Dir(pat)); len(parents) > 0 {
			continue
		}
		for p := filepath.Dir(filepath.Dir(pat)); ; p = filepath.Dir(p) {
			found := false
			matches, _ := filepath.Glob(p)
			for _, m := range matches {
				if info, err := os.Stat(m); err == nil && info.IsDir() {
					if found = true; !seen[m] {
						seen[m] = true
						out = append(out, m)
					}
				}
			}
			if found || p == "/" || p == "." || filepath.Dir(p) == p {
				break
			}
		}
	}
	return out
}

// Targets is what the settings cover now, as a list.
type Targets struct {
	// Files are the protected files that exist now. A name may be a link
	// to the file.
	Files []Place
	// Dirs are the folders to be asked about: each protected folder with
	// all folders below it, and each folder that holds a protected file or
	// may come to hold one.
	Dirs []Place
	// Cut says that the limit was reached and not everything is listed.
	Cut bool
}

// Targets looks through the file system for what the patterns cover now.
func (c *Config) Targets(limit int) Targets {
	var t Targets
	seen := map[string]bool{}
	c.Each(func(p Place, dir bool) bool {
		if seen[p.Path] {
			return true
		}
		if len(t.Files)+len(t.Dirs) >= limit {
			t.Cut = true
			return false
		}
		seen[p.Path] = true
		if dir {
			t.Dirs = append(t.Dirs, p)
		} else {
			t.Files = append(t.Files, p)
		}
		return true
	})
	return t
}
