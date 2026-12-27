package detect

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"hash/maphash"
	"regexp"
	"slices"
	"sort"
	"strings"
	"unicode"

	"claimtag/internal/match"
)

// AllowWord, anywhere on a line, says that what looks like a secret there is
// none.
const AllowWord = "claimtag:allow"

// Allowed returns a function that says whether a find in text stands on a
// line that holds the allow word.
func Allowed(text []byte) func(f Find) bool {
	word := []byte(AllowWord)
	if !bytes.Contains(text, word) {
		return func(Find) bool { return false }
	}
	from, to, yes := 0, -1, false // the line looked at last: one line can hold many finds
	return func(f Find) bool {
		if f.Start >= from && f.End <= to {
			return yes
		}
		from, to = bytes.LastIndexByte(text[:f.Start], '\n')+1, len(text)
		if i := bytes.IndexByte(text[f.End:], '\n'); i >= 0 {
			to = f.End + i
		}
		yes = bytes.Contains(text[from:to], word)
		return yes
	}
}

// SearchUnder is Search for a value that a program has read already, and that
// stands under name there: a field of a JSON object, a variable of the
// environment.
func SearchUnder(name, value string, opt Options) []Find {
	out, _ := searchUnder(name, value, opt)
	return out
}

func searchUnder(name, value string, opt Options) (out []Find, more bool) {
	text := []byte(value)
	out, more = searchAll(text, opt)
	p := placeOf(opt.Name)
	if p.kind == kindUnknown || p.kind == kindCode {
		p.kind = kindData
	}
	if name == "" || len(name) > maxName || p.kind == kindLock {
		return out, more
	}
	for i := range out {
		if ofPerson(out[i], name) {
			out[i].Sure = Likely
		}
	}
	from := len(value) - len(strings.TrimLeft(value, " \t\r\n"))
	to := len(strings.TrimRight(value, " \t\r\n"))
	if from >= to {
		return out, more
	}
	w := words(name)
	c, _, doubt := classify(w)
	if c == notSecret {
		if c, _ = mentions(w, p.kind == kindEnv); c == notSecret || !machineMade(value[from:to]) {
			return out, more
		}
	}
	s := &search{text: text, place: p}
	s.value(span{from, to, true}, name, c, doubt)
	for i := range s.out {
		s.out[i].Line = 1 + strings.Count(value[:from], "\n")
	}
	if len(s.out) == 0 {
		return out, more
	}
	return resolve(append(out, s.out...)), more
}

// MadeForLogins says whether a file of this name is made to hold logins, one
// to a line: a real .env file, .npmrc, credentials. Options.Name with such a
// name makes the search stricter.
func MadeForLogins(name string) bool {
	p := placeOf(name)
	return p.kind == kindEnv && !p.practice
}

// Hidden is a secret that was taken out of a text. It says what the secret
// looked like and never what it was.
type Hidden struct {
	Name   string // "GitHub token", "a password inside an address"
	Number int    // the same for equal values that one Hider met
	// What says it in full where the name stands beside the value and Name
	// leaves it out: "a value under a name that says password".
	What string
}

// String is the stand-in that takes the secret's place.
func (h Hidden) String() string {
	return fmt.Sprintf("[hidden by claimtag: %s (%d)]", h.Name, h.Number)
}

var (
	standInForm = regexp.MustCompile(`\[hidden by claimtag: [^\[\]()\n]{1,60} \(\d{1,6}\)\]`)
	noteFirst   = regexp.MustCompile(`^` + standInForm.String())
)

// noteAt returns the length of the stand-in that a text begins with, or 0.
func noteAt(text []byte) int {
	if len(text) == 0 || text[0] != '[' {
		return 0
	}
	return len(noteFirst.Find(text[:min(len(text), 100)])) // no stand-in is longer
}

// HoldsStandIn says whether a text holds a stand-in that a Hider wrote.
// Whoever writes such a text into a file overwrites the value it stands for.
func HoldsStandIn(text string) bool {
	return strings.Contains(text, "[hidden by claimtag: ") && standInForm.MatchString(text)
}

// A Hider takes what looks like a secret out of texts and puts a stand-in in
// its place. It takes out what is likely or certain, and leaves what is only
// possible.
//
// It works in two steps, because a value that stands under a telling name in
// one place may stand alone in the next: Look goes over all the texts that
// belong together, and Hide then takes every copy of what was found out of
// each of them, also a copy in base64 or another encoding.
//
// The zero value is ready.
type Hider struct {
	// Keep, when set, says that a value stays although it looks like a
	// secret: a mask that was made in the shape of a key.
	Keep func(value string) bool
	// Memory, when set, is asked first what is in a text.
	Memory *Memory
	// Hidden is what was found, each value once.
	Hidden []Hidden
	// Places is how many places were changed.
	Places int

	used   map[int]bool // the numbers of the notes that Hide put in
	seed   maphash.Seed
	number map[uint64]int // of a value, by its hash
	texts  map[uint64]*inText
	// the text that was asked for last
	lastText string
	last     *inText

	copies finder         // values that are looked for everywhere
	alone  map[string]int // values that count only where they stand alone
	sizes  []int          // the lengths of those
	begins [256]bool      // and their first bytes
}

// inText is what is to be done in one text and in no other.
type inText struct {
	whole int   // the number of the note that takes the place of all of it
	cuts  []cut // values that are too ordinary to be looked for elsewhere
}

// Cut is a place in a text that Hide changes.
type Cut struct {
	Start, End int
	Hidden     Hidden
}

// cut is a part of a text that goes, and the number of its note.
type cut struct{ start, end, number int }

// maxHidden is how many different values one Hider takes out one by one. A
// text with more is a list of secrets: it goes as a whole.
const maxHidden = 10000

// Look notes what looks like a secret in text.
func (h *Hider) Look(text string, opt Options) {
	finds, more := h.Memory.search("", text, opt)
	h.look(text, finds, more)
}

// LookUnder is Look for a value that stands under a name: see SearchUnder.
func (h *Hider) LookUnder(name, value string, opt Options) {
	finds, more := h.Memory.search(name, value, opt)
	h.look(value, finds, more)
}

// Text is Look and Hide for a text that stands for itself.
func (h *Hider) Text(text string, opt Options) string {
	h.Look(text, opt)
	return h.Hide(text)
}

func (h *Hider) look(text string, finds []Find, more bool) {
	var allowed func(Find) bool
	for i, f := range finds {
		if f.Sure < Likely {
			continue
		}
		if allowed == nil {
			allowed = Allowed([]byte(text))
		}
		if allowed(f) || h.Keep != nil && h.Keep(text[f.Start:f.End]) {
			continue
		}
		if more || len(h.Hidden) >= maxHidden {
			h.in(text).whole = h.next(Hidden{Name: "a list of many secrets", What: "a list of many secrets"})
			return
		}
		end := f.End
		if f.Form == "" && strings.HasPrefix(f.Rule, "format/") {
			// A key that goes on after what its format asks for goes as a whole.
			next := len(text)
			if i+1 < len(finds) {
				next = finds[i+1].Start
			}
			for end < next && keyByte(text[end]) {
				end++
			}
		}
		h.note(f, text, f.Start, end)
	}
}

// in returns what is noted for one text.
func (h *Hider) in(text string) *inText {
	if h.last != nil && h.lastText == text {
		return h.last // it is asked for each find in a text, which may be long
	}
	key := h.hash(text)
	if h.texts[key] == nil {
		if h.texts == nil {
			h.texts = map[uint64]*inText{}
		}
		h.texts[key] = &inText{}
	}
	h.lastText, h.last = text, h.texts[key]
	return h.last
}

func (h *Hider) hash(s string) uint64 {
	if h.number == nil {
		h.seed, h.number = maphash.MakeSeed(), map[uint64]int{}
	}
	return maphash.String(h.seed, s)
}

func (h *Hider) next(one Hidden) int {
	one.Number = len(h.Hidden) + 1
	h.Hidden = append(h.Hidden, one)
	return one.Number
}

// note gives a value its number, and decides where it is looked for.
func (h *Hider) note(f Find, text string, start, end int) {
	value := text[start:end]
	key := h.hash(value)
	n, met := h.number[key]
	if !met {
		one := Hidden{Name: f.Name, What: f.Name}
		if f.Rule == "secret-name" || f.Rule == "table-column" || f.Rule == "bare-value" {
			one.Name = "a value" // the name stands beside it, or there is none
		}
		n = h.next(one)
		h.number[key] = n
	}
	switch reachOf(value) {
	case here:
		in := h.in(text)
		in.cuts = append(in.cuts, cut{start, end, n})
	case whereAlone:
		if !met {
			if h.alone == nil {
				h.alone = map[string]int{}
			}
			h.alone[value] = n
			h.begins[value[0]] = true
			if !slices.Contains(h.sizes, len(value)) {
				h.sizes = append(h.sizes, len(value))
			}
		}
	default:
		if !met {
			h.copies.add(value, n)
		}
	}
}

type reach int

const (
	everywhere reach = iota
	whereAlone       // not inside a longer word or number
	here             // only where it was found
)

// reachOf says where else a value is a secret. POSTGRES_PASSWORD=postgres is
// one; every other "postgres" in the same text is not, and hiding it would
// tell more than it hides. 847392 is not taken out of 18473925.
func reachOf(value string) reach {
	letters, digits := 0, 0
	for _, r := range value {
		switch {
		case r >= '0' && r <= '9':
			digits++
		case unicode.IsLetter(r):
			letters++
		default:
			letters, digits = -maxValue, -maxValue
		}
	}
	switch n := len(value); {
	case digits == n && n < 6, letters > 0 && digits == 0 && n < 16 && !mixed(value):
		return here
	case digits == n && n <= 24, n < headLen:
		return whereAlone
	}
	return everywhere
}

// mixed says whether small and capital letters are mixed as in no word.
func mixed(s string) bool {
	low := strings.ToLower(s)
	return s != low && s != strings.ToUpper(s) && s[1:] != low[1:]
}

// Hide returns text without the values that Look found, in this text or in
// another.
func (h *Hider) Hide(text string) string {
	cuts := h.Cuts(text)
	if len(cuts) == 0 {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	pos := 0
	for _, c := range cuts {
		b.WriteString(text[pos:c.Start])
		b.WriteString(c.StandIn(text))
		pos = c.End
		if h.used == nil {
			h.used = map[int]bool{}
		}
		h.used[c.Hidden.Number] = true
	}
	b.WriteString(text[pos:])
	h.Places += len(cuts)
	return b.String()
}

// Used returns what Hide has put a note in the place of. Hidden may hold more: a
// value in a line that went as a whole.
func (h *Hider) Used() (out []Hidden) {
	for _, one := range h.Hidden {
		if h.used[one.Number] {
			out = append(out, one)
		}
	}
	return out
}

// StandIn is what takes the place of a cut in text: the note, and as many line
// breaks as go with the value, so that the lines that follow keep their
// numbers.
func (c Cut) StandIn(text string) string {
	if c.Start == 0 && c.End == len(text) {
		return c.Hidden.String()
	}
	return c.Hidden.String() + strings.Repeat("\n", strings.Count(text[c.Start:c.End], "\n"))
}

// Cuts returns the places that Hide takes out of text, in their order.
func (h *Hider) Cuts(text string) []Cut {
	if len(h.Hidden) == 0 || text == "" {
		return nil
	}
	var cuts []cut
	if in := h.texts[h.hash(text)]; in != nil {
		if in.whole > 0 {
			return []Cut{{0, len(text), h.Hidden[in.whole-1]}}
		}
		cuts = append(cuts, in.cuts...)
	}
	cuts = h.standingAlone(text, cuts)
	if len(h.copies.values) > 0 {
		left := room
		cuts = h.copies.in([]byte(text), DefaultDepth, &left, cuts)
	}
	sort.SliceStable(cuts, func(i, j int) bool {
		if cuts[i].start != cuts[j].start {
			return cuts[i].start < cuts[j].start
		}
		return cuts[i].end > cuts[j].end
	})
	var out []Cut
	for i := 0; i < len(cuts); {
		c := cuts[i]
		for i++; i < len(cuts) && cuts[i].start < c.end; i++ {
			c.end = max(c.end, cuts[i].end) // two that overlap go together
		}
		out = append(out, Cut{c.start, c.end, h.Hidden[c.number-1]})
	}
	return out
}

// standingAlone finds the values that count only where they are not a part
// of a longer word.
func (h *Hider) standingAlone(text string, cuts []cut) []cut {
	if len(h.alone) == 0 {
		return cuts
	}
	for i := 0; i < len(text); i++ {
		if !h.begins[text[i]] || i > 0 && keyByte(text[i-1]) && keyByte(text[i]) {
			continue
		}
		for _, n := range h.sizes {
			end := i + n
			if end > len(text) || end < len(text) && keyByte(text[end]) && keyByte(text[end-1]) {
				continue
			}
			if number := h.alone[text[i:end]]; number > 0 {
				cuts = append(cuts, cut{i, end, number})
			}
		}
	}
	return cuts
}

// headLen is how many bytes of a value the finder goes by.
const headLen = 8

// finder looks for many values at once, in one pass over a text however many
// there are.
type finder struct {
	values []numbered
	heads  map[uint64][]int32 // the values that begin with these eight bytes
	filter [1 << 10]uint64    // a bit for each head, to pass over most places quickly
}

type numbered struct {
	value  string
	number int
}

func bitOf(head uint64) (word int, bit uint64) {
	sum := head * 0x9e3779b97f4a7c15 >> 48
	return int(sum >> 6), 1 << (sum & 63)
}

// add takes a value of headLen bytes or more.
func (f *finder) add(value string, number int) {
	if f.heads == nil {
		f.heads = map[uint64][]int32{}
	}
	head := binary.LittleEndian.Uint64([]byte(value[:headLen]))
	f.heads[head] = append(f.heads[head], int32(len(f.values)))
	f.values = append(f.values, numbered{value, number})
	word, bit := bitOf(head)
	f.filter[word] |= bit
}

// in adds the places in data where a value stands, as it is or in an encoding
// up to depth layers deep.
func (f *finder) in(data []byte, depth int, left *int, cuts []cut) []cut {
	for i := 0; i+headLen <= len(data); i++ {
		head := binary.LittleEndian.Uint64(data[i:])
		if word, bit := bitOf(head); f.filter[word]&bit == 0 {
			continue
		}
		for _, k := range f.heads[head] {
			v := f.values[k]
			if end := i + len(v.value); end <= len(data) && string(data[i:end]) == v.value {
				cuts = append(cuts, cut{i, end, v.number})
			}
		}
	}
	if depth == 0 {
		return cuts
	}
	match.Decoded(data, headLen, left, func(_ string, decoded []byte, source func(start, end int) (int, int)) {
		for _, c := range f.in(decoded, depth-1, left, nil) {
			if start, end := source(c.start, c.end); start < end {
				cuts = append(cuts, cut{start, end, c.number})
			}
		}
	})
	return cuts
}

func keyByte(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '_' || c == '-'
}
