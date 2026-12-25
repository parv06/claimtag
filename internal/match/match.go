// Package match finds known secrets in text and replaces them with their masks.
//
// A secret is found by exact comparison only: in the text as it is, and in
// what the text decodes to through the ordinary encodings (see peel.go). The
// matcher never guesses, so it does not raise false alarms; and it does not
// catch a secret that was disguised on purpose.
//
// The originals are held in locked memory outside the Go heap and are compared
// in place. No search structure is built from them.
package match

import (
	"bytes"
	"errors"
	"sort"
	"sync"

	"claimtag/internal/secmem"
)

// Depth is how many encodings deep the matcher looks: 2 finds base64 inside
// base64, 3 finds gzip inside base64 inside a JSON string.
const Depth = 3

// Hit is one replacement. It never holds a value.
type Hit struct {
	ID   string `json:"id"`
	Mask string `json:"mask"`
	// Form says how the secret was written: "plain", "base64", "hex",
	// "base64>gzip" and so on.
	Form string `json:"form"`
}

type pattern struct {
	id, mask string
	value    []byte // lives in locked memory
}

// Builder collects the secrets a Matcher will look for.
type Builder struct {
	items []pattern
	bufs  []*secmem.Buf
}

// Add copies value into locked memory. The caller keeps ownership of value.
func (b *Builder) Add(id, mask string, value []byte) error {
	buf, err := secmem.From(value)
	if err != nil {
		return err
	}
	b.bufs = append(b.bufs, buf)
	b.items = append(b.items, pattern{id: id, mask: mask, value: buf.Bytes()})
	return nil
}

// Build returns the matcher. The Builder must not be used afterwards.
func (b *Builder) Build() *Matcher {
	m := &Matcher{items: b.items, bufs: b.bufs}
	// Longer secrets first, so that a secret that contains another wins.
	sort.SliceStable(m.items, func(i, j int) bool { return len(m.items[i].value) > len(m.items[j].value) })
	if len(m.items) > 0 {
		m.longest = len(m.items[0].value)
		m.shortest = len(m.items[len(m.items)-1].value)
	}
	b.items, b.bufs = nil, nil
	return m
}

// Matcher replaces known secrets with masks. It is safe for concurrent use
// until Close.
type Matcher struct {
	// mu keeps Close from wiping the secrets while a call is comparing
	// against them.
	mu                sync.RWMutex
	closed            bool
	items             []pattern
	bufs              []*secmem.Buf
	longest, shortest int
	window            int // overrides the stream window; for tests
}

// Close wipes the secrets the matcher holds.
func (m *Matcher) Close() {
	if m == nil {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for _, b := range m.bufs {
		b.Free()
	}
	m.items, m.bufs = nil, nil
	m.closed = true
}

// ErrClosed is returned when a matcher is used after Close, which happens
// when the vault locks.
var ErrClosed = errors.New("the vault was locked")

// Len returns the number of secrets the matcher knows.
func (m *Matcher) Len() int {
	if m == nil {
		return 0
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	return len(m.items)
}

// span is a stretch of text that gives away one or more secrets.
type span struct {
	start, end int
	items      []int
	form       string
}

// Mask returns text with every known secret replaced by its mask, and what
// was replaced. The whole text is examined at once. After Close it returns
// nothing at all: text is never passed on unexamined.
func (m *Matcher) Mask(text []byte) ([]byte, []Hit) {
	out, hits, _ := m.TryMask(text)
	return out, hits
}

// TryMask is Mask, and reports false when the matcher was closed.
func (m *Matcher) TryMask(text []byte) ([]byte, []Hit, bool) {
	if m == nil {
		return append([]byte(nil), text...), nil, true
	}
	m.mu.RLock()
	defer m.mu.RUnlock()
	if m.closed {
		return nil, nil, false
	}
	out, hits := m.mask(text)
	return out, hits, true
}

func (m *Matcher) mask(text []byte) ([]byte, []Hit) {
	if len(m.items) == 0 {
		return append([]byte(nil), text...), nil
	}
	spans := resolve(m.find(text, Depth))
	if len(spans) == 0 {
		return append([]byte(nil), text...), nil
	}
	out := make([]byte, 0, len(text))
	var hits []Hit
	pos := 0
	for _, s := range spans {
		out = append(out, text[pos:s.start]...)
		out, hits = m.emit(out, hits, s)
		pos = s.end
	}
	return append(out, text[pos:]...), hits
}

func (m *Matcher) emit(out []byte, hits []Hit, s span) ([]byte, []Hit) {
	for _, i := range s.items {
		out = append(out, m.items[i].mask...)
		hits = append(hits, Hit{ID: m.items[i].id, Mask: m.items[i].mask, Form: s.form})
	}
	return out, hits
}

// find returns every place in data that gives away a secret, directly or
// through up to depth encodings. Spans may overlap; resolve sorts that out.
func (m *Matcher) find(data []byte, depth int) []span {
	var spans []span
	if len(data) < m.shortest {
		return nil
	}
	for i, it := range m.items {
		for from := 0; from+len(it.value) <= len(data); {
			j := bytes.Index(data[from:], it.value)
			if j < 0 {
				break
			}
			spans = append(spans, span{start: from + j, end: from + j + len(it.value), items: []int{i}, form: "plain"})
			from += j + len(it.value)
		}
	}
	if depth == 0 {
		return spans
	}
	peel(data, m.shortest, func(v *view) {
		for _, s := range m.find(v.data, depth-1) {
			form := v.form
			if s.form != "plain" {
				form += ">" + s.form
			}
			spans = append(spans, span{start: int(v.from[s.start]), end: int(v.to[s.end-1]), items: s.items, form: form})
		}
	})
	return spans
}

// resolve sorts spans and joins the ones that overlap, so that every byte
// that gives away a secret is replaced exactly once.
func resolve(spans []span) []span {
	if len(spans) < 2 {
		return spans
	}
	sort.SliceStable(spans, func(i, j int) bool {
		if spans[i].start != spans[j].start {
			return spans[i].start < spans[j].start
		}
		return spans[i].end > spans[j].end
	})
	out := spans[:1]
	for _, s := range spans[1:] {
		cur := &out[len(out)-1]
		if s.start >= cur.end {
			out = append(out, s)
			continue
		}
		if s.end <= cur.end {
			continue // inside a span that is replaced anyway
		}
		// A partial overlap: two secrets share bytes of an encoded run. Replace both together.
		cur.end = s.end
		for _, i := range s.items {
			if !contains(cur.items, i) {
				cur.items = append(append([]int(nil), cur.items...), i)
			}
		}
	}
	return out
}

func contains(list []int, x int) bool {
	for _, v := range list {
		if v == x {
			return true
		}
	}
	return false
}
