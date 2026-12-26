package match

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// These tests look at each decoder by itself: at the bytes it decodes, and at
// the place in the source that every decoded byte is said to come from. That
// place decides which characters are replaced by a mask, so it is checked
// byte for byte.

// seen is one decoded view, in a form that compares and prints well.
type seen struct {
	form string
	data string
	// span[i] is where data[i] came from: the half-open range [from, to).
	span [][2]int
}

func (s seen) String() string { return fmt.Sprintf("%s %q %v", s.form, s.data, s.span) }

func collect(run func(emit func(*view))) []seen {
	var out []seen
	run(func(v *view) {
		s := seen{form: v.form, data: string(v.data)}
		if len(v.from) != len(v.data) || len(v.to) != len(v.data) {
			panic("a view whose record of places does not match its bytes")
		}
		for i := range v.data {
			s.span = append(s.span, [2]int{int(v.from[i]), int(v.to[i])})
		}
		out = append(out, s)
	})
	return out
}

// sp writes spans as pairs: sp(0, 2, 2, 4) is [0,2) and [2,4).
func sp(n ...int) [][2]int {
	var out [][2]int
	for i := 0; i+1 < len(n); i += 2 {
		out = append(out, [2]int{n[i], n[i+1]})
	}
	return out
}

// each gives every one of n bytes the same span.
func each(n, from, to int) [][2]int {
	out := make([][2]int, n)
	for i := range out {
		out[i] = [2]int{from, to}
	}
	return out
}

func same(t *testing.T, name string, got, want []seen) {
	t.Helper()
	if len(got) == 0 && len(want) == 0 {
		return
	}
	if !reflect.DeepEqual(got, want) {
		var g, w strings.Builder
		for _, s := range got {
			fmt.Fprintf(&g, "\n    %v", s)
		}
		for _, s := range want {
			fmt.Fprintf(&w, "\n    %v", s)
		}
		t.Errorf("%s:\n  got:%s\n  want:%s", name, g.String(), w.String())
	}
}

// ---- percent-encoding -------------------------------------------------------

func TestPercentRuns(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		minLen int
		want   []seen
	}{
		{"every kind of space ends a run", "a%41 b%42\nc%43\td%44\re%45", 2, []seen{
			{"url", "aA", sp(0, 1, 1, 4)},
			{"url", "bB", sp(5, 6, 6, 9)},
			{"url", "cC", sp(10, 11, 11, 14)},
			{"url", "dD", sp(15, 16, 16, 19)},
			{"url", "eE", sp(20, 21, 21, 24)},
		}},
		{"a plus is read as itself and as a space", "x+y%2Bz", 2, []seen{
			{"url", "x+y+z", sp(0, 1, 1, 2, 2, 3, 3, 6, 6, 7)},
			{"url", "x y+z", sp(0, 1, 1, 2, 2, 3, 3, 6, 6, 7)},
		}},
		// The matcher searches for this spelling of a secret directly: see Builder.Add.
		{"a plus without any escape is not decoded", "p+q r+s%", 2, nil},
		{"an escape cut off at the end of the text", "%41%4", 2, []seen{
			{"url", "A%4", sp(0, 3, 3, 4, 4, 5)},
		}},
		{"an escape cut off at the end of a run", "%41%4 %42%", 2, []seen{
			{"url", "A%4", sp(0, 3, 3, 4, 4, 5)},
			{"url", "B%", sp(6, 9, 9, 10)},
		}},
		{"nothing that is an escape", "%4g%zz% 100%", 2, nil},
		{"a first digit of zero", "q%0Ar", 2, []seen{{"url", "q\nr", sp(0, 1, 1, 4, 4, 5)}}},
		{"a second digit of zero", "s%40t", 2, []seen{{"url", "s@t", sp(0, 1, 1, 4, 4, 5)}}},
		{"both cases of hex", "%4a%4A%ff%FF", 2, []seen{{"url", "JJ\xff\xff", sp(0, 3, 3, 6, 6, 9, 9, 12)}}},
		{"a run as long as the shortest secret is decoded", "ab %41", 3, []seen{{"url", "A", sp(3, 6)}}},
		{"a run shorter than the shortest secret is not", "ab %41", 4, nil},
	}
	for _, c := range cases {
		got := collect(func(emit func(*view)) { peelPercent([]byte(c.in), c.minLen, emit) })
		same(t, c.name, got, c.want)
	}
}

// ---- backslash escapes ------------------------------------------------------

func TestBackslashEscapes(t *testing.T) {
	const base = 100 // the line starts here in the text
	fffd := "\xef\xbf\xbd"
	emoji := "\xf0\x9f\x98\x80"
	kept := func(s string) [][2]int { // every byte stands for itself
		var out [][2]int
		for i := range s {
			out = append(out, [2]int{base + i, base + i + 1})
		}
		return out
	}
	cases := []struct {
		name    string
		line    string
		data    string
		span    [][2]int
		changed bool
	}{
		{"eight digits after a capital U", `\U0001F600`, emoji, each(4, 100, 110), true},
		{"eight digits in small letters, and text after", `\U0001f600x`, emoji + "x", append(each(4, 100, 110), sp(110, 111)...), true},
		{"eight digits for an ordinary letter", `\U00000041`, "A", sp(100, 110), true},
		{"the last character there is", `\U0010FFFF`, "\xf4\x8f\xbf\xbf", each(4, 100, 110), true},
		{"eight digits past the last character are kept", `\U00110000`, `\U00110000`, kept(`\U00110000`), false},
		{"seven digits after a capital U are kept", `\U0001F60`, `\U0001F60`, kept(`\U0001F60`), false},
		{"digits in braces", `\u{1F600}`, emoji, each(4, 100, 109), true},
		{"two digits in braces, and text after", `\u{e9}b`, "\xc3\xa9b", append(each(2, 100, 106), sp(106, 107)...), true},
		{"one digit in braces", `\u{9}`, "\t", sp(100, 105), true},
		{"six digits in braces", `\u{10FFFF}`, "\xf4\x8f\xbf\xbf", each(4, 100, 110), true},
		{"half a pair in braces", `\u{d800}`, fffd, each(3, 100, 108), true},
		{"empty braces are kept", `\u{}`, `\u{}`, kept(`\u{}`), false},
		{"seven digits in braces are kept", `\u{1234567}`, `\u{1234567}`, kept(`\u{1234567}`), false},
		{"braces past the last character are kept", `\u{110000}`, `\u{110000}`, kept(`\u{110000}`), false},
		{"braces with a wrong digit are kept", `\u{4g}`, `\u{4g}`, kept(`\u{4g}`), false},
		{"braces that are not closed are kept", `\u{41`, `\u{41`, kept(`\u{41`), false},
		{"\\u in the middle", `a\u0041b`, "aAb", sp(100, 101, 101, 107, 107, 108), true},
		// An escape that does not stand at the start of the line: its place in
		// the text is the line's start plus its own, not the line's start alone.
		{"eight digits after plain text", `ab\U00000041`, "abA", sp(100, 101, 101, 102, 102, 112), true},
		{"digits in braces after plain text", `ab\u{e9}`, "ab\xc3\xa9", append(sp(100, 101, 101, 102), each(2, 102, 108)...), true},
		{"\\x twice", `\x41\x7a`, "Az", sp(100, 104, 104, 108), true},
		{"the one-letter escapes", `\n\r\t\b\f\"\'\\\/`, "\n\r\t\b\f\"'\\/",
			sp(100, 102, 102, 104, 104, 106, 106, 108, 108, 110, 110, 112, 112, 114, 114, 116, 116, 118), true},
		{"an escape after plain text", `ab\n`, "ab\n", sp(100, 101, 101, 102, 102, 104), true},
		{"an unknown escape is kept", `\q`, `\q`, sp(100, 101, 101, 102), false},
		{"a backslash at the end is kept", `ab\`, `ab\`, sp(100, 101, 101, 102, 102, 103), false},
		{"\\u with a wrong digit is kept", `\u00zz`, `\u00zz`, sp(100, 101, 101, 102, 102, 103, 103, 104, 104, 105, 105, 106), false},
		{"\\u cut off is kept", `\u00`, `\u00`, sp(100, 101, 101, 102, 102, 103, 103, 104), false},
		{"\\x with a wrong digit is kept", `\xg1`, `\xg1`, sp(100, 101, 101, 102, 102, 103, 103, 104), false},
		{"four digits after a capital U are no escape", `\U0041`, `\U0041`, sp(100, 101, 101, 102, 102, 103, 103, 104, 104, 105, 105, 106), false},
		{"a surrogate pair", `\ud83d\ude00`, "\xf0\x9f\x98\x80", each(4, 100, 112), true},
		{"a surrogate pair in capitals", `\uD83D\uDE00`, "\xf0\x9f\x98\x80", each(4, 100, 112), true},
		{"the lowest pair", `\ud800\udc00`, "\xf0\x90\x80\x80", each(4, 100, 112), true},
		{"the highest pair", `\udbff\udfff`, "\xf4\x8f\xbf\xbf", each(4, 100, 112), true},
		{"a pair after plain text", `ab\ud83d\ude00`, "ab\xf0\x9f\x98\x80", append(sp(100, 101, 101, 102), each(4, 102, 114)...), true},
		{"a first half at the end of the line", `\ud83d`, fffd, each(3, 100, 106), true},
		{"a first half and an ordinary character", `\ud83d\u0041`, fffd + "A", append(each(3, 100, 106), sp(106, 112)...), true},
		{"a first half and plain text", `\ud83dabcdef`, fffd + "abcdef",
			append(each(3, 100, 106), sp(106, 107, 107, 108, 108, 109, 109, 110, 110, 111, 111, 112)...), true},
		{"a first half and another kind of escape", `\ud83d\x4142`, fffd + "A42", append(each(3, 100, 106), sp(106, 110, 110, 111, 111, 112)...), true},
		{"two second halves", `\udc00\udc00`, fffd + fffd, append(each(3, 100, 106), each(3, 106, 112)...), true},
		{"an ordinary character and a second half", `\u0041\udc00`, "A" + fffd, append(sp(100, 106), each(3, 106, 112)...), true},
		{"a first half and the character after the second halves", `\ud83d\ue000`, fffd + "\xee\x80\x80", append(each(3, 100, 106), each(3, 106, 112)...), true},
		{"a first half and a cut-off second half", `\ud83d\ude0`, fffd + `\ude0`,
			append(each(3, 100, 106), sp(106, 107, 107, 108, 108, 109, 109, 110, 110, 111)...), true},
	}
	for _, c := range cases {
		v := &view{form: "escape"}
		changed := unescapeBackslash([]byte(c.line), base, v)
		got := collect(func(emit func(*view)) { emit(v) })
		same(t, c.name, got, []seen{{"escape", c.data, c.span}})
		if changed != c.changed {
			t.Errorf("%s: changed = %v, want %v", c.name, changed, c.changed)
		}
	}
}

// ---- HTML character references ---------------------------------------------

func TestHTMLReferences(t *testing.T) {
	const base = 50
	plain := func(s string) [][2]int { // every byte stands for itself
		var out [][2]int
		for i := range s {
			out = append(out, [2]int{base + i, base + i + 1})
		}
		return out
	}
	kept := func(name, s string) struct {
		name, line, data string
		span             [][2]int
		changed          bool
	} {
		return struct {
			name, line, data string
			span             [][2]int
			changed          bool
		}{name, s, s, plain(s), false}
	}
	cases := []struct {
		name, line, data string
		span             [][2]int
		changed          bool
	}{
		{"decimal in the middle", "a&#65;b", "aAb", sp(50, 51, 51, 56, 56, 57), true},
		{"hex in both cases", "&#x41;&#X4a;&#x4A;", "AJJ", sp(50, 56, 56, 62, 62, 68), true},
		{"the five names", "&amp;&lt;&gt;&quot;&apos;", "&<>\"'", sp(50, 55, 55, 59, 59, 63, 63, 69, 69, 75), true},
		{"a character of three bytes", "&#8364;", "\xe2\x82\xac", each(3, 50, 57), true},
		{"the highest character", "&#x10FFFF;", "\xf4\x8f\xbf\xbf", each(4, 50, 60), true},
		{"the lowest character that is decoded", "&#1;", "\x01", sp(50, 54), true},
		{"leading zeros", "&#000000065;", "A", sp(50, 62), true},
		{"a reference after plain text", "x &#65;", "x A", sp(50, 51, 51, 52, 52, 57), true},
		kept("character zero is not decoded", "&#0;"),
		kept("character zero in hex is not decoded", "&#x0;"),
		kept("a number above the highest character", "&#x110000;"),
		kept("a number above the highest character, in decimal", "&#1114112;"),
		kept("no digits", "&#;"),
		kept("no hex digits", "&#x;"),
		kept("a letter among the digits", "&#12a;"),
		kept("no hex digit", "&#xZZ;"),
		kept("a name that is not one of the five", "&nbsp;"),
		kept("a name in capitals", "&AMP;"),
		kept("nothing between & and ;", "&;"),
		kept("an & at the end", "a&"),
		kept("no semicolon", "&#65 &amp"),
		kept("a semicolon too far away", "&#0000000065;"),
	}
	for _, c := range cases {
		v := &view{form: "html"}
		changed := unescapeHTML([]byte(c.line), base, v)
		got := collect(func(emit func(*view)) { emit(v) })
		same(t, c.name, got, []seen{{"html", c.data, c.span}})
		if changed != c.changed {
			t.Errorf("%s: changed = %v, want %v", c.name, changed, c.changed)
		}
	}
}

func TestEscapesAreDecodedLineByLine(t *testing.T) {
	// The first line is empty, and each of the others starts with the escape.
	got := collect(func(emit func(*view)) {
		peelLines([]byte("\n\\u0041\n\\u0042\nplain\n\\u0043"), '\\', "escape", unescapeBackslash, emit)
	})
	same(t, "backslash", got, []seen{
		{"escape", "A", sp(1, 7)},
		{"escape", "B", sp(8, 14)},
		{"escape", "C", sp(21, 27)},
	})
	got = collect(func(emit func(*view)) {
		peelLines([]byte("&#65;\n\n&#66;"), '&', "html", unescapeHTML, emit)
	})
	same(t, "html", got, []seen{{"html", "A", sp(0, 5)}, {"html", "B", sp(7, 12)}})
}

// ---- Unicode look-alikes ----------------------------------------------------

func TestUnicodeView(t *testing.T) {
	cases := []struct {
		name, in string
		want     []seen
	}{
		{"a zero-width space is dropped", "a\u200bb", []seen{{"unicode", "ab", sp(0, 1, 4, 5)}}},
		{"full-width letters, from the first to the last", "\uff01\uff5e\uff21", []seen{{"unicode", "!~A", sp(0, 3, 3, 6, 6, 9)}}},
		{"the characters next to the full-width range are kept", "\u200b\uff00\uff5f",
			[]seen{{"unicode", "\uff00\uff5f", append(each(3, 3, 6), each(3, 6, 9)...)}}},
		{"a byte that is not UTF-8 is kept", "\xff\u200bz", []seen{{"unicode", "\xffz", sp(0, 1, 4, 5)}}},
		{"other characters are kept", "\u00e9\u200b\u20ac", []seen{{"unicode", "\u00e9\u20ac", append(each(2, 0, 2), each(3, 5, 8)...)}}},
		{"nothing to undo, nothing reported", "plain \u00e9 text \xff", nil},
	}
	for _, zw := range []rune{0x200B, 0x200C, 0x200D, 0x200E, 0x200F, 0x2060, 0xFEFF, 0x00AD} {
		in := "x" + string(zw) + "y"
		cases = append(cases, struct {
			name, in string
			want     []seen
		}{fmt.Sprintf("U+%04X is dropped", zw), in, []seen{{"unicode", "xy", sp(0, 1, len(in)-1, len(in))}}})
	}
	for _, c := range cases {
		got := collect(func(emit func(*view)) { peelUnicode([]byte(c.in), emit) })
		same(t, c.name, got, c.want)
	}
}

// ---- base64 -----------------------------------------------------------------

// ref64 decodes base64 characters the plain way, most significant bit first,
// and drops the bits that do not fill a byte.
func ref64(chars string) string {
	var out []byte
	acc, bits := 0, 0
	for _, c := range []byte(chars) {
		acc = acc<<6 | strings.IndexByte("ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/", c)
		bits += 6
		if bits >= 8 {
			bits -= 8
			out = append(out, byte(acc>>bits))
			acc &= 1<<bits - 1
		}
	}
	return string(out)
}

func TestBase64Views(t *testing.T) {
	// "QUJDREVG" is ABCDEF. Eight characters are just enough for six bytes.
	got := collect(func(emit func(*view)) { peelBase64([]byte("QUJDREVG"), 6, emit) })
	same(t, "all four starting points", got, []seen{
		{"base64", "ABCDEF", sp(0, 2, 1, 3, 2, 4, 4, 6, 5, 7, 6, 8)},
		{"base64", ref64("UJDREVG"), sp(1, 3, 2, 4, 3, 5, 5, 7, 6, 8)},
		{"base64", ref64("JDREVG"), sp(2, 4, 3, 5, 4, 6, 6, 8)},
		{"base64", ref64("DREVG"), sp(3, 5, 4, 6, 5, 7)},
	})

	none := func(name, in string, minLen int) {
		t.Helper()
		same(t, name, collect(func(emit func(*view)) { peelBase64([]byte(in), minLen, emit) }), nil)
	}
	none("a run too short to hold the shortest secret", "QUJDREV", 6)
	none("two runs that are each too short", "QUJD REVG", 6)
	none("no base64 at all", "... !!! ???", 1)

	first := func(in string, minLen int) seen {
		t.Helper()
		got := collect(func(emit func(*view)) { peelBase64([]byte(in), minLen, emit) })
		if len(got) == 0 {
			t.Fatalf("%q: nothing decoded", in)
		}
		return got[0]
	}
	for _, c := range []struct {
		name, in string
		minLen   int
		want     seen
	}{
		{"wrapped over two lines", "QUJD\nREVG", 6, seen{"base64", "ABCDEF", sp(0, 2, 1, 3, 2, 4, 5, 7, 6, 8, 7, 9)}},
		{"wrapped with CRLF and indentation", "QUJD\r\n \tREVG", 6, seen{"base64", "ABCDEF", sp(0, 2, 1, 3, 2, 4, 8, 10, 9, 11, 10, 12)}},
		{"a line that starts with the letter A", "QUJD\nAAAA", 6, seen{"base64", "ABC\x00\x00\x00", sp(0, 2, 1, 3, 2, 4, 5, 7, 6, 8, 7, 9)}},
		{"the URL-safe alphabet", "-_-_", 3, seen{"base64", "\xfb\xff\xbf", sp(0, 2, 1, 3, 2, 4)}},
		{"the standard alphabet", "+/+/", 3, seen{"base64", "\xfb\xff\xbf", sp(0, 2, 1, 3, 2, 4)}},
		{"padding ends the run", "QUJDRA==", 4, seen{"base64", "ABCD", sp(0, 2, 1, 3, 2, 4, 4, 6)}},
		{"a last group of three characters", "QUJDREU=", 5, seen{"base64", "ABCDE", sp(0, 2, 1, 3, 2, 4, 4, 6, 5, 7)}},
	} {
		if got := first(c.in, c.minLen); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s:\n  got:  %v\n  want: %v", c.name, got, c.want)
		}
	}

	count := func(in string, minLen int) int {
		return len(collect(func(emit func(*view)) { peelBase64([]byte(in), minLen, emit) }))
	}
	if n := count("QUJDREVG\n.x", 6); n != 4 {
		t.Errorf("a line break that no base64 follows: %d views, want 4", n)
	}
	if n := count("QUJDREVG\n\nQUJDREVG", 6); n != 8 {
		t.Errorf("an empty line between two values: %d views, want 8 (two separate runs)", n)
	}
	if n := count("QUJDREVG \nQUJDREVG", 6); n != 8 {
		t.Errorf("a space before the line break: %d views, want 8 (two separate runs)", n)
	}
	if n := count("QUJDREVG\rQUJDREVG", 6); n != 8 {
		t.Errorf("a carriage return alone: %d views, want 8 (two separate runs)", n)
	}
	// With a shortest secret of one byte a run of two characters is decoded.
	// It has two starting points, not four.
	same(t, "a run shorter than four", collect(func(emit func(*view)) { peelBase64([]byte("QU"), 1, emit) }),
		[]seen{{"base64", "A", sp(0, 2)}, {"base64", "", nil}})
}

// ---- hex --------------------------------------------------------------------

func TestHexViews(t *testing.T) {
	cases := []struct {
		name   string
		in     string
		minLen int
		want   []seen
	}{
		{"an unbroken run, from both starting points", "414243", 3, []seen{
			{"hex", "ABC", sp(0, 2, 2, 4, 4, 6)},
			{"hex", "\x14\x24", sp(1, 3, 3, 5)},
		}},
		{"both cases of digit", "4a4B", 2, []seen{{"hex", "JK", sp(0, 2, 2, 4)}, {"hex", "\xa4", sp(1, 3)}}},
		{"a run too short for the shortest secret", ".4142", 3, nil},
		{"a run that starts with zero", "0041", 2, []seen{{"hex", "\x00A", sp(0, 2, 2, 4)}, {"hex", "\x04", sp(1, 3)}}},
		{"pairs with a space", "4A 6F", 9, []seen{{"hex", "Jo", sp(0, 2, 3, 5)}}},
		{"pairs with a colon, a dash, a comma", "4a:6f-70,71", 9, []seen{{"hex", "Jopq", sp(0, 2, 3, 5, 6, 8, 9, 11)}}},
		{"pairs written as 0x", "0x4a, 0x6f", 9, []seen{{"hex", "Jo", sp(2, 4, 8, 10)}}},
		{"pairs written as 0X", "0X4A, 0X6F", 9, []seen{{"hex", "Jo", sp(2, 4, 8, 10)}}},
		{"0x with nothing between the pairs is not joined", "0x4a0x6f", 9, []seen{{"hex", "o", sp(6, 8)}}},
		{"three separators join", "4A   6F", 9, []seen{{"hex", "Jo", sp(0, 2, 5, 7)}}},
		{"four separators do not", "4A    6F", 9, []seen{{"hex", "J", sp(0, 2)}, {"hex", "o", sp(6, 8)}}},
		{"a pair that starts with zero", "0A 6F", 9, []seen{{"hex", "\no", sp(0, 2, 3, 5)}}},
		{"a pair that starts with zero, further on", "4A 05 6F", 9, []seen{{"hex", "J\x05o", sp(0, 2, 3, 5, 6, 8)}}},
		{"another character between two pairs", "4A;6F", 9, []seen{{"hex", "J", sp(0, 2)}, {"hex", "o", sp(3, 5)}}},
		{"a letter before the second pair", "4A g6F", 9, []seen{{"hex", "J", sp(0, 2)}, {"hex", "o", sp(4, 6)}}},
		{"three digits are no pair", "4A0 6F 70", 9, []seen{{"hex", "op", sp(4, 6, 7, 9)}}},
		{"a digit before a pair", "04A 6F", 9, []seen{{"hex", "o", sp(4, 6)}}},
		{"a pair at the very end", "x 4A", 9, []seen{{"hex", "J", sp(2, 4)}}},
		{"a line break is no separator", "4A\n6F", 9, []seen{{"hex", "J", sp(0, 2)}, {"hex", "o", sp(3, 5)}}},
	}
	for _, c := range cases {
		got := collect(func(emit func(*view)) { peelHex([]byte(c.in), c.minLen, emit) })
		same(t, c.name, got, c.want)
	}
}

// ---- base32 -----------------------------------------------------------------

func TestBase32Views(t *testing.T) {
	lens := func(got []seen) []int {
		var out []int
		for _, s := range got {
			out = append(out, len(s.data))
		}
		return out
	}
	// "IFBEGRCF" is ABCDE: eight characters carry five bytes.
	got := collect(func(emit func(*view)) { peelBase32([]byte("IFBEGRCF"), 5, emit) })
	if len(got) != 8 {
		t.Fatalf("%d views of an eight-character run, want one for each of the eight starting points", len(got))
	}
	same(t, "the first starting point", got[:1], []seen{{"base32", "ABCDE", sp(0, 2, 1, 4, 3, 5, 4, 7, 6, 8)}})
	if l := lens(got); !reflect.DeepEqual(l, []int{5, 4, 3, 3, 2, 1, 1, 0}) {
		t.Errorf("bytes decoded from each starting point: %v", l)
	}
	same(t, "the second starting point", got[1:2], []seen{{"base32", got[1].data, sp(1, 3, 2, 5, 4, 6, 5, 8)}})

	// Two groups: the sixth byte begins at the ninth character, and the
	// fifth ends with the eighth.
	got = collect(func(emit func(*view)) { peelBase32([]byte("IFBEGRCFIFBEGRCF"), 5, emit) })
	if len(got) != 8 {
		t.Fatalf("%d views of a sixteen-character run, want 8", len(got))
	}
	same(t, "two groups", got[:1], []seen{{"base32", "ABCDEABCDE", sp(0, 2, 1, 4, 3, 5, 4, 7, 6, 8, 8, 10, 9, 12, 11, 13, 12, 15, 14, 16)}})

	for _, c := range []struct {
		name, in string
		minLen   int
		want     string
	}{
		{"a run that starts with the letter A", "AEBAGBAF", 5, "\x01\x02\x03\x04\x05"},
		{"the highest digit", "77777777", 5, "\xff\xff\xff\xff\xff"},
		{"the lowest digit", "22222222", 5, "\xd6\xb5\xad\x6b\x5a"},
		{"a run after other text", "key=IFBEGRCF", 5, "ABCDE"},
	} {
		got := collect(func(emit func(*view)) { peelBase32([]byte(c.in), c.minLen, emit) })
		if len(got) != 8 || got[0].data != c.want {
			t.Errorf("%s: got %v", c.name, got)
		}
	}
	none := func(name, in string, minLen int) {
		t.Helper()
		same(t, name, collect(func(emit func(*view)) { peelBase32([]byte(in), minLen, emit) }), nil)
	}
	none("a run too short for the shortest secret", "IFBEGRC", 5)
	none("a short run after other text", ".IFBEGRC", 5)
	none("small letters are not base32", "ifbegrcf", 5)
	none("the digits 0, 1, 8 and 9 are not base32", "01890189", 5)

	// A run shorter than eight has as many starting points as characters.
	got = collect(func(emit func(*view)) { peelBase32([]byte("IFBEG"), 3, emit) })
	if l := lens(got); !reflect.DeepEqual(l, []int{3, 2, 1, 1, 0}) {
		t.Errorf("a five-character run: bytes decoded from each starting point: %v", l)
	}
}

// ---- compressed and wide-character data -----------------------------------

// packable is text that a compressor shortens, so that it is written with
// codes and not copied as it is. A short text is copied, and a test with it
// passes without anything being inflated.
var packable = strings.Repeat("the same words again and again, ", 12) + "and then the END"

func packed(t *testing.T, how string, text string) []byte {
	t.Helper()
	var buf bytes.Buffer
	switch how {
	case "gzip":
		w := gzip.NewWriter(&buf)
		w.Write([]byte(text))
		w.Close()
	case "zlib":
		w := zlib.NewWriter(&buf)
		w.Write([]byte(text))
		w.Close()
	}
	if bytes.Contains(buf.Bytes(), []byte(text[len(text)-16:])) {
		t.Fatalf("the %s data holds the text in clear: this test would pass without inflating", how)
	}
	return buf.Bytes()
}

// of keeps the views of one form.
func of(form string, all []seen) []seen {
	var out []seen
	for _, s := range all {
		if s.form == form {
			out = append(out, s)
		}
	}
	return out
}

// inflated keeps the views of one form that hold exactly text. A byte inside
// a compressed stream can look like the start of another one and inflate to
// a few bytes of nonsense; those views are of no interest here.
func inflated(form, text string, all []seen) []seen {
	var out []seen
	for _, s := range of(form, all) {
		if s.data == text {
			out = append(out, s)
		}
	}
	return out
}

func TestCompressedStreamsAreInflated(t *testing.T) {
	binary := func(data []byte) []seen {
		room := maxInflateTotal
		return collect(func(emit func(*view)) { peelBinary(data, &room, emit) })
	}
	for _, how := range []string{"gzip", "zlib"} {
		z := packed(t, how, packable)
		whole := func(from int) seen { return seen{how, packable, each(len(packable), from, from+len(z))} }

		got := func(data []byte) []seen { return inflated(how, packable, binary(data)) }
		same(t, how+": alone", got(z), []seen{whole(0)})
		// The stream is replaced from its first byte to its last, and not what
		// stands around it.
		same(t, how+": between other bytes", got(append(append([]byte("ab"), z...), "cd"...)), []seen{whole(2)})
		two := append(append(append([]byte{}, z...), "--"...), z...)
		same(t, how+": two streams", got(two), []seen{whole(0), whole(len(z) + 2)})

		// A start that leads nowhere counts as a try. After maxInflateTries of
		// them the rest of the data is not looked at.
		dud := []byte{0x1f, 0x8b, 8, 0}
		if how == "zlib" {
			dud = []byte{0x78, 0x9c, 0xff}
		}
		last := append(bytes.Repeat(dud, maxInflateTries-1), z...)
		same(t, how+": the last try finds it", got(last), []seen{whole((maxInflateTries - 1) * len(dud))})
		late := append(bytes.Repeat(dud, maxInflateTries), z...)
		same(t, how+": one start too many", got(late), nil)
	}

	// The letter x is the first byte of a zlib stream. A row of them is text,
	// and must not use up the tries.
	z := packed(t, "zlib", packable)
	xs := strings.Repeat("x", 3*maxInflateTries)
	same(t, "zlib: after a row of the letter x", inflated("zlib", packable, binary(append([]byte(xs), z...))),
		[]seen{{"zlib", packable, each(len(packable), len(xs), len(xs)+len(z))}})

	// Data that only starts like a stream gives nothing.
	same(t, "gzip: a header and nothing else", of("gzip", binary([]byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 3, 1, 2})), nil)
	same(t, "zlib: a header and nothing else", of("zlib", binary([]byte{0x78, 0x9c, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff})), nil)
}

func TestInflatedDataIsLimitedInTotal(t *testing.T) {
	text := strings.Repeat("the same words again and again, ", 8)
	z := packed(t, "zlib", text)
	three := append(append(append([]byte{}, z...), z...), z...)
	room := len(text) + 100
	views := of("zlib", collect(func(emit func(*view)) { peelBinary(three, &room, emit) }))
	total, full, part := 0, 0, 0
	for _, v := range views {
		total += len(v.data)
		switch v.data {
		case text:
			full++
		case text[:100]:
			part++
		}
	}
	// The first stream in full, the second as far as there was room, the third not at all.
	if room != 0 || total != len(text)+100 || full != 1 || part != 1 {
		t.Errorf("room left %d, %d bytes inflated, %d streams in full, %d in part; want 0, %d, 1, 1", room, total, full, part, len(text)+100)
	}
	// No room: nothing is inflated, and wide characters are still read.
	room = 0
	wide := append(append([]byte{}, z...), "a\x00b\x00c\x00d\x00e\x00f\x00g\x00h\x00"...)
	got := collect(func(emit func(*view)) { peelBinary(wide, &room, emit) })
	if len(of("zlib", got)) != 0 || len(of("gzip", got)) != 0 {
		t.Errorf("without room, these were inflated: %v", got)
	}
	// One search shares its room over all depths.
	if maxInflateTotal < 4*maxInflate {
		t.Errorf("the total of %d leaves no room for a few streams of %d", maxInflateTotal, maxInflate)
	}
}

func TestWideCharactersAreNarrowed(t *testing.T) {
	binary := func(data []byte) []seen {
		room := 0 // wide characters need none
		return of("utf16", collect(func(emit func(*view)) { peelBinary(data, &room, emit) }))
	}
	le := []byte{'a', 0, 'b', 0, 'c', 0, 'd', 0}
	be := []byte{0, 'a', 0, 'b', 0, 'c', 0, 'd'}
	same(t, "low byte first", binary(le), []seen{{"utf16", "abcd", sp(0, 2, 2, 4, 4, 6, 6, 8)}})
	same(t, "high byte first", binary(be), []seen{{"utf16", "abcd", sp(0, 2, 2, 4, 4, 6, 6, 8)}})
	same(t, "an odd byte at the end", binary(append(append([]byte{}, le...), 'e')),
		[]seen{{"utf16", "abcde", sp(0, 2, 2, 4, 4, 6, 6, 8, 8, 9)}})
	same(t, "three characters are too few", binary(le[:6]), nil)

	// Four of five second bytes are zero: just enough.
	same(t, "four zeros in five", binary([]byte{'a', 0, 'b', 0, 'c', 0, 'd', 0, 'e', 'f'}),
		[]seen{{"utf16", "abcde", sp(0, 2, 2, 4, 4, 6, 6, 8, 8, 10)}})
	same(t, "three zeros in five", binary([]byte{'a', 0, 'b', 0, 'c', 0, 'd', 'e', 'f', 'g'}), nil)
	same(t, "ordinary text", binary([]byte("ordinary text, no zero bytes")), nil)
}

// ---- all decoders together --------------------------------------------------

func TestPeelReportsOnlyViewsThatCanHoldASecret(t *testing.T) {
	forms := func(in string, minLen int) []string {
		var out []string
		room := maxInflateTotal
		peel([]byte(in), minLen, &room, func(v *view) {
			if len(v.data) < minLen {
				t.Errorf("%q: a view of %d bytes was reported, shorter than %d", in, len(v.data), minLen)
			}
			out = append(out, v.form+":"+string(v.data))
		})
		return out
	}
	has := func(list []string, want string) bool {
		for _, s := range list {
			if s == want {
				return true
			}
		}
		return false
	}
	// Each encoding at the very start of the text.
	for _, c := range []struct{ in, want string }{
		{"%41%42%43", "url:ABC"},
		{`\u0041\u0042\u0043`, "escape:ABC"},
		{"&#65;&#66;&#67;", "html:ABC"},
		{"\uff21\uff22\uff23", "unicode:ABC"}, // nothing but full-width letters
		{"a+b%2Bc", "url:a b+c"},
		{"QUJD", "base64:ABC"},
		{"414243", "hex:ABC"},
		{"IFBEG===", "base32:ABC"},
	} {
		if got := forms(c.in, 3); !has(got, c.want) {
			t.Errorf("%q: %q is not among the views %q", c.in, c.want, got)
		}
		if got := forms(c.in, 6); len(got) != 0 {
			t.Errorf("%q with a shortest secret of 6 bytes: views %q", c.in, got)
		}
	}
	if got := forms("... !!! ??? ;;;", 3); len(got) != 0 {
		t.Errorf("text with nothing to decode gave the views %q", got)
	}
}
