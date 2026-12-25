package match

import "io"

// Writer masks a stream. Text written to it comes out of the underlying
// writer with known secrets replaced by masks.
//
// It holds back a tail of the stream, long enough for the longest secret in
// its longest ordinary encoding, so that a secret split over two writes is
// still found. Close flushes the tail.
//
// One limit follows from working on a stream: a secret inside compressed data
// is found only when the whole compressed run lies within the tail.
type Writer struct {
	m      *Matcher
	w      io.Writer
	buf    []byte
	hits   []Hit
	window int
	err    error
}

// NewWriter returns a Writer that masks what is written to it and passes the
// result to w.
func (m *Matcher) NewWriter(w io.Writer) *Writer {
	return &Writer{m: m, w: w, window: m.streamWindow()}
}

// streamWindow is how much of the stream is held back. The longest ordinary
// encoding of a secret is \uXXXX for every byte, six times its length; two
// layers of base64 on top of that stay well under eight times with the slack.
func (m *Matcher) streamWindow() int {
	if m == nil {
		return 0
	}
	if m.window > 0 {
		return m.window
	}
	w := m.longest*12 + 1024
	if w < 4096 {
		w = 4096
	}
	return w
}

// Write implements io.Writer.
func (w *Writer) Write(p []byte) (int, error) {
	if w.err != nil {
		return 0, w.err
	}
	w.buf = append(w.buf, p...)
	threshold := 4 * w.window
	if threshold < 64*1024 {
		threshold = 64 * 1024
	}
	if w.m != nil && w.m.window > 0 {
		threshold = 2 * w.window
	}
	if len(w.buf) >= threshold {
		w.flush(false)
	}
	if w.err != nil {
		return 0, w.err
	}
	return len(p), nil
}

// Close writes out what was held back. It does not close the underlying writer.
func (w *Writer) Close() error {
	if w.err == nil {
		w.flush(true)
	}
	clear(w.buf)
	w.buf = nil
	return w.err
}

// Hits returns what was replaced so far.
func (w *Writer) Hits() []Hit { return w.hits }

func (w *Writer) flush(final bool) {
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
		w.buf = w.buf[:0]
		return
	}
	spans := resolve(w.m.find(w.buf, Depth))
	// Everything before the commit point is final. The rest is looked at again
	// together with what comes next.
	commit := len(w.buf)
	if !final {
		commit = len(w.buf) - w.window
		for _, s := range spans {
			if s.start < commit && s.end > commit {
				// Do not cut through a secret. The window is longer than any
				// encoded secret, so one that reaches back over the cut is
				// complete and goes out now. Cutting at its start instead would
				// lose the alignment of the encoded run it sits in.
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
		out, w.hits = w.m.emit(out, w.hits, s)
		pos = s.end
	}
	out = append(out, w.buf[pos:commit]...)
	_, w.err = w.w.Write(out)
	rest := copy(w.buf, w.buf[commit:])
	clear(w.buf[rest:])
	w.buf = w.buf[:rest]
}
