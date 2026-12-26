package rules

import (
	"regexp/syntax"
	"sort"
	"strings"
	"unicode/utf8"
)

// needed returns a small set of texts such that every match of pattern holds
// at least one of them, or nil when no useful set can be worked out. It reads
// the pattern's structure, never a guess: a set that left out one way to
// match would make Detect miss a key without a word.
//
// The texts are at least minNeed characters long, because a shorter one is
// in nearly every file and saves nothing.
func needed(pattern string) []string {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil
	}
	exact, start, any := walk(re)
	best := pick(any, exact, start)
	if best == nil || shortest(best) < minNeed {
		return nil
	}
	sort.Strings(best)
	return best
}

// keyByte are the characters that keys and the addresses around them are
// written with.
var keyByte = func() (t [256]bool) {
	for b := range t {
		t[b] = wordByte(byte(b)) || strings.IndexByte("-.=+/:~%|", byte(b)) >= 0
	}
	return t
}()

// shortFormat is how long a format may be that has other characters in it as
// well, such as the spaces of "-----BEGIN PRIVATE KEY".
const shortFormat = 64

// beginnings returns the few texts of which every match of pattern begins
// with one, and whether a match also has to begin where a word begins. It
// returns nil when there is no such small set, or when looking at those
// places alone could miss a match: then the whole text has to be searched.
func beginnings(pattern string) (starts []string, edge bool) {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil {
		return nil, false
	}
	if longest, plain := extent(re); !plain && (longest < 0 || longest > shortFormat) {
		return nil, false
	}
	first := re
	for first.Op == syntax.OpConcat || first.Op == syntax.OpCapture {
		first = first.Sub[0]
	}
	edge = first.Op == syntax.OpWordBoundary
	_, starts, _ = walk(re)
	least := minNeed
	if edge {
		least = minEdge
	}
	if len(starts) == 0 || shortest(starts) < least || inEachOther(starts) {
		return nil, false
	}
	for _, a := range starts {
		if edge && !wordByte(a[0]) {
			return nil, false
		}
	}
	sort.Strings(starts)
	return starts, edge
}

// inEachOther says whether one of the texts is inside another one, but not at
// its beginning. It would be met before it.
func inEachOther(texts []string) bool {
	for _, a := range texts {
		for _, b := range texts {
			if strings.LastIndex(a, b) > 0 {
				return true
			}
		}
	}
	return false
}

// inside is beginnings for a pattern whose matches have such a text not at
// their beginning but at a fixed distance from it, which is before. The keys
// of Microsoft are made like that: 76 characters, "+ASt", and 8 more.
func inside(pattern string) (texts []string, before int, edge bool) {
	re, err := syntax.Parse(pattern, syntax.Perl)
	if err != nil || re.Op != syntax.OpConcat {
		return nil, 0, false
	}
	if longest, plain := extent(re); !plain && (longest < 0 || longest > shortFormat) {
		return nil, 0, false
	}
	parts := re.Sub
	if parts[0].Op == syntax.OpWordBoundary {
		edge, parts = true, parts[1:]
	}
	for len(parts) > 0 {
		rest := &syntax.Regexp{Op: syntax.OpConcat, Sub: parts}
		if _, start, _ := walk(rest); len(start) > 0 && shortest(start) >= minNeed && !inEachOther(start) {
			sort.Strings(start)
			return start, before, edge
		}
		n := width(parts[0])
		if n < 0 {
			return nil, 0, false
		}
		before += n
		parts = parts[1:]
	}
	return nil, 0, false
}

// width returns how long every text is that re can match, or -1 when they
// differ or are not known.
func width(re *syntax.Regexp) int {
	switch re.Op {
	case syntax.OpLiteral, syntax.OpCharClass:
		if n, _ := extent(re); n >= 0 {
			return n
		}
	case syntax.OpCapture:
		return width(re.Sub[0])
	case syntax.OpRepeat:
		if n := width(re.Sub[0]); n >= 0 && re.Min == re.Max {
			return n * re.Min
		}
	}
	return -1
}

// extent returns the length of the longest text re can match, or -1 when
// there is no such length, and whether it matches key characters only. Both
// are on the safe side: what is not understood is endless and not plain.
func extent(re *syntax.Regexp) (longest int, plain bool) {
	switch re.Op {
	case syntax.OpEmptyMatch, syntax.OpWordBoundary:
		return 0, true
	case syntax.OpLiteral, syntax.OpCharClass:
		if re.Flags&syntax.FoldCase != 0 {
			return -1, false
		}
		plain = true
		length := len(re.Rune)
		if re.Op == syntax.OpCharClass {
			length = 1
			for i := 0; i+1 < len(re.Rune); i += 2 {
				if re.Rune[i+1] >= utf8.RuneSelf {
					return -1, false
				}
				for r := re.Rune[i]; r <= re.Rune[i+1]; r++ {
					plain = plain && keyByte[byte(r)]
				}
			}
			return length, plain
		}
		for _, r := range re.Rune {
			if r >= utf8.RuneSelf {
				return -1, false
			}
			plain = plain && keyByte[byte(r)]
		}
		return length, plain
	case syntax.OpCapture, syntax.OpQuest:
		return extent(re.Sub[0])
	case syntax.OpStar, syntax.OpPlus:
		_, plain = extent(re.Sub[0])
		return -1, plain
	case syntax.OpRepeat:
		longest, plain = extent(re.Sub[0])
		if re.Max < 0 || longest < 0 {
			return -1, plain
		}
		return longest * re.Max, plain
	case syntax.OpConcat, syntax.OpAlternate:
		plain = true
		for _, sub := range re.Sub {
			l, p := extent(sub)
			plain = plain && p
			switch {
			case l < 0 || longest < 0:
				longest = -1
			case re.Op == syntax.OpConcat:
				longest += l
			default:
				longest = max(longest, l)
			}
		}
		return longest, plain
	}
	return -1, false
}

const (
	minNeed  = 3
	minEdge  = 2  // the same where only the beginning of a word is looked at
	maxSet   = 24 // more texts than this are not worth looking for
	maxClass = 8  // a character class with more members is "anything"
)

// walk returns three things about what re can match.
//
// exact is every text re can match, when those are few; nil otherwise.
// start is a set of texts of which each match begins with one. It is never
// nil: when nothing is known it is the empty text alone.
// any is a set of texts of which each match holds one; nil if unknown.
func walk(re *syntax.Regexp) (exact, start, any []string) {
	nothing := []string{""}
	switch re.Op {
	case syntax.OpEmptyMatch, syntax.OpBeginLine, syntax.OpEndLine, syntax.OpBeginText, syntax.OpEndText,
		syntax.OpWordBoundary, syntax.OpNoWordBoundary:
		return nothing, nothing, nil

	case syntax.OpLiteral:
		if re.Flags&syntax.FoldCase != 0 {
			return nil, nothing, nil
		}
		lit := []string{string(re.Rune)}
		return lit, lit, nil

	case syntax.OpCharClass:
		if re.Flags&syntax.FoldCase != 0 {
			return nil, nothing, nil
		}
		var out []string
		for i := 0; i+1 < len(re.Rune); i += 2 {
			for r := re.Rune[i]; r <= re.Rune[i+1]; r++ {
				if len(out) == maxClass {
					return nil, nothing, nil
				}
				out = append(out, string(r))
			}
		}
		return out, out, nil

	case syntax.OpCapture:
		return walk(re.Sub[0])

	case syntax.OpPlus:
		e, s, a := walk(re.Sub[0])
		return nil, s, pick(a, e)

	case syntax.OpRepeat:
		if re.Min < 1 {
			return nil, nothing, nil
		}
		e, s, a := walk(re.Sub[0])
		return nil, s, pick(a, e)

	case syntax.OpAlternate:
		// Every way has to be covered, or nothing is known.
		allExact, allAny := true, true
		for _, sub := range re.Sub {
			e, s, a := walk(sub)
			if e == nil {
				allExact = false
			}
			one := pick(a, e, s)
			if one == nil {
				allAny = false
			}
			exact = append(exact, e...)
			start = append(start, s...)
			any = append(any, one...)
		}
		if !allExact || len(exact) > maxSet {
			exact = nil
		}
		if !allAny || len(any) > maxSet {
			any = nil
		}
		if len(start) > maxSet {
			start = nothing
		}
		return unique(exact), unique(start), unique(any)

	case syntax.OpConcat:
		// Parts that are known exactly are joined into longer texts: all
		// combinations of [sr], "k_", (test|live), "_". A part that is not
		// known exactly ends the run, after what it is known to begin
		// with has been joined on. The best run is kept.
		run := nothing
		whole := true
		var best []string
		for _, sub := range re.Sub {
			e, s, a := walk(sub)
			if e != nil && len(run)*len(e) <= maxSet {
				run = cross(run, e)
				continue
			}
			joined := run
			if len(run)*len(s) <= maxSet {
				joined = cross(run, s)
			}
			if whole {
				start = joined // what the whole thing begins with
			}
			whole = false
			best = pick(best, joined, a)
			run = nothing
		}
		if whole {
			return run, run, nil
		}
		return nil, start, pick(best, run)
	}
	// Anything else (a star, an optional part, any character) may match
	// the empty text, or too much to list.
	return nil, nothing, nil
}

func cross(a, b []string) []string {
	out := make([]string, 0, len(a)*len(b))
	for _, x := range a {
		for _, y := range b {
			out = append(out, x+y)
		}
	}
	return out
}

func unique(in []string) []string {
	if in == nil {
		return nil
	}
	seen := map[string]bool{}
	out := in[:0:0]
	for _, s := range in {
		if !seen[s] {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}

func shortest(set []string) int {
	n := -1
	for _, s := range set {
		if n < 0 || len(s) < n {
			n = len(s)
		}
	}
	return n
}

// pick returns the most useful of the sets: the one whose shortest text is
// longest, and among equals the one with fewer texts. An empty or missing set
// is never picked over a real one.
func pick(sets ...[]string) []string {
	var best []string
	for _, s := range sets {
		if len(s) == 0 || len(s) > maxSet || shortest(s) == 0 {
			continue // an empty text is in everything: such a set says nothing
		}
		if best == nil || shortest(s) > shortest(best) || shortest(s) == shortest(best) && len(s) < len(best) {
			best = s
		}
	}
	return best
}
