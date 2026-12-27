package hook

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"claimtag/internal/detect"
	"claimtag/internal/literal"
)

// A search that starts above a file with the logins of another program goes on
// (see logins.go), and so does the search of a tool that the hook does not
// know, or of a script. The lines of protected files that such an output shows
// are not judged by how they look. Each is hidden as a whole: whatever stands
// in that file is none of the AI tool's business.

// ofProtected is what the note in the place of such a line says.
const ofProtected = "a line of a protected file"

// maxBases is how many folders are tried for a name that is not a full path.
const maxBases = 16

// protectedLines notes the lines of protected files in an output. The output of
// a search is read in every form that searches have. In that of any other
// command, or in a file that was read, only what cannot be anything else counts:
// NAME:3:TEXT, but not NAME: TEXT, which is how programs say what is wrong with
// a file.
func (m *masking) protectedLines(v any) {
	search := lists(m.ev)
	marks := m.policy.marks()
	if marks == nil {
		return
	}
	bases, left := m.policy.bases(m.ev), maxWords/4
	of := map[string]string{} // what on the list a name in the output leads to
	protected := func(name string) bool {
		for _, base := range bases {
			path := m.policy.absolute(name, base)
			if left--; left >= 0 {
				path = m.policy.physical(path)
			}
			if prot := m.policy.protects(filepath.Clean(path)); prot != "" {
				of[name] = m.policy.show(prot)
				return true
			}
			if inFull(name) {
				break
			}
		}
		return false
	}
	for _, t := range stringsIn(v, 0) {
		for _, file := range detect.ShownIn([]byte(t), marks, protected) {
			if !search && file.As == detect.UnderAName {
				continue
			}
			var lines []detect.Line
			for _, l := range file.Lines {
				text := t[l.Start:l.End]
				if len(text) <= 6 && digits(text) { // grep -c gives a number
					continue
				}
				if !search && file.As == detect.Beside && len(text) > 1 && text[0] == ' ' && text[1] != ' ' {
					continue
				}
				lines = append(lines, l)
			}
			m.hider.Take(t, ofProtected, of[file.Name], lines)
		}
	}
}

// lists says whether a tool call is a search, or something that the hook does
// not know: its output may be written like that of one.
func lists(ev Event) bool {
	switch {
	case len(ev.Search) > 0:
		return true
	case ev.Command != "":
		for _, cmd := range simpleCommands(ev.Command, 0) {
			if walk, _, _ := walks(cmd.texts()); walk {
				return true
			}
		}
		return false
	}
	return len(ev.Paths) == 0
}

// marks are texts one of which is in the path of everything that is protected.
func (p Policy) marks() *literal.Set {
	seen := map[string]bool{}
	var texts []string
	add := func(name string) {
		if name = strings.ToLower(name); len(name) > 1 && !seen[name] {
			seen[name] = true
			texts = append(texts, name)
		}
	}
	for _, path := range p.Protected {
		add(filepath.Base(path))
	}
	for _, path := range p.Logins {
		add(filepath.Base(path))
	}
	if p.logins != nil {
		for _, name := range p.logins.names {
			add(name) // a link has another name than the file it leads to
		}
	}
	if len(texts) == 0 {
		return nil
	}
	return literal.New(texts, true)
}

// bases are the folders that a name in an output may start from: the one the
// AI tool works in, those its command may run in, and those that the call names.
func (p Policy) bases(ev Event) []string {
	out := []string{ev.Cwd}
	start := ev.Cwd
	add := func(path string) {
		for _, base := range []string{start, out[len(out)-1]} { // cd a && cd b
			if abs := p.absolute(path, base); len(out) < maxBases && filepath.IsAbs(abs) {
				if info, err := os.Stat(abs); err == nil && info.IsDir() {
					out = append(out, abs)
					return
				}
			}
		}
	}
	for _, folder := range ev.Search {
		if folder != "" {
			add(folder)
		}
	}
	for _, start = range p.runsIn(ev) {
		if len(out) < maxBases && !slices.Contains(out, start) {
			out = append(out, start)
		}
		for n, w := range crude(ev.Command) {
			if n < maxLoose && w.text != "" && len(w.text) <= maxFolder && !hasMeta(w.text) {
				add(w.text)
			}
		}
	}
	return out
}

// isFile says whether a path that a search was given is a file, and not the
// folder it looks through.
func isFile(path, cwd string) bool {
	if !filepath.IsAbs(path) && cwd != "" {
		path = filepath.Join(cwd, path)
	}
	if filepath.IsAbs(path) {
		if info, err := os.Stat(path); err == nil {
			return !info.IsDir()
		}
	}
	ext := filepath.Ext(path)
	return ext != "" && ext != filepath.Base(path)
}

// apart tells the lines of protected files from what looks like a secret. files
// are the entries of the protected list that the lines come from.
func apart(hidden []detect.Hidden) (guessed []detect.Hidden, files []string) {
	for _, h := range hidden {
		switch {
		case h.Name != ofProtected:
			guessed = append(guessed, h)
		case !slices.Contains(files, h.What):
			files = append(files, h.What)
		}
	}
	return guessed, files
}

// taken says what was taken out of a text, for the log and for messages. more is
// what is said about the values: that the vault does not know them.
func taken(hidden []detect.Hidden, more string) string {
	guessed, files := apart(hidden)
	var parts []string
	if len(guessed) > 0 {
		parts = append(parts, "what looks like a secret"+more+": "+kinds(guessed))
	}
	if len(files) > 0 {
		if more := len(files) - 3; more > 0 {
			files = append(files[:3], fmt.Sprintf("%d more", more))
		}
		parts = append(parts, "lines of files on the protected list ("+strings.Join(files, ", ")+")")
	}
	return strings.Join(parts, " and ")
}
