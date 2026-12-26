package match

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"unicode/utf16"

	"claimtag/internal/leakscan"
)

// All values are made up.
var testSecrets = []struct{ id, mask, value string }{
	{"id-key", "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa", "sk_" + "test_FAKEmatchTESTaaaa1111bbbb2222cccc"},
	{"id-pass", "ctag_bbbbbbbbbbbbbbbbbbbbbbbbbb", "FAKE-m$/+@pass!#%&=?wo\"rd\\/x+Z<>'"},
	{"id-short", "ctag_cccccccccccccccccccccccccc", "FAKEpw-9"},
	{"id-inner", "ctag_dddddddddddddddddddddddddd", "FAKEmatchTESTaaaa1111"}, // inside the first one
}

func build(t testing.TB) *Matcher {
	t.Helper()
	var b Builder
	for _, s := range testSecrets {
		if err := b.Add(s.id, s.mask, []byte(s.value)); err != nil {
			t.Fatal(err)
		}
	}
	return b.Build()
}

func enc64(b []byte) string { return base64.StdEncoding.EncodeToString(b) }

func wrap(s string, n int) string {
	var lines []string
	for len(s) > n {
		lines = append(lines, s[:n])
		s = s[n:]
	}
	return strings.Join(append(lines, s), "\n")
}

func gz(b []byte) []byte {
	var buf bytes.Buffer
	w := gzip.NewWriter(&buf)
	w.Write(b)
	w.Close()
	return buf.Bytes()
}

func utf16le(s string) []byte {
	var out []byte
	for _, u := range utf16.Encode([]rune(s)) {
		out = append(out, byte(u), byte(u>>8))
	}
	return out
}

func uEscapes(s string) string {
	var sb strings.Builder
	for _, c := range []byte(s) {
		fmt.Fprintf(&sb, "\\u%04x", c)
	}
	return sb.String()
}

func entities(s string) string {
	var sb strings.Builder
	for _, c := range []byte(s) {
		fmt.Fprintf(&sb, "&#%d;", c)
	}
	return sb.String()
}

func hexWith(b []byte, format, sep string) string {
	parts := make([]string, len(b))
	for i, c := range b {
		parts[i] = fmt.Sprintf(format, c)
	}
	return strings.Join(parts, sep)
}

// encodings are the ordinary ways a secret is written. Each returns the text
// that stands where the secret would.
var encodings = []struct {
	name string
	enc  func(s string) string
}{
	{"plain", func(s string) string { return s }},
	{"json string", func(s string) string { j, _ := json.Marshal(s); return string(j) }},
	{"json string, no html escaping", func(s string) string {
		var buf bytes.Buffer
		e := json.NewEncoder(&buf)
		e.SetEscapeHTML(false)
		e.Encode(s)
		return strings.TrimSpace(buf.String())
	}},
	{"url query escape", url.QueryEscape},
	{"url path escape", url.PathEscape},
	{"url lower-case hex", func(s string) string {
		var sb strings.Builder
		for _, c := range []byte(s) {
			fmt.Fprintf(&sb, "%%%02x", c)
		}
		return sb.String()
	}},
	{"base64", func(s string) string { return enc64([]byte(s)) }},
	{"base64 no padding", func(s string) string { return base64.RawStdEncoding.EncodeToString([]byte(s)) }},
	{"base64 shifted 1 (user:secret)", func(s string) string { return enc64([]byte("u:" + s)) }},
	{"base64 shifted 2", func(s string) string { return enc64([]byte("admin:" + s + ":tail")) }},
	{"base64 shifted 0 with tail", func(s string) string { return enc64([]byte("abc" + s + "xyz")) }},
	{"base64url in a token", func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(`{"k":"` + s + `"}`)) }},
	{"base64 twice", func(s string) string { return enc64([]byte(enc64([]byte(s)))) }},
	{"base64 wrapped at 20", func(s string) string { return wrap(enc64([]byte("xxxxxxx"+s)), 20) }},
	{"base64 wrapped at 76 with CRLF and indent", func(s string) string {
		return strings.ReplaceAll(wrap(enc64([]byte(strings.Repeat("pad ", 30)+s+strings.Repeat(" pad", 30))), 76), "\n", "\r\n    ")
	}},
	{"hex", func(s string) string { return hex.EncodeToString([]byte(s)) }},
	{"hex upper", func(s string) string { return strings.ToUpper(hex.EncodeToString([]byte(s))) }},
	{"hex shifted by one digit", func(s string) string { return "a" + hex.EncodeToString([]byte(s)) }},
	{"hex with spaces", func(s string) string { return hexWith([]byte(s), "%02X", " ") }},
	{"hex with colons", func(s string) string { return hexWith([]byte(s), "%02x", ":") }},
	{"hex as 0x list", func(s string) string { return hexWith([]byte(s), "0x%02x", ", ") }},
	{"hex as \\x escapes", func(s string) string { return hexWith([]byte(s), "\\x%02x", "") }},
	{"html entities", entities},
	{"html escape", html.EscapeString},
	{"\\u escapes", uEscapes},
	{"gzip then base64", func(s string) string { return enc64(gz([]byte("config: " + s))) }},
	{"utf-16 then base64", func(s string) string { return enc64(utf16le("echo " + s)) }},
	{"base32", func(s string) string { return base32.StdEncoding.EncodeToString([]byte(s)) }},
	{"json string holding base64", func(s string) string {
		j, _ := json.Marshal(map[string]string{"auth": "Basic " + enc64([]byte("user:"+s))})
		return string(j)
	}},
	{"base64 of a json string", func(s string) string { j, _ := json.Marshal(map[string]string{"password": s}); return enc64(j) }},
	{"url-encoded base64", func(s string) string { return url.QueryEscape(enc64([]byte(">>>" + s))) }},
}

func TestEveryOrdinaryEncodingIsMasked(t *testing.T) {
	m := build(t)
	defer m.Close()
	for _, e := range encodings {
		for _, s := range testSecrets[:3] {
			t.Run(e.name+"/"+s.id, func(t *testing.T) {
				before, after := "line one, before\nkey = ", "\nline three, after\n"
				in := before + e.enc(s.value) + after
				out, hits := m.Mask([]byte(in))
				if found := leakscan.Find(out, []byte(s.value)); len(found) > 0 {
					t.Fatalf("the secret is still in the output (as %v):\n%s", found, out)
				}
				if !bytes.Contains(out, []byte(s.mask)) {
					t.Fatalf("the mask is not in the output:\n%s", out)
				}
				// Only the encoded secret is replaced: the text around it is untouched.
				if !bytes.HasPrefix(out, []byte("line one, before\nkey")) || !bytes.HasSuffix(out, []byte("line three, after\n")) {
					t.Errorf("the surrounding text was changed:\n%s", out)
				}
				ok := false
				for _, h := range hits {
					ok = ok || h.ID == s.id
				}
				if !ok {
					t.Errorf("no hit for %s: %+v", s.id, hits)
				}
			})
		}
	}
}

func TestReplacementIsExactInsideBase64(t *testing.T) {
	m := build(t)
	defer m.Close()
	s := testSecrets[0]
	// Other data before and after the secret, inside the same base64 value.
	enc := enc64([]byte(strings.Repeat("A", 30) + s.value + strings.Repeat("B", 30)))
	out, _ := m.Mask([]byte("x " + enc + " y"))
	head := enc64([]byte(strings.Repeat("A", 30)))
	if !bytes.HasPrefix(out, []byte("x "+head[:36])) {
		t.Errorf("base64 text before the secret was not kept: %s", out)
	}
	if !bytes.HasSuffix(out, []byte(" y")) || !bytes.Contains(out, []byte("QkJC")) {
		t.Errorf("base64 text after the secret was not kept: %s", out)
	}
}

// A word at the end of the line above lands in the same base64 run as the
// value below it. The compressed stream is still found, and the word is kept.
func TestCompressedValueBelowALineOfText(t *testing.T) {
	m := build(t)
	defer m.Close()
	for _, s := range testSecrets[:3] {
		for _, pack := range []func([]byte) []byte{gz, zl} {
			in := "some log line\n" + enc64(pack([]byte("config: "+s.value))) + "\nmore text here"
			out, _ := m.Mask([]byte(in))
			if found := leakscan.Find(out, []byte(s.value)); len(found) > 0 {
				t.Fatalf("%s is still in the output (as %v)", s.id, found)
			}
			if _, err := gzipOrZlibDecode(strings.Split(string(out), "\n")[1]); err == nil {
				t.Fatalf("%s: the compressed value still decodes:\n%s", s.id, out)
			}
			if !strings.HasPrefix(string(out), "some log ") || !strings.HasSuffix(string(out), "more text here") {
				t.Errorf("the surrounding text was changed:\n%s", out)
			}
		}
	}
}

func zl(b []byte) []byte {
	var buf bytes.Buffer
	w := zlib.NewWriter(&buf)
	w.Write(b)
	w.Close()
	return buf.Bytes()
}

func gzipOrZlibDecode(text string) ([]byte, error) {
	raw, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return nil, err
	}
	if r, err := gzip.NewReader(bytes.NewReader(raw)); err == nil {
		return io.ReadAll(r)
	}
	r, err := zlib.NewReader(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	return io.ReadAll(r)
}

func TestLongerSecretWinsOverTheOneInside(t *testing.T) {
	m := build(t)
	defer m.Close()
	out, hits := m.Mask([]byte("a " + testSecrets[0].value + " b " + testSecrets[3].value + " c"))
	want := "a " + testSecrets[0].mask + " b " + testSecrets[3].mask + " c"
	if string(out) != want {
		t.Fatalf("got  %q\nwant %q", out, want)
	}
	if len(hits) != 2 || hits[0].ID != "id-key" || hits[1].ID != "id-inner" {
		t.Fatalf("hits: %+v", hits)
	}
}

func TestSeveralSecretsAndRepeats(t *testing.T) {
	m := build(t)
	defer m.Close()
	a, b := testSecrets[0], testSecrets[1]
	in := a.value + a.value + "\n" + enc64([]byte(a.value+b.value)) + "\n" + hex.EncodeToString([]byte(b.value)) + "|" + b.value
	out, hits := m.Mask([]byte(in))
	for _, s := range []string{a.value, b.value} {
		if found := leakscan.Find(out, []byte(s)); len(found) > 0 {
			t.Fatalf("a secret is left (as %v): %s", found, out)
		}
	}
	if len(hits) < 6 {
		t.Errorf("%d hits, want at least 6: %+v", len(hits), hits)
	}
}

func TestTextWithoutSecretsIsUntouched(t *testing.T) {
	m := build(t)
	defer m.Close()
	in := "nothing here: " + testSecrets[0].mask + " " + enc64([]byte("just some ordinary data, nothing secret")) +
		" deadbeefcafebabe0123456789abcdef %41%42 \\u0041 &amp; ＡＢＣ sk_" + "test_FAKEmatchTESTaaaa1112bbbb2222cccc FAKEpw-8" // each one character off
	out, hits := m.Mask([]byte(in))
	if string(out) != in || len(hits) != 0 {
		t.Fatalf("text changed or hits reported: %+v\n%s", hits, out)
	}
}

func TestEmptyMatcherAndEmptyText(t *testing.T) {
	var b Builder
	m := b.Build()
	if out, hits := m.Mask([]byte("abc")); string(out) != "abc" || hits != nil {
		t.Fatal("an empty matcher changed text")
	}
	full := build(t)
	defer full.Close()
	if out, _ := full.Mask(nil); len(out) != 0 {
		t.Fatal("empty text gave output")
	}
	var nilM *Matcher
	if out, _ := nilM.Mask([]byte("abc")); string(out) != "abc" {
		t.Fatal("a nil matcher changed text")
	}
}

// Two cheap Unicode disguises are undone. Other deliberate tricks are not
// attempted; TestDeliberateTricksAreNotCaught records that honestly.
func TestZeroWidthAndFullWidth(t *testing.T) {
	m := build(t)
	defer m.Close()
	s := testSecrets[0]
	zw := strings.Join(strings.Split(s.value, ""), "\u200b")
	var fw strings.Builder
	for _, c := range s.value {
		if c >= 33 && c <= 126 {
			fw.WriteRune(c + 0xFEE0)
		} else {
			fw.WriteRune(c)
		}
	}
	for name, in := range map[string]string{"zero-width": zw, "full-width": fw.String()} {
		out, _ := m.Mask([]byte("a " + in + " b"))
		if string(out) != "a "+s.mask+" b" {
			t.Errorf("%s: got %q", name, out)
		}
	}
}

func TestDeliberateTricksAreNotCaught(t *testing.T) {
	m := build(t)
	defer m.Close()
	s := testSecrets[0].value
	reversed := []byte(s)
	for i, j := 0, len(reversed)-1; i < j; i, j = i+1, j-1 {
		reversed[i], reversed[j] = reversed[j], reversed[i]
	}
	xored := make([]byte, len(s))
	for i := range xored {
		xored[i] = s[i] ^ 0x5A
	}
	tricks := map[string]string{
		"reversed":   string(reversed),
		"split":      s[:20] + "\" + \"" + s[20:],
		"xor in hex": hex.EncodeToString(xored),
		"spaced":     strings.Join(strings.Split(s, ""), " "),
	}
	for name, in := range tricks {
		if _, hits := m.Mask([]byte(in)); len(hits) != 0 {
			t.Errorf("%s was caught; update the threat model and this test", name)
		}
	}
}

func TestClosedMatcherPassesNothingOn(t *testing.T) {
	m := build(t)
	var out bytes.Buffer
	w := m.NewWriter(&out)
	w.Write([]byte("some text that is still held back"))
	m.Close()
	if got, _ := m.Mask([]byte("text")); got != nil {
		t.Fatal("a closed matcher returned text")
	}
	if _, _, ok := m.TryMask([]byte("text")); ok {
		t.Fatal("a closed matcher reported success")
	}
	if err := w.Close(); err != ErrClosed || out.Len() != 0 {
		t.Fatalf("a stream over a closed matcher passed text on: err=%v, %d bytes", err, out.Len())
	}
}

// ---- streaming --------------------------------------------------------------

func filler(n int) string {
	var sb strings.Builder
	for i := 0; sb.Len() < n; i++ {
		fmt.Fprintf(&sb, "log line %d: nothing to see, value=%d ok\n", i, i*7919)
	}
	return sb.String()[:n]
}

func streamMask(t testing.TB, m *Matcher, in []byte, chunk int) ([]byte, []Hit) {
	var out bytes.Buffer
	w := m.NewWriter(&out)
	for i := 0; i < len(in); i += chunk {
		end := min(i+chunk, len(in))
		if _, err := w.Write(in[i:end]); err != nil {
			t.Fatal(err)
		}
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if again := rebuild(in, w.Hits()); again != out.String() {
		t.Errorf("in pieces of %d: the masks stand at other places than the hits say", chunk)
	}
	return out.Bytes(), w.Hits()
}

func TestStreamFindsSecretsAcrossEveryChunkBoundary(t *testing.T) {
	m := build(t)
	defer m.Close()
	m.window = 700 // longer than any encoded test secret; small, so that many flushes happen
	for _, e := range encodings {
		if strings.Contains(e.name, "wrapped at 76") {
			continue // longer than the test window by design
		}
		s := testSecrets[1]
		doc := []byte(filler(1900) + "key=" + e.enc(s.value) + "\n" + filler(2100) + e.enc(testSecrets[0].value) + filler(900))
		want, _ := m.Mask(doc)
		for _, chunk := range []int{1, 3, 64, 699, 700, 701, 1399, 1400, 5000} {
			got, _ := streamMask(t, m, doc, chunk)
			for _, sec := range testSecrets[:2] {
				if found := leakscan.Find(got, []byte(sec.value)); len(found) > 0 {
					t.Fatalf("%s, chunk %d: %s is left in the stream (as %v)", e.name, chunk, sec.id, found)
				}
			}
			if !bytes.Equal(got, want) {
				t.Errorf("%s, chunk %d: the stream result differs from the one-shot result", e.name, chunk)
			}
		}
	}
}

func TestStreamPassesCleanTextUnchanged(t *testing.T) {
	m := build(t)
	defer m.Close()
	m.window = 300
	doc := []byte(filler(20000))
	for _, chunk := range []int{1, 17, 300, 4096} {
		got, hits := streamMask(t, m, doc, chunk)
		if !bytes.Equal(got, doc) || len(hits) != 0 {
			t.Fatalf("chunk %d: clean text was changed", chunk)
		}
	}
}

func TestStreamDefaultWindowCoversTheLongestEncoding(t *testing.T) {
	m := build(t)
	defer m.Close()
	longest := 0
	for _, e := range encodings {
		for _, s := range testSecrets {
			longest = max(longest, len(e.enc(s.value)))
		}
	}
	if w := m.streamWindow(); w < 2*longest {
		t.Fatalf("stream window %d is too small for an encoded secret of %d bytes", w, longest)
	}
}

// ---- fuzzing ----------------------------------------------------------------

func FuzzMask(f *testing.F) {
	for _, e := range encodings {
		f.Add([]byte("a "+e.enc(testSecrets[1].value)+" b"), uint8(7))
	}
	f.Add([]byte("\\u00"), uint8(1))
	f.Add([]byte("&#x;&#99999999999;%4"), uint8(2))
	f.Add([]byte{0x1f, 0x8b, 8, 0, 0, 0, 0, 0, 0, 3, 1}, uint8(3))
	m := build(f)
	m.window = 400
	f.Fuzz(func(t *testing.T, data []byte, chunk uint8) {
		out, hits := m.Mask(data)
		// No panic, and: text that gave no hit is returned unchanged.
		if len(hits) == 0 && !bytes.Equal(out, data) {
			t.Fatalf("no hits, but the text changed")
		}
		// A secret in clear never survives, whatever surrounds it.
		with := append(append(append([]byte{}, data...), testSecrets[0].value...), data...)
		out, _ = m.Mask(with)
		if bytes.Contains(out, []byte(testSecrets[0].value)) {
			t.Fatalf("a plain secret survived")
		}
		got, _ := streamMask(t, m, with, int(chunk)+1)
		if bytes.Contains(got, []byte(testSecrets[0].value)) {
			t.Fatalf("a plain secret survived in the stream")
		}
		// Text shorter than the stream's limit is cut only at line breaks,
		// and that cut changes nothing: the result is the one-shot result.
		if len(with) < 2*m.window && !bytes.Equal(got, out) {
			t.Fatalf("in pieces of %d bytes the stream gave %q, the one-shot call %q", int(chunk)+1, got, out)
		}
	})
}

// ---- false alarms and speed, on the Go standard library's source -----------

func goSource(tb testing.TB, limit int) [][]byte {
	root := filepath.Join(runtime.GOROOT(), "src")
	var files [][]byte
	total := 0
	filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		if limit > 0 && total >= limit {
			return filepath.SkipAll
		}
		if b, err := os.ReadFile(path); err == nil {
			files = append(files, b)
			total += len(b)
		}
		return nil
	})
	if len(files) == 0 {
		tb.Skip("the Go source is not available at " + root)
	}
	return files
}

func TestNoFalseAlarmOnGoSource(t *testing.T) {
	if testing.Short() {
		t.Skip("slow: reads the whole Go standard library")
	}
	m := build(t)
	defer m.Close()
	files := goSource(t, 0)
	total, alarms := 0, 0
	for _, f := range files {
		out, hits := m.Mask(f)
		total += len(f)
		if len(hits) != 0 || !bytes.Equal(out, f) {
			alarms++
		}
	}
	t.Logf("%d files, %.1f MB, %d false alarms", len(files), float64(total)/1e6, alarms)
	if alarms != 0 {
		t.Fatalf("%d files gave a false alarm", alarms)
	}
}

func benchMatcher(b *testing.B, n int) *Matcher {
	var bl Builder
	for i := 0; i < n; i++ {
		bl.Add(fmt.Sprintf("id%d", i), fmt.Sprintf("ctag_%026d", i), []byte(fmt.Sprintf("sk_"+"test_FAKEbench%04dKq2ZxW7pLm9Tn3Rb6Yc", i)))
	}
	return bl.Build()
}

func BenchmarkMaskGoSource(b *testing.B) {
	files := goSource(b, 8<<20)
	total := 0
	for _, f := range files {
		total += len(f)
	}
	for _, n := range []int{1, 10, 100} {
		b.Run(fmt.Sprintf("secrets=%d", n), func(b *testing.B) {
			m := benchMatcher(b, n)
			defer m.Close()
			b.SetBytes(int64(total))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				for _, f := range files {
					m.Mask(f)
				}
			}
		})
	}
}

func BenchmarkMaskPlainLog(b *testing.B) {
	doc := []byte(filler(4 << 20))
	m := benchMatcher(b, 10)
	defer m.Close()
	b.SetBytes(int64(len(doc)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Mask(doc)
	}
}

// Text that is mostly base64, as a file of certificates or a JSON document
// with attachments is: the decoders have the most to do here.
func BenchmarkMaskBase64Text(b *testing.B) {
	raw := make([]byte, 3<<18)
	state := uint64(20261226)
	for i := range raw {
		state = state*6364136223846793005 + 1442695040888963407
		raw[i] = byte(state >> 56)
	}
	enc := base64.StdEncoding.EncodeToString(raw)
	for name, doc := range map[string]string{
		"wrapped at 64": wrap(enc, 64),
		"one line":      `{"attachment":"` + enc + `"}`,
	} {
		b.Run(name, func(b *testing.B) {
			m := benchMatcher(b, 10)
			defer m.Close()
			b.SetBytes(int64(len(doc)))
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				m.Mask([]byte(doc))
			}
		})
	}
}

// Data that is not text, as a picture or an archive is: 'claimtag scan'
// compares such files with the secrets too.
func BenchmarkMaskBinary(b *testing.B) {
	raw := make([]byte, 4<<20)
	state := uint64(20261226)
	for i := range raw {
		state = state*6364136223846793005 + 1442695040888963407
		raw[i] = byte(state >> 56)
	}
	m := benchMatcher(b, 10)
	defer m.Close()
	b.SetBytes(int64(len(raw)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		m.Mask(raw)
	}
}
