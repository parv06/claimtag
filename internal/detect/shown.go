package detect

import (
	"bytes"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"claimtag/internal/literal"
)

// This file reads what programs print that show lines of more than one file: a
// search, a diff, "tail" with several names. Each line says there which file it
// is from, or a line above it does:
//
//	config/.env:3:DB_PASSWORD=...     grep, rg, git grep; -3- for a line around the find
//	==> config/.env <==               head and tail
//	config/.env                       rg --heading, and the search tools of some AI tools, which
//	3:DB_PASSWORD=...                 also write "File: " before the name and "Line 3: " or "L3: "
//	config/.env:3:1                   Cline: line and column of a find, and the lines around it
//	> 3: DB_PASSWORD=...
//	+++ b/config/.env                 a diff, and the patches that an AI tool writes

// Shown are the lines of one file in a text that shows several.
type Shown struct {
	Name  string // as it is written there
	As    ShownAs
	Lines []Line
}

// Line is a line of a file, without what a program wrote in front of it.
type Line struct{ Start, End int }

// ShownAs is how the lines of a file follow its name.
type ShownAs int

const (
	Beside     ShownAs = iota + 1 // on the line that names it
	Headed                        // all lines below ==> NAME <==, up to the next name
	UnderAName                    // below a line that is a name and nothing more: those with numbers, or up to an empty line
	InADiff                       // lines that begin with a sign
)

// ShownIn finds the lines of files in a text, for the files that want says yes
// to. One of marks has to be in every name that is asked about, in small or
// capital letters: the rest of the text is passed over quickly.
func ShownIn(text []byte, marks *literal.Set, want func(name string) bool) (out []Shown) {
	type file struct {
		name string
		as   ShownAs
	}
	at := map[file]int{} // where a name stands in out, or -1 for one that is not wanted
	find := func(name string, as ShownAs) int {
		i, met := at[file{name, as}]
		if !met {
			if i = -1; want(name) {
				i, out = len(out), append(out, Shown{Name: name, As: as})
			}
			if len(at) < 1<<14 {
				at[file{name, as}] = i
			}
		}
		return i
	}
	read := 0
	marks.Each(text, func(_, hit int) bool {
		if hit < read {
			return true
		}
		from := max(0, hit-maxHeading)
		if nl := bytes.LastIndexByte(text[from:hit], '\n'); nl >= 0 {
			from += nl + 1
		} else if from > 0 {
			from = -1 // too far behind the beginning of its line to be a name
		}
		end := lineEnd(text, hit)
		read = end
		if from < 0 {
			return true
		}
		name, as, rest := nameAt(text[from:end], hit-from)
		if as == 0 || as == InADiff && bytes.HasPrefix(text[from:], []byte("--- ")) && !bytes.HasPrefix(text[min(end+1, len(text)):], []byte("+++ ")) {
			return true
		}
		found := 0
		if as == Beside {
			if found = aFind(text[from:end], rest, text[min(end+1, len(text)):]); found > 0 {
				as = UnderAName
			}
		}
		i := find(name, as)
		if i < 0 {
			return true
		}
		if found > 0 {
			var lines []Line
			lines, read = around(text, from, end+1, found)
			out[i].Lines = append(out[i].Lines, lines...)
			return true
		}
		if as == Beside {
			out[i].Lines = append(out[i].Lines, trimmed(text, from+rest, end))
			return true
		}
		var lines []Line
		lines, read = below(text, end+1, name, as)
		out[i].Lines = append(out[i].Lines, lines...)
		return true
	})
	return out
}

func lineEnd(text []byte, from int) int {
	if nl := bytes.IndexByte(text[from:], '\n'); nl >= 0 {
		return from + nl
	}
	return len(text)
}

func trimmed(text []byte, from, to int) Line {
	if to > from && text[to-1] == '\r' {
		to--
	}
	return Line{from, to}
}

// afterColor returns the place behind the signs that color a text.
func afterColor(line []byte, i int) int {
	for i+2 < len(line) && line[i] == 0x1b && line[i+1] == '[' {
		j := i + 2
		for j < len(line) && (line[j] >= '0' && line[j] <= '9' || line[j] == ';') {
			j++
		}
		if j == len(line) {
			break
		}
		i = j + 1
	}
	return i
}

var (
	aroundFind = regexp.MustCompile(`^-\d{1,7}-`)
	// what stands before a line below the name of its file
	findLead = regexp.MustCompile(`^[ \t]*(?:\x1b\[[0-9;]*[A-Za-z])*(?:L|Line )?\d{1,7}(?:, Char \d{1,7})?(?:\x1b\[[0-9;]*[A-Za-z])*[ \t]*(?:[:|\t-]|→)[ ]?`)
	// what Cline puts before a line around a find
	aroundLead = regexp.MustCompile(`(?m)\A[> ] (\d{1,7}):(?: |\r?$)`)
	// a search over the saved output of another: out.txt:5:/home/a/.env:3:TEXT
	inside = []*regexp.Regexp{regexp.MustCompile(`^.+[:-]\d{1,7}[:-][ \t]*(\S.*)$`), regexp.MustCompile(`^..+:((?:/[^/]|~|[A-Za-z]:[/\\]).*)$`)}
	inFull = regexp.MustCompile(`^(?:[/\\~]|\.\.?[/\\]|[A-Za-z]:[/\\])`)
)

// nameAt reads a line that a program wrote to say which file its text is from.
// hit is a place in the name. as is 0 for any other line, and rest is where the
// text of the file begins on the same line.
func nameAt(line []byte, hit int) (name string, as ShownAs, rest int) {
	i := 0
	for i < len(line) && (line[i] == ' ' || line[i] == '\t') {
		i++
	}
	i = afterColor(line, i)
	lead := bytes.TrimRight(line[min(i, len(line)):], " \t\r")
	for _, sign := range []string{"+++ ", "--- ", "*** Update File: ", "*** Add File: ", "*** Delete File: "} {
		if after, ok := bytes.CutPrefix(lead, []byte(sign)); ok {
			after, _, _ = bytes.Cut(after, []byte("\t")) // the time that diff writes there
			name = strings.Trim(string(after), `" `)
			if sign == "+++ " || sign == "--- " {
				name = strings.TrimPrefix(strings.TrimPrefix(name, "a/"), "b/")
			}
			return name, InADiff, 0
		}
	}
	if bytes.HasPrefix(lead, []byte("==> ")) {
		if j := bytes.LastIndex(lead, []byte(" <==")); j > 4 {
			return string(lead[4:j]), Headed, 0
		}
	}
	if bytes.HasPrefix(lead, []byte("File: ")) {
		i += 6
	}
	end := max(hit, i)
	for end < len(line) && line[end] != ':' && line[end] != 0x1b && line[end] != '\r' && !(line[end] == '-' && aroundFind.Match(line[end:min(end+10, len(line))])) {
		end++
	}
	if end <= i {
		return "", 0, 0
	}
	name = strings.TrimRight(string(line[i:end]), " \t")
	for _, form := range inside {
		if m := form.FindStringSubmatch(name); m != nil {
			name = m[1]
		}
	}
	at := afterColor(line, end)
	switch {
	case at >= len(line) || line[at] == '\r':
		as = UnderAName
	case line[at] == '-':
		if n := aroundFind.Find(line[at:min(at+10, len(line))]); n != nil {
			as, rest = Beside, at+len(n)
		}
	case line[at] == ':':
		at = afterColor(line, at+1)
		if len(bytes.TrimSpace(line[at:])) == 0 {
			as = UnderAName
			break
		}
		as, rest = Beside, at
		digits := at
		for digits < len(line) && digits-at < 8 && line[digits] >= '0' && line[digits] <= '9' {
			digits++
		}
		if next := afterColor(line, digits); digits > at && next < len(line) && line[next] == ':' {
			rest = afterColor(line, next+1)
		}
	}
	if as == 0 || !fileLike(name, rest > at) {
		return "", 0, 0
	}
	return name, as, rest
}

// fileLike says whether what stands before a colon can be the name of a file,
// and is no part of a sentence. A line with a number behind it is surer.
func fileLike(name string, numbered bool) bool {
	switch {
	case name == "" || len(name) > maxHeading || strings.ContainsFunc(name, func(r rune) bool { return r < ' ' }):
		return false
	case strings.Contains(name, "://") || strings.HasPrefix(name, "// "): // an address, a comment of a program
		return false
	case inFull.MatchString(name):
		return true
	case numbered:
		return !strings.ContainsAny(name, "\"'`<>|{}=;")
	}
	// "credentials:" is a name in settings far more often than the file.
	return strings.ContainsAny(name, `./\`) && !strings.ContainsAny(name, " \"'`<>|{}()[]=;,*$")
}

// below returns the lines of a file that follow the line which names it, and
// where they end.
func below(text []byte, from int, name string, as ShownAs) (lines []Line, end int) {
	pos := from
	bare := false // the lines have no numbers
	for n := 0; pos < len(text); n++ {
		to := lineEnd(text, pos)
		line := text[pos:to]
		at := 0
		switch as {
		case Headed:
			if bytes.HasPrefix(line, []byte("==> ")) && bytes.HasSuffix(bytes.TrimRight(line, "\r"), []byte(" <==")) {
				return lines, pos
			}
		case InADiff:
			if n == 0 && bytes.HasPrefix(line, []byte("+++ ")) {
				pos = to + 1
				continue
			}
			next := text[min(to+1, len(text)):]
			if len(line) > 0 && bytes.IndexByte([]byte("+- @\\\r"), line[0]) < 0 || bytes.HasPrefix(line, []byte("--- ")) && bytes.HasPrefix(next, []byte("+++ ")) {
				return lines, pos
			}
			at = min(1, len(line))
			if len(line) > 0 && (line[0] == '@' || line[0] == '\\') {
				at = len(line)
			}
		case UnderAName:
			lead := findLead.FindIndex(line)
			switch {
			case !bare && lead != nil:
				at = lead[1]
			case !bare && len(lines) > 0 && string(bytes.TrimSpace(line)) == "--": // between two finds
				at = len(line)
			case !bare && len(lines) > 0, len(bytes.TrimSpace(line)) == 0, !strings.ContainsAny(name, `/\`) && text[from-2] != ':', pathAgain(line, name):
				return lines, pos
			default:
				bare = true
			}
		}
		if l := trimmed(text, pos+at, to); l.Start < l.End {
			lines = append(lines, l)
		}
		pos = to + 1
	}
	return lines, min(pos, len(text))
}

// aFind returns the number of the line that Cline has found, when heading is
// NAME:LINE:COLUMN and nothing more, and lines around the find are below it.
func aFind(heading []byte, rest int, below []byte) int {
	column := bytes.TrimRight(heading[rest:], "\r")
	if len(column) == 0 || len(column) > 7 || !digitsOnly(string(column)) || !aroundLead.Match(below[:min(len(below), 20)]) {
		return 0
	}
	before := heading[:rest-1]
	number, _ := strconv.Atoi(string(before[bytes.LastIndexByte(before, ':')+1:]))
	return number
}

// around returns the lines around the find of Cline on line found. The heading
// begins at from, and the lines below it at next. When ripgrep has searched, an
// empty line follows each of them, and those before the find stand above the
// heading.
func around(text []byte, from, next, found int) (lines []Line, end int) {
	// take adds a line if it has the number that is wanted, or any for 0.
	take := func(start, end, want int) (number int) {
		lead := aroundLead.FindSubmatchIndex(text[start:end])
		if lead == nil {
			return 0
		}
		number, _ = strconv.Atoi(string(text[start+lead[2] : start+lead[3]]))
		if want > 0 && number != want {
			return 0
		}
		lines = append(lines, trimmed(text, start+lead[1], end))
		return number
	}
	if bytes.HasSuffix(text[:from], []byte("\n\n\n")) {
		for to := from - 3; found > 1; found-- {
			start := bytes.LastIndexByte(text[:to], '\n') + 1
			if take(start, to, found-1) == 0 || !bytes.HasSuffix(text[:start], []byte("\n\n")) {
				break
			}
			to = start - 2
		}
		slices.Reverse(lines)
	}
	for want := 0; next < len(text); {
		if want > 0 && text[next] == '\n' {
			next++
		}
		to := lineEnd(text, next)
		number := take(next, to, want)
		if number == 0 {
			break
		}
		want, next = number+1, to+1
	}
	return lines, min(next, len(text))
}

// pathAgain says whether a line is one more path, as in a list of files.
func pathAgain(line []byte, name string) bool {
	if inFull.Match(line) {
		return true
	}
	first := name[:max(strings.IndexAny(name, `/\`), 0)]
	return first != "" && bytes.HasPrefix(line, []byte(first)) && len(line) > len(first) && (line[len(first)] == '/' || line[len(first)] == '\\')
}

// Take hides parts of a text whatever stands in them. what says it in the
// words of a note: "a line of a file with logins", and from says it in full. A
// part that is such a note already stays: the same text may be looked at twice.
func (h *Hider) Take(text, what, from string, parts []Line) {
	var cuts []cut
	for _, p := range parts {
		if p.Start < p.End && !noted(text[p.Start:p.End], what) {
			cuts = append(cuts, cut{p.Start, p.End, len(h.Hidden) + 1})
		}
	}
	if len(cuts) > 0 {
		h.next(Hidden{Name: what, What: from})
		in := h.in(text)
		in.cuts = append(in.cuts, cuts...)
	}
}

// noted says whether a line is a note and nothing more, or the beginning of one
// where a long output was cut off.
func noted(line, what string) bool {
	line = strings.TrimSpace(line)
	if at := standInForm.FindStringIndex(line); at != nil {
		return at[0] == 0 && at[1] == len(line)
	}
	return len(line) > 8 && strings.HasPrefix("[hidden by claimtag: "+what+" (", strings.TrimRight(line, ". …"))
}
