package match

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"io"
	"slices"
	"unicode/utf8"
)

// A view is what a piece of text decodes to through one encoding, with a
// record of where each decoded byte came from. That record lets a secret
// found in the decoded bytes be replaced in the original text exactly, without
// touching its neighbours.
type view struct {
	data []byte
	// from[i] is the offset in the source of the first byte that produced
	// data[i]; to[i] is the offset just after the last one.
	from, to []int32
	form     string
}

// newView returns an empty view with room for n decoded bytes.
func newView(form string, n int) *view {
	return &view{form: form, data: make([]byte, 0, n), from: make([]int32, 0, n), to: make([]int32, 0, n)}
}

// reset empties v for another use, with room for n decoded bytes. A view
// is valid only until the call it was handed to returns (see peel), so a
// decoder that reports many small views fills the same one each time.
func (v *view) reset(form string, n int) *view {
	v.form = form
	v.data = slices.Grow(v.data[:0], n)
	v.from = slices.Grow(v.from[:0], n)
	v.to = slices.Grow(v.to[:0], n)
	return v
}

// same appends bytes that stand for themselves: data[k] came from the one
// source byte at base+k.
func (v *view) same(data []byte, base int) {
	if v == nil || len(data) == 0 {
		return
	}
	n := len(v.data)
	v.data = append(v.data, data...)
	v.from = slices.Grow(v.from, len(data))[:n+len(data)]
	v.to = slices.Grow(v.to, len(data))[:n+len(data)]
	from, to := v.from[n:], v.to[n:]
	for k := range from {
		from[k], to[k] = int32(base+k), int32(base+k+1)
	}
}

// add appends one decoded byte. On a nil view it does nothing: a decoder is
// first run that way, to learn whether it would change anything at all,
// and builds its view only then. Most text decodes to itself, and a view
// costs nine bytes for each byte of text.
func (v *view) add(b byte, from, to int) {
	if v == nil {
		return
	}
	v.data = append(v.data, b)
	v.from = append(v.from, int32(from))
	v.to = append(v.to, int32(to))
}

// maxInflate bounds what a compressed run may expand to.
const maxInflate = 1 << 20

// maxInflateTotal bounds what all compressed runs in one text, at every
// depth, may expand to together. Without it a small text of streams inside
// streams could keep the matcher busy for minutes.
const maxInflateTotal = 8 << 20

// maxInflateTries bounds how many possible starts of a compressed stream are
// tried in one piece of data.
const maxInflateTries = 16

// peel calls yield for every way a part of data decodes through one ordinary
// encoding. minLen is the length of the shortest secret: a view shorter than
// that cannot hold one and is not reported.
//
// A view belongs to the decoder that made it and is valid only until yield
// returns: yield takes what it needs from it and keeps no part of it.
//
// room is how many bytes compressed data may still expand to in this search;
// what is used is taken off it.
func peel(data []byte, minLen int, room *int, yield func(*view)) {
	emit := func(v *view) {
		if len(v.data) >= minLen {
			yield(v)
		}
	}
	peelBinary(data, room, emit)
	if bytes.IndexByte(data, '%') >= 0 {
		peelPercent(data, minLen, emit)
	}
	if bytes.IndexByte(data, '\\') >= 0 {
		peelLines(data, '\\', "escape", unescapeBackslash, emit)
	}
	if bytes.IndexByte(data, '&') >= 0 {
		peelLines(data, '&', "html", unescapeHTML, emit)
	}
	if hasHighByte(data) {
		peelUnicode(data, emit)
	}
	peelBase64(data, minLen, emit)
	peelHex(data, minLen, emit)
	peelBase32(data, minLen, emit)
}

func hasHighByte(data []byte) bool {
	for _, c := range data {
		if c >= 0x80 {
			return true
		}
	}
	return false
}

// ---- compressed and wide-character data -----------------------------------

func peelBinary(data []byte, room *int, emit func(*view)) {
	// A compressed stream is replaced as a whole, from its first byte to its
	// last: what stands before or after it in the same run is left alone. The
	// stream may start anywhere, because a word on the line above can end up
	// in the same base64 run.
	whole := func(form string, out []byte, start, end int) {
		v := &view{form: form, data: out, from: make([]int32, len(out)), to: make([]int32, len(out))}
		for i := range out {
			v.from[i], v.to[i] = int32(start), int32(end)
		}
		emit(v)
	}
	// inflate reads what r expands to, as far as there is room for it.
	inflate := func(r io.Reader) []byte {
		out, _ := io.ReadAll(io.LimitReader(r, int64(min(maxInflate, *room))))
		*room -= len(out)
		return out
	}
	tries := 0
	for off := 0; off+10 < len(data) && tries < maxInflateTries && *room > 0; off++ {
		j := bytes.Index(data[off:], []byte{0x1f, 0x8b, 8})
		if j < 0 {
			break
		}
		off += j
		tries++
		src := bytes.NewReader(data[off:])
		if r, err := gzip.NewReader(src); err == nil {
			r.Multistream(false)
			if out := inflate(r); len(out) > 0 {
				whole("gzip", out, off, len(data)-src.Len())
			}
		}
	}
	tries = 0
	for off := 0; off+6 < len(data) && tries < maxInflateTries && *room > 0; off++ {
		if data[off] != 0x78 || (0x7800|int(data[off+1]))%31 != 0 {
			continue
		}
		tries++
		src := bytes.NewReader(data[off:])
		if r, err := zlib.NewReader(src); err == nil {
			if out := inflate(r); len(out) > 0 {
				whole("zlib", out, off, len(data)-src.Len())
			}
		}
	}
	// UTF-16 text in ASCII range has a zero in every second byte.
	if n := len(data) / 2; n >= 4 {
		var zeroOdd, zeroEven int
		for i := 0; i+1 < len(data); i += 2 {
			if data[i] == 0 {
				zeroEven++
			}
			if data[i+1] == 0 {
				zeroOdd++
			}
		}
		for _, c := range []struct{ zeros, first int }{{zeroOdd, 0}, {zeroEven, 1}} {
			if c.zeros*10 < n*8 {
				continue
			}
			v := newView("utf16", len(data)/2+1)
			for i := c.first; i < len(data); i += 2 {
				v.add(data[i], i-c.first, min(i-c.first+2, len(data)))
			}
			emit(v)
		}
	}
}

// ---- percent-encoding -------------------------------------------------------

func isSpace(c byte) bool { return c == ' ' || c == '\n' || c == '\r' || c == '\t' }

// hexTab and b32Tab give the value of a hex digit, in either case, and of a
// character of the standard base32 alphabet; -1 for every other byte.
var hexTab, b32Tab = func() (h, b [256]int8) {
	for i := range h {
		h[i], b[i] = -1, -1
	}
	for i, c := range "0123456789abcdef" {
		h[c] = int8(i)
	}
	for i, c := range "ABCDEF" {
		h[c] = int8(i + 10)
	}
	for i, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZ234567" {
		b[c] = int8(i)
	}
	return
}()

func unhex(c byte) int { return int(hexTab[c]) }

// peelPercent decodes every run of non-space characters that holds a %XX. A
// run that also holds a + is read a second time with every + as a space, as
// in a submitted form. (A form value with a + and no %XX at all is not decoded
// here: the matcher searches for that spelling of a secret directly, see
// Builder.Add.)
func peelPercent(data []byte, minLen int, emit func(*view)) {
	var scratch view
	for i := 0; i < len(data); {
		for i < len(data) && isSpace(data[i]) {
			i++
		}
		start := i
		encoded, plus := false, false
		for i < len(data) && !isSpace(data[i]) {
			if data[i] == '%' && i+2 < len(data) && unhex(data[i+1]) >= 0 && unhex(data[i+2]) >= 0 {
				encoded = true
			}
			if data[i] == '+' {
				plus = true
			}
			i++
		}
		if !encoded || i-start < minLen {
			continue // decoding never makes a run longer
		}
		for _, plusIsSpace := range []bool{false, true} {
			if plusIsSpace && !plus {
				break
			}
			v := scratch.reset("url", i-start)
			for j := start; j < i; j++ {
				c := data[j]
				if c == '%' && j+2 < i && unhex(data[j+1]) >= 0 && unhex(data[j+2]) >= 0 {
					v.add(byte(unhex(data[j+1])<<4|unhex(data[j+2])), j, j+3)
					j += 2
					continue
				}
				if c == '+' && plusIsSpace {
					c = ' '
				}
				v.add(c, j, j+1)
			}
			emit(v)
		}
	}
}

// ---- escapes that are decoded line by line ---------------------------------

// peelLines decodes every line that holds the trigger byte.
func peelLines(data []byte, trigger byte, form string, decode func(line []byte, base int, v *view) bool, emit func(*view)) {
	var scratch view
	for start := 0; start < len(data); {
		end := bytes.IndexByte(data[start:], '\n')
		if end < 0 {
			end = len(data)
		} else {
			end += start
		}
		line := data[start:end]
		// The first run only asks whether the line would change.
		if bytes.IndexByte(line, trigger) >= 0 && decode(line, start, nil) {
			// An escape may stand for up to four bytes, and the shortest
			// one that does, "&#x80;", is longer than that: a decoded
			// line is never longer than the line.
			v := scratch.reset(form, len(line))
			decode(line, start, v)
			emit(v)
		}
		start = end + 1
	}
}

func hexRun(s []byte, n int) (int, bool) {
	if len(s) < n {
		return 0, false
	}
	v := 0
	for i := 0; i < n; i++ {
		d := unhex(s[i])
		if d < 0 {
			return 0, false
		}
		v = v<<4 | d
	}
	return v, true
}

func (v *view) addRune(r rune, from, to int) {
	if v == nil {
		return
	}
	var buf [4]byte
	n := utf8.EncodeRune(buf[:], r)
	for i := 0; i < n; i++ {
		v.add(buf[i], from, to)
	}
}

// unescapeBackslash undoes the escapes of JSON, JavaScript, C and Python
// strings: \uXXXX (with surrogate pairs), \xXX, and the one-letter escapes.
func unescapeBackslash(line []byte, base int, v *view) bool {
	changed := false
	for i := 0; i < len(line); {
		// Everything up to the next backslash stands for itself.
		if k := bytes.IndexByte(line[i:], '\\'); k != 0 {
			if k < 0 {
				k = len(line) - i
			}
			v.same(line[i:i+k], base+i)
			i += k
			continue
		}
		c := line[i]
		if i+1 >= len(line) {
			v.add(c, base+i, base+i+1)
			i++
			continue
		}
		switch e := line[i+1]; e {
		case 'U':
			// \U0001F600, as Python, Go and C write a character: eight digits.
			if r, ok := hexRun(line[i+2:], 8); ok && r <= utf8.MaxRune {
				v.addRune(rune(r), base+i, base+i+10)
				i += 10
				changed = true
				continue
			}
		case 'u':
			if i+2 < len(line) && line[i+2] == '{' {
				// \u{1F600}, as JavaScript, Rust and Swift write it: one to six digits.
				if n := bytes.IndexByte(line[i+3:min(i+10, len(line))], '}'); n >= 1 {
					if r, ok := hexRun(line[i+3:], n); ok && r <= utf8.MaxRune {
						v.addRune(rune(r), base+i, base+i+n+4)
						i += n + 4
						changed = true
						continue
					}
				}
			}
			if r, ok := hexRun(line[i+2:], 4); ok {
				n := 6
				if r >= 0xD800 && r < 0xDC00 && len(line) >= i+12 && line[i+6] == '\\' && line[i+7] == 'u' {
					if lo, ok := hexRun(line[i+8:], 4); ok && lo >= 0xDC00 && lo < 0xE000 {
						r = 0x10000 + (r-0xD800)<<10 + (lo - 0xDC00)
						n = 12
					}
				}
				v.addRune(rune(r), base+i, base+i+n)
				i += n
				changed = true
				continue
			}
		case 'x':
			if b, ok := hexRun(line[i+2:], 2); ok {
				v.add(byte(b), base+i, base+i+4)
				i += 4
				changed = true
				continue
			}
		case 'n', 'r', 't', 'b', 'f', '"', '\'', '\\', '/':
			out := e
			switch e {
			case 'n':
				out = '\n'
			case 'r':
				out = '\r'
			case 't':
				out = '\t'
			case 'b':
				out = '\b'
			case 'f':
				out = '\f'
			}
			v.add(out, base+i, base+i+2)
			i += 2
			changed = true
			continue
		}
		v.add(c, base+i, base+i+1)
		i++
	}
	return changed
}

var htmlNames = map[string]byte{"amp": '&', "lt": '<', "gt": '>', "quot": '"', "apos": '\''}

// unescapeHTML undoes numeric character references and the five named ones.
func unescapeHTML(line []byte, base int, v *view) bool {
	changed := false
	for i := 0; i < len(line); {
		// Everything up to the next ampersand stands for itself.
		if k := bytes.IndexByte(line[i:], '&'); k != 0 {
			if k < 0 {
				k = len(line) - i
			}
			v.same(line[i:i+k], base+i)
			i += k
			continue
		}
		// The longest reference that is decoded is "&#x10FFFF;", ten bytes.
		if semi := bytes.IndexByte(line[i:min(i+12, len(line))], ';'); semi > 1 {
			if r, ok := htmlRef(line[i+1 : i+semi]); ok {
				v.addRune(r, base+i, base+i+semi+1)
				i += semi + 1
				changed = true
				continue
			}
		}
		v.add(line[i], base+i, base+i+1)
		i++
	}
	return changed
}

// htmlRef returns the character that the body of a character reference stands
// for: "#65", "#x41", or one of the five names. A reference to character 0,
// or to a number that is no character, is not decoded.
func htmlRef(body []byte) (rune, bool) {
	if b, named := htmlNames[string(body)]; named {
		return rune(b), true
	}
	if len(body) < 2 || body[0] != '#' {
		return 0, false
	}
	n, digits := 0, body[1:]
	if digits[0] == 'x' || digits[0] == 'X' {
		h, ok := hexRun(digits[1:], len(digits)-1)
		if !ok || len(digits) < 2 {
			return 0, false
		}
		n = h
	} else {
		for _, d := range digits {
			if d < '0' || d > '9' {
				return 0, false
			}
			n = n*10 + int(d-'0')
		}
	}
	if n < 1 || n > utf8.MaxRune {
		return 0, false
	}
	return rune(n), true
}

// ---- Unicode look-alikes ----------------------------------------------------

func zeroWidth(r rune) bool {
	switch r {
	case 0x200B, 0x200C, 0x200D, 0x200E, 0x200F, 0x2060, 0xFEFF, 0x00AD:
		return true
	}
	return false
}

// peelUnicode drops zero-width characters and turns full-width forms into
// plain ASCII. These two are cheap to undo exactly; other disguises are not attempted.
func peelUnicode(data []byte, emit func(*view)) {
	// The first run only asks whether anything would change.
	if !foldUnicode(data, nil) {
		return
	}
	v := newView("unicode", len(data))
	foldUnicode(data, v)
	emit(v)
}

// foldUnicode writes data to v without its zero-width characters and with
// full-width forms as ASCII, and reports whether that changed anything.
func foldUnicode(data []byte, v *view) bool {
	changed := false
	for i := 0; i < len(data); {
		// A byte below 0xC2 or above 0xF4 begins no character of more than
		// one byte: it is ASCII, or it is not UTF-8 and counts as one byte.
		// Either way it stands for itself.
		j := i
		for j < len(data) && (data[j] < 0xC2 || data[j] > 0xF4) {
			j++
		}
		if j > i {
			v.same(data[i:j], i)
			i = j
			continue
		}
		r, n := utf8.DecodeRune(data[i:])
		switch {
		case zeroWidth(r):
			changed = true
		case r >= 0xFF01 && r <= 0xFF5E:
			v.add(byte(r-0xFEE0), i, i+n)
			changed = true
		default:
			// Also a byte that is not UTF-8: it counts as one byte and is kept.
			for j := 0; j < n; j++ {
				v.add(data[i+j], i, i+n)
			}
		}
		i += n
	}
	return changed
}

// ---- base64 -----------------------------------------------------------------

var b64 = func() (t [256]int8) {
	for i := range t {
		t[i] = -1
	}
	for i, c := range "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789" {
		t[c] = int8(i)
	}
	t['+'], t['/'] = 62, 63
	t['-'], t['_'] = 62, 63 // the URL-safe alphabet
	return
}()

// lineBreak reports how many bytes at data[i:] are a line break followed by
// indentation, as in base64 that was wrapped over lines.
func lineBreak(data []byte, i int) int {
	j := i
	if j < len(data) && data[j] == '\r' {
		j++
	}
	if j >= len(data) || data[j] != '\n' {
		return 0
	}
	j++
	for j < len(data) && (data[j] == ' ' || data[j] == '\t') {
		j++
	}
	return j - i
}

// peelBase64 decodes every run of base64 characters, standard or URL-safe,
// also when the run is wrapped over lines. Text glued in front of an encoded
// value shifts where its groups of four begin, so each run is decoded at all
// four starting points.
func peelBase64(data []byte, minLen int, emit func(*view)) {
	minChars := (minLen*4 + 2) / 3
	var idx []int32
	var scratch view
	flush := func() {
		if len(idx) >= minChars {
			for cut := 0; cut < 4 && cut < len(idx); cut++ {
				emit(decodeBase64(&scratch, data, idx[cut:]))
			}
		}
		idx = idx[:0]
	}
	for i := 0; i < len(data); i++ {
		c := data[i]
		if b64[c] >= 0 {
			idx = append(idx, int32(i))
			continue
		}
		// A wrapped value goes on after the line break and its indentation.
		if n := lineBreak(data, i); n > 0 && i+n < len(data) && b64[data[i+n]] >= 0 {
			i += n - 1
			continue
		}
		flush()
	}
	flush()
}

// decodeBase64 decodes the characters of data that idx lists into v, which
// it empties first.
func decodeBase64(v *view, data []byte, idx []int32) *view {
	n := len(idx)
	v.reset("base64", n*3/4+3)
	for i := 0; i+1 < n; i += 4 {
		var q [4]uint32
		k := 0
		for ; k < 4 && i+k < n; k++ {
			q[k] = uint32(b64[data[idx[i+k]]])
		}
		at := func(j int) int { return int(idx[i+j]) }
		v.add(byte(q[0]<<2|q[1]>>4), at(0), at(1)+1)
		if k > 2 {
			v.add(byte(q[1]<<4|q[2]>>2), at(1), at(2)+1)
		}
		if k > 3 {
			v.add(byte(q[2]<<6|q[3]), at(2), at(3)+1)
		}
	}
	return v
}

// ---- hex --------------------------------------------------------------------

// hexGap reports how many bytes at data[i:] separate two hex pairs in a dump:
// a few of " ,:-" and then an optional "0x".
func hexGap(data []byte, i int) int {
	j := i
	for j < len(data) && j-i < 3 && (data[j] == ' ' || data[j] == ',' || data[j] == ':' || data[j] == '-') {
		j++
	}
	if j+1 < len(data) && data[j] == '0' && (data[j+1] == 'x' || data[j+1] == 'X') {
		j += 2
	}
	return j - i
}

// peelHex decodes runs of hex digits, in either case, with or without
// separators between the pairs.
func peelHex(data []byte, minLen int, emit func(*view)) {
	var scratch view
	// Unbroken runs. A hex digit glued in front shifts the pairs, so both starts are tried.
	for i := 0; i < len(data); {
		if unhex(data[i]) < 0 {
			i++
			continue
		}
		start := i
		for i < len(data) && unhex(data[i]) >= 0 {
			i++
		}
		if i-start >= 2*minLen {
			for cut := 0; cut < 2; cut++ {
				v := scratch.reset("hex", (i-start)/2)
				for j := start + cut; j+1 < i; j += 2 {
					v.add(byte(unhex(data[j])<<4|unhex(data[j+1])), j, j+2)
				}
				emit(v)
			}
		}
	}
	// Pairs with separators: "4A 6F", "4a:6f", "0x4a, 0x6f". A pair stands
	// alone: no hex digit directly before or after it.
	isPair := func(p int) bool {
		return p+1 < len(data) && unhex(data[p]) >= 0 && unhex(data[p+1]) >= 0 &&
			(p+2 >= len(data) || unhex(data[p+2]) < 0) && (p == 0 || unhex(data[p-1]) < 0)
	}
	for i := 0; i < len(data); i++ {
		if !isPair(i) {
			continue
		}
		v := scratch.reset("hex", 0)
		j := i
		for isPair(j) {
			v.add(byte(unhex(data[j])<<4|unhex(data[j+1])), j, j+2)
			g := hexGap(data, j+2)
			j += 2 + g
			if g == 0 {
				break
			}
		}
		emit(v)
		i = j - 1
	}
}

// ---- base32 -----------------------------------------------------------------

func b32val(c byte) int { return int(b32Tab[c]) }

// peelBase32 decodes runs of the standard base32 alphabet.
func peelBase32(data []byte, minLen int, emit func(*view)) {
	minChars := (minLen*8 + 4) / 5
	var scratch view
	for i := 0; i < len(data); {
		if b32val(data[i]) < 0 {
			i++
			continue
		}
		start := i
		for i < len(data) && b32val(data[i]) >= 0 {
			i++
		}
		if i-start < minChars {
			continue
		}
		// A stream may be cut inside a run, so each of the eight positions in
		// a group is tried as the start.
		for cut := 0; cut < 8 && start+cut < i; cut++ {
			v := scratch.reset("base32", (i-start)*5/8+1)
			var acc uint32
			// first is the character that holds the first bits of the next byte.
			bits, first := 0, start+cut
			for j := start + cut; j < i; j++ {
				acc = acc<<5 | uint32(b32val(data[j]))
				bits += 5
				if bits >= 8 {
					bits -= 8
					v.add(byte(acc>>bits), first, j+1)
					acc &= 1<<bits - 1
					first = j + 1
					if bits > 0 {
						first = j // what is left of this character goes into the next byte
					}
				}
			}
			emit(v)
		}
	}
}
