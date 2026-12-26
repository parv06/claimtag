package match

import (
	"bytes"
	"io"
	"unicode/utf8"
)

// Writer masks a stream. Text written to it comes out of the underlying
// writer with known secrets replaced by masks.
//
// It holds back what may still become part of a match, so that a secret split
// over two writes is found. Two rules decide how much that is:
//
//   - When the text so far ends with a line break, only what can reach across
//     that break is held back (see lineCut). A stream of lines, such as
//     server-sent events, passes without delay.
//   - Otherwise text is collected, and when enough has come, all of it goes
//     out except a tail that is long enough for the longest secret in its
//     longest ordinary encoding.
//
// Close writes out what is left.
//
// One limit follows from working on a stream: compressed or wide-character
// data that is not wrapped in another encoding is examined only as far as it
// lies in what is held back at one time.
type Writer struct {
	m      *Matcher
	w      io.Writer
	buf    []byte
	hits   []Hit
	window int // the tail that is kept when collected text goes out
	limit  int // how much is collected before that happens
	gone   int // how much of what was written has gone out
	err    error
	// binary: what is held back has a byte that ordinary text does not have.
	// high: it has a byte outside ASCII.
	binary, high bool
	scans        int // how often the buffer was searched; for tests
}

// NewWriter returns a Writer that masks what is written to it and passes the
// result to w.
func (m *Matcher) NewWriter(w io.Writer) *Writer {
	window := m.streamWindow()
	limit := max(4*window, 64*1024)
	if m != nil && m.window > 0 {
		limit = 2 * window // tests, which want many small steps
	}
	return &Writer{m: m, w: w, window: window, limit: limit}
}

// streamWindow is the tail that is held back. The longest ordinary encoding
// of a secret is \uXXXX for every byte, six times its length; two layers of
// base64 on top of that stay under twelve times.
func (m *Matcher) streamWindow() int {
	if m == nil {
		return 0
	}
	if m.window > 0 {
		return m.window
	}
	return max(m.longest*12+1024, 4096)
}

// How much of the buffer a flush may write out.
const (
	cutTail = iota // all but the tail
	cutLine        // what cannot reach across the line break at the end
	cutEnd         // everything: the stream is closed
)

// Write implements io.Writer.
func (w *Writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	w.buf = append(w.buf, p...)
	w.note(p)
	switch {
	case w.m == nil, len(w.buf) >= w.limit:
		w.flush(cutTail)
	case len(w.buf) > 0 && w.buf[len(w.buf)-1] == '\n':
		w.flush(cutLine)
	}
	if w.err != nil {
		return 0, w.err
	}
	return len(p), nil
}

// Close writes out what was held back. It does not close the underlying writer.
func (w *Writer) Close() error {
	if w.err == nil {
		w.flush(cutEnd)
	}
	clear(w.buf)
	w.buf = nil
	return w.err
}

// Hits returns what was replaced so far.
func (w *Writer) Hits() []Hit { return w.hits }

// Passed returns how many bytes of what was written have been searched to the
// end and gone out, with a mask in place of every secret in them.
func (w *Writer) Passed() int { return w.gone }

// note records what kind of bytes p adds to the buffer.
func (w *Writer) note(p []byte) {
	for _, c := range p {
		switch {
		case c >= 0x80:
			w.high = true
		case c < 0x20 && c != '\n' && c != '\r' && c != '\t', c == 0x7f:
			w.binary = true
		}
	}
}

func (w *Writer) flush(how int) {
	if w.m != nil {
		w.m.mu.RLock()
		defer w.m.mu.RUnlock()
		if w.m.closed {
			// The vault locked in the middle of the stream. What is left is
			// dropped, not passed on unexamined.
			clear(w.buf)
			w.buf = w.buf[:0]
			w.err = ErrClosed
			return
		}
	}
	if w.m == nil || len(w.m.items) == 0 {
		_, w.err = w.w.Write(w.buf)
		w.gone += len(w.buf)
		w.buf = w.buf[:0]
		w.binary, w.high = false, false
		return
	}
	// Everything before the commit point is final. The rest is looked at again
	// together with what comes next.
	commit := len(w.buf)
	switch how {
	case cutTail:
		commit = len(w.buf) - w.window
	case cutLine:
		if commit = w.lineCut(); commit == 0 {
			return
		}
	}
	w.scans++
	spans := resolve(w.m.search(w.buf))
	if how != cutEnd {
		for _, s := range spans {
			if s.start < commit && s.end > commit {
				// Do not cut through a secret. One that reaches back over the
				// cut is complete and goes out now. Cutting at its start
				// instead would lose the alignment of the encoded run it sits in.
				commit = s.end
			}
		}
	}
	out := make([]byte, 0, commit)
	pos := 0
	for _, s := range spans {
		if s.end > commit {
			break
		}
		out = append(out, w.buf[pos:s.start]...)
		out, w.hits = w.m.emit(out, w.hits, s, w.gone)
		pos = s.end
	}
	out = append(out, w.buf[pos:commit]...)
	_, w.err = w.w.Write(out)
	w.gone += commit
	rest := copy(w.buf, w.buf[commit:])
	clear(w.buf[rest:])
	w.buf = w.buf[:rest]
	w.binary, w.high = false, false
	w.note(w.buf)
}

// lineCut says how much of the buffer may go out when the buffer ends with a
// line break; 0 means nothing.
//
// A line break ends every encoding the matcher undoes: a percent-encoded run
// ends at any space, escapes and character references are read line by line,
// hex pairs and base32 do not continue on the next line. Two things can reach
// from before the break to after it: a base64 value that is wrapped over
// lines, and a secret that itself holds a line break. Where either may have
// begun, the buffer is kept from there on. What stands before can never
// become part of a later match, and goes out at once.
//
// The caller holds the matcher's lock.
func (w *Writer) lineCut() int {
	if w.binary || (w.high && !isText(w.buf)) {
		// Compressed or wide-character data: a byte in it that happens to be
		// a line break ends nothing.
		return 0
	}
	if w.high && len(w.m.tails) > 0 {
		// A secret of several lines may stand here in full-width letters or
		// with zero-width characters in it. The comparison below would not
		// see that.
		return 0
	}
	n := len(w.buf)
	// No encoded secret is longer than the tail that the other rule keeps:
	// what stands before that tail may go in any case.
	lo := max(0, n-w.window)
	tail := w.buf[lo:]
	keep := lo + openRun(tail)
	if w.high {
		// The matcher also reads the text with zero-width characters taken
		// out and full-width letters made plain. A wrapped value may be open
		// in that reading and not in the text as it is.
		peelUnicode(tail, func(v *view) {
			if k := openRun(v.data); k < len(v.data) {
				keep = min(keep, lo+int(v.from[k]))
			}
		})
	}
	if keep == lo {
		// The value began before the tail, or the buffer begins with it:
		// nothing can go out at this line break. Once enough has come, the
		// other rule lets go of what lies before the tail, with one search
		// for all of it and not one for every line.
		return 0
	}
	for _, t := range w.m.tails {
		if t.k <= n && n-t.k < keep && bytes.Equal(w.buf[n-t.k:], w.m.items[t.item].value[:t.k]) {
			keep = n - t.k
		}
	}
	return keep
}

// isText reports whether p is UTF-8. Up to three bytes at its start may be
// the end of a character that an earlier cut went through.
func isText(p []byte) bool {
	for i := 0; i < 3 && len(p) > 0 && p[0]&0xC0 == 0x80; i++ {
		p = p[1:]
	}
	return utf8.Valid(p)
}

// openRun returns where the base64 value starts that the line break at the
// end of data may be in the middle of: the base64 characters directly before
// the break, and those of the lines above that a break and indentation join
// them to, as lineBreak has it. It returns len(data) when no base64 character
// stands before the break. data ends with a line feed.
func openRun(data []byte) int {
	i := len(data) - 1
	if i > 0 && data[i-1] == '\r' {
		i--
	}
	start := len(data)
	for {
		j := i
		for j > 0 && b64[data[j-1]] >= 0 {
			j--
		}
		if j == i {
			return start
		}
		start = j
		k := j
		for k > 0 && (data[k-1] == ' ' || data[k-1] == '\t') {
			k--
		}
		if k == 0 || data[k-1] != '\n' {
			return start
		}
		k--
		if k > 0 && data[k-1] == '\r' {
			k--
		}
		i = k
	}
}
