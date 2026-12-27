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
// file requirements.toml. claimtag's hooks need three of them. Without the
// first, even the hooks for the whole machine run only until somebody switches
// hooks off, and an option or a setting of a project is enough for that.
// Without the second, the model is given what a command prints while it goes on
// running, and can type into it, and no hook is asked about either. Without the
// third, a user who switches memories on has Codex read the files of earlier
// sessions and send them to a model, with what the user's own commands (typed
// with !) printed in them: again no hook is asked, and what one took out of a
// session before that time was never taken out of these.
// https://learn.chatgpt.com/docs/enterprise/managed-configuration

// pin is such a switch, and what it has to be.
type pin struct {
	table, name string
	on          bool
	why         string
	// without says what follows where the administrator has it the other way.
	without string
}

var codexPins = []pin{
	{table: "features", name: "hooks", on: true, why: "no option, setting or project switches the hooks off"},
	{table: "features", name: "unified_exec", on: false, why: "output goes out when a command has ended, so the hooks see all of it",
		without: "What a command prints while it goes on running then reaches the model past the hooks."},
	{table: "features", name: "memories", on: false, why: "earlier sessions are not sent out again, past every hook",
		without: "For a user who has memories on, Codex then sends earlier sessions to a model again, and no hook is asked."},
}

const (
	pinTable = "[features]"
	pinHead  = "# Added by claimtag. To take it out: claimtag agents remove codex --system"
)

var (
	pinLine = regexp.MustCompile(`^[ \t]*(hooks|unified_exec|memories|auto_recap)[ \t]*=[ \t]*(true|false)[ \t]*# claimtag: `)
	oddForm = errors.New("it is written in a form that claimtag does not change")
)

func (p pin) String() string { return fmt.Sprintf("%s = %v", p.name, p.on) }

func (p pin) full() string { return p.table + "." + p.name }

// in says how a file sets the switch: not at all, as it has to be, or not.
func (p pin) in(r *tomlReader) (set, right bool) {
	off, set := r.off[p.full()]
	return set, set && off != p.on
}

// pinned returns a file of requirements with the switches fixed, and the lines
// that were added for it. left are those that the administrator has set in
// another way: they stay.
func pinned(raw []byte) (out []byte, added []string, left []pin, err error) {
	return setPins(raw, codexPins, pinHead)
}

// setPins does that for the switches of one table. head is the line that says
// where they come from.
func setPins(raw []byte, pins []pin, head string) (out []byte, added []string, left []pin, err error) {
	table := pins[0].table
	before := readToml(raw)
	for _, p := range pins {
		set, right := p.in(before)
		_, text := before.found[p.full()]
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
	if rest, there := before.tables[table]; !there {
		lines = append([]string{head, "[" + table + "]"}, added...)
		if len(bytes.TrimSpace(raw)) > 0 {
			lines = append([]string{""}, lines...)
		}
	} else if at -= rest; rest < 0 {
		return nil, nil, nil, oddForm
	}
	above := string(raw[:at])
	if above != "" && !strings.HasSuffix(above, "\n") {
		above += eol
	}
	out = []byte(above + strings.Join(lines, eol) + eol + string(raw[at:]))
	// Codex may not start with a file that it cannot read.
	after := readToml(out)
	for _, p := range pins {
		if set, right := p.in(after); !set || !right && !slices.Contains(left, p) {
			return nil, nil, nil, oddForm
		}
	}
	if !sameBut(before, after, pins...) {
		return nil, nil, nil, oddForm
	}
	return out, added, left, nil
}

// sameBut says whether two files say the same, but for these switches. Without
// any they are the ones that the administrator can fix.
func sameBut(a, b *tomlReader, pins ...pin) bool {
	if len(pins) == 0 {
		pins = codexPins
	}
	rest := func(off map[string]bool) map[string]bool {
		off = maps.Clone(off)
		for _, p := range pins {
			delete(off, p.full())
		}
		return off
	}
	return maps.Equal(a.found, b.found) && maps.Equal(rest(a.off), rest(b.off))
}

// unpinned takes claimtag's lines out again.
func unpinned(raw []byte) (out []byte, took []string) { return takePins(raw, codexPins, pinHead) }

func takePins(raw []byte, pins []pin, head string) (out []byte, took []string) {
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
		if !is(i, head) {
			continue
		}
		from, to, next := i, i+1, i+2
		for is(next, "") {
			next++
		}
		// The table goes too, unless somebody else has a switch in it by now.
		if is(i+1, "["+pins[0].table+"]") && (next >= len(lines) || strings.HasPrefix(strings.TrimSpace(lines[next]), "[")) {
			if to = i + 2; is(i-1, "") {
				from = i - 1
			}
		}
		lines = slices.Delete(lines, from, to)
		break
	}
	out = []byte(strings.Join(lines, ""))
	before, after, gone := readToml(raw), readToml(out), 0
	for _, p := range pins {
		was, _ := p.in(before)
		if is, _ := p.in(after); was && !is {
			gone++
		}
	}
	if gone != len(took) || !sameBut(before, after, pins...) { // such a line inside a text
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

// pinChanges is the change that fixes the switches, and a note about each one
// that stays as the administrator wants it.
func (s systemSetup) pinChanges() (changes []change, notes []string) {
	path := s.pins()
	if path == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return []change{{path: path, refused: err}}, nil
	}
	out, added, left, err := pinned(raw)
	if err != nil {
		byHand := "\n      " + pinTable
		for _, p := range codexPins {
			byHand += "\n      " + p.String()
		}
		return []change{{path: path, refused: fmt.Errorf("%s: %w. The hooks need these lines there:%s", path, err, byHand)}}, nil
	}
	for _, p := range left {
		p.on = !p.on
		notes = append(notes, path+" says "+p.String()+", and that stays. "+p.without)
	}
	if len(added) == 0 {
		return nil, notes
	}
	return []change{{path: path, summary: append([]string{"add to " + pinTable + ":"}, below(added)...), content: out, was: &raw}}, notes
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
