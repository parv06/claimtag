package main

import (
	"fmt"
	"os"
	"strings"

	"claimtag/internal/hook"
)

// toolSetting is a setting of an AI tool on which claimtag's plugin depends. It
// stands at the top of a settings file, among what the user has chosen. It goes
// in and out with the plugin in the user's own settings; the one of a project
// changes nothing of the user's.
type toolSetting struct {
	file        func(home string, getenv func(string) string) string
	name, value string
	// fine says whether a file is right as it stands.
	fine func(raw []byte) bool
	// on and off tell the user what the tool does with it and without it.
	on, off string
	// lost is what an AI tool would do that takes it away: "keep from ...".
	lost string
	// gap is what doctor says when it is missing, and fix what helps.
	gap, fix string
}

// clineShortens has Cline cut a conversation that gets too long for the model.
// By default it has the model write a summary, and no plugin sees that request.
var clineShortens = &toolSetting{
	file: hook.ClineSettings, name: "compactionStrategy", value: "basic", fine: hook.ClineShortens,
	on:   `set compactionStrategy to "basic": Cline then cuts a conversation that gets too long by itself. Without this it has the model write a summary, in a request that no plugin sees`,
	off:  "take compactionStrategy out again: Cline then has the model write a summary of a conversation that gets too long",
	lost: "have Cline send whole conversations to the model for a summary, in a request that claimtag does not see",
	gap:  "when a conversation gets too long, Cline has the model write a summary of it, in a request that no plugin sees. A secret that you typed, or that a tool printed before claimtag was there, goes out in it",
	fix:  `Run 'claimtag agents install cline --user', or choose "Truncation" for the compaction in Cline's settings`,
}

func (s *toolSetting) path(at scope) string { return s.file(at.dir, os.Getenv) }

// in is what has to be done for the setting to be right.
func (s *toolSetting) in(at scope) []change {
	f := hookFile{path: s.path(at)}
	c := f.newChange(at)
	doc, raw, err := f.open()
	c.was = &raw
	if err == nil && s.fine(raw) {
		return nil
	}
	if err == nil {
		doc.set(s.name, s.value)
		c.content, err = writeObject(doc, raw)
	}
	switch {
	case err != nil:
		c.refused = byHand(c.path, err, fmt.Sprintf("%q: %q", s.name, s.value))
	case len(raw) == 0:
		c.summary = []string{"new file: " + s.on}
	default:
		c.summary = []string{s.on, "everything else in the file stays as it is"}
	}
	return []change{c}
}

// out takes the setting away again. One that the user has changed since stays.
func (s *toolSetting) out(at scope) []change {
	f := hookFile{path: s.path(at)}
	c := f.newChange(at)
	doc, raw, err := f.open()
	c.was = &raw
	switch {
	case cannotTell(err):
		c.refused = fmt.Errorf("claimtag cannot see whether its setting %s is in this file: %w", s.name, err)
		return []change{c}
	case err != nil && strings.Contains(string(raw), s.name):
		c.refused = fmt.Errorf("%s was left alone: %w. Take %s out by hand", c.path, err, s.name)
		return []change{c}
	case err != nil || doc.get(s.name) != s.value:
		return nil
	}
	doc.drop(s.name)
	if info, err := os.Lstat(c.path); len(doc.keys) == 0 && err == nil && info.Mode().IsRegular() {
		c.gone, c.summary = true, []string{"delete this file: nothing but claimtag's setting is in it. " + strings.ToUpper(s.off[:1]) + s.off[1:]}
		return []change{c}
	}
	c.content, c.refused = writeObject(doc, raw)
	c.summary = []string{s.off, "everything else in the file stays as it is"}
	return []change{c}
}
