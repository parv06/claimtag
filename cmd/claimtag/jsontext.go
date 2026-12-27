package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"slices"
)

// This file writes a changed object back into the text that it was read from.
// What did not change is copied as it stands there: line breaks, blank lines,
// the way a letter is escaped, a key that is there twice. A file is the same
// again when claimtag's entries are out, and a version control system shows
// those entries and nothing else.

// piece is a value in a text, with the parts of an object or a list. A part of
// an object begins at its key.
type piece struct {
	from, to int
	parts    []piecePart
}

type piecePart struct {
	key  string
	from int
	piece
}

// skipBlanks returns the next place that holds something else than a blank.
func skipBlanks(text []byte, at int) int {
	for at < len(text) && bytes.IndexByte([]byte(" \t\r\n"), text[at]) >= 0 {
		at++
	}
	return at
}

// pieceAt finds the parts of the value that begins at a place. The text is one
// that readObject could read.
func pieceAt(text []byte, at int) piece {
	p := piece{from: at, to: at + 1}
	switch text[at] {
	case '{', '[':
		for i := skipBlanks(text, at+1); ; i = skipBlanks(text, i) {
			if text[i] == ',' {
				i = skipBlanks(text, i+1)
			}
			if text[i] == '}' || text[i] == ']' {
				p.to = i + 1
				return p
			}
			part := piecePart{from: i}
			if text[at] == '{' {
				key := pieceAt(text, i)
				json.Unmarshal(text[key.from:key.to], &part.key)
				i = skipBlanks(text, skipBlanks(text, key.to)+1) // past the colon
			}
			part.piece = pieceAt(text, i)
			p.parts = append(p.parts, part)
			i = part.to
		}
	case '"':
		for ; text[p.to] != '"'; p.to++ {
			if text[p.to] == '\\' {
				p.to++
			}
		}
		p.to++
	default:
		for p.to < len(text) && bytes.IndexByte([]byte(" \t\r\n,]}"), text[p.to]) < 0 {
			p.to++
		}
	}
	return p
}

// rewriter writes a value in the place of the one that a text holds.
type rewriter struct {
	old    []byte
	indent string // what one level is indented with
	out    bytes.Buffer
	err    error
}

// newPart is a part of an object or a list as it is to be. was is its place
// among the parts of the text, or -1. as says that it stays as it is there.
type newPart struct {
	was   int
	as    bool
	key   string
	value any
}

// rewrite puts an object in the place of the one in a text.
func rewrite(o *object, old []byte) ([]byte, error) {
	w := rewriter{old: old, indent: indentOf(old)}
	p := pieceAt(old, skipBlanks(old, len(old)-len(bytes.TrimPrefix(old, byteOrderMark))))
	w.out.Write(old[:p.from])
	w.value(p, o)
	w.out.Write(old[p.to:])
	if w.err != nil {
		return nil, w.err
	}
	if again, err := readObject(w.out.Bytes()); err != nil || !sameJSON(again, o) {
		return nil, errors.New("claimtag cannot make the change without changing something else")
	}
	return w.out.Bytes(), nil
}

func (w *rewriter) read(p piece) any {
	dec := json.NewDecoder(bytes.NewReader(w.old[p.from:p.to]))
	dec.UseNumber()
	v, err := readValue(dec, 0)
	if err != nil {
		w.err = err
	}
	return v
}

// value writes v in the place of a piece.
func (w *rewriter) value(p piece, v any) {
	was := w.read(p)
	if sameJSON(was, v) {
		w.out.Write(w.old[p.from:p.to])
		return
	}
	switch v := v.(type) {
	case *object:
		if o, ok := was.(*object); ok {
			w.parts(p, membersNow(p, o, v))
			return
		}
	case []any:
		if list, ok := was.([]any); ok {
			w.parts(p, itemsNow(list, v))
			return
		}
	}
	line, _, indent := w.lines(p)
	w.fresh(v, indent, line)
}

func (w *rewriter) fresh(v any, indent, line string) {
	if err := writeValue(&w.out, v, indent, line); err != nil {
		w.err = err
	}
}

// membersNow lists the members that an object will have. Of several with the
// same key the last one is in force; the others are left alone.
func membersNow(p piece, was, o *object) (now []newPart) {
	last := map[string]int{}
	for i, m := range p.parts {
		last[m.key] = i
	}
	for i, m := range p.parts {
		if last[m.key] != i {
			now = append(now, newPart{was: i, as: true})
		} else if o.has(m.key) {
			now = append(now, newPart{was: i, value: o.get(m.key)})
		}
	}
	for _, k := range o.keys {
		if !was.has(k) {
			now = append(now, newPart{was: -1, key: k, value: o.get(k)})
		}
	}
	return now
}

// itemsNow finds the items of a list that were there before. Those of others
// are all still there, in the same order, some of them without a hook of
// claimtag that they held.
func itemsNow(was, list []any) (now []newPart) {
	next := 0
	for _, v := range list {
		part := newPart{was: -1, value: v}
		for i := next; i < len(was); i++ {
			left, had := without(was[i])
			theirs := left != nil || !had
			if sameJSON(was[i], v) || theirs && sameJSON(left, v) {
				part.was, next = i, i+1
				break
			}
			if theirs {
				break
			}
		}
		now = append(now, part)
	}
	return now
}

// parts writes an object or a list with the parts that it has now, each as the
// ones around it are written.
func (w *rewriter) parts(p piece, now []newPart) {
	line, end, indent := w.lines(p)
	w.out.WriteByte(w.old[p.from])
	for i, n := range now {
		switch {
		case i == 0 && len(p.parts) > 0:
			w.out.Write(w.old[p.from+1 : p.parts[0].from])
		case i > 0 && n.was > 0:
			w.out.Write(w.old[p.parts[n.was-1].to:p.parts[n.was].from])
		case i > 0:
			w.out.WriteString("," + line)
		default:
			w.out.WriteString(line)
		}
		if n.was < 0 {
			if w.old[p.from] == '{' {
				w.fresh(n.key, indent, line)
				w.out.WriteString(": ")
			}
			w.fresh(n.value, indent, line)
			continue
		}
		part := p.parts[n.was]
		w.out.Write(w.old[part.from:part.piece.from])
		if n.as {
			w.out.Write(w.old[part.piece.from:part.to])
		} else {
			w.value(part.piece, n.value)
		}
	}
	if len(now) > 0 {
		w.out.WriteString(end)
	}
	w.out.WriteByte(w.old[p.to-1])
}

// lines says how a new part of an object or a list is to be written: what
// stands before it, what stands before the closing bracket, and how much
// deeper one level is.
func (w *rewriter) lines(p piece) (line, end, indent string) {
	if n := len(p.parts); n > 0 {
		gap := w.old[p.from+1 : p.parts[0].from]
		if n > 1 {
			gap = w.old[p.parts[n-2].to:p.parts[n-1].from]
			gap = gap[bytes.IndexByte(gap, ',')+1:]
		}
		end = string(w.old[p.parts[n-1].to : p.to-1])
		if i := bytes.LastIndexByte(gap, '\n'); i >= 0 {
			if i > 0 && gap[i-1] == '\r' {
				i--
			}
			return string(gap[i:]), end, w.indent
		}
		if len(gap) == 0 && bytes.Contains(w.old, []byte(`": `)) {
			return " ", end, ""
		}
		return string(gap), end, ""
	}
	// An empty one is written as the file is: with a line for each part, or
	// all on one line.
	text := bytes.TrimSpace(bytes.TrimPrefix(w.old, byteOrderMark))
	if !slices.Contains(text, '\n') && len(text) != p.to-p.from {
		return "", "", ""
	}
	end = "\n"
	if bytes.Contains(w.old, []byte("\r\n")) {
		end = "\r\n"
	}
	from := bytes.LastIndexByte(w.old[:p.from], '\n') + 1
	for from < p.from && (w.old[from] == ' ' || w.old[from] == '\t') {
		end += string(w.old[from])
		from++
	}
	return end + w.indent, end, w.indent
}
