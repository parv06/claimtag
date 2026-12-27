// Package rules holds data about key formats. The data files are shared with
// the browser extension, so they are plain JSON and carry no code.
package rules

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"regexp"
	"slices"
	"sort"
	"strings"

	"claimtag/internal/literal"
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
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Pattern string         `json:"pattern"`
	Check   string         `json:"check"` // what else must be true: see checks
	re      *regexp.Regexp // finds the key anywhere in a text

	// The five below are set when every match has one of a few known texts
	// at its beginning, or at a fixed distance from it, which is so for
	// nearly all keys. Then only the places where such a text stands are
	// looked at, with at.
	starts []string
	before int            // the distance
	at     *regexp.Regexp // re, but only at the very beginning of a text
	edge   bool           // the key begins where a word begins: \b
	joined *regexp.Regexp // at, for a key that other text may follow at once

	// needs is for the others. They are texts of which every match holds at
	// least one, or nil when none could be worked out. A text that has none
	// of them is not searched with re, which is the slow part.
	needs []string
}

var formats = func() []Format {
	var d struct {
		Formats []Format `json:"formats"`
	}
	if err := json.Unmarshal(formatsJSON, &d); err != nil {
		panic("rules/formats.json: " + err.Error())
	}
	for i := range d.Formats {
		f := &d.Formats[i]
		f.re = regexp.MustCompile(f.Pattern)
		if f.Check != "" && checks[f.Check] == nil {
			panic("rules/formats.json: " + f.ID + ": no such check: " + f.Check)
		}
		if f.starts, f.edge = beginnings(f.Pattern); f.starts == nil {
			f.starts, f.before, f.edge = inside(f.Pattern)
		}
		if f.starts != nil {
			f.at = regexp.MustCompile("^(?:" + f.Pattern + ")")
			f.joined = f.at
			if open := strings.TrimSuffix(f.Pattern, `\b`); open != f.Pattern {
				f.joined = regexp.MustCompile("^(?:" + open + ")")
			}
		} else {
			f.needs = needed(f.Pattern)
		}
	}
	return d.Formats
}()

// places looks for the starts and the needs of all formats in one pass. uses
// says for each of its texts which formats it belongs to.
var places, uses = func() (*literal.Set, [][]int) {
	var texts []string
	var uses [][]int
	at := map[string]int{}
	for i, f := range formats {
		for _, t := range append(append([]string(nil), f.starts...), f.needs...) {
			n, ok := at[t]
			if !ok {
				n = len(texts)
				at[t] = n
				texts = append(texts, t)
				uses = append(uses, nil)
			}
			uses[n] = append(uses[n], i)
		}
	}
	return literal.New(texts, false), uses
}()

// Formats returns the known key formats.
func Formats() []Format { return formats }

// Finding is a place in a text that has the shape of a key. It carries the
// position and never the text itself.
type Finding struct {
	ID, Name   string
	Start, End int
	Line       int // counted from 1
	rank       int // the place of the format in the file
}

// Detect returns the places in text that look like a well-known key. It is a
// guess from the shape alone, good for a warning and for nothing more.
func Detect(text []byte) []Finding { return detect(text, false) }

// DetectJoined is Detect for text in which one thing may follow the other
// with nothing between them, as the values of a row do in the file of a
// database. A key whose beginning is telling enough is found there right
// behind a letter, and right before one.
func DetectJoined(text []byte) []Finding { return detect(text, true) }

// telling is how long the beginning of a key has to be to be told from the
// middle of a word: "sk-" is in "task-list".
const telling = 4

func detect(text []byte, joined bool) []Finding {
	var out []Finding
	var seen []progress // for each format; made when it is first needed
	run := 0            // the run of key characters around the last place ends here
	places.Each(text, func(t, place int) bool {
		if seen == nil {
			seen = make([]progress, len(formats))
		}
		for _, i := range uses[t] {
			f, p := &formats[i], &seen[i]
			if f.starts == nil || p.whole {
				p.whole = true
				continue
			}
			start := place - f.before
			if start < 0 {
				continue
			}
			at := f.at
			if joined && places.Len(t) >= telling {
				at = f.joined
			} else if f.edge && start > 0 && wordByte(text[start-1]) {
				continue
			}
			if start < p.end {
				continue
			}
			if run < place {
				run = place
			}
			for run < len(text) && keyByte[text[run]] {
				run++
			}
			// A key does not reach beyond the run it stands in, apart from
			// the few short formats that beginnings lets through.
			stop := min(max(run, start+shortFormat), len(text))
			if m := at.FindIndex(text[start:stop]); m != nil {
				p.end = start + m[1]
				if !f.holds(text[start:p.end]) {
					continue
				}
				out = append(out, Finding{ID: f.ID, Name: f.Name, Start: start, End: p.end, rank: i})
				continue
			}
			// A text made for the purpose can begin a key at every step
			// and never complete one. The search of the whole text takes
			// the same time whatever is in it.
			if p.wasted += stop - start; p.wasted > 2*len(text)+1<<16 {
				p.whole = true
			}
		}
		return true
	})
	for i := range formats {
		f := &formats[i]
		if (f.starts != nil || f.needs != nil) && (seen == nil || !seen[i].whole) {
			continue
		}
		if f.starts != nil { // searched in part already
			out = slices.DeleteFunc(out, func(o Finding) bool { return o.rank == i })
		}
		for _, loc := range f.re.FindAllIndex(text, -1) {
			if f.holds(text[loc[0]:loc[1]]) {
				out = append(out, Finding{ID: f.ID, Name: f.Name, Start: loc[0], End: loc[1], rank: i})
			}
		}
	}
	return onePerPlace(text, out)
}

// holds says whether what the pattern found passes the check of the format, and
// is no stand-in from a document.
func (f *Format) holds(key []byte) bool {
	return !crossedOut(key) && (f.Check == "" || checks[f.Check](key))
}

// crossedOut says whether a key ends in a row of x: ghp_xxxxxxxxxxxx stands in
// documents and in files such as .env.example where the real one belongs.
func crossedOut(key []byte) bool {
	n := 0
	for i := len(key) - 1; i >= 0 && key[i]|0x20 == 'x'; i-- {
		n++
	}
	return n >= 8
}

// progress is what Detect remembers about one format while it goes through a
// text.
type progress struct {
	end    int  // where its last finding ends
	wasted int  // how many characters were looked at for nothing
	whole  bool // search the whole text for it at the end
}

// onePerPlace keeps one finding for each place: at the earliest start, the
// longest match, and of two that are the same length the format that stands
// first in the file. It also counts the lines.
func onePerPlace(text []byte, out []Finding) []Finding {
	sort.Slice(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End > b.End
		}
		return a.rank < b.rank
	})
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

func wordByte(b byte) bool {
	return b >= '0' && b <= '9' || b >= 'A' && b <= 'Z' || b >= 'a' && b <= 'z' || b == '_'
}
