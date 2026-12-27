package detect

import (
	"bytes"
	"sort"
)

// Many programs put a number before each line of a file that they show:
//
//	     1→TEXT      the tools of AI programs that read a file
//	     1	TEXT      the same, cat -n, nl
//	00001| TEXT      1 | TEXT      1: TEXT      1. TEXT      L1: TEXT
//	1:TEXT           grep -n
//	> 1: TEXT        the line that a search has found
//	   1 │ TEXT      programs that draw a frame
//
// A good part of the rules goes by the beginning of a line, or by what a file
// holds and nothing else. So the lines are judged without their numbers, as
// they stand in the file.

// listing is a part of a text in which every line has a number, and each a
// higher one than the line before.
type listing struct {
	from, to int
	first    int    // the number of its first line
	lines    []Line // without the numbers, and with the line breaks
}

// maxListings is how many listings of one text are looked at.
const maxListings = 200

// listings finds them. One line alone can begin with a number for many reasons:
// a token may be 123456:ABC. It counts when the number is 1, or when there are
// spaces in it and the text is from a file whose name is known.
func listings(text []byte, named bool) (out []listing) {
	var open listing
	var sign byte
	last := 0
	done := func() {
		if n := len(open.lines); n > 1 || n == 1 && (open.first == 1 || named && bytes.ContainsAny(text[open.from:open.to], " \t")) {
			out = append(out, open.unspaced(text, sign))
		}
		open = listing{}
	}
	for at := 0; at < len(text) && len(out) < maxListings; {
		next := min(lineEnd(text, at)+1, len(text))
		number, begin, as := lineNumbered(text[at:next])
		if as != sign || number <= last {
			done()
		}
		if as != 0 {
			if len(open.lines) == 0 {
				open.from, open.first, sign = at, number, as
			}
			open.lines = append(open.lines, Line{at + begin, next})
			open.to, last = next, number
		}
		at = next
	}
	done()
	return out
}

// lineNumbered reads the number before a line. begin is where the line itself
// begins, and sign what stands between the two, or 0 when there is no number.
func lineNumbered(line []byte) (number, begin int, sign byte) {
	blank := func(i int) int {
		for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
			i++
		}
		return i
	}
	i := blank(0)
	if i < len(line) && line[i] == '>' {
		i = blank(i + 1)
	}
	if bytes.HasPrefix(line[i:], []byte("Line ")) {
		i += 5
	} else if i < len(line) && line[i] == 'L' {
		i++
	}
	from := i
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		if i-from == 7 {
			return 0, 0, 0
		}
		number = 10*number + int(line[i]-'0')
		i++
	}
	if i == from {
		return 0, 0, 0
	}
	if rest := line[i:]; len(rest) > 1 && rest[0] == '.' && bytes.IndexByte([]byte(" \r\n"), rest[1]) >= 0 {
		return number, i + 1, '.'
	}
	for i < len(line) && line[i] == ' ' {
		i++
	}
	for _, s := range []string{"\t", ":", "|", "→", "│"} {
		if bytes.HasPrefix(line[i:], []byte(s)) {
			return number, i + len(s), s[len(s)-1]
		}
	}
	return 0, 0, 0
}

// unspaced takes off the space that stands between the sign and the text, when
// it does so on every line that is not empty.
func (l listing) unspaced(text []byte, sign byte) listing {
	if sign == '\t' || sign == "→"[2] {
		return l
	}
	for _, line := range l.lines {
		if rest := text[line.Start:line.End]; len(bytes.TrimRight(rest, "\r\n")) > 0 && rest[0] != ' ' {
			return l
		}
	}
	for i, line := range l.lines {
		if line.Start < line.End && text[line.Start] == ' ' {
			l.lines[i].Start++
		}
	}
	return l
}

// unnumbered judges what a listing shows as it would be judged in its file.
func (s *search) unnumbered(l listing, depth int, left *int) {
	p := s.place
	p.unnumbered = true
	if p.is == Secret && l.first != 1 {
		p.is = Whole // the secret is in the first line of such a file
	}
	file := make([]byte, 0, l.to-l.from)
	at := make([]int, len(l.lines)) // where each line begins in file
	for i, line := range l.lines {
		at[i] = len(file)
		file = append(file, s.text[line.Start:line.End]...)
	}
	back := func(i int) int {
		n := sort.SearchInts(at, i+1) - 1
		return l.lines[n].Start + i - at[n]
	}
	for _, f := range look(file, p, false, depth, left) {
		if len(s.out) < maxFinds && f.Start < f.End {
			f.Start, f.End = back(f.Start), back(f.End-1)+1
			s.out = append(s.out, f)
		}
	}
}

// inListing says whether a place is in a part that was judged by unnumbered.
func (s *search) inListing(at int) bool {
	for _, l := range s.listings {
		if l.from <= at && at < l.to {
			return true
		}
	}
	return false
}
