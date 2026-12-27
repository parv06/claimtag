// Package detect looks for secrets that the vault was never told about.
//
// It goes by what a text looks like, in two ways. One is the shape of a
// well-known key, which package rules holds. The other is the place a value
// stands in: the password of an address, the token of an Authorization
// header, a value under a name such as db_password, the data of a
// Kubernetes Secret. Both are also looked for inside the ordinary encodings.
//
// Every find is a guess, and says how sure it is. A find carries positions
// and never the text itself. Nothing here asks a provider whether a key is
// real: that would send the key to the provider.
//
// What it cannot find is a secret that looks like nothing: a random text
// with no telling name beside it, a password that is a plain word.
// docs/DETECTION.md says how often that is, measured.
package detect

import (
	"bytes"
	"slices"
	"sort"
	"strings"

	"claimtag/internal/match"
	"claimtag/rules"
)

// Sure says how sure a find is.
type Sure int

const (
	// Possible: the place is one where secrets stand, and the value was not
	// ruled out. Often a setting, a test value or a name.
	Possible Sure = iota + 1
	// Likely: the shape of a well-known key, or a value in a place for
	// secrets that looks as if a program made it, or as a password that a
	// person made up.
	Likely
	// Certain: nothing else has this form, such as a private key block
	// with its body.
	Certain
)

func (s Sure) String() string {
	switch s {
	case Certain:
		return "certain"
	case Likely:
		return "likely"
	case Possible:
		return "possible"
	}
	return ""
}

// Find is one place that looks like a secret.
type Find struct {
	// Rule is a stable id: "format/" and the id of a key format, or the
	// name of a rule of this package, such as "url-password".
	Rule string
	// Name says what was found, for people: "GitHub token" for a format,
	// and with its article for everything else: "a password inside an
	// address".
	Name string
	// Under is the name the value stands under, when it has one. It is
	// taken from the text, so a caller that prints it treats it as such.
	Under string
	Sure  Sure
	// Start and End are the place of the value in the text. For a find
	// inside an encoding they are the place of the encoded text that holds
	// it.
	Start, End int
	Line       int // counted from 1
	// Form is empty for a value written plainly, and else the encoding it
	// was found in: "base64", "hex" and so on, the outermost first.
	Form string
}

// Options say what is known about a text.
type Options struct {
	// Name is the file's name or path when the text is a file: some rules
	// go by it. It is empty for text of unknown origin.
	Name string
	// Depth is how many encodings inside each other are opened. 0 opens
	// none.
	Depth int
	// Scraps says that the text is what Readable made of a file that is not
	// text. Only what has a form of its own counts there: the shape of a
	// well-known key, a private key, an address with a login. A name next to
	// a value says little among the scraps of a program.
	Scraps bool
	// Is says what the text is: with no name beside a value, that decides
	// how the value is judged.
	Is Extent
	// Listed says that only the lines of files made for logins are looked at,
	// in a text that shows lines of several files.
	Listed bool
	// Personal asks for the numbers of people as well: payment cards, bank
	// accounts, identity numbers.
	Personal bool
}

// Extent says of a text whether it is all there is.
type Extent int

const (
	// Piece is a part of something, such as a field of a larger answer. A
	// value that stands alone in it is as often an id.
	Piece Extent = iota
	// Whole is a file, or all that a command printed.
	Whole
	// Message is what a person writes or pastes for somebody to read.
	Message
	// Secret is what a program printed that was asked for a secret, such as
	// a password manager. A file's name can say the same, and is looked at
	// in any case.
	Secret
)

// DefaultDepth is how deep encodings are opened by the callers that have no
// reason to choose.
const DefaultDepth = 2

const (
	// room bounds what compressed data inside one text may expand to.
	room = 8 << 20
	// minEncoded is the length of the shortest decoded text worth a look:
	// no rule finds anything in less.
	minEncoded = 12
	// maxFinds is where the search of one text stops adding to its list. A
	// text with more is a list of secrets, and the first ones say so.
	maxFinds = 10000
)

// Search returns the places in text that look like a secret, in the order
// they stand in, at most one for each place.
func Search(text []byte, opt Options) []Find {
	out, _ := searchAll(text, opt)
	return out
}

// searchAll is Search, and says whether there is more than it returns.
func searchAll(text []byte, opt Options) (out []Find, more bool) {
	left := room
	in := placeOf(opt.Name)
	if opt.Scraps {
		in = place{practice: in.practice, joined: true}
	} else if in.is = opt.Is; in.is != Piece && secretFile(opt.Name) {
		in.is = Secret
	}
	in.personal = opt.Personal && !opt.Scraps && in.kind != kindLock
	if opt.Listed {
		s := &search{text: text, place: in}
		s.shown(&left)
		out = s.out
	} else {
		out = look(text, in, false, opt.Depth, &left)
	}
	more = len(out) >= maxFinds
	if opt.Scraps {
		out = slices.DeleteFunc(out, func(f Find) bool { return !strings.HasPrefix(f.Rule, "format/") && f.Rule != "url-password" })
	}
	out = resolve(out)
	line, pos := 1, 0
	for i := range out {
		line += bytes.Count(text[pos:out[i].Start], []byte("\n"))
		pos = out[i].Start
		out[i].Line = line
	}
	return out, more
}

// Assigned judges a value that a program has read from a file of settings,
// where it was given to name: it may have run over several lines there, or have
// held escapes, so that Search does not see it whole.
func Assigned(name, value string) (Find, bool) {
	for _, f := range Search([]byte(value), Options{Name: ".env", Depth: DefaultDepth}) {
		if f.Sure >= Likely {
			f.Under = name
			return f, true
		}
	}
	s := &search{text: []byte(value), place: place{kind: kindEnv}}
	c, _, doubt := classify(words(name))
	if c == notSecret {
		weak := false
		if c, weak = mentions(words(name), true); c == notSecret || weak && !machineMade(value) && !chosen(value) {
			return Find{}, false
		}
	}
	s.value(span{0, len(value), true}, name, c, doubt)
	for _, f := range s.out {
		if f.Sure >= Likely {
			return f, true
		}
	}
	return Find{}, false
}

// Offered says whether a line of a .env file is worth asking about when its
// secrets are moved into a vault: more than what Assigned is sure of, because
// a person looks at the list before anything is stored.
func Offered(name, value string) bool {
	if SecretName(name) {
		return true
	}
	if _, yes := Assigned(name, value); yes {
		return true
	}
	c, _ := mentions(words(name), true)
	return c != notSecret && !otherThing(value) && !reference(value)
}

// search is the work on one text.
type search struct {
	text []byte
	place
	decoded bool // the text was written in an encoding inside another one
	out     []Find
	columns []column // names that may stand at the top of a column, for table
	// listings are the parts with a number before each line. They have been
	// judged without the numbers.
	listings []listing

	// How far each rule has read. A rule that looks ahead does not start
	// again inside what it has seen, so that a text of nothing but
	// beginnings takes no longer than any other.
	nameEnd, cookieEnd, kubeEnd int
	commandEnd                  [len(commands)]int
}

func (s *search) add(rule, name, under string, sure Sure, start, end int) {
	if s.practice && sure > Possible {
		sure = Possible
	}
	if start < end && noteAt(s.text[start:]) > 0 {
		return // hidden before. It may be the first word only, where a rule expects a value without spaces
	}
	if len(s.out) < maxFinds && start < end {
		s.out = append(s.out, Find{Rule: rule, Name: name, Under: under, Sure: sure, Start: start, End: end})
	}
}

func look(text []byte, p place, decoded bool, depth int, left *int) []Find {
	s := &search{text: text, place: p, decoded: decoded}
	if !decoded && !p.joined && !p.unnumbered && p.kind != kindLock && texty(text) {
		s.listings = listings(text, p.named)
		for _, l := range s.listings {
			s.unnumbered(l, depth, left)
			if len(l.lines) > 1 && p.form == 0 && len(bytes.TrimSpace(text[:l.from])) == 0 && len(bytes.TrimSpace(text[l.to:])) == 0 {
				return s.out // that was all
			}
		}
	}
	formats := rules.Detect
	if p.joined {
		formats = rules.DetectJoined
	}
	if decoded && !texty(text) {
		formats = func([]byte) []rules.Finding { return nil } // compressed data, or nothing: what is in it decides
	}
	for _, f := range formats(text) {
		sure, end := Likely, f.End
		if f.ID == "private-key" {
			// The first line alone opens nothing. It is in every program
			// that reads such files.
			sure = Possible
			if to := keyBlock(text, f.End); to > 0 {
				sure, end = Certain, to
			}
		}
		s.out = append(s.out, Find{Rule: "format/" + f.ID, Name: f.Name, Sure: sure, Start: f.Start, End: end})
	}
	if texty(text) {
		s.structure()
		if s.is != Piece && s.kind != kindLock {
			s.alone()
		}
		if s.personal {
			s.numbers()
		}
		if !decoded && !p.joined {
			s.pasted(left)
			s.triedOut()
		}
	}
	if depth <= 0 {
		return s.out
	}
	match.Decoded(text, minEncoded, left, func(form string, decoded []byte, source func(start, end int) (int, int)) {
		if depth <= 1 && !texty(decoded) {
			return
		}
		inner := place{practice: p.practice}
		same := form == "utf16"
		if same {
			inner = p // the same file, in other letters
		}
		for _, f := range look(decoded, inner, !same, depth-1, left) {
			if f.Start, f.End = source(f.Start, f.End); f.Start >= f.End || len(s.out) >= maxFinds {
				continue
			}
			if f.Form != "" {
				f.Form = form + ">" + f.Form
			} else {
				f.Form = form
			}
			s.out = append(s.out, f)
		}
	})
	return s.out
}

// texty says whether bytes read as text. What an encoding opens to is often
// not text at all, and shapes would be found in it by chance.
func texty(data []byte) bool {
	if len(data) > 1<<16 {
		data = data[:1<<16]
	}
	odd := 0
	for _, c := range data {
		if c < 0x20 && c != '\n' && c != '\r' && c != '\t' || c == 0x7f {
			odd++
		}
	}
	return len(data) > 0 && odd*20 <= len(data)
}

// keyBlock returns where a private key block ends whose first line ends at
// from, or 0 when what follows is not a key: a program that looks for the
// line, a sentence about it.
func keyBlock(text []byte, from int) int {
	after := text[from:min(from+1<<16, len(text))]
	if i := bytes.Index(after, []byte("-----END ")); i >= 0 {
		// The last dashes of the line belong to it.
		if j := bytes.Index(after[i+9:min(i+9+64, len(after))], []byte("-----")); j >= 0 && body(after[:i]) {
			return from + i + 9 + j + 5
		}
	}
	// The end is missing: as far as the lines look like one.
	nl := bytes.IndexByte(after, '\n')
	if nl < 0 {
		if nl = bytes.Index(after, []byte("-----")); nl < 0 {
			return 0
		}
		nl += 4
	}
	end := nl + 1
	for i := nl + 1; i < len(after); i++ {
		c := after[i]
		if keyLetter(c) {
			end = i + 1
		} else if c != '\n' && c != '\r' && c != ' ' && c != '\t' && c != '\\' {
			break
		}
	}
	if !keyLines(after[nl+1 : end]) {
		return 0
	}
	return from + end
}

func keyLetter(c byte) bool {
	return c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '+' || c == '/' || c == '='
}

// keyLines says whether b holds what the lines of a key are made of: one long
// run of base64. Text about keys is made of words, with spaces between them.
func keyLines(b []byte) bool {
	for i := 0; i < len(b); i++ {
		var upper, lower, digit bool
		from := i
		for ; i < len(b) && keyLetter(b[i]); i++ {
			switch c := b[i]; {
			case c >= 'A' && c <= 'Z':
				upper = true
			case c >= 'a' && c <= 'z':
				lower = true
			case c >= '0' && c <= '9':
				digit = true
			}
		}
		if i-from >= 40 && upper && lower && digit {
			return true
		}
	}
	return false
}

// body says whether a key stands between the two lines of its block, and not
// something else, such as a placeholder.
func body(b []byte) bool {
	nl := bytes.Index(b, []byte("-----"))
	if nl < 0 {
		return false
	}
	n, odd := 0, 0
	for _, c := range b[nl+5:] {
		if keyLetter(c) {
			n++
		} else if c != '\n' && c != '\r' && c != ' ' && c != '\t' && c != '\\' {
			odd++ // Proc-Type: 4,ENCRYPTED, quotation marks and commas of a program
		}
	}
	return odd*4 <= n && keyLines(b[nl+5:])
}

// resolve keeps one find for each place. Where two overlap, the surer one
// stays; of two equally sure, the one that names a key format, then the one
// written plainly, then the one that knows more than a name, then the longer. When both are at least likely, the place
// of the one that stays is widened to hold both: whoever takes the find out
// of the text has to take out all of it.
func resolve(all []Find) []Find {
	better := func(a, b Find) bool {
		if a.Sure != b.Sure {
			return a.Sure > b.Sure
		}
		af, bf := strings.HasPrefix(a.Rule, "format/"), strings.HasPrefix(b.Rule, "format/")
		if af != bf {
			return af
		}
		if (a.Form == "") != (b.Form == "") {
			return a.Form == ""
		}
		if (a.Rule == "secret-name") != (b.Rule == "secret-name") {
			return b.Rule == "secret-name" // the other rule knows more about the place
		}
		return a.End-a.Start > b.End-b.Start
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Start != all[j].Start {
			return all[i].Start < all[j].Start
		}
		return better(all[i], all[j])
	})
	var kept []Find
	for _, f := range all {
		n := len(kept)
		if n == 0 || f.Start >= kept[n-1].End {
			kept = append(kept, f)
			continue
		}
		last := &kept[n-1]
		winner := *last
		if better(f, *last) {
			winner = f
		}
		if f.Sure >= Likely && last.Sure >= Likely {
			winner.Start, winner.End = min(f.Start, last.Start), max(f.End, last.End)
		}
		*last = winner
	}
	return kept
}
