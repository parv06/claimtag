package match

import (
	"bytes"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"claimtag/internal/leakscan"
)

// The tests in match_test.go ask whether a secret is gone. These ask what
// exactly was replaced, how it is reported, and where the matcher stops.

// lineSecret is a secret of several lines, as a private key is. It is not in
// testSecrets, because a matcher that knows such a secret is more careful
// with a stream (see Writer.lineCut); both kinds of matcher are tested.
var lineSecret = struct{ id, mask, value string }{
	"id-lines", "ctag_eeeeeeeeeeeeeeeeeeeeeeeeee",
	"-----BEGIN FAKE KEY-----\nRkFLRWtleWZha2VrZXk=\r\nFAKE line three, with a comma\n-----END FAKE KEY-----",
}

// oddSecrets hold what the usual ones do not: a space, a tab, a tilde, a
// character outside the first plane.
var oddSecrets = []struct{ id, mask, value string }{
	{"id-words", "ctag_ffffffffffffffffffffffffff", "FAKE two words and~more!"},
	{"id-tab", "ctag_gggggggggggggggggggggggggg", "FAKE\tafter-a-tab\x01end"},
	{"id-emoji", "ctag_hhhhhhhhhhhhhhhhhhhhhhhhhh", "FAKE-\U0001F600-emoji-pass"},
}

type known = struct{ id, mask, value string }

func buildOf(t testing.TB, secrets ...known) *Matcher {
	t.Helper()
	var b Builder
	for _, s := range secrets {
		if err := b.Add(s.id, s.mask, []byte(s.value)); err != nil {
			t.Fatal(err)
		}
	}
	return b.Build()
}

// buildAll knows the usual secrets, the odd ones, and the one of several lines.
func buildAll(t testing.TB) *Matcher {
	t.Helper()
	all := append([]known{}, testSecrets...)
	all = append(all, oddSecrets...)
	return buildOf(t, append(all, lineSecret)...)
}

func pad64(s string) string { return strings.Repeat("=", (3-len(s)%3)%3) }

func pad32(s string) string {
	e := base32.StdEncoding.EncodeToString([]byte(s))
	return e[len(strings.TrimRight(e, "=")):]
}

// whole lists the encodings in which the encoded text stands for the secret
// and nothing else, with what is left of it once the secret is taken out.
var whole = map[string]struct{ lead, trail func(s string) string }{
	"plain":                         {},
	"json string":                   {lead: quote, trail: quote},
	"json string, no html escaping": {lead: quote, trail: quote},
	"url query escape":              {},
	"url path escape":               {},
	"url lower-case hex":            {},
	"base64":                        {trail: pad64},
	"base64 no padding":             {},
	"hex":                           {},
	"hex upper":                     {},
	"hex with spaces":               {},
	"hex with colons":               {},
	"hex as 0x list":                {lead: func(string) string { return "0x" }},
	"hex as \\x escapes":            {},
	"html entities":                 {},
	"html escape":                   {},
	"\\u escapes":                   {},
	"base32":                        {trail: pad32},
}

func quote(string) string { return `"` }

func TestOnlyTheCharactersThatCarryTheSecretAreReplaced(t *testing.T) {
	m := buildAll(t)
	defer m.Close()
	all := append(append([]known{}, testSecrets[:3]...), oddSecrets...)
	all = append(all, lineSecret)
	checked := 0
	for _, e := range encodings {
		w, ok := whole[e.name]
		if !ok {
			continue
		}
		for _, s := range all {
			if s.id == "id-emoji" && (e.name == "html entities" || e.name == "\\u escapes") {
				// These two test encoders write every byte as a character of
				// its own. That is the encoding only for ASCII: a real encoder
				// writes one reference for the whole character, which
				// TestMoreEncodingsAndTheFormThatIsReported covers.
				checked += 4
				continue
			}
			enc := e.enc(s.value)
			lead, trail := "", ""
			if w.lead != nil {
				lead = w.lead(s.value)
			}
			if w.trail != nil {
				trail = w.trail(s.value)
			}
			// In the middle of a text, at its very start, at its very end, and alone.
			for _, around := range [][2]string{{"line one\nkey = ", "\nline three\n"}, {"", "\nafter\n"}, {"before\nkey = ", ""}, {"", ""}} {
				in := around[0] + enc + around[1]
				want := around[0] + lead + s.mask + trail + around[1]
				out, hits := m.Mask([]byte(in))
				if string(out) != want {
					t.Errorf("%s, %s:\n   in: %q\n  got: %q\n want: %q", e.name, s.id, in, out, want)
				}
				if len(hits) != 1 || hits[0].ID != s.id || hits[0].Mask != s.mask {
					t.Errorf("%s, %s: hits %+v, want one for this secret", e.name, s.id, hits)
				}
				checked++
			}
		}
	}
	if checked != len(whole)*len(all)*4 {
		t.Fatalf("%d cases were checked: the list of encodings has changed, bring the table in this file in line", checked)
	}
}

// packed64 is text holding the secret, really compressed (not stored as it
// is), and then written as base64.
func packed64(t *testing.T, pack func([]byte) []byte, secret string) string {
	t.Helper()
	z := pack([]byte(strings.Repeat("the same setting again; ", 10) + "password: " + secret + strings.Repeat(" and more of the same", 10)))
	if bytes.Contains(z, []byte(secret)) {
		t.Fatal("the compressed data holds the secret in clear: this test would pass without inflating")
	}
	return enc64(z)
}

func TestCompressedDataIsInflatedAndReplacedAsAWhole(t *testing.T) {
	m := buildAll(t)
	defer m.Close()
	for name, pack := range map[string]func([]byte) []byte{"gzip": gz, "zlib": zl} {
		for _, s := range append(append([]known{}, testSecrets[:3]...), lineSecret) {
			enc := packed64(t, pack, s.value)
			in := "some log line\nblob: " + enc + "\nmore text here"
			out, hits := m.Mask([]byte(in))
			// The base64 characters of the stream go, the padding stays.
			want := "some log line\nblob: " + s.mask + strings.Repeat("=", strings.Count(enc, "=")) + "\nmore text here"
			if string(out) != want {
				t.Errorf("%s, %s:\n  got: %q\n want: %q", name, s.id, out, want)
			}
			if len(hits) != 1 || hits[0].ID != s.id || hits[0].Form != "base64>"+name {
				t.Errorf("%s, %s: hits %+v", name, s.id, hits)
			}
		}
	}
}

// More ways a secret is written, each with the form the matcher reports.
func TestMoreEncodingsAndTheFormThatIsReported(t *testing.T) {
	m := buildAll(t)
	defer m.Close()
	key, words, emoji, tab := testSecrets[0], oddSecrets[0], oddSecrets[2], oddSecrets[1]
	utf16be := func(s string) []byte {
		le := utf16le(s)
		for i := 0; i+1 < len(le); i += 2 {
			le[i], le[i+1] = le[i+1], le[i]
		}
		return le
	}
	fullWidth := func(s string) string {
		var sb strings.Builder
		for _, c := range s {
			if c >= 33 && c <= 126 {
				c += 0xFEE0
			}
			sb.WriteRune(c)
		}
		return sb.String()
	}
	hexEntities := func(s string, format string) string {
		var sb strings.Builder
		for _, c := range []byte(s) {
			fmt.Fprintf(&sb, format, c)
		}
		return sb.String()
	}
	cases := []struct {
		name string
		s    known
		in   string
		form string
		want string // "" when only the secret's absence is checked
	}{
		{"plain", key, "a " + key.value + " b", "plain", "a " + key.mask + " b"},
		{"base64", key, "a " + enc64([]byte(key.value)) + " b", "base64", "a " + key.mask + "= b"},
		{"hex", key, hex.EncodeToString([]byte(key.value)), "hex", key.mask},
		{"base32", key, base32.StdEncoding.EncodeToString([]byte(key.value)), "base32", key.mask + pad32(key.value)},
		{"percent-encoded", testSecrets[1], url.QueryEscape(testSecrets[1].value), "url", testSecrets[1].mask},
		{"a submitted form, where a space is a plus", words, "user=me&pass=" + strings.ReplaceAll(words.value, " ", "+"), "url", "user=me&pass=" + words.mask},
		{"a form with other escapes", words, "pass=" + url.QueryEscape(words.value) + "&x=%41", "url", "pass=" + words.mask + "&x=%41"},
		{"\\u escapes", key, uEscapes(key.value), "escape", key.mask},
		{"a surrogate pair, as Python writes JSON", emoji, `{"p": "FAKE-\ud83d\ude00-emoji-pass"}`, "escape", `{"p": "` + emoji.mask + `"}`},
		{"eight digits, as Python and Go write a string", emoji, `p = "FAKE-\U0001f600-emoji-pass"`, "escape", `p = "` + emoji.mask + `"`},
		{"digits in braces, as JavaScript and Rust write a string", emoji, `p = "FAKE-\u{1F600}-emoji-pass"`, "escape", `p = "` + emoji.mask + `"`},
		{"one decimal reference for the character", emoji, `<b>FAKE-&#128512;-emoji-pass</b>`, "html", `<b>` + emoji.mask + `</b>`},
		{"one hex reference for the character", emoji, `<b>FAKE-&#x1F600;-emoji-pass</b>`, "html", `<b>` + emoji.mask + `</b>`},
		{"the bytes of the character as \\x escapes", emoji, `FAKE-\xf0\x9f\x98\x80-emoji-pass`, "escape", emoji.mask},
		{"the bytes of the character percent-encoded", emoji, `FAKE-%F0%9F%98%80-emoji-pass`, "url", emoji.mask},
		{"a form value, a plus for each space and nothing else encoded", words, "pass=FAKE+two+words+and~more!&next=1", "url", "pass=" + words.mask + "&next=1"},
		{"that form value inside base64", words, enc64([]byte("pass=FAKE+two+words+and~more!")), "base64>url", ""},
		{"a tab and a control character in a JSON string", tab, `{"p": "FAKE\tafter-a-tab\u0001end"}`, "escape", `{"p": "` + tab.mask + `"}`},
		{"decimal character references", key, entities(key.value), "html", key.mask},
		{"hex character references", key, hexEntities(key.value, "&#x%02x;"), "html", key.mask},
		{"hex character references in capitals", key, hexEntities(key.value, "&#X%02X;"), "html", key.mask},
		{"full-width letters and nothing else", key, fullWidth(key.value), "unicode", key.mask},
		{"full-width, from ! to ~", words, "x " + fullWidth(words.value) + " y", "unicode", "x " + words.mask + " y"},
		{"hex pairs with a byte below 16", tab, hexWith([]byte(tab.value), "%02x", " "), "hex", tab.mask},
		{"hex as a 0X list in capitals", key, hexWith([]byte(key.value), "0X%02X", ", "), "hex", "0X" + key.mask},
		{"base64 twice", key, enc64([]byte(enc64([]byte(key.value)))), "base64>base64", ""},
		{"base64 three times", key, enc64([]byte(enc64([]byte(enc64([]byte(key.value)))))), "base64>base64>base64", ""},
		// Every character percent-encoded: read as it stands, this is no base64.
		{"percent-encoded base64", key, hexEntities(enc64([]byte(">>>"+key.value)), "%%%02X"), "url>base64", ""},
		// Only what must be encoded is: the base64 of the secret itself stands
		// in the text as it is, and the shorter way to it is the one reported.
		{"base64 in a query string", key, "q=" + url.QueryEscape(enc64([]byte(">>>"+key.value))), "base64", ""},
		{"\\u escapes of base64", key, uEscapes(enc64([]byte(key.value))), "escape>base64", ""},
		{"UTF-16, low byte first, in base64", key, enc64(utf16le("echo " + key.value)), "base64>utf16", ""},
		{"UTF-16, high byte first, in base64", key, enc64(utf16be("echo " + key.value)), "base64>utf16", ""},
		{"UTF-16 as it is", key, string(utf16le("say " + key.value + " now")), "utf16", string(utf16le("say ")) + key.mask + string(utf16le(" now"))},
		{"UTF-16, high byte first, as it is", key, string(utf16be("say " + key.value + " now")), "utf16", string(utf16be("say ")) + key.mask + string(utf16be(" now"))},
		{"base64 wrapped at 20 with CRLF and indentation", key, strings.ReplaceAll(wrap(enc64([]byte(key.value)), 20), "\n", "\r\n\t  "), "base64", key.mask + "="},
		{"base64 wrapped so that a line starts with A", key, enc64([]byte("\x00\x00\x00" + key.value))[:4] + "\n" + enc64([]byte("\x00\x00\x00" + key.value))[4:], "base64", ""},
	}
	for _, c := range cases {
		out, hits := m.Mask([]byte(c.in))
		if found := leakscan.Find(out, []byte(c.s.value)); len(found) > 0 {
			t.Errorf("%s: the secret is still in the output (as %v): %q", c.name, found, out)
			continue
		}
		if c.want != "" && string(out) != c.want {
			t.Errorf("%s:\n  got: %q\n want: %q", c.name, out, c.want)
		}
		if len(hits) != 1 {
			t.Errorf("%s: %d hits, want 1: %+v", c.name, len(hits), hits)
			continue
		}
		if want := (Hit{ID: c.s.id, Mask: c.s.mask, Form: c.form, Start: hits[0].Start, End: hits[0].End}); hits[0] != want {
			t.Errorf("%s: hit %+v, want %+v", c.name, hits[0], want)
		}
		if again := rebuild([]byte(c.in), hits); again != string(out) {
			t.Errorf("%s: the mask stands at another place than the hit says:\n  got: %q\n want: %q", c.name, again, out)
		}
	}
}

// rebuild puts the masks at the places that the hits name.
func rebuild(in []byte, hits []Hit) string {
	var b strings.Builder
	pos, last := 0, -1
	for _, h := range hits {
		if h.Start != last { // two secrets in one place come one after the other
			if h.Start < pos || h.End <= h.Start || h.End > len(in) {
				return fmt.Sprintf("a hit at %d to %d of %d bytes, after one that ends at %d", h.Start, h.End, len(in), pos)
			}
			b.Write(in[pos:h.Start])
			pos, last = h.End, h.Start
		}
		b.WriteString(h.Mask)
	}
	b.Write(in[pos:])
	return b.String()
}

func TestThreeLayersAreFoundAndFourAreNot(t *testing.T) {
	m := build(t)
	defer m.Close()
	in := testSecrets[0].value
	for layers := 1; layers <= 4; layers++ {
		in = enc64([]byte(in))
		out, hits := m.Mask([]byte(in))
		if layers <= Depth && (len(hits) != 1 || bytes.Equal(out, []byte(in))) {
			t.Errorf("%d layers of base64: not found", layers)
		}
		if layers > Depth && (len(hits) != 0 || !bytes.Equal(out, []byte(in))) {
			t.Errorf("%d layers of base64 were found: Depth is %d; update the documents and this test", layers, Depth)
		}
	}
}

// ---- which secret is named --------------------------------------------------

func TestOverlappingSecretsGiveOneMask(t *testing.T) {
	long := known{"id-long", "ctag_llllllllllllllllllllllllll", "FAKEouter-HEAD-middle-TAIL9"}
	head := known{"id-head", "ctag_mmmmmmmmmmmmmmmmmmmmmmmmmm", "FAKEouter-HEAD"}
	tail := known{"id-tail", "ctag_nnnnnnnnnnnnnnnnnnnnnnnnnn", "middle-TAIL9"}
	for _, order := range [][]known{{long, head, tail}, {tail, head, long}} {
		m := buildOf(t, order...)
		out, hits := m.Mask([]byte("x " + long.value + " y " + head.value + " z " + tail.value))
		want := "x " + long.mask + " y " + head.mask + " z " + tail.mask
		if string(out) != want {
			t.Errorf("got %q\nwant %q", out, want)
		}
		if len(hits) != 3 || hits[0].ID != "id-long" || hits[1].ID != "id-head" || hits[2].ID != "id-tail" {
			t.Errorf("hits: %+v", hits)
		}
		m.Close()
	}
}

func TestTwoSecretsThatShareBytesAreBothNamed(t *testing.T) {
	a := known{"id-a", "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa", "FAKEfirst-SHARED"}
	b := known{"id-b", "ctag_bbbbbbbbbbbbbbbbbbbbbbbbbb", "SHARED-second9"}
	m := buildOf(t, a, b)
	defer m.Close()
	out, hits := m.Mask([]byte("<FAKEfirst-SHARED-second9>"))
	if string(out) != "<"+a.mask+b.mask+">" || len(hits) != 2 {
		t.Fatalf("got %q, hits %+v", out, hits)
	}
}

func TestTheFirstOfTwoEqualValuesIsNamed(t *testing.T) {
	// The same value stored under two names: the answer must not depend on
	// chance, so the one added first is named.
	first := known{"id-first", "ctag_ffffffffffffffffffffffffff", "FAKEsame-value-1234"}
	second := known{"id-second", "ctag_ssssssssssssssssssssssssss", "FAKEsame-value-1234"}
	other := known{"id-other", "ctag_oooooooooooooooooooooooooo", "FAKEother-value-567"} // same length
	for i := 0; i < 20; i++ {
		m := buildOf(t, first, other, second)
		out, hits := m.Mask([]byte(first.value + " " + other.value))
		if string(out) != first.mask+" "+other.mask || len(hits) != 2 || hits[0].ID != "id-first" {
			t.Fatalf("got %q, hits %+v", out, hits)
		}
		m.Close()
	}
}

func TestResolve(t *testing.T) {
	type sps = []span
	one := func(start, end int, items ...int) span {
		return span{start: start, end: end, items: items, form: "plain"}
	}
	for _, c := range []struct {
		name     string
		in, want sps
	}{
		{"nothing", nil, nil},
		{"one", sps{one(3, 9, 0)}, sps{one(3, 9, 0)}},
		{"apart, out of order", sps{one(20, 30, 1), one(0, 10, 0)}, sps{one(0, 10, 0), one(20, 30, 1)}},
		{"one ends where the next begins", sps{one(0, 5, 0), one(5, 9, 1)}, sps{one(0, 5, 0), one(5, 9, 1)}},
		{"same start, the longer one first", sps{one(0, 16, 0), one(0, 8, 1)}, sps{one(0, 16, 0)}},
		{"same start, the shorter one first", sps{one(0, 8, 1), one(0, 16, 0)}, sps{one(0, 16, 0)}},
		{"inside", sps{one(0, 16, 0), one(4, 8, 1)}, sps{one(0, 16, 0)}},
		{"same end", sps{one(0, 16, 0), one(8, 16, 1)}, sps{one(0, 16, 0)}},
		{"the same span twice", sps{one(2, 7, 0), one(2, 7, 0)}, sps{one(2, 7, 0)}},
		{"sharing bytes", sps{one(0, 10, 0), one(5, 15, 1)}, sps{one(0, 15, 0, 1)}},
		{"sharing bytes, the same secret", sps{one(0, 10, 0), one(5, 15, 0)}, sps{one(0, 15, 0)}},
		{"a chain", sps{one(0, 10, 0), one(5, 15, 1), one(12, 20, 2), one(30, 31, 3)}, sps{one(0, 20, 0, 1, 2), one(30, 31, 3)}},
	} {
		if got := resolve(c.in); !reflect.DeepEqual(got, c.want) && (len(got) != 0 || len(c.want) != 0) {
			t.Errorf("%s: got %+v, want %+v", c.name, got, c.want)
		}
	}
}

func TestLenAndEmptyValues(t *testing.T) {
	var none *Matcher
	if none.Len() != 0 {
		t.Error("a nil matcher knows secrets")
	}
	m := build(t)
	if m.Len() != len(testSecrets) {
		t.Errorf("Len() = %d, want %d", m.Len(), len(testSecrets))
	}
	m.Close()
	if m.Len() != 0 {
		t.Error("a closed matcher still knows secrets")
	}
	var b Builder
	if err := b.Add("id", "ctag_xxxxxxxxxxxxxxxxxxxxxxxxxx", nil); err == nil {
		t.Fatal("an empty value was accepted: it would match everywhere")
	}
	// A secret of one byte is unreasonable and must still not break a decoder.
	if err := b.Add("id", "ctag_xxxxxxxxxxxxxxxxxxxxxxxxxx", []byte("Z")); err != nil {
		t.Fatal(err)
	}
	tiny := b.Build()
	defer tiny.Close()
	for _, in := range []string{"QU", "a+b", "%5A", "5A", "5a 5A", "LI======", "\\u005a", "&#90;", "\uff3a"} {
		if out, _ := tiny.Mask([]byte(in)); bytes.Contains(out, []byte("Z")) {
			t.Errorf("%q: got %q", in, out)
		}
	}
}

// ---- streams ----------------------------------------------------------------

// stepper feeds a stream piece by piece and looks at what has come out after
// each piece.
type stepper struct {
	t   *testing.T
	out bytes.Buffer
	w   *Writer
	in  strings.Builder
}

func step(t *testing.T, m *Matcher) *stepper {
	s := &stepper{t: t}
	s.w = m.NewWriter(&s.out)
	return s
}

func (s *stepper) write(p string) {
	s.t.Helper()
	n, err := s.w.Write([]byte(p))
	if err != nil || n != len(p) {
		s.t.Fatalf("Write of %d bytes returned %d, %v", len(p), n, err)
	}
	s.in.WriteString(p)
}

// passed fails unless everything written so far has come out unchanged.
func (s *stepper) passed(what string) {
	s.t.Helper()
	if s.out.String() != s.in.String() {
		s.t.Errorf("%s: held back %q", what, strings.TrimPrefix(s.in.String(), s.out.String()))
	}
}

func TestStreamOfLinesIsNotDelayed(t *testing.T) {
	for name, m := range map[string]*Matcher{"usual secrets": build(t), "also a secret of several lines": buildAll(t)} {
		s := step(t, m)
		for _, event := range []string{
			"event: message\ndata: {\"delta\":\"Hello\"}\n\n",
			"data: {\"delta\":\" world\"}\n\n",
			": a comment that keeps the connection open\n\n",
			"data: [DONE]\r\n\r\n",
			"{\"response\":\"one JSON object on each line\",\"done\":false}\n",
			"{\"done\":true}\r\n",
			"A sentence that ends with a full stop.\n",
			"\n",
		} {
			s.write(event)
			s.passed(name + ", " + event)
		}
		if err := s.w.Close(); err != nil {
			t.Fatal(err)
		}
		m.Close()
	}
}

func TestStreamKeepsOnlyTheLastWordOfALine(t *testing.T) {
	m := build(t)
	defer m.Close()
	s := step(t, m)
	// The last word could be the first line of a wrapped base64 value.
	s.write("first line of text\n")
	if got := s.out.String(); got != "first line of " {
		t.Errorf("after a line that ends with a word: %q is out", got)
	}
	s.write("second line.\n")
	s.passed("after a line that ends with a full stop")
	// Without a line break nothing can be said yet.
	s.write("no line break here")
	if got := s.out.String(); got != "first line of text\nsecond line.\n" {
		t.Errorf("text without a line break went out early: %q", got)
	}
	s.write("\n")
	if got := s.out.String(); got != "first line of text\nsecond line.\nno line break " {
		t.Errorf("got %q", got)
	}
	if err := s.w.Close(); err != nil {
		t.Fatal(err)
	}
	s.passed("after Close")
}

func TestStreamOfOtherLanguagesIsNotDelayed(t *testing.T) {
	m := build(t)
	defer m.Close()
	s := step(t, m)
	for _, event := range []string{
		"data: caf\u00e9 au lait, s'il vous pla\u00eet.\n\n",
		"data: \u4f60\u597d\uff0c\u4e16\u754c\uff01\n\n", // with a full-width comma and exclamation mark
		"data: \u3053\u3093\u306b\u3061\u306f\u3002\n\n",
		"data: \U0001F600\n\n",
	} {
		s.write(event)
		s.passed(event)
	}
	// A line that ends with full-width letters is held like one that ends
	// with a word: the matcher reads those letters as plain ones.
	s.write("data: \uff21\uff22\uff23\n")
	if got := strings.TrimPrefix(s.in.String(), s.out.String()); got != "\uff21\uff22\uff23\n" {
		t.Errorf("held back %q, want the full-width letters and the line break", got)
	}
	s.w.Close()
}

func TestStreamWithASecretOfSeveralLinesIsMoreCareful(t *testing.T) {
	m := buildAll(t)
	defer m.Close()
	// Text outside ASCII is not cut at a line break: the secret could stand
	// there in full-width letters.
	s := step(t, m)
	s.write("data: caf\u00e9.\n\n")
	if s.out.Len() != 0 {
		t.Errorf("%q went out", s.out.String())
	}
	s.w.Close()
	s.passed("after Close")

	// The first lines of the secret stay until the rest has come.
	lines := strings.SplitAfter(lineSecret.value, "\n")
	s = step(t, m)
	s.write("key follows.\n")
	s.passed("before the secret")
	for i, line := range lines {
		s.write(line)
		if got := s.out.String(); got != "key follows.\n" {
			t.Fatalf("after line %d of the secret, this is out: %q", i+1, got)
		}
	}
	s.write("\nnext.\n")
	if got := s.out.String(); got != "key follows.\n"+lineSecret.mask+"\nnext.\n" {
		t.Errorf("got %q", got)
	}
	s.w.Close()

	// Lines that only look like its beginning are let go as soon as they differ.
	s = step(t, m)
	s.write(lines[0])
	if s.out.Len() != 0 {
		t.Errorf("the first line of the secret went out: %q", s.out.String())
	}
	s.write("something else.\n")
	s.passed("a first line and then other text")
	s.w.Close()
}

func TestStreamHoldsBinaryData(t *testing.T) {
	m := build(t)
	defer m.Close()
	s := step(t, m)
	s.write("text.\n")
	s.passed("text")
	s.write("a tab\tis text too.\r\n")
	s.passed("a line with a tab")
	for _, c := range []string{"\x00", "\x01", "\x1b", "\x1f", "\x7f", "\x0b", "\x0c"} {
		one := step(t, m)
		one.write("with " + c + " in it.\n")
		if one.out.Len() != 0 {
			t.Errorf("a line with the byte %q went out at its line break", c)
		}
		one.w.Close()
		one.passed("after Close")
	}
	// A zero byte or a control character: this may be compressed or
	// wide-character data, in which a line feed ends nothing.
	s.write("\x00a\x00b.\n")
	s.write("more.\n")
	if got := s.out.String(); got != "text.\na tab\tis text too.\r\n" {
		t.Errorf("binary data went out at a line break: %q", got)
	}
	s.w.Close()
	s.passed("after Close")
}

func TestStreamGoesBackToLinesWhenBinaryDataHasLeft(t *testing.T) {
	m := build(t)
	defer m.Close()
	m.window = 100 // the limit is then 200 bytes
	defer func() { m.window = 0 }()
	s := step(t, m)
	s.write(strings.Repeat("x", 190))
	s.write("\x01 control.\n") // 201 bytes: all but the last 100 go out
	if s.out.Len() != 101 {
		t.Fatalf("%d bytes are out at the limit, want 101", s.out.Len())
	}
	// The control byte is among the 100 that stayed: still no cut at a line break.
	s.write("plain line.\n")
	if s.out.Len() != 101 {
		t.Fatalf("a line went out while binary data was held: %d bytes are out", s.out.Len())
	}
	// More text pushes it out, and lines pass again as they come.
	s.write(strings.Repeat("y", 100) + ".\n")
	line := "a line of plain text that ends with a full stop.\n"
	s.write(line)
	s.write(line)
	s.write(line)
	s.passed("lines after the binary data has left")
	s.w.Close()
}

// A compressed stream can hold a line feed and no other control character,
// and then nothing but its bytes outside ASCII tells it from text. Such bytes
// are held like binary data unless they are UTF-8.
func TestTextIsRecognized(t *testing.T) {
	for in, want := range map[string]bool{
		"":                                     true,
		"plain":                                true,
		"caf\xc3\xa9":                          true,
		"\xa9 the end of a character, cut off": true,
		"\x80\x80\x80 three bytes of one":      true,
		"\x80\x80\x80\x80 four":                false,
		"a\xa9":                                false,
		"cut off at the end \xc3":              false,
		"x\x9c\xce\xfe":                        false, // the start of a compressed stream
		"\xff\xfe":                             false,
	} {
		if got := isText([]byte(in)); got != want {
			t.Errorf("isText(%q) = %v, want %v", in, got, want)
		}
	}
	// Bytes outside ASCII that are no text are held like binary data.
	m := build(t)
	defer m.Close()
	s := step(t, m)
	s.write("x\x9c\xce\xfe.\n")
	if s.out.Len() != 0 {
		t.Errorf("bytes that are no text went out at a line break: %q", s.out.String())
	}
	s.w.Close()
	s.passed("after Close")
}

// A value of many lines is not searched again for every line that comes.
func TestStreamSearchesALongWrappedValueOnceALimit(t *testing.T) {
	m := build(t)
	defer m.Close()
	doc := "certificates:\n" + wrap(strings.Repeat("QUJDREVGR0hJSktMTU5PUFFSU1RVVldYWVo0NTY3", 5000), 76) + "\n"
	var out bytes.Buffer
	w := m.NewWriter(&out)
	for _, line := range strings.SplitAfter(doc, "\n") {
		if _, err := w.Write([]byte(line)); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if out.String() != doc {
		t.Fatal("text without a secret was changed")
	}
	// One search when the first line of the value comes, one each time the
	// limit is reached, one at the end.
	if most := len(doc)/(w.limit-w.window) + 3; w.scans > most {
		t.Errorf("%d searches for %d bytes in %d lines, want at most %d", w.scans, len(doc), strings.Count(doc, "\n"), most)
	}
}

// streamInPieces writes doc in the given pieces and requires, after each
// piece, that what is out is the beginning of the one-shot result.
func streamInPieces(t *testing.T, m *Matcher, doc []byte, cuts []int, what string) {
	t.Helper()
	want, wantHits := m.Mask(doc)
	var out bytes.Buffer
	w := m.NewWriter(&out)
	pos := 0
	for _, c := range append(cuts, len(doc)) {
		if c <= pos {
			continue
		}
		if _, err := w.Write(doc[pos:c]); err != nil {
			t.Fatal(err)
		}
		pos = c
		if !bytes.HasPrefix(want, out.Bytes()) {
			t.Fatalf("%s: after %d of %d bytes the stream has written something the one-shot result does not begin with\n  stream:   %q\n  one-shot: %q", what, pos, len(doc), out.Bytes(), want)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(out.Bytes(), want) {
		t.Fatalf("%s: the stream result differs from the one-shot result\n  stream:   %q\n  one-shot: %q", what, out.Bytes(), want)
	}
	if again := rebuild(doc, w.Hits()); again != out.String() {
		t.Errorf("%s: the masks stand at other places than the hits of the stream say:\n  got: %q\n want: %q", what, again, out.String())
	}
	if len(w.Hits()) != len(wantHits) {
		t.Errorf("%s: %d hits in the stream, %d in one shot", what, len(w.Hits()), len(wantHits))
	}
}

func lineEnds(doc []byte) []int {
	var cuts []int
	for i, c := range doc {
		if c == '\n' {
			cuts = append(cuts, i+1)
		}
	}
	return cuts
}

// Every way of writing a secret that has line breaks in it, fed line by line:
// the place where a stream of lines is cut.
func TestStreamCutAtLineBreaksFindsWhatSpansThem(t *testing.T) {
	key := testSecrets[0]
	b64 := enc64([]byte("xxxxxxx" + key.value + "yy"))
	fullWidth := func(s string) string {
		var sb strings.Builder
		for _, c := range s {
			if c >= 33 && c <= 126 {
				c += 0xFEE0
			}
			sb.WriteRune(c)
		}
		return sb.String()
	}
	zeroWidth := func(s string) string { return strings.Join(strings.Split(s, ""), "\u200b") }
	docs := map[string]string{
		"wrapped at 20":                                    "cert:\n" + wrap(b64, 20) + "\nend.\n",
		"wrapped at 4":                                     "cert:\n" + wrap(b64, 4) + "\nend.\n",
		"wrapped at 1":                                     "cert:\n" + wrap(b64, 1) + "\nend.\n",
		"wrapped with CRLF":                                "cert:\r\n" + strings.ReplaceAll(wrap(b64, 16), "\n", "\r\n") + "\r\nend.\r\n",
		"wrapped with indentation":                         "cert: |\n    " + strings.ReplaceAll(wrap(b64, 16), "\n", "\n    ") + "\nend.\n",
		"wrapped with tabs, after words":                   "words before " + strings.ReplaceAll(wrap(b64, 16), "\n", "\n\t") + "\n",
		"wrapped, in full-width letters":                   "cert:\n" + fullWidth(wrap(b64, 12)) + "\nend.\n",
		"wrapped, with zero-width characters":              "cert:\n" + zeroWidth(wrap(b64, 12)) + "\nend.\n",
		"wrapped, a zero-width character at each line end": "cert:\n" + strings.ReplaceAll(wrap(b64, 12), "\n", "\u200b\n\u200b") + "\nend.\n",
		"wrapped twice":                                    "cert:\n" + wrap(enc64([]byte(wrap(b64, 30))), 24) + "\nend.\n",
		"the secret of several lines":                      "key:\n" + lineSecret.value + "\nend.\n",
		"the secret of several lines, twice":               lineSecret.value + "\n" + lineSecret.value + "\n",
		"its first line, and then again in full":           strings.SplitAfter(lineSecret.value, "\n")[0] + lineSecret.value + "\n",
		"its first two lines, and then other text":         strings.Join(strings.SplitAfter(lineSecret.value, "\n")[:2], "") + "other text.\n",
		"the secret of several lines, wrapped base64":      "key:\n" + wrap(enc64([]byte(lineSecret.value)), 20) + "\n",
		"a secret at the end of each line":                 "a " + key.value + "\nb " + key.value + "\r\nc " + key.value + "\n",
		"a secret in base64 at the end of a line":          "auth: Basic " + enc64([]byte("user:"+key.value)) + "\nnext: line\n",
		"percent-encoded before a wrapped value":           "q=%41" + wrap(b64, 16) + "\nend.\n",
		"a line of text and then the secret, no space":     "word\n" + key.value + "\n",
	}
	for name, m := range map[string]*Matcher{"usual secrets": build(t), "also a secret of several lines": buildAll(t)} {
		for what, doc := range docs {
			d := []byte(doc)
			// A document about the secret of several lines holds nothing for
			// the matcher that does not know it, and the one with only its
			// beginning holds nothing for either.
			linesOnly := strings.Contains(doc, "BEGIN FAKE KEY") || strings.Contains(doc, enc64([]byte(lineSecret.value))[:16])
			if _, hits := m.Mask(d); len(hits) == 0 && !(linesOnly && name == "usual secrets") && !strings.Contains(what, "first two lines") {
				t.Errorf("%s, %s: the one-shot call finds nothing; this document tests nothing", name, what)
			}
			streamInPieces(t, m, d, lineEnds(d), name+", "+what+", line by line")
			var every []int
			for i := 1; i < len(d); i++ {
				every = append(every, i)
			}
			streamInPieces(t, m, d, every, name+", "+what+", byte by byte")
		}
		m.Close()
	}
}

func TestOpenRun(t *testing.T) {
	for _, c := range []struct {
		in   string
		want int // -1: no base64 stands before the line break
	}{
		{"\n", -1},
		{"\r\n", -1},
		{"abc\n", 0},
		{"abc\r\n", 0},
		{"x abc\n", 2},
		{"x. \n", -1},
		{"abc \n", -1},
		{"abc=\n", -1},
		{"abc\n\n", -1},
		{"ab\ncd\n", 0},
		{"ab\r\n  cd\n", 0},
		{"ab\n\t cd\r\n", 0},
		{"x: ab\ncd\nef\n", 3},
		{"ab.\ncd\n", 4},
		{"ab \ncd\n", 4},
		{"ab\n\ncd\n", 4},
		{"ab\rcd\n", 3},
		{"ab\n- cd\n", 5},
		{"  cd\n", 2},
		{"\n  cd\n", 3},
		{"-_+/\n", 0},
	} {
		got := openRun([]byte(c.in))
		if want := c.want; want < 0 {
			want = len(c.in)
			if got != want {
				t.Errorf("openRun(%q) = %d, want %d (nothing open)", c.in, got, want)
			}
		} else if got != want {
			t.Errorf("openRun(%q) = %d, want %d", c.in, got, want)
		}
	}
}

func TestStreamWindowAndLimit(t *testing.T) {
	var none *Matcher
	if none.streamWindow() != 0 {
		t.Error("a nil matcher has a window")
	}
	m := build(t) // the longest secret has 41 bytes
	defer m.Close()
	if w := m.streamWindow(); w != 4096 {
		t.Errorf("window %d, want the least one, 4096", w)
	}
	long := buildOf(t, known{"id", "ctag_xxxxxxxxxxxxxxxxxxxxxxxxxx", strings.Repeat("FAKE", 500)})
	defer long.Close()
	if w := long.streamWindow(); w != 2000*12+1024 {
		t.Errorf("window %d for a secret of 2000 bytes, want %d", w, 2000*12+1024)
	}
	if w := long.NewWriter(nil); w.limit != 4*(2000*12+1024) || w.window != 2000*12+1024 {
		t.Errorf("limit %d, window %d: want four windows and one", w.limit, w.window)
	}
	if w := m.NewWriter(nil); w.limit != 64*1024 {
		t.Errorf("limit %d, want 64 KiB", w.limit)
	}

	// Text without a line break: nothing goes out before the limit, and then
	// all but the window.
	s := step(t, m)
	s.write(strings.Repeat(".", 64*1024-1))
	if s.out.Len() != 0 {
		t.Errorf("%d bytes went out before the limit", s.out.Len())
	}
	s.write(".")
	if s.out.Len() != 64*1024-4096 {
		t.Errorf("%d bytes are out at the limit, want all but the window: %d", s.out.Len(), 64*1024-4096)
	}
	s.w.Close()
	s.passed("after Close")

	m.window = 100 // as the tests set it: the limit is then twice the window
	s = step(t, m)
	s.write(strings.Repeat(".", 199))
	if s.out.Len() != 0 {
		t.Errorf("%d bytes went out before the limit", s.out.Len())
	}
	s.write(".")
	if s.out.Len() != 100 {
		t.Errorf("%d bytes are out, want 100", s.out.Len())
	}
	m.window = 0
}

type failing struct{ after int }

func (f *failing) Write(p []byte) (int, error) {
	if f.after <= 0 {
		return 0, fmt.Errorf("the reader has gone")
	}
	f.after--
	return len(p), nil
}

func TestStreamReportsErrorsAndPassesWithoutSecrets(t *testing.T) {
	// No matcher at all: everything passes at once.
	var none *Matcher
	var out bytes.Buffer
	w := none.NewWriter(&out)
	if n, err := w.Write([]byte("no line break")); n != 13 || err != nil || out.String() != "no line break" {
		t.Errorf("a stream without a matcher: n=%d err=%v out=%q", n, err, out.String())
	}
	if err := w.Close(); err != nil || len(w.Hits()) != 0 {
		t.Errorf("Close: %v, hits %v", err, w.Hits())
	}
	// A matcher without secrets: lines pass at once, the rest at Close.
	var b Builder
	empty := b.Build()
	out.Reset()
	w = empty.NewWriter(&out)
	w.Write([]byte("line\nand "))
	if out.String() != "line\n" && out.String() != "" {
		t.Errorf("out: %q", out.String())
	}
	w.Write([]byte("more\n"))
	if out.String() != "line\nand more\n" {
		t.Errorf("out: %q", out.String())
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	// The reader goes away: the error comes back from Write, and again from
	// every call after it.
	m := build(t)
	defer m.Close()
	w = m.NewWriter(&failing{after: 1})
	if n, err := w.Write([]byte("first.\n")); n != 7 || err != nil {
		t.Fatalf("first write: %d, %v", n, err)
	}
	if n, err := w.Write([]byte("second.\n")); n != 0 || err == nil {
		t.Fatalf("a failed write returned %d, %v", n, err)
	}
	if n, err := w.Write([]byte("third.\n")); n != 0 || err == nil {
		t.Fatalf("a write after a failed one returned %d, %v", n, err)
	}
	if err := w.Close(); err == nil {
		t.Fatal("Close after a failed write reported success")
	}
}

// Documents put together at random from every way of writing every secret,
// cut at random places: the stream must give what the one-shot call gives.
// The documents are shorter than the stream's limit, so that only the cut at
// line breaks is at work.
func TestStreamEqualsOneShotOnRandomDocuments(t *testing.T) {
	if testing.Short() {
		t.Skip("slow")
	}
	rounds := 400
	for name, m := range map[string]*Matcher{"usual secrets": build(t), "also a secret of several lines": buildAll(t)} {
		all := append([]known{}, testSecrets...)
		if name != "usual secrets" {
			all = append(append(all, oddSecrets...), lineSecret)
		}
		rng := newRand(20261226)
		for round := 0; round < rounds; round++ {
			doc := randomDocument(rng, all)
			if len(doc) >= m.NewWriter(nil).limit {
				t.Fatalf("a document of %d bytes: longer than the limit", len(doc))
			}
			for chunking := 0; chunking < 3; chunking++ {
				var cuts []int
				switch chunking {
				case 0:
					cuts = lineEnds(doc)
				case 1: // a few cuts anywhere
					for i := 0; i < 1+rng.next(6); i++ {
						cuts = append(cuts, rng.next(len(doc)+1))
					}
					sortInts(cuts)
				case 2: // some of the line ends, and a few cuts anywhere
					for _, c := range lineEnds(doc) {
						if rng.next(3) > 0 {
							cuts = append(cuts, c)
						}
					}
					for i := 0; i < rng.next(4); i++ {
						cuts = append(cuts, rng.next(len(doc)+1))
					}
					sortInts(cuts)
				}
				streamInPieces(t, m, doc, cuts, fmt.Sprintf("%s, document %d, chunking %d", name, round, chunking))
			}
		}
		m.Close()
	}
}

// A small generator of its own, so that the documents are the same on every
// machine and with every version of Go.
type rnd struct{ state uint64 }

func newRand(seed uint64) *rnd { return &rnd{seed} }

func (r *rnd) next(n int) int {
	r.state = r.state*6364136223846793005 + 1442695040888963407
	return int((r.state >> 33) % uint64(n))
}

func sortInts(a []int) {
	for i := 1; i < len(a); i++ {
		for j := i; j > 0 && a[j] < a[j-1]; j-- {
			a[j], a[j-1] = a[j-1], a[j]
		}
	}
}

func randomDocument(r *rnd, secrets []known) []byte {
	seps := []string{" ", "\n", "\r\n", "\n\n", "", ", ", "\t", "\n  ", ": ", ".\n", "=\n", "\n\t"}
	words := []string{"log", "line", "value", "ok", "{\"k\":\"v\"}", "data:", "QUJD", "4a", "x", "0x1f", "caf\u00e9", "\uff21\uff22", "\u200b", "%41", "&amp;", "\\n", "-----", "==", "a+b", "END"}
	disguise := []func(string) string{
		func(s string) string { return s },
		func(s string) string { return s },
		func(s string) string { return wrap(s, 1+r.next(40)) },
		func(s string) string { return strings.ReplaceAll(wrap(s, 4+r.next(30)), "\n", "\r\n") },
		func(s string) string { return strings.ReplaceAll(wrap(s, 4+r.next(30)), "\n", "\n    ") },
		func(s string) string { return strings.Join(strings.Split(s, ""), "\u200b") },
		func(s string) string {
			var sb strings.Builder
			for _, c := range s {
				if c >= 33 && c <= 126 {
					c += 0xFEE0
				}
				sb.WriteRune(c)
			}
			return sb.String()
		},
	}
	var sb strings.Builder
	for i := 0; i < 4+r.next(24); i++ {
		switch r.next(5) {
		case 0, 1:
			sb.WriteString(words[r.next(len(words))])
		case 2:
			e := encodings[r.next(len(encodings))]
			s := secrets[r.next(len(secrets))]
			sb.WriteString(disguise[r.next(len(disguise))](e.enc(s.value)))
		case 3:
			// A piece of an encoded secret: the beginning of something that
			// does not come.
			e := encodings[r.next(len(encodings))]
			enc := e.enc(secrets[r.next(len(secrets))].value)
			a := r.next(len(enc))
			sb.WriteString(enc[a : a+r.next(len(enc)-a)+1])
		case 4:
			s := secrets[r.next(len(secrets))].value
			sb.WriteString(wrap(base64.StdEncoding.EncodeToString([]byte(words[r.next(len(words))]+s)), 2+r.next(60)))
		}
		sb.WriteString(seps[r.next(len(seps))])
	}
	return []byte(sb.String())
}
