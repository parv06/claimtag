package broker

import (
	"bytes"
	"strings"
)

// pgStatements reads SQL text the way PostgreSQL's own reader does, far
// enough to tell a statement's words from what stands in a string, in a
// quoted name or in a comment. Each statement is given to see as a list: a
// bare word in small letters, `"` for a quoted name, `'` for a string of any
// kind and `.` for every other sign. It returns true as soon as see does.
//
// A statement ends at a semicolon, and at a zero byte: in the messages that
// carry statements, that is where the text ends and other fields begin.
//
// backslash says how a plain string is read. With the server's setting
// standard_conforming_strings on, the default, a backslash in it is a
// character like any other. With it off, a backslash takes the next
// character with it, a quote included, so the string ends elsewhere. A
// session can switch the setting, which is why a caller asks both ways.
func pgStatements(text []byte, backslash bool, see func(words []string) bool) bool {
	var words []string
	end := func() bool {
		found := len(words) > 0 && see(words)
		words = words[:0]
		return found
	}
	n := len(text)
	for i := 0; i < n; {
		c := text[i]
		switch {
		case c == ';' || c == 0:
			if end() {
				return true
			}
			i++
		case c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f' || c == '\v':
			i++
		case c == '-' && i+1 < n && text[i+1] == '-':
			for i < n && text[i] != '\n' && text[i] != '\r' && text[i] != 0 {
				i++
			}
		case c == '/' && i+1 < n && text[i+1] == '*':
			// Comments of this kind can hold one another.
			depth := 1
			for i += 2; i < n && depth > 0; {
				switch {
				case text[i] == '/' && i+1 < n && text[i+1] == '*':
					depth++
					i += 2
				case text[i] == '*' && i+1 < n && text[i+1] == '/':
					depth--
					i += 2
				default:
					i++
				}
			}
		case c == '\'':
			i = pgQuoted(text, i+1, '\'', backslash)
			words = append(words, "'")
		case c == '"':
			i = pgQuoted(text, i+1, '"', false)
			words = append(words, `"`)
		case c == '$':
			if after, ok := pgDollarQuoted(text, i); ok {
				i = after
				words = append(words, "'")
			} else {
				i++
				words = append(words, ".")
			}
		case pgNameStart(c):
			j := i + 1
			for j < n && (pgNameStart(text[j]) || text[j] >= '0' && text[j] <= '9' || text[j] == '$') {
				j++
			}
			word := strings.ToLower(string(text[i:j]))
			switch {
			case word == "e" && j < n && text[j] == '\'':
				// An escape string: backslashes count, whatever the setting.
				i = pgQuoted(text, j+1, '\'', true)
				words = append(words, "'")
			case word == "u" && j+1 < n && text[j] == '&' && (text[j+1] == '\'' || text[j+1] == '"'):
				// With Unicode escapes. A quote in it is doubled, never escaped.
				i = pgQuoted(text, j+2, text[j+1], false)
				words = append(words, string(text[j+1]))
			default:
				i = j
				words = append(words, word)
			}
		default:
			i++
			words = append(words, ".")
		}
	}
	return end()
}

// pgNameStart reports whether a name or keyword can begin with c.
func pgNameStart(c byte) bool {
	return c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c == '_' || c >= 0x80
}

// pgQuoted returns the place after a string or quoted name that began just
// before i. A doubled quote is part of it. So is a quote after a backslash,
// when backslashes count. One that is never closed runs to the end.
func pgQuoted(text []byte, i int, quote byte, backslash bool) int {
	for i < len(text) {
		switch {
		case backslash && text[i] == '\\':
			i += 2
		case text[i] == quote && i+1 < len(text) && text[i+1] == quote:
			i += 2
		case text[i] == quote:
			return i + 1
		default:
			i++
		}
	}
	return len(text)
}

// pgDollarQuoted returns the place after a string written as $tag$ ... $tag$
// that begins at i, where the tag may be empty. $1 is a parameter, not such
// a string.
func pgDollarQuoted(text []byte, i int) (after int, ok bool) {
	j := i + 1
	for j < len(text) && (pgNameStart(text[j]) || j > i+1 && text[j] >= '0' && text[j] <= '9') {
		j++
	}
	if j >= len(text) || text[j] != '$' {
		return 0, false
	}
	mark := text[i : j+1]
	if at := bytes.Index(text[j+1:], mark); at >= 0 {
		return j + 1 + at + len(mark), true
	}
	return len(text), true
}

// pgSetsRolePassword reports whether text holds a statement that gives a
// role a password, as plain SQL: ALTER or CREATE, then ROLE, USER or GROUP,
// then the word PASSWORD before the statement ends. "USER MAPPING" is
// something else. Words inside a string, a quoted name or a comment are not
// the statement's own, so a row that is inserted with such a text passes.
func pgSetsRolePassword(text []byte) bool {
	sets := func(w []string) bool {
		if len(w) < 4 || w[0] != "alter" && w[0] != "create" {
			return false
		}
		if w[1] != "role" && w[1] != "user" && w[1] != "group" || w[2] == "mapping" {
			return false
		}
		for _, word := range w[3:] {
			if word == "password" {
				return true
			}
		}
		return false
	}
	return pgStatements(text, false, sets) || pgStatements(text, true, sets)
}
