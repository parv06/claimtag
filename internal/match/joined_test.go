package match

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
)

// shortest is less than the length of any secret here, as the least length of
// a value in the vault is for the client that joins texts.
const shortest = 8

// alike checks that searching the joined texts gives the same answer for each
// text as searching it by itself, and returns how many searches it took.
func alike(t testing.TB, m *Matcher, texts [][]byte, size int) int {
	t.Helper()
	got := make([]*Found, len(texts))
	groups := Join(texts, shortest, size)
	for _, j := range groups {
		masked, hits := m.Mask(j.Text())
		found, ok := j.Split(masked, hits)
		if !ok || len(found) != len(j.Parts) {
			t.Fatalf("the answer for %q does not fit to its texts", j.Text())
		}
		for k, i := range j.Parts {
			if got[i] != nil {
				t.Fatalf("text %d is asked about twice", i)
			}
			got[i] = &found[k]
		}
	}
	for i, text := range texts {
		masked, hits := m.Mask(text)
		if got[i] == nil {
			t.Fatalf("text %d is not asked about", i)
		}
		if !bytes.Equal(got[i].Text, masked) || !slices.Equal(got[i].Hits, hits) {
			t.Fatalf("text %d of %d, %q\n by itself: %q %+v\n joined:    %q %+v", i, len(texts), text, masked, hits, got[i].Text, got[i].Hits)
		}
	}
	return len(groups)
}

func allSecrets() []known {
	all := append([]known{}, testSecrets...)
	return append(append(all, oddSecrets...), lineSecret)
}

func TestJoinedTextsFindTheSame(t *testing.T) {
	m := buildAll(t)
	defer m.Close()
	secrets := allSecrets()
	r := newRand(27)
	encoded := func() string {
		return encodings[r.next(len(encodings))].enc(secrets[r.next(len(secrets))].value)
	}
	rounds, found := 250, 0
	if testing.Short() {
		rounds = 50
	}
	for range rounds {
		texts := make([][]byte, 1+r.next(12))
		for i := range texts {
			switch r.next(12) {
			case 0: // nothing but a secret, up to both ends of the text
				texts[i] = []byte(encoded())
			case 1:
				texts[i] = [][]byte{gz([]byte(encoded())), zl([]byte(encoded())), utf16le(encoded()), []byte("x^2 \u200bx\u200b^"), {0}, []byte("\xa9\xf0\x9f"), {}, []byte("x\n"), []byte("\r")}[r.next(9)]
			default:
				texts[i] = randomDocument(r, secrets)
			}
		}
		// One that begins in a text and ends in the next is in neither.
		for range r.next(4) {
			i, whole := r.next(len(texts)), encoded()
			cut := r.next(len(whole))
			texts[i] = append(slices.Clone(texts[i]), whole[:cut]...)
			if i+1 < len(texts) {
				texts[i+1] = append([]byte(whole[cut:]), texts[i+1]...)
			}
		}
		alike(t, m, texts, []int{50, 2 << 10, 1 << 20}[r.next(3)])
		for _, text := range texts {
			_, hits := m.Mask(text)
			found += len(hits)
		}
	}
	if found < rounds {
		t.Errorf("only %d secrets in all of the texts", found)
	}
}

// What a search does with a text as a whole. In each case, texts that are
// joined without looking at them give another answer.
func TestTextsThatStayApart(t *testing.T) {
	half := known{"id-half", "ctag_kkkkkkkkkkkkkkkkkkkkkkkkkk", "\xa9FAKE-from-the-middle-of-a-letter"}
	m := buildOf(t, append(allSecrets(), half)...)
	defer m.Close()
	secret := testSecrets[0].value
	zeros := enc64(gz(make([]byte, maxInflate)))
	bombs := make([][]byte, 9)
	for i := range bombs {
		bombs[i] = []byte(fmt.Sprint(i, " ", zeros))
	}
	for what, texts := range map[string][][]byte{
		"compressed data uses up the room": append(bombs, []byte(enc64(gz([]byte("config: "+secret))))),
		"places where it may begin":        {[]byte(strings.Repeat("max x^2 ", 20)), zl([]byte(secret))},
		"places in letters":                {[]byte(strings.Repeat("max x y ", 20)), zl([]byte(secret))},
		"wide characters":                  {[]byte("a text without any"), utf16le("a password: " + secret)},
		"look-alikes":                      {[]byte("caf\u00e9" + half.value[1:]), []byte("a\u200bb and more")},
	} {
		alike(t, m, texts, 1<<20)
		var apart []Hit
		var want [][]byte
		for _, text := range texts {
			masked, hits := m.Mask(text)
			want, apart = append(want, masked), append(apart, hits...)
		}
		if len(apart) == 0 {
			t.Errorf("%s: nothing was found at all", what)
		}
		if masked, _ := m.Mask(bytes.Join(texts, between)); bytes.Equal(masked, bytes.Join(want, between)) {
			t.Errorf("%s: this makes no difference, so the test shows nothing", what)
		}
	}
	// The other way round as well: what is no secret in any of them is none
	// when they are joined.
	alike(t, m, [][]byte{[]byte("log in with " + secret[:9]), []byte(secret[9:] + " please"), []byte(enc64([]byte(secret))[:12]), []byte(enc64([]byte(secret))[12:])}, 1<<20)
}

func TestFewSearchesForManyTexts(t *testing.T) {
	m := build(t)
	defer m.Close()
	var texts [][]byte
	total := 0
	for i, file := range goSource(t, 3<<20) {
		if i%40 == 7 {
			file = append(slices.Clone(file), "\n// "+enc64([]byte("u:"+testSecrets[0].value))...)
		}
		for part := range slices.Chunk(file, 5000) {
			texts = append(texts, part)
			total += len(part)
		}
		texts = append(texts, file)
		total += len(file)
	}
	const size = 1 << 20
	n := alike(t, m, texts, size)
	// Long files are searched by themselves, and so are the few texts with a
	// sign in them that may begin compressed data.
	by := 0
	for _, text := range texts {
		if len(text) > alone || bare(text) {
			by++
		}
	}
	t.Logf("%d texts, %.1f MB: %d searches, %d of them for one text", len(texts), float64(total)/1e6, n, by)
	if most := by + total/size + 3; n > most {
		t.Errorf("%d searches for %d texts, want at most %d", n, len(texts), most)
	}
}

// An answer that does not fit to the texts is not cut up.
func TestSplitRefusesWhatDoesNotFit(t *testing.T) {
	secret := testSecrets[0]
	m := buildOf(t, secret, known{"id-between", "ctag_mmmmmmmmmmmmmmmmmmmmmmmmmm", "FAKE\n\x00\nborder"})
	defer m.Close()
	texts := [][]byte{[]byte("one " + secret.value), []byte("two"), []byte(secret.value + " three " + secret.value)}
	j := Join(texts, shortest, 1<<20)[0]
	if len(j.Parts) != 3 {
		t.Fatalf("%+v is not one group", j.Parts)
	}
	masked, hits := m.Mask(j.Text())
	if _, ok := j.Split(masked, hits); !ok {
		t.Fatal("the answer itself is refused")
	}
	if hits[0].Start != 4 || len(hits) != 3 {
		t.Errorf("the hits were changed: %+v", hits)
	}
	change := func(edit func(h []Hit) []Hit) []Hit { return edit(slices.Clone(hits)) }
	for what, answer := range map[string]struct {
		masked []byte
		hits   []Hit
	}{
		"no places":            {masked, change(func(h []Hit) []Hit { h[0].Start, h[0].End = 0, 0; return h })},
		"no hits":              {masked, nil},
		"one hit less":         {masked, hits[:2]},
		"one hit more":         {masked, append(slices.Clone(hits), hits[2])},
		"another order":        {masked, change(func(h []Hit) []Hit { slices.Reverse(h); return h })},
		"another mask":         {masked, change(func(h []Hit) []Hit { h[1].Mask = "ctag_x"; return h })},
		"a place too long":     {masked, change(func(h []Hit) []Hit { h[0].End += 5; return h })},
		"less text":            {masked[:len(masked)-1], hits},
		"more text":            {append(slices.Clone(masked), 'x'), hits},
		"the text as it was":   {j.Text(), hits},
		"nothing":              {nil, nil},
		"a border is not here": {bytes.ReplaceAll(masked, between, []byte("\n")), hits},
	} {
		if found, ok := j.Split(answer.masked, answer.hits); ok {
			t.Errorf("%s: %+v", what, found)
		}
	}
	// A secret that holds what stands between two texts.
	j = Join([][]byte{[]byte("ends with FAKE"), []byte("border begins")}, shortest, 1<<20)[0]
	if masked, hits := m.Mask(j.Text()); len(hits) != 1 {
		t.Errorf("%q", masked)
	} else if _, ok := j.Split(masked, hits); ok {
		t.Error("a find that reaches from one text into the next was cut up")
	}
	if got := Join(nil, shortest, 1<<20); len(got) != 0 {
		t.Errorf("%+v for no texts", got)
	}
}

func FuzzJoined(f *testing.F) {
	m := buildAll(f)
	f.Cleanup(m.Close)
	secret := testSecrets[0].value
	for _, s := range [][3]string{{"a", "b", "c"}, {secret, enc64([]byte(secret)), "x " + secret}, {"x^", "\r", enc64(gz([]byte(secret)))}, {"\u200b", uEscapes(secret), "\uff21"}, {"%4", "1%41", "\\u00"}} {
		f.Add([]byte(s[0]), []byte(s[1]), []byte(s[2]))
	}
	f.Fuzz(func(t *testing.T, a, b, c []byte) {
		alike(t, m, [][]byte{a, []byte(secret), b, []byte(enc64([]byte("u:" + secret))), c, a}, 1<<20)
	})
}

func BenchmarkJoin(b *testing.B) {
	var texts [][]byte
	total := 0
	for _, file := range goSource(b, 2<<20) {
		for part := range slices.Chunk(file, 8000) {
			texts = append(texts, part)
			total += len(part)
		}
	}
	b.SetBytes(int64(total))
	for b.Loop() {
		Join(texts, shortest, 1<<20)
	}
}
