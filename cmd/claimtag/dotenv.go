package main

import (
	"bytes"
	"regexp"
)

// A .env file is read by many programs, and they do not agree on all of it.
// Node's dotenv ends an unquoted value at any "#"; python-dotenv and
// godotenv (which Docker Compose builds on) want white space before it.
// godotenv and Compose put variables in the place of "$NAME"; python-dotenv
// does that for "${NAME}" only, also inside single quotes; Node's dotenv
// never does. Inside double quotes all three read \n and \r the same way and
// every other escape differently.
//
// An importer that guesses stores a value that is not the one the owner's
// program uses, or leaves half of a secret behind in the file. So this reader
// takes a value only where those three read the same thing, and says why
// where they do not (envEntry.Doubt). A shell that sources the file and
// "docker run --env-file" read by rules of their own: docs/SPEC.md.

// envEntry is one NAME=value assignment.
type envEntry struct {
	Name  string
	Value []byte // the value as programs read it
	Line  int    // the line the assignment begins on, counted from 1
	Lines int    // how many lines the value runs over
	// Start and End say where the value's text stands in the file, without
	// its quotes. That text is what a mask replaces.
	Start, End int
	// Doubt is empty, or says why programs do not agree on this value.
	Doubt string
}

// dotenv is what a .env file was read as.
type dotenv struct {
	Entries []envEntry
	// Unread are the numbers of the lines that are neither blank, nor a
	// comment, nor an assignment. They are named to the owner, so that no
	// line is passed over in silence.
	Unread []int
}

var (
	envAssign = regexp.MustCompile(`^[ \t]*(?:export[ \t]+)?([A-Za-z_][A-Za-z0-9_.-]*)[ \t]*=[ \t]*`)
	envBare   = regexp.MustCompile(`^[ \t]*(?:export[ \t]+)?[A-Za-z_][A-Za-z0-9_.-]*[ \t]*$`)
	envNote   = regexp.MustCompile(`[ \t]+#`)
)

const (
	doubtHash     = "it holds a # outside of quotes, where Node's dotenv ends the value and other programs do not"
	doubtNotes    = "a # follows it twice, and programs end the value at different ones"
	doubtDollar   = "it holds a $, which Docker Compose and others replace by the value of a variable"
	doubtBrace    = "it holds ${, which python-dotenv replaces by the value of a variable, also inside single quotes"
	doubtEscape   = `it holds a backslash escape that programs read in different ways (only \n and \r mean the same everywhere)`
	doubtEscape1  = `it holds a backslash before a quote or a backslash, which python-dotenv reads as one character and others as two`
	doubtAfter    = "text follows its closing quote"
	doubtOpen     = "its opening quote is not closed on that line"
	doubtBacktick = "it starts with a backtick, which Node's dotenv reads as a quote"
	doubtControl  = "it holds a character that cannot be shown"
)

// parseEnv reads the assignments of a .env file. A value in single or
// double quotes may run over several lines.
func parseEnv(data []byte) dotenv {
	var out dotenv
	pos, line := 0, 1
	if bytes.HasPrefix(data, []byte("\xef\xbb\xbf")) {
		pos = 3 // a byte order mark
	}
	for pos < len(data) {
		end := lineEnd(data, pos)
		text := bytes.TrimSuffix(data[pos:end], []byte("\r"))
		if t := bytes.TrimLeft(text, " \t"); len(t) == 0 || t[0] == '#' {
			pos, line = end+1, line+1
			continue
		}
		m := envAssign.FindSubmatchIndex(text)
		if m == nil {
			if !envBare.Match(text) { // a name alone declares nothing
				out.Unread = append(out.Unread, line)
			}
			pos, line = end+1, line+1
			continue
		}
		e := envEntry{Name: string(text[m[2]:m[3]]), Line: line, Lines: 1}
		at := pos + m[1] // where the value begins
		if at < pos+len(text) && (data[at] == '"' || data[at] == '\'') {
			quote := data[at]
			closing := at + 1
			for closing < len(data) && data[closing] != quote {
				if quote == '"' && data[closing] == '\\' && closing+1 < len(data) {
					closing++ // an escaped character does not close the value
				}
				closing++
			}
			var after []byte
			if closing < len(data) {
				after = bytes.TrimLeft(bytes.TrimSuffix(data[closing+1:lineEnd(data, closing)], []byte("\r")), " \t")
			}
			more := 0
			if closing < len(data) {
				more = bytes.Count(data[at:closing], []byte("\n"))
			}
			switch {
			case closing >= len(data), more > 0 && len(after) > 0 && after[0] != '#':
				// No closing quote, or the next quote stands on a later
				// line in the middle of other text: the quote was left
				// open. The lines after this one are read as lines, so
				// that an assignment among them is not passed over.
				e.Start, e.End = at, pos+len(text)
				e.Value = append([]byte(nil), data[e.Start:e.End]...)
				e.Doubt = doubtOpen
			default:
				e.Start, e.End = at+1, closing
				e.Value, e.Doubt = unquote(data[at+1:closing], quote)
				if len(after) > 0 && after[0] != '#' {
					e.Doubt = doubtAfter
				}
				e.Lines += more
				end = lineEnd(data, closing)
			}
		} else {
			v := text[m[1]:]
			if note := envNote.FindIndex(v); note != nil {
				// White space and a #: the start of a comment for every reader.
				if envNote.Match(v[note[1]:]) {
					e.Doubt = doubtNotes
				}
				v = v[:note[0]]
			}
			v = bytes.TrimRight(v, " \t")
			e.Start, e.End = at, at+len(v)
			e.Value = append([]byte(nil), v...)
			switch {
			case e.Doubt != "":
			case bytes.IndexByte(v, '#') >= 0:
				e.Doubt = doubtHash
			case bytes.IndexByte(v, '$') >= 0:
				e.Doubt = doubtDollar
			case len(v) > 0 && v[0] == '`':
				e.Doubt = doubtBacktick
			case hasControl(v, false):
				e.Doubt = doubtControl
			}
		}
		out.Entries = append(out.Entries, e)
		pos, line = end+1, line+e.Lines
	}
	return out
}

// lineEnd returns the place of the line feed that ends the line holding
// data[from], or len(data).
func lineEnd(data []byte, from int) int {
	if i := bytes.IndexByte(data[from:], '\n'); i >= 0 {
		return from + i
	}
	return len(data)
}

// unquote reads the text between two quotes. In single quotes every
// character stands for itself. In double quotes \n and \r stand for a line
// feed and a carriage return; no other escape is read the same way by
// every program. A line break inside the quotes is a line feed, also in a
// file with Windows line ends.
func unquote(raw []byte, quote byte) (value []byte, doubt string) {
	value = make([]byte, 0, len(raw))
	note := func(why string) {
		if doubt == "" {
			doubt = why
		}
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case c == '\r' && i+1 < len(raw) && raw[i+1] == '\n':
			// dropped: the line feed that follows is the line break
		case c == '\\' && quote == '\'':
			value = append(value, c)
			if i+1 == len(raw) || raw[i+1] == '\\' {
				note(doubtEscape1)
			}
		case c == '\\':
			i++
			switch {
			case i < len(raw) && raw[i] == 'n':
				value = append(value, '\n')
			case i < len(raw) && raw[i] == 'r':
				value = append(value, '\r')
			default:
				value = append(value, c)
				if i < len(raw) {
					value = append(value, raw[i])
				}
				note(doubtEscape)
			}
		case c == '$' && quote == '"':
			value = append(value, c)
			note(doubtDollar)
		case c == '$' && i+1 < len(raw) && raw[i+1] == '{':
			value = append(value, c)
			note(doubtBrace)
		default:
			value = append(value, c)
		}
	}
	if hasControl(value, true) {
		note(doubtControl)
	}
	return value, doubt
}

// hasControl reports whether p holds a control character. With breaks, line
// breaks and tabs do not count: a quoted value may hold them.
func hasControl(p []byte, breaks bool) bool {
	for _, c := range p {
		if breaks && (c == '\n' || c == '\r' || c == '\t') {
			continue
		}
		if c < 0x20 || c == 0x7f {
			return true
		}
	}
	return false
}
