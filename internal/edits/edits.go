// Package edits describes changes to a text by their places, for a program
// that has the text already. The browser extension puts masks into a page:
// it is told what goes where, and no text travels back.
package edits

import (
	"sort"
	"unicode/utf8"
)

// Edit is one change.
type Edit struct {
	// Start and End are the place of what goes. JavaScript counts text in
	// UTF-16 code units, and so do they once ToUTF16 has gone over them.
	Start int `json:"start"`
	End   int `json:"end"`
	// With is what takes its place: a mask, or a note.
	With string `json:"with"`
	// Name says what it was, and never its value: the secret's name in the
	// vault, or what the value looks like.
	Name string `json:"name"`
}

// ToUTF16 turns places that are counted in bytes of text into places that are
// counted in UTF-16 code units. A place inside a character moves outwards, so
// that nothing of what was to go stays.
func ToUTF16(text string, list []Edit) {
	type place struct {
		at  *int
		end bool
	}
	places := make([]place, 0, 2*len(list))
	for i := range list {
		places = append(places, place{&list[i].Start, false}, place{&list[i].End, true})
	}
	sort.SliceStable(places, func(i, j int) bool { return *places[i].at < *places[j].at })
	pos, units := 0, 0
	for _, p := range places {
		for pos < *p.at && pos < len(text) {
			r, size := utf8.DecodeRuneInString(text[pos:])
			if pos+size > *p.at && !p.end {
				break // the place is inside this character: begin before it
			}
			pos += size
			units++
			if r > 0xFFFF {
				units++
			}
		}
		*p.at = units
	}
}
