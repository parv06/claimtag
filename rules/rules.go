// Package rules holds data about key formats. The data files are shared with
// the browser extension, so they are plain JSON and carry no code.
package rules

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"regexp"
	"sort"
	"strings"
)

//go:embed prefixes.json
var prefixesJSON []byte

var prefixes = func() []string {
	var d struct {
		Prefixes []string `json:"prefixes"`
	}
	if err := json.Unmarshal(prefixesJSON, &d); err != nil {
		panic("rules/prefixes.json: " + err.Error())
	}
	return d.Prefixes
}()

// PublicPrefixLen returns the length of the longest known provider prefix
// that value starts with, or 0.
func PublicPrefixLen(value []byte) int {
	best := 0
	for _, p := range prefixes {
		if len(p) > best && strings.HasPrefix(string(value), p) {
			best = len(p)
		}
	}
	return best
}

//go:embed formats.json
var formatsJSON []byte

// Format is the shape of one kind of well-known key.
type Format struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Pattern string `json:"pattern"`
	Example string `json:"example"`
	re      *regexp.Regexp
	// needs are texts of which every match holds at least one, or nil when
	// none could be worked out. A file that holds none of them is not
	// searched with the pattern, which is the slow part.
	needs [][]byte
}

var formats = func() []Format {
	var d struct {
		Formats []Format `json:"formats"`
	}
	if err := json.Unmarshal(formatsJSON, &d); err != nil {
		panic("rules/formats.json: " + err.Error())
	}
	for i := range d.Formats {
		d.Formats[i].re = regexp.MustCompile(d.Formats[i].Pattern)
		for _, n := range needed(d.Formats[i].Pattern) {
			d.Formats[i].needs = append(d.Formats[i].needs, []byte(n))
		}
	}
	return d.Formats
}()

// Formats returns the known key formats.
func Formats() []Format { return formats }

// Finding is a place in a text that has the shape of a key. It carries the
// position and never the text itself.
type Finding struct {
	ID, Name   string
	Start, End int
	Line       int // counted from 1
}

// Detect returns the places in text that look like a well-known key. It is a
// guess from the shape alone, good for a warning and for nothing more.
func Detect(text []byte) []Finding {
	var out []Finding
	for _, f := range formats {
		if f.needs != nil && !holdsAny(text, f.needs) {
			continue
		}
		for _, loc := range f.re.FindAllIndex(text, -1) {
			out = append(out, Finding{ID: f.ID, Name: f.Name, Start: loc[0], End: loc[1]})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		return out[i].End > out[j].End
	})
	// One finding per place: the longest match at the earliest start wins.
	kept := out[:0]
	end, line, pos := 0, 1, 0
	for _, f := range out {
		if f.Start < end {
			continue
		}
		line += bytes.Count(text[pos:f.Start], []byte("\n"))
		pos = f.Start
		f.Line = line
		kept = append(kept, f)
		end = f.End
	}
	return kept
}

func holdsAny(text []byte, needs [][]byte) bool {
	for _, n := range needs {
		if bytes.Contains(text, n) {
			return true
		}
	}
	return false
}
