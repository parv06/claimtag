package lsp

import (
	"sort"
	"unicode/utf8"
)

// lines knows where each line of a text starts, and turns a place in the
// text (a count of bytes) into the line and character an editor speaks of,
// and back.
//
// The protocol counts a character in UTF-16 code units unless the editor
// and the server agreed on UTF-8: a letter outside the Basic Multilingual
// Plane is then two characters, and four in UTF-8. A line ends at "\n",
// "\r\n" or a single "\r", as the protocol says.
type lines struct {
	text   string
	starts []int // where each line starts
	utf8   bool  // characters are counted in bytes
}

func newLines(text string, utf8Positions bool) *lines {
	l := &lines{text: text, starts: []int{0}, utf8: utf8Positions}
	for i := 0; i < len(text); i++ {
		switch text[i] {
		case '\n':
			l.starts = append(l.starts, i+1)
		case '\r':
			if i+1 < len(text) && text[i+1] == '\n' {
				i++
			}
			l.starts = append(l.starts, i+1)
		}
	}
	return l
}

// bounds returns where a line starts and where its text ends, the line
// break not included.
func (l *lines) bounds(line int) (int, int) {
	start := l.starts[line]
	end := len(l.text)
	if line+1 < len(l.starts) {
		end = l.starts[line+1]
		for end > start && (l.text[end-1] == '\n' || l.text[end-1] == '\r') {
			end--
		}
	}
	return start, end
}

// offset returns the place in the text of a line and character. A line past
// the last one is the end of the text, and a character past the end of its
// line is the end of that line: the protocol asks for both.
func (l *lines) offset(line, char int) int {
	if line < 0 {
		return 0
	}
	if line >= len(l.starts) {
		return len(l.text)
	}
	start, end := l.bounds(line)
	if char <= 0 {
		return start
	}
	if l.utf8 {
		return min(start+char, end)
	}
	at := start
	for units := 0; at < end; {
		r, size := utf8.DecodeRuneInString(l.text[at:end])
		units++
		if r >= 0x10000 {
			units++
		}
		if units > char {
			break // the character lies inside this letter, or is this letter
		}
		at += size
	}
	return at
}

// A walker turns places in a text into positions. Places are mostly asked for
// in their order, and a line can be as long as the file, so it goes on from the
// place before when that is on the same line.
type walker struct {
	*lines
	at, char int
}

func (l *lines) walk() *walker { return &walker{lines: l} }

// position returns the line and character of a place in the text.
func (w *walker) position(at int) place {
	at = max(0, min(at, len(w.text)))
	line := sort.Search(len(w.starts), func(i int) bool { return w.starts[i] > at }) - 1
	start := w.starts[line]
	if w.utf8 {
		return place{line, at - start}
	}
	i, char := start, 0
	if w.at >= start && w.at <= at {
		i, char = w.at, w.char
	}
	for i < at {
		r, size := utf8.DecodeRuneInString(w.text[i:])
		char++
		if r >= 0x10000 {
			char++
		}
		i += size
	}
	w.at, w.char = i, char
	return place{line, char}
}

// span returns a piece of the text as a range.
func (w *walker) span(start, end int) span {
	return span{Start: w.position(start), End: w.position(end)}
}
