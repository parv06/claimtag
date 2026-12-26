package detect

import (
	"bytes"
	"sort"
)

// SearchBinary searches data that is not text: a compiled program, a
// database, the notes that a camera or a program left in a picture. It looks
// at the runs of readable characters in it, and says where in the data a find
// stands. See Options.Scraps for what counts.
func SearchBinary(data []byte, opt Options) []Find {
	text, runs := readable(data)
	if len(text) == 0 {
		return nil
	}
	back := func(pos int) int {
		i := sort.Search(len(runs), func(i int) bool { return runs[i].text > pos }) - 1
		return min(runs[i].data+(pos-runs[i].text)*runs[i].step, len(data))
	}
	opt.Scraps = true
	out := Search(text, opt)
	for i := range out {
		f := &out[i]
		f.Start, f.End = back(f.Start), back(f.End-1)+1
		f.Line = 1 + bytes.Count(data[:f.Start], []byte{'\n'})
	}
	return out
}

// Readable returns the runs of readable characters in data, each on lines of
// its own.
func Readable(data []byte) []byte {
	text, _ := readable(data)
	return text
}

// minRun is the shortest run of readable characters that is looked at. Eight
// in a row are rare in data that is random, and no key is shorter.
const minRun = 8

// run is a run of readable characters: where it begins in the text that is
// searched and in the data, and how many bytes a character takes there.
type run struct{ text, data, step int }

func printable(c byte) bool {
	return c >= ' ' && c <= '~' || c == '\t' || c == '\n' || c == '\r'
}

// readable collects the runs of readable characters, each on lines of its
// own. A run of UTF-16 has a zero byte after each character.
func readable(data []byte) (text []byte, runs []run) {
	for i := 0; i < len(data); {
		if !printable(data[i]) {
			i++
			continue
		}
		end := i + 1
		for end < len(data) && printable(data[end]) {
			end++
		}
		if end-i >= minRun {
			runs = append(runs, run{len(text), i, 1})
			text = append(append(text, data[i:end]...), '\n')
			i = end
			continue
		}
		// The last character of a short run may begin one of UTF-16.
		wide := end - 1
		n := 0
		for wide+2*n+1 < len(data) && printable(data[wide+2*n]) && data[wide+2*n+1] == 0 {
			n++
		}
		if n < minRun {
			i = end
			continue
		}
		runs = append(runs, run{len(text), wide, 2})
		for k := range n {
			text = append(text, data[wide+2*k])
		}
		text = append(text, '\n')
		i = wide + 2*n
	}
	return text, runs
}
