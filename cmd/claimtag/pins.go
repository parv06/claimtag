package main

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Codex lets the administrator fix some of its switches for everybody, in the
// file requirements.toml. claimtag's hooks need two of them. Without the first,
// even the hooks for the whole machine run only until somebody switches hooks
// off, and an option or a setting of a project is enough for that. Without the
// second, the model is given what a command prints while it goes on running, and
// can type into it, and no hook is asked about either.
// https://learn.chatgpt.com/docs/enterprise/managed-configuration

// pin is such a switch, and what it has to be.
type pin struct {
	name string
	on   bool
	why  string
}

var codexPins = []pin{
	{"hooks", true, "no option, setting or project switches the hooks off"},
	{"unified_exec", false, "output goes out when a command has ended, so the hooks see all of it"},
}

const (
	pinTable = "[features]"
	pinHead  = "# Added by claimtag. To take it out: claimtag agents remove codex --system"
)

var (
	pinLine = regexp.MustCompile(`^[ \t]*(hooks|unified_exec)[ \t]*=[ \t]*(true|false)[ \t]*# claimtag: `)
	oddForm = errors.New("it is written in a form that claimtag does not change")
)

func (p pin) String() string { return fmt.Sprintf("%s = %v", p.name, p.on) }

// in says how a file sets the switch: not at all, as it has to be, or not.
func (p pin) in(r *tomlReader) (set, right bool) {
	off, set := r.off["features."+p.name]
	return set, set && off != p.on
}

// pinned returns a file of requirements with the switches fixed, and the lines
// that were added for it. left are those that the administrator has set in
// another way: they stay.
func pinned(raw []byte) (out []byte, added []string, left []pin, err error) {
	before := readToml(raw)
	for _, p := range codexPins {
		set, right := p.in(before)
		_, text := before.found["features."+p.name]
		switch {
		case text:
			return nil, nil, nil, oddForm
		case !set:
			added = append(added, p.String()+" # claimtag: "+p.why)
		case !right && p.name == "hooks":
			return nil, nil, nil, errors.New("it switches hooks off for everybody (hooks = false)")
		case !right:
			left = append(left, p)
		}
	}
	if len(added) == 0 {
		return raw, nil, left, nil
	}
	eol := "\n"
	if bytes.Contains(raw, []byte("\r\n")) {
		eol = "\r\n"
	}
	at, lines := len(raw), added
	if rest, there := before.tables["features"]; !there {
		lines = append([]string{pinHead, pinTable}, added...)
		if len(bytes.TrimSpace(raw)) > 0 {
			lines = append([]string{""}, lines...)
		}
	} else if at -= rest; rest < 0 {
		return nil, nil, nil, oddForm
	}
	head := string(raw[:at])
	if head != "" && !strings.HasSuffix(head, "\n") {
		head += eol
	}
	out = []byte(head + strings.Join(lines, eol) + eol + string(raw[at:]))
	// Codex may not start with a file that it cannot read.
	after := readToml(out)
	for _, p := range codexPins {
		if set, right := p.in(after); !set || !right && !slices.Contains(left, p) {
			return nil, nil, nil, oddForm
		}
	}
	if !sameBut(before, after) {
		return nil, nil, nil, oddForm
	}
	return out, added, left, nil
}

// sameBut says whether two files say the same, but for these switches.
func sameBut(a, b *tomlReader) bool {
	rest := func(off map[string]bool) map[string]bool {
		off = maps.Clone(off)
		for _, p := range codexPins {
			delete(off, "features."+p.name)
		}
		return off
	}
	return maps.Equal(a.found, b.found) && maps.Equal(rest(a.off), rest(b.off))
}

// unpinned takes claimtag's lines out again.
func unpinned(raw []byte) (out []byte, took []string) {
	var lines []string
	for _, line := range strings.SplitAfter(string(raw), "\n") {
		if pinLine.MatchString(line) {
			took = append(took, strings.TrimSpace(line))
		} else {
			lines = append(lines, line)
		}
	}
	is := func(i int, text string) bool { return i >= 0 && i < len(lines) && strings.TrimSpace(lines[i]) == text }
	for i := range lines {
		if !is(i, pinHead) {
			continue
		}
		from, to, next := i, i+1, i+2
		for is(next, "") {
			next++
		}
		// The table goes too, unless somebody else has a switch in it by now.
		if is(i+1, pinTable) && (next >= len(lines) || strings.HasPrefix(strings.TrimSpace(lines[next]), "[")) {
			if to = i + 2; is(i-1, "") {
				from = i - 1
			}
		}
		lines = slices.Delete(lines, from, to)
		break
	}
	out = []byte(strings.Join(lines, ""))
	before, after, gone := readToml(raw), readToml(out), 0
	for _, p := range codexPins {
		was, _ := p.in(before)
		if is, _ := p.in(after); was && !is {
			gone++
		}
	}
	if gone != len(took) || !sameBut(before, after) { // such a line inside a text
		return raw, nil
	}
	return out, took
}

// pins is the file with such switches, for a tool that has one.
func (s systemSetup) pins() string {
	if !s.pinned {
		return ""
	}
	return filepath.Join(filepath.Dir(s.file()), "requirements.toml")
}

// pinChanges is the change that fixes the switches, and a note about one that
// stays as the administrator wants it.
func (s systemSetup) pinChanges() (changes []change, note string) {
	path := s.pins()
	if path == "" {
		return nil, ""
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return []change{{path: path, refused: err}}, ""
	}
	out, added, left, err := pinned(raw)
	if err != nil {
		byHand := "\n      " + pinTable
		for _, p := range codexPins {
			byHand += "\n      " + p.String()
		}
		return []change{{path: path, refused: fmt.Errorf("%s: %w. The hooks need these lines there:%s", path, err, byHand)}}, ""
	}
	for _, p := range left {
		p.on = !p.on
		note = path + " says " + p.String() + ", and that stays. What a command prints while it goes on running then reaches the model past the hooks."
	}
	if len(added) == 0 {
		return nil, note
	}
	return []change{{path: path, summary: append([]string{"add to " + pinTable + ":"}, below(added)...), content: out, was: &raw}}, note
}

// unpinChanges takes the switches out again.
func (s systemSetup) unpinChanges() []change {
	path := s.pins()
	raw, err := os.ReadFile(path)
	if path != "" && err != nil && cannotTell(err) {
		return []change{{path: path, refused: fmt.Errorf("claimtag cannot see whether its switches are in this file: %w", err)}}
	}
	if path == "" || err != nil {
		return nil
	}
	out, took := unpinned(raw)
	switch {
	case len(took) == 0:
		return nil
	case len(bytes.TrimSpace(out)) == 0:
		return []change{{path: path, gone: true, was: &raw, summary: []string{"delete this file: it holds the switches that claimtag fixed for every user of this machine, and nothing else"}}}
	}
	return []change{{path: path, summary: append([]string{"take out:"}, below(took)...), content: out, was: &raw, public: true, mode: 0o644}}
}

// below returns lines set in under the one before them.
func below(lines []string) (out []string) {
	for _, line := range lines {
		out = append(out, "  "+line)
	}
	return out
}
