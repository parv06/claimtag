package match

import (
	"bytes"
	"runtime"
	"unicode/utf8"

	"claimtag/internal/atonce"
)

// A client of the vault that has a thousand short texts would have to wait for
// a thousand answers. Join makes a few long texts of them, in such a way that a
// search of those finds what a search of each text by itself finds, no less
// and no more.
//
// Between two texts stand a line break, a zero byte and a line break. A line
// break ends every encoding that the matcher undoes (see lineCut), except for a
// base64 value that is wrapped over lines. That one goes on where the next line
// begins with one of its characters, and a zero byte is none.
//
// Three things the matcher does with a text as a whole, and there the
// neighbours of a text count:
//
//   - It expands only so much compressed data in one search. What each text
//     needs is measured, and texts are joined as long as there is room for all
//     of them. It also tries only so many places where compressed data may
//     begin. A text that can hold some as it stands, not in another encoding,
//     stays alone.
//   - It reads a text as UTF-16 when every second byte is zero. A text with a
//     zero byte stays alone.
//   - It reads a text once more with its look-alikes made plain when it has any
//     (see peelUnicode). Texts that have some are joined with each other only.
var between = []byte("\n\x00\n")

// alone is the length from which a text is not joined with others. There is
// little to win, and it need not be measured.
const alone = 64 << 10

// Joined is a number of texts that are searched as one.
type Joined struct {
	// Parts says which texts they are, by their places in what Join was given.
	Parts []int
	texts [][]byte
}

// Found is what a search finds in one text.
type Found struct {
	Text []byte // with its masks
	Hits []Hit
}

// Join sorts texts into groups of about size bytes. minLen is the length of the
// shortest secret.
func Join(texts [][]byte, minLen, size int) []Joined {
	needs := make([]need, len(texts))
	atonce.Each(len(texts), min(runtime.GOMAXPROCS(0), 8), func(i int) { needs[i] = needOf(texts[i], minLen) })

	var out []Joined
	// The group that is being filled, for texts without look-alikes and for
	// those with some.
	var open [2]struct{ at, size, room int }
	open[0].at, open[1].at = -1, -1
	for i, text := range texts {
		n := needs[i]
		if n.alone {
			out = append(out, Joined{Parts: []int{i}, texts: [][]byte{text}})
			continue
		}
		g := &open[0]
		if n.folds {
			g = &open[1]
		}
		// One stream may expand to maxInflate. As long as that much is left,
		// none is cut short because of what came before it.
		if g.at < 0 || g.size+len(text) > size || g.room+n.room > maxInflateTotal-maxInflate {
			g.at, g.size, g.room = len(out), 0, 0
			out = append(out, Joined{})
		}
		j := &out[g.at]
		j.Parts, j.texts = append(j.Parts, i), append(j.texts, text)
		g.size += len(text) + len(between)
		g.room += n.room
	}
	return out
}

// need is what a search does with one text as a whole.
type need struct {
	alone bool
	folds bool // it has look-alikes
	room  int  // how much compressed data is expanded
}

func needOf(text []byte, minLen int) need {
	if len(text) > alone || bare(text) {
		return need{alone: true}
	}
	var n need
	room := maxInflateTotal
	peel(text, minLen, &room, func(v *view) {
		if v.form == "unicode" {
			n.folds = true
			n.alone = n.alone || bare(v.data)
		}
		expand(v.data, minLen, Depth-1, &room)
	})
	n.room = maxInflateTotal - room
	n.alone = n.alone || n.room > maxInflate
	return n
}

// expand undoes the encodings of data as find does, for nothing but the
// compressed data that comes to light.
func expand(data []byte, minLen, depth int, room *int) {
	if len(data) < minLen {
		return
	}
	if depth == 1 { // what is decoded here is not decoded any further
		peelBinary(data, room, func(*view) {})
		return
	}
	peel(data, minLen, room, func(v *view) { expand(v.data, minLen, depth-1, room) })
}

// bare reports whether data may hold compressed or wide-character data as it
// stands. A stream of gzip and most of zlib begin with a byte that is no text.
// One header of zlib is the two letters below.
func bare(data []byte) bool {
	for _, c := range data {
		if c < ' ' && !isSpace(c) {
			return true
		}
	}
	return !utf8.Valid(data) || bytes.Contains(data, []byte("x^"))
}

// Text is what has to be searched.
func (j Joined) Text() []byte {
	if len(j.texts) == 1 {
		return j.texts[0]
	}
	return bytes.Join(j.texts, between)
}

// Split returns what the search of Text says about each of the texts, in the
// order of Parts. It says no when the answer does not fit to them. That is so
// when a secret holds the very bytes that stand between two texts.
func (j Joined) Split(masked []byte, hits []Hit) ([]Found, bool) {
	rest := masked
	take := func(want []byte) bool {
		fits := bytes.HasPrefix(rest, want)
		if fits {
			rest = rest[len(want):]
		}
		return fits
	}
	out := make([]Found, 0, len(j.texts))
	from := 0 // where the text begins
	for i, text := range j.texts {
		if i > 0 && !take(between) {
			return nil, false
		}
		f := Found{Text: text}
		begin, done := len(masked)-len(rest), 0
		for len(hits) > 0 && hits[0].Start < from+len(text) {
			start, end := hits[0].Start-from, hits[0].End-from
			if start < done || end <= start || end > len(text) || !take(text[done:start]) {
				return nil, false
			}
			// Secrets that share bytes have one place, and all their masks
			// stand there.
			for len(hits) > 0 && hits[0].Start-from == start && hits[0].End-from == end {
				if !take([]byte(hits[0].Mask)) {
					return nil, false
				}
				h := hits[0]
				h.Start, h.End = start, end
				f.Hits, hits = append(f.Hits, h), hits[1:]
			}
			done = end
		}
		if !take(text[done:]) {
			return nil, false
		}
		if len(f.Hits) > 0 {
			f.Text = masked[begin : len(masked)-len(rest)]
		}
		out = append(out, f)
		from += len(text) + len(between)
	}
	return out, len(hits) == 0 && len(rest) == 0
}
