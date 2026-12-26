package detect

import (
	"bytes"
	"regexp"
	"sort"
	"strings"

	"claimtag/internal/literal"
)

// This file finds the parts of a text that were copied out of a file made for
// logins: a few lines of a .env file in a message, or a whole one that a tool
// put into a request together with its name. They are judged as they would be
// in the file itself, where a bad password counts as much as a good one.

// piece is a part of the text that is judged by itself.
type piece struct{ from, to int }

// pasted judges those parts and adds what is likely there.
func (s *search) pasted(left *int) {
	if s.kind != kindUnknown || s.named {
		return // the file's own name says what it is
	}
	s.judge(kindEnv, false, s.settings(), left)
	for _, a := range s.attached() {
		p := placeOf(a.name)
		s.judge(p.kind, p.pgpass, a.lines, left)
	}
}

// judge looks at pieces of the text as if they were the lines of one file.
func (s *search) judge(k kind, pgpass bool, lines []piece, left *int) {
	if len(lines) == 0 {
		return
	}
	size := 0
	for _, l := range lines {
		size += l.to - l.from + 1
	}
	file := make([]byte, 0, size)
	at := make([]int, len(lines)) // where each line begins in file
	for i, l := range lines {
		at[i] = len(file)
		file = append(append(file, s.text[l.from:l.to]...), '\n')
	}
	for _, f := range look(file, place{kind: k, pgpass: pgpass, is: Piece}, false, 0, left) {
		i := sort.SearchInts(at, f.Start+1) - 1
		l := lines[i]
		if f.Sure < Likely || f.End > at[i]+l.to-l.from {
			continue // a key of several lines is found without this
		}
		if v := file[f.Start:f.End]; f.Form == "" && capitals.Match(v) && !machineMade(string(v)) {
			continue // PRIVATE_KEY=HEX_KEY says what belongs there
		}
		f.Start, f.End = l.from+f.Start-at[i], l.from+f.End-at[i]
		if len(s.out) < maxFinds {
			s.out = append(s.out, f)
		}
	}
}

var capitals = regexp.MustCompile(`^[A-Z][A-Z0-9]*(?:_[A-Z0-9]+)+$`)

// before a setting on its line: the number that a tool puts there, the sign of
// a diff or of an answer to a mail, the command that sets it.
var settingLead = regexp.MustCompile(`^[ \t]*(?:\d{1,6}[ \t]*(?:\t|→|\||:)[ \t]*)?(?:[+>|-][ \t]?|\$[ \t])?[ \t]*(?:export[ \t]+|set[ \t]+|ENV[ \t]+|ARG[ \t]+)?["']?$`)

// maxLead is how much may stand before a setting on its line.
const maxLead = 60

// settings returns the lines that read NAME=value with the name in capitals,
// where at least two of them stand together. In a message one is enough, and it
// may stand in the middle of a sentence.
func (s *search) settings() (out []piece) {
	t := s.text
	var last piece  // the setting before
	joined := false // it is in out
	for k := 0; k < len(t); k++ {
		i := bytes.IndexByte(t[k:], '=')
		if i < 0 {
			break
		}
		k += i
		from := k
		for from > 0 && k-from <= maxName && capital(t[from-1]) {
			from--
		}
		if k-from < 3 || k-from > maxName || t[from] >= '0' && t[from] <= '9' || k+1 < len(t) && t[k+1] == '=' {
			continue
		}
		if from > 0 && (wordish(t[from-1]) || bytes.IndexByte([]byte(".-/$?&%{:@#"), t[from-1]) >= 0) {
			continue // a part of something longer, or of an address
		}
		start := bytes.LastIndexByte(t[max(0, from-maxLead):from], '\n') + 1 + max(0, from-maxLead)
		if start > max(0, from-maxLead) || from <= maxLead {
			if lead := t[start:from]; settingLead.Match(lead) {
				end := len(t)
				if nl := bytes.IndexByte(t[k:], '\n'); nl >= 0 {
					end = k + nl
				}
				here := piece{from, end}
				if n := len(lead); n > 0 && isQuote(lead[n-1]) { // "NAME=value"
					if q := bytes.IndexByte(t[k:end], lead[n-1]); q >= 0 {
						here.to = k + q
					}
				}
				if last.to > 0 && s.together(last.to, start) {
					if !joined {
						out = append(out, last)
					}
					out = append(out, here)
					last, joined = here, true
				} else {
					last, joined = here, false
					if s.is == Message {
						out, joined = append(out, piece{from, s.valueEnd(k+1, end)}), true
					}
				}
				k = end - 1
				continue
			}
		}
		if s.is == Message {
			end := len(t)
			if nl := bytes.IndexByte(t[k:], '\n'); nl >= 0 {
				end = k + nl
			}
			out = append(out, piece{from, s.valueEnd(k+1, end)})
		}
	}
	return out
}

func capital(b byte) bool { return b >= 'A' && b <= 'Z' || b == '_' || b >= '0' && b <= '9' }

// together says whether only empty lines and comments stand between the end of
// one line and the start of another.
func (s *search) together(end, start int) bool {
	if start-end > 2000 {
		return false
	}
	for n, line := range bytes.Split(s.text[min(end, start):start], []byte("\n")) {
		if n == 0 {
			continue // the rest of the first line: the quotation mark that ends it
		}
		line = bytes.TrimLeft(line, " \t\r0123456789→|:+>-")
		if len(line) > 0 && line[0] != '#' {
			return false
		}
	}
	return true
}

// valueEnd returns where a value ends that stands in a sentence: with its
// quotation mark, or before the next space.
func (s *search) valueEnd(from, end int) int {
	t := s.text
	if from < end && isQuote(t[from]) {
		if q := bytes.IndexByte(t[from+1:end], t[from]); q >= 0 {
			return from + 1 + q + 1
		}
	}
	to := from
	for to < end && t[to] > ' ' && !isQuote(t[to]) {
		to++
	}
	for to > from && bytes.IndexByte([]byte(",;)."), t[to-1]) >= 0 {
		to--
	}
	return to
}

// attachment is a file that a text holds as a whole, with its name.
type attachment struct {
	name  string
	lines []piece
}

// How programs put a file into a text. The name is in the first group.
//
//	<file path="config/.env"> ... </file>     <path>.env</path><content> ... </content>
//	config/.env: and a fence                  ```.env (1-10) ... ```
//	Content from @.env: ...                   --- .env --- ...
var (
	fileTag    = regexp.MustCompile(`<[a-z][a-z_-]{1,30}(?:[ \t][^<>]{0,200}?)?[ \t](?:path|name|file|filename|file_path|filepath|src|source|title)="([^"<>]{1,300})"[^<>]{0,200}>`)
	pathTag    = regexp.MustCompile(`<(?:path|file_path|filename|source|document_path)>([^<>]{1,300})</[a-z_]+>`)
	fenceName  = regexp.MustCompile("^[ \t]{0,3}```+[ \t]*(?:[a-zA-Z0-9+-]{1,20}[ \t:]+)?([^\\s`:=]{1,300})[^`]{0,40}$")
	nameLine   = regexp.MustCompile("^[ \t#*>-]{0,8}(?:(?:File|Path|Filename|Content from|Contents of)[ \t]?:?[ \t]+)?[*`\"'@]{0,3}([^\\s`*\"'@:]{1,300})[*`\"']{0,3}[ \t]*:?[*]{0,2}[ \t]*$")
	bannerLine = regexp.MustCompile(`^(?:---|===|###)[ \t]+(?:File:[ \t]*)?([^\s]{1,300})[ \t]+(?:---|===|###)[ \t]*$`)
)

const (
	maxAttached = 200 // how many files one text may hold that are looked at
	maxHeading  = 700 // how long the line is that names one
)

// loginFiles are the names, and the ends of names, of files made for logins.
var loginFiles = func() *literal.Set {
	texts := []string{".env", ".tfvars"}
	for name := range envNames {
		texts = append(texts, name)
	}
	return literal.New(texts, true)
}()

// fileLine is a line that says which file follows.
type fileLine struct {
	name    string
	at, end int // of the heading: the file begins at end
	fenced  bool
}

// attached finds the files made for logins that a text holds as a whole.
func (s *search) attached() (out []attachment) {
	t := s.text
	var all []fileLine
	read := 0 // where the line ends that was looked at last
	loginFiles.Each(t, func(_, at int) bool {
		if at < read {
			return true
		}
		from, to := bytes.LastIndexByte(t[max(0, at-maxHeading):at], '\n')+1+max(0, at-maxHeading), len(t)
		if nl := bytes.IndexByte(t[at:min(at+maxHeading, len(t))], '\n'); nl >= 0 {
			to = at + nl
		} else {
			to = min(at+maxHeading, len(t))
		}
		read = to
		if h, ok := s.fileLine(from, to); ok && to-from < maxHeading {
			all = append(all, h)
			read = max(read, h.end)
		}
		return len(all) < maxAttached
	})
	for i, h := range all {
		to := len(t)
		if i+1 < len(all) {
			to = max(h.end, all[i+1].at)
		}
		stop := []string{"\n</", "\n--- ", "\n=== ", "\n### ", "\nContent from @"}
		if h.fenced {
			stop = []string{"\n```"}
		}
		for _, end := range stop {
			if i := bytes.Index(t[h.end:to], []byte(end)); i >= 0 {
				to = h.end + i
			}
		}
		out = append(out, attachment{h.name, s.linesOf(h.end, to)})
	}
	return out
}

// fileLine says whether the line at from..to names a file that follows it.
func (s *search) fileLine(from, to int) (h fileLine, ok bool) {
	t := s.text
	line := bytes.TrimRight(t[from:to], "\r")
	for _, form := range []*regexp.Regexp{fileTag, pathTag, fenceName, bannerLine, nameLine} {
		m := form.FindSubmatchIndex(line)
		if m == nil {
			continue
		}
		h = fileLine{string(line[m[2]:m[3]]), from + m[0], from + m[1], form == fenceName}
		if !MadeForLogins(h.name) {
			continue
		}
		if form != nameLine || bytes.Contains(line, []byte("Content from")) {
			return h, true
		}
		// A name alone on its line says that a file follows only with a fence
		// after it.
		next := bytes.TrimLeft(t[to:min(to+200, len(t))], " \t\r\n")
		if !bytes.HasPrefix(next, []byte("```")) {
			continue
		}
		i := to + bytes.Index(t[to:], []byte("```"))
		nl := bytes.IndexByte(t[i:min(i+maxHeading, len(t))], '\n')
		if nl < 0 {
			continue
		}
		h.end, h.fenced = i+nl, true
		return h, true
	}
	return h, false
}

// lineNumber is what a tool puts before each line of a file.
var lineNumber = regexp.MustCompile(`^[ \t]*\d{1,6}[ \t]*(?:\t|→|\||:)[ \t]?`)

func (s *search) linesOf(from, to int) (out []piece) {
	for from < to {
		end := to
		if nl := bytes.IndexByte(s.text[from:to], '\n'); nl >= 0 {
			end = from + nl
		}
		line := s.text[from:end]
		at := from
		if n := lineNumber.FindIndex(line); n != nil {
			at += n[1]
		}
		if strings.TrimSpace(string(s.text[at:end])) != "" {
			out = append(out, piece{at, end})
		}
		from = end + 1
	}
	return out
}
