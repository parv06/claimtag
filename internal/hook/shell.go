package hook

import (
	"regexp"
	"slices"
	"strings"
)

// A shell command is read the way a shell reads it, as far as that can be
// done without running it: quotes are taken off, pieces that a shell would
// join are joined, escapes are undone and {a,b} is written out. What comes
// out are the words the programs of the command would be given.
//
// This is not a shell. A value that only exists when the command runs (a
// variable, the output of another command, a path a program builds itself)
// cannot be seen here, and no reading of the text will ever show it.

// escapeByte is the character that takes the special meaning from the next
// one: the backslash in sh, the backtick in PowerShell. On Windows a
// backslash is part of a path, but not to Git Bash.
func escapeByte(windows bool) byte {
	if windows {
		return '`'
	}
	return '\\'
}

// bashToo reports whether a line has to be read in one more way: on Windows it
// may be run by PowerShell and cmd.exe, or by Git Bash, which takes a backslash
// away. "gr\ep -r x ~" searches the home folder then.
func bashToo(text string) bool { return backslashes && strings.IndexByte(text, '\\') >= 0 }

// shellCommands splits a command line into its simple commands, each a
// list of words. Operators such as ; | && ( ) and line breaks end a simple
// command; redirections end a word.
func shellCommands(text string) [][]string {
	var out [][]string
	for _, cmd := range simpleCommands(text, 0) {
		out = append(out, cmd.texts())
	}
	return out
}

// simple is one simple command.
type simple struct {
	words []word
	// cut says that the command goes on behind the output of another one: what
	// follows in "cat $(ls) x" is read as a command of its own. piped says that
	// it is given the output of the one before, and grouped that this one is the
	// last of several in "(...)", which all print to it.
	cut, piped, grouped bool
}

func (c simple) texts() []string {
	var out []string
	for _, w := range c.words {
		out = append(out, w.text)
	}
	return out
}

// word is a word as the program is given it, and what the shell does with it.
type word struct {
	text string
	// written: it follows a ">", so the shell itself writes to that file,
	// whatever the program does. given: it follows a "<", and the shell opens it.
	// typed: it follows a "<<<", and the program reads it.
	written, given, typed bool
	// quoted: every wildcard in it is in quotes. The shell leaves such a word
	// as it is, and the program is given the pattern.
	quoted bool
	// varies: a variable is in it. runs: the output of a command is.
	varies, runs bool
	// doc: it is the text of a here-document.
	doc bool
	// plain: it is a text that names nothing for its program: see markTexts.
	plain bool
}

// maxGroups is how deep groups in parentheses inside a word are read.
const maxGroups = 8

func simpleCommands(text string, depth int) []simple { return new(lexer).commands(text, depth) }

// inAnyShell returns the commands of a line in each way that bashToo speaks of.
func inAnyShell(text string) []simple {
	cmds := simpleCommands(text, 0)
	if bashToo(text) {
		cmds = append(cmds, (&lexer{sh: true}).commands(text, 0)...)
	}
	return cmds
}

// maxStarts is how many places are looked at where a shell may begin anew.
const maxStarts = 16

// lexer cuts a command line into its simple commands.
type lexer struct {
	// comments: a "#" begins a comment. That is so in every shell but a zsh that
	// somebody types into, which runs what follows. An AI tool that uses the
	// terminal of an editor types into one.
	comments bool
	// whole: a command between two backticks, or in "$(...)", "<(...)" or
	// "(...)", is a part of the word it stands in, which is how the program gets
	// it: "grep -r $(cat x) ~" is one command then. What it runs itself is seen
	// in the other reading.
	whole bool
	// zsh: a "(" where an argument stands is a part of a word, as in zsh. That
	// word goes on over blanks and "|", and ends at the next ";", "&", "<" or
	// ">", whether a ")" came or not. What follows belongs to the command again:
	// "grep -r x <<< (a b >out ~" searches the home folder. The other shells
	// find an error in such a line. The "$" before a '"' is one, which bash
	// takes off: it counts when the word is read again, by eval. And braces round
	// commands need no blanks.
	zsh bool
	// sh: on Windows, the line is read as Git Bash does. Elsewhere it is anyway.
	sh bool

	// What it comes across. remark: a comment that the two would read in
	// different ways ("# don't"). unclosed: a quote or a group that never ends.
	// unsure: something that not every shell reads the way it is done here, or
	// an error, after which a shell that somebody types into runs the next line,
	// be it the text of a here-document. loose: something that zsh reads in a way
	// of its own: a "(" where an argument stands, in a line where not every "("
	// has its ")", or $"...", or "{ls}".
	remark, unclosed, unsure, loose bool
	// openAt is where that quote or group begins.
	openAt int
	// starts are the places behind the first line break in each quote and
	// here-document: there a shell goes on that has found an error before it.
	starts []int
	// code is the text without its comments, if they are left out.
	code strings.Builder
	from int
}

func (l *lexer) commands(text string, depth int) []simple {
	var (
		cmds   []simple
		cmd    simple
		read   strings.Builder // the word so far
		open   bool            // a word is being read, even if it is empty so far ("")
		target bool            // the next word follows a ">"
		source bool            // or a "<"
		typed  bool            // which is a "<<<"
		// Wildcards of the word that are in quotes, and that are not.
		quoted, bare bool
		varies, runs bool
		// Here-documents whose text begins on the next line, with the number
		// of the command that each belongs to.
		docs []hereDoc
		// level counts the groups that are open, and ticks the backticks. idle:
		// there is no command that a ";" or "|" could end.
		level, ticks int
		group        int // where the outermost of them begins
		idle         = true
		// called: the command has a word that is more than "then", "do" or "!",
		// so a "(" behind it is no subshell. parens: how many are open in the
		// word, as zsh reads it. grouped, stray: there is such a "(", and a ")"
		// that ends nothing.
		called, grouped, stray bool
		parens                 int
		shut                   bool // a ")" ends here, with blanks behind it at most
		// goesOn says of each group that is open whether it stands in a command,
		// as "$(...)" does: that one goes on behind it.
		goesOn []bool
		// dollar is where the last "$" of the word stands that is a character and
		// begins no variable: '$', "\$", "$" before a blank. For eval it does.
		dollar = -1
	)
	windows := backslashes && !l.sh
	esc := escapeByte(windows)
	breaks := func(from, to int) {
		if to = min(to, len(text)); depth == 0 && from < to && len(l.starts) < maxStarts {
			if i := strings.IndexByte(text[from:to], '\n'); i >= 0 {
				l.starts = append(l.starts, from+i+1)
			}
		}
	}
	endWord := func() {
		if open {
			shut = false
			called = called || !target && !source && !keywords[read.String()]
			cmd.words = append(cmd.words, word{text: read.String(), written: target, given: source, typed: source && typed, quoted: quoted && !bare, varies: varies, runs: runs})
			read.Reset()
			open, target, source, typed, quoted, bare, varies, runs = false, false, false, false, false, false, false, false
			idle, dollar = false, -1
		}
	}
	inQuotes := func(s string) {
		read.WriteString(s)
		quoted = quoted || hasMeta(s)
	}
	// asIs is for a text in which even a "$" is a character.
	asIs := func(s string) {
		if at := strings.LastIndexByte(s, '$'); at >= 0 {
			dollar = read.Len() + at
		}
		inQuotes(s)
	}
	// atQuote keeps a name apart from what follows it when the quote at i is
	// taken off: "$X"grep is ${X}grep, and not $Xgrep. But '$X'grep is $Xgrep.
	atQuote := func(i int) {
		rest := text[i:]
		next := strings.TrimLeft(rest[:min(len(rest), 64)], `"'`)
		if next == "" || !isName("a"+next[:1]) {
			return
		}
		s := read.String()
		from := max(0, len(s)-64)
		if at := strings.LastIndexByte(s[from:], '$'); at >= 0 && from+at != dollar {
			// zsh has "$=X" and the like, also without a name.
			if name := s[from+at+1:]; isName(name) || name != "" && strings.TrimLeft(name, "=^~+") == "" {
				read.Reset()
				read.WriteString(s[:from+at] + "${" + name + "}")
			}
		}
	}
	// behindDollar is how long a variable at i is, when it stands in a name that
	// begins with such a "$". Read again, "$"$@"X" and '$'"$1"X are $X if there is
	// nothing in $@ and $1, and otherwise some variable with another name.
	behindDollar := func(i int) int {
		if text[i] != '$' || dollar < 0 || dollar >= read.Len() {
			return 0
		}
		if name := read.String()[dollar+1:]; len(name) > 64 || name != "" && !isName("a"+strings.TrimPrefix(name, "{")) {
			return 0
		}
		return len(variable.FindString(text[i:min(len(text), i+64)]))
	}
	endCmd := func() {
		endWord()
		if len(cmd.words) > 0 {
			cmds = append(cmds, cmd)
			cmd = simple{}
		}
		called = false
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		if argument := open || called || target || source; c == '(' && argument && !runsGroup(text[:i]) {
			grouped = true
			if l.zsh {
				parens++
				read.WriteByte(c)
				open, bare = true, true
				continue
			}
		}
		if parens > 0 {
			switch c {
			case ';', '&', '<', '>':
				parens = 0
			case '(', ')', '}', '|', ' ', '\t', '\r', '\n':
				if c == '(' {
					parens++
				} else if c == ')' {
					parens--
				}
				read.WriteByte(c)
				continue
			}
		}
		if windows && doubtful(text[i:]) {
			// Git Bash runs what stands between two backticks.
			l.unsure, runs, cmd.cut = true, runs || c == '`', cmd.cut || c == '`'
		}
		switch {
		case c == '#' && !open:
			line, _, _ := strings.Cut(text[i:], "\n")
			if !l.comments {
				l.remark = l.remark || strings.ContainsAny(line, "'\"`\\<>$;&|()")
				read.WriteByte(c)
				open = true
				break
			}
			if depth == 0 {
				l.code.WriteString(text[l.from:i])
				l.from = i + len(line)
			}
			i += len(line) - 1
		case l.whole && (c == '`' || strings.HasPrefix(text[i:], "$(")):
			var end int
			if c == '$' {
				end = groupEnd(text, i+1, 0, esc)
			} else {
				end = ticksEnd(text, i)
			}
			read.WriteString(text[i:end])
			open, runs = true, true
			i = end - 1
		case l.whole && (c == '<' || c == '>') && strings.HasPrefix(text[i+1:], "("):
			// "<(...)" and ">(...)": the program gets the name of a pipe.
			read.WriteString("/dev/fd/63")
			open = true
			i = groupEnd(text, i+1, 0, esc) - 1
		case l.whole && c == '(' && !open && len(cmd.words) > 0:
			// "(...)" behind a word is "$(...)" in fish and PowerShell, and a
			// pattern in zsh.
			end := groupEnd(text, i, 0, esc)
			read.WriteString("$" + text[i:end])
			open, runs = true, true
			i = end - 1
		case c == esc && i+1 < len(text):
			i++
			if text[i] != '\n' { // an escaped line break joins two lines
				asIs(text[i : i+1])
				open = true
			}
		case c == esc && !windows: // the last character: zsh drops it
			l.unsure = true
		case c == '\'':
			open = true
			atQuote(i)
			end := strings.IndexByte(text[i+1:], '\'')
			if end < 0 {
				l.unclosed, l.openAt = true, i
				breaks(i, len(text))
				asIs(text[i+1:])
				i = len(text)
				break
			}
			breaks(i, i+1+end)
			asIs(text[i+1 : i+1+end])
			i += end + 1
			l.unsure = l.unsure || windows || text[i-1] == '\\' // cmd.exe has no such quotes, and in fish \' does not end them
		case c == '$' && open && behindDollar(i) > 0:
			varies = true
			i += behindDollar(i) - 1
		case c == '$' && i+1 < len(text) && text[i+1] == '"': // $"..." is "..." in bash
			l.unsure, l.loose = true, true
			if l.zsh {
				asIs("$")
				open = true
			}
		case c == '$' && i+1 < len(text) && text[i+1] == '\'' && !windows:
			// $'...': the escapes of C, which a shell undoes.
			open = true
			end := i + 2
			for end < len(text) && text[end] != '\'' {
				if text[end] == '\\' && end+1 < len(text) {
					end++
				}
				end++
			}
			raw := text[i+2 : min(end, len(text))]
			if end >= len(text) {
				l.unclosed, l.openAt = true, i
			}
			l.unsure = l.unsure || strings.Contains(raw, `\'`) // the first of them ends the quotes in dash
			breaks(i, end)
			asIs(ansiC(raw))
			i = end
		case c == '"':
			open = true
			atQuote(i)
			from := i
			for i++; i < len(text) && text[i] != '"'; i++ {
				if windows && doubtful(text[i:]) {
					l.unsure, runs = true, runs || text[i] == '`'
				}
				if text[i] == esc && i+1 < len(text) && strings.IndexByte("\"\\$`\n", text[i+1]) >= 0 {
					if i++; text[i] != '\n' {
						asIs(text[i : i+1])
					}
					continue
				}
				varies = varies || expands(text[i:])
				if n := behindDollar(i); n > 0 {
					i += n - 1
					continue
				}
				l.unsure = l.unsure || text[i] == '!' && varies // no such line: an error
				runs = runs || text[i] == '`'
				if strings.HasPrefix(text[i:], "$(") {
					// The quotes in here are others than those around it.
					runs = true
					end := groupEnd(text, i+1, 0, esc)
					inQuotes(text[i:end])
					i = end - 1
					continue
				}
				if bareDollar(text[i:]) {
					dollar = read.Len()
				}
				inQuotes(text[i : i+1])
			}
			breaks(from, i)
			if i < len(text) {
				atQuote(i)
			} else {
				l.unclosed, l.openAt = true, from
			}
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
		case c == '(' && i > 0 && text[i-1] == '$' && i+1 < len(text) && text[i+1] == '(':
			// $((2 * 3)): a sum. What stands in it is text, not a pattern.
			end := strings.Index(text[i:], "))")
			runs = runs || end < 0
			if end < 0 {
				end = len(text) - i
				l.unclosed, l.openAt = true, i
			}
			// A shell that somebody types into finds a mistake in the first line of
			// it, as in $((!x, and goes on with the next.
			breaks(i, i+end)
			sum := text[min(i+2, i+end) : i+end]
			l.unsure = l.unsure || strings.IndexByte(sum, '\n') >= 0
			// Not a sum after all: $((cat x); (ls)).
			runs = runs || strings.ContainsAny(sum, ";~`'\"\\\n") || strings.Contains(sum, "$(")
			inQuotes(sum)
			i += end + 1
		case c == '<' && strings.HasPrefix(text[i:], "<<") && !strings.HasPrefix(text[i:], "<<<"):
			endWord()
			l.unsure = l.unsure || target || source
			var doc hereDoc
			doc, i = hereDocAt(text, i+2, l.zsh)
			doc.of = len(cmds)
			docs = append(docs, doc)
		case c == '<' && strings.HasPrefix(text[i:], "<<<"):
			endWord()
			l.unsure = l.unsure || target || source
			i += 2
			target, source, typed = false, true, true
		case c == '\n' && len(docs) > 0:
			endWord()
			breaks(i, i+1)
			for _, doc := range docs {
				w, closed := word{doc: true, quoted: true}, false
				w.text, i, closed = doc.read(text, i)
				if !doc.asIs {
					w.varies = strings.Contains(w.text, "$")
					w.runs = strings.Contains(w.text, "$(") || strings.Contains(w.text, "`")
				}
				w.runs = w.runs || !closed || doc.odd
				if doc.of < len(cmds) {
					cmds[doc.of].words = append(cmds[doc.of].words, w)
				} else {
					cmd.words = append(cmd.words, w)
				}
			}
			docs = nil
			endCmd()
		case c == '(' && open && text[i-1] != '$':
			// A group in the middle of a word is a pattern: ~/.(ssh|x) in
			// zsh, ~/.@(ssh|x) in bash. It is read as "any name". What is
			// inside is also read as commands, for the case that it is not
			// a pattern after all.
			unclosed, end := 1, i+1
			for ; end < len(text) && unclosed > 0; end++ {
				switch text[end] {
				case '(':
					unclosed++
				case ')':
					unclosed--
				}
			}
			inner := text[i+1 : end]
			if unclosed == 0 {
				inner = text[i+1 : end-1]
			} else {
				l.unclosed, l.openAt = true, i
			}
			if w := read.String(); w != "" && strings.IndexByte("@+?!", w[len(w)-1]) >= 0 {
				read.Reset()
				read.WriteString(w[:len(w)-1])
			}
			read.WriteByte('*')
			if depth < maxGroups {
				before, was := l.openAt, l.unclosed
				cmds = append(cmds, l.commands(inner, depth+1)...)
				if l.openAt = before; !was {
					l.openAt = i
				}
			}
			cmd.cut, l.unsure = true, true // in some shells it is an error
			i = end - 1
		case c == '&' && strings.HasPrefix(text[i:], "&>"): // "&>FILE" is one redirection
			endWord()
			l.unsure = l.unsure || idle
		case c == '\n' || c == ';' || c == '|' || c == '&' || c == '(' || c == ')' || c == '`' && !windows:
			endWord()
			l.unsure = l.unsure || target || source // a redirection to nowhere, or "<(...)", which not every shell has
			target, source = false, false
			switch c {
			case '(':
				// What stands in parentheses behind a word is run, and its output
				// takes that place: "$(...)" in sh, "(...)" in fish and PowerShell.
				// In the others that is an error.
				l.unsure = l.unsure || !idle && text[i-1] != '$'
				cmd.cut = cmd.cut || len(cmd.words) > 0
				if level++; level == 1 && ticks%2 == 0 {
					group = i
				}
				idle = true
			case ')':
				level--
				l.unsure, stray = l.unsure || level < 0, stray || level < 0
				idle = false
			case '`':
				cmd.cut = true
				if ticks++; level <= 0 && ticks%2 == 1 {
					group = i
				}
				idle = false
			case '\n':
				idle = true
			default:
				l.unsure = l.unsure || idle
				idle = true
			}
			endCmd()
			switch last := len(goesOn) - 1; {
			case c == '(':
				goesOn = append(goesOn, runsGroup(text[:i]))
			case c == ')' && last >= 0:
				called, goesOn = goesOn[last], goesOn[:last]
			case c == '`':
				called = ticks%2 == 0
			}
			if both := text[i:min(i+2, len(text))]; both == "&&" || both == "||" {
				i++
			} else if c == '|' {
				cmd.piped, cmd.grouped = true, shut
				if both == "|&" {
					i++
				}
			}
			shut = c == ')'
		case c == '<' || c == '>':
			if digits(read.String()) { // "2>": the number of a stream
				read.Reset()
				open = false
			}
			endWord()
			again := i > 0 && c == '>' && (target && text[i-1] == '>' && (i < 2 || text[i-2] != '>') || source && text[i-1] == '<') // ">>", "<>"
			l.unsure = l.unsure || (target || source) && !again || strings.HasPrefix(text[i:], "<#")                                // a comment in PowerShell
			target, source = c == '>', c == '<'
			if i+1 < len(text) && (text[i+1] == '&' || c == '>' && text[i+1] == '|') { // ">&FILE", ">|FILE"
				l.unsure = l.unsure || again // ">>|FILE" is an error in bash
				i++
				gap := len(text[i+1:]) - len(strings.TrimLeft(text[i+1:], " \t"))
				if n := stream(text[i+1+gap:]); n > 0 && text[i] == '&' { // "2>&1" names no file
					i += gap
					l.unsure = l.unsure || text[i+1] == '-' && i+2 < len(text) && strings.IndexByte(" \t\r\n;|&<>()", text[i+2]) < 0
					i += n
					target, source = false, false
				}
			}
			if target && i+1 < len(text) && (text[i+1] == '!' || text[i+1] == '|') {
				l.unsure = true // ">!" is ">" in zsh, and the file "!" in the others
			}
		case c == '{' && !open && !called && !target && !source && i+1 < len(text) && strings.IndexByte(" \t\r\n", text[i+1]) < 0:
			// "{ls ~}" is "{ ls ~; }" in zsh.
			l.loose = true
			read.WriteByte(c)
			open = true
			if l.zsh {
				endWord()
			}
		case c == '}' && (open || called) && !l.zsh && strings.Count(read.String(), "{") <= strings.Count(read.String(), "}") &&
			(i+1 == len(text) || strings.IndexByte(" \t\r\n;|&)}<>", text[i+1]) >= 0):
			// "{ ls ~}", "{ ls ~; x= }": in zsh a "}" ends the group at the end of
			// a word, too, and where an argument would stand.
			l.loose = true
			read.WriteByte(c)
			open = true
		case c == '}' && l.zsh && strings.Count(read.String(), "{") <= strings.Count(read.String(), "}") &&
			(i+1 == len(text) || strings.IndexByte(" \t\r\n;|&)}<>", text[i+1]) >= 0):
			endCmd()
			read.WriteByte(c)
			open = true
			endWord()
		default:
			if bareDollar(text[i:]) {
				dollar = read.Len()
			}
			read.WriteByte(c)
			open = true
			bare = bare || c == '*' || c == '?' || c == '['
			varies = varies || expands(text[i:])
			l.unsure = l.unsure || c == '!' && varies
		}
	}
	endCmd()
	l.unsure = l.unsure || target || source
	if !l.unclosed && (level > 0 || ticks%2 > 0) {
		l.unclosed, l.openAt = true, group
	}
	l.loose = l.loose || grouped && (l.unclosed || stray)
	if depth == 0 && l.comments {
		l.code.WriteString(text[min(l.from, len(text)):])
	}
	return cmds
}

// runsGroup reports whether a "(" behind before begins commands and not a part
// of a word, wherever it stands: "$(ls)", "<(ls)" and ">(ls)".
func runsGroup(before string) bool {
	if strings.HasSuffix(before, "<<") || strings.HasSuffix(before, ">>") {
		return false
	}
	return before != "" && strings.IndexByte("$<>", before[len(before)-1]) >= 0
}

// expands reports whether a shell puts something else in the place of what s
// begins with: a variable, or in a shell that somebody types into a word of an
// earlier line ("!$").
func expands(s string) bool {
	return s[0] == '$' || s[0] == '!' && len(s) > 1 && strings.IndexByte(" \t\r\n=(\"", s[1]) < 0
}

// doubtful reports whether s begins with something that the shells of Windows do
// not agree about: a backtick, a quote behind a backslash or a "^", or one of
// the typographic quotes, which PowerShell takes for quotes.
func doubtful(s string) bool {
	return s[0] == '`' || len(s) > 1 && (s[0] == '\\' && (s[1] == '"' || s[1] == '\'') || s[0] == '^' && s[1] == '"') ||
		len(s) > 2 && s[:2] == "\xe2\x80" && s[2] >= 0x98 && s[2] <= 0x9f
}

// bareDollar reports whether s begins with a "$" that no shell takes for the
// beginning of something.
func bareDollar(s string) bool {
	return s[0] == '$' && (len(s) == 1 || strings.IndexByte(" \t\r\n\"'\\/.,:;|&<>)]}%`", s[1]) >= 0)
}

// variable is one that can be empty, at the beginning of a text.
var variable = regexp.MustCompile(`^\$(?:[@*!1-9]|[A-Za-z_][A-Za-z0-9_]*|\{[^{}]*\})`)

func digits(s string) bool { return s != "" && strings.Trim(s, "0123456789") == "" }

// stream returns the length of the number of a stream that s begins with, or of
// the "-" that closes one.
func stream(s string) int {
	n := len(s) - len(strings.TrimLeft(s, "0123456789"))
	if n == 0 && strings.HasPrefix(s, "-") {
		return 1 // in bash even where something follows: ">&-x" is ">&- x"
	}
	if n < len(s) && strings.IndexByte(" \t\r\n;|&<>()", s[n]) < 0 {
		return 0 // the name of a file that begins with a number
	}
	return n
}

// ticksEnd returns the place behind the backtick that ends what the one at i
// begins.
func ticksEnd(text string, i int) int {
	for i++; i < len(text); i++ {
		switch text[i] {
		case '\\':
			i++
		case '`':
			return i + 1
		}
	}
	return len(text)
}

// groupEnd returns the place behind the ")" that ends the group whose "(" is
// at i. Quotes, groups in the group and here-documents are passed over. esc
// takes the special meaning from the next character.
func groupEnd(text string, i, depth int, esc byte) int {
	var docs []hereDoc
	level := 0
	for ; i < len(text); i++ {
		switch c := text[i]; {
		case c == esc:
			i++
		case c == '\'':
			end := strings.IndexByte(text[i+1:], '\'')
			if end < 0 {
				return len(text)
			}
			i += end + 1
		case c == '"':
			for i++; i < len(text) && text[i] != '"'; i++ {
				if text[i] == esc {
					i++
				} else if strings.HasPrefix(text[i:], "$(") {
					if depth >= maxGroups {
						return len(text)
					}
					i = groupEnd(text, i+1, depth+1, esc) - 1
				}
			}
		case c == '(':
			level++
		case c == ')':
			if level--; level == 0 {
				return i + 1
			}
		case strings.HasPrefix(text[i:], "<<<"):
			i += 2
		case strings.HasPrefix(text[i:], "<<"):
			var doc hereDoc
			doc, i = hereDocAt(text, i+2, false)
			docs = append(docs, doc)
		case c == '\n':
			for _, doc := range docs {
				_, i, _ = doc.read(text, i)
			}
			docs = nil
		}
	}
	return len(text)
}

// hereDoc is a text that a command line gives to a program: "<<EOF", and all
// lines up to one that says EOF.
type hereDoc struct {
	end  string
	tabs bool // "<<-": the lines may be indented with tabs
	asIs bool // the word is in quotes: the shell changes nothing in the text
	odd  bool // the word is one that shells may read in different ways
	of   int  // the command it belongs to
}

// hereDocAt reads the word after "<<" and returns the place of its last
// character. In zsh a "(" is a part of it, with the blanks and "|" behind it.
func hereDocAt(text string, i int, zsh bool) (hereDoc, int) {
	var doc hereDoc
	if i < len(text) && text[i] == '-' {
		doc.tabs = true
		i++
	}
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	var end strings.Builder
	quote, parens := byte(0), 0
	for ; i < len(text) && (text[i] != '\n' || parens > 0); i++ {
		c := text[i]
		if quote == 0 && strings.IndexByte(";&<>", c) >= 0 {
			break
		}
		if quote == 0 && strings.IndexByte(" \t\n()|", c) >= 0 {
			if c == '(' && zsh {
				parens++
			} else if parens == 0 {
				break
			} else if c == ')' {
				parens--
			}
			end.WriteByte(c)
			continue
		}
		switch {
		case c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote, doc.asIs = c, true
		case c != '\\' || quote == '\'':
			end.WriteByte(c)
		default:
			doc.asIs = true
			if i+1 < len(text) && text[i+1] != '\n' {
				i++
				end.WriteByte(text[i])
			}
		}
	}
	doc.end = end.String()
	doc.odd = quote != 0 || strings.Trim(doc.end, "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789_-. ") != "" || doc.end == ""
	return doc, i - 1
}

// read returns the text of the document, which begins after the line end at i,
// the place of the line end before what follows it, and whether the word that
// ends it was found.
func (d hereDoc) read(text string, i int) (body string, end int, closed bool) {
	start := i + 1
	for at := start; at <= len(text); {
		stop := strings.IndexByte(text[at:], '\n')
		if stop < 0 {
			stop = len(text) - at
		}
		line := strings.TrimSuffix(text[at:at+stop], "\r")
		if d.tabs {
			line = strings.TrimLeft(line, "\t")
		}
		if line == d.end {
			return text[start:at], at + stop, true
		}
		at += stop + 1
	}
	return text[min(start, len(text)):], len(text), false
}

// shells are the programs that run a text they are given as a command line of
// its own.
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true, "mksh": true, "ash": true, "fish": true,
	"csh": true, "tcsh": true, "eval": true, "source": true, ".": true, "su": true, "ssh": true, "script": true, "watch": true,
	"parallel": true, "pwsh": true, "powershell": true, "cmd": true, "iex": true, "invoke-expression": true, "invoke-command": true}

// runsText reports whether a simple command hands a text to a shell.
func runsText(words []string) bool {
	for _, w := range words {
		if len(w) < 200 && shells[program(w)] {
			return true
		}
	}
	return false
}

// unset returns a text, without its quotes, as it is when no variable in it has
// a value and no command in it prints anything: "~/.ss$X"h is ~/.ssh then. A
// value given for that case is put in: ~/.${X:-ssh}.
func unset(text string) string { return filled(text, "") }

// filled is unset with something else in the place of each variable and each
// command.
func filled(text, with string) string {
	if !strings.ContainsAny(text, "$`") {
		return text
	}
	var b strings.Builder
	last := -1 // two that touch are one
	fill := func() {
		if b.Len() != last {
			b.WriteString(with)
			last = b.Len()
		}
	}
	for i := 0; i < len(text); i++ {
		rest := text[i+1:]
		switch {
		case text[i] == '"' || text[i] == '\'':
		case text[i] == '`':
			fill()
			i = ticksEnd(text, i) - 1
		case text[i] != '$' || rest == "":
			b.WriteByte(text[i])
		case rest[0] == '(':
			fill()
			i = groupEnd(text, i+1, 0, escapeByte(backslashes)) - 1
		case rest[0] == '{':
			end := 1
			for level := 1; end < len(rest); end++ {
				if rest[end] == '{' {
					level++
				} else if rest[end] == '}' {
					if level--; level == 0 {
						break
					}
				}
			}
			name := strings.TrimLeft(rest[1:end], "=^~+")                 // which zsh has there, as in ${=X}
			if at := strings.IndexAny(name, "-="); at > 0 && with == "" { // ${X-a} ${X:-a} ${X=a} ${X:=a}
				b.WriteString(unset(name[at+1:]))
			}
			fill()
			i += end + 1
		case strings.IndexByte("@*#?!$0123456789", rest[0]) >= 0:
			fill()
			i++
		default:
			if strings.IndexByte("=^~+", rest[0]) >= 0 { // zsh: $=X
				i++
				rest = rest[1:]
			}
			fill()
			for n := 1; n <= len(rest) && isName(rest[:n]); n++ {
				i++
			}
		}
	}
	return b.String()
}

// ansiC undoes the escapes inside $'...'.
func ansiC(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '\\' || i+1 == len(s) {
			b.WriteByte(s[i])
			continue
		}
		i++
		switch c := s[i]; {
		case c == 'n':
			b.WriteByte('\n')
		case c == 't':
			b.WriteByte('\t')
		case c == 'x':
			v, n := 0, 0
			for n < 2 && i+1 < len(s) && hexVal(s[i+1]) >= 0 {
				i++
				v, n = v<<4|hexVal(s[i]), n+1
			}
			if n > 0 {
				b.WriteByte(byte(v))
			}
		case c >= '0' && c <= '7':
			v, n := int(c-'0'), 1
			for n < 3 && i+1 < len(s) && s[i+1] >= '0' && s[i+1] <= '7' {
				i++
				v, n = v<<3|int(s[i]-'0'), n+1
			}
			b.WriteByte(byte(v))
		default:
			b.WriteByte(c) // \\ \' \" and what is not an escape
		}
	}
	return b.String()
}

func hexVal(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

// maxBraces is how many words one word with {a,b} in it may become. A word
// that would become more is left as it is written.
const maxBraces = 64

// maxWord is the longest word that is read as a path.
const maxWord = 4096

// braces writes out {a,b,c} the way a shell does: x{a,b}y is xay and xby.
// A group without a comma stays as it is, and so does a word that is too
// long to be a path.
func braces(word string) []string {
	out := []string{word}
	if len(word) > maxWord || !strings.Contains(word, "{") {
		return out
	}
	for round := 0; round < 8; round++ {
		var next []string
		changed := false
		for _, w := range out {
			parts, ok := oneBrace(w)
			if !ok {
				next = append(next, w)
				continue
			}
			changed = true
			next = append(next, parts...)
			if len(next) > maxBraces {
				return []string{word}
			}
		}
		out = next
		if !changed {
			break
		}
	}
	return out
}

// oneBrace writes out the first group of w that holds a comma.
func oneBrace(w string) ([]string, bool) {
	for start := 0; start < len(w); start++ {
		if w[start] != '{' {
			continue
		}
		depth, commas := 0, []int{}
		for i := start; i < len(w); i++ {
			switch w[i] {
			case '{':
				depth++
			case ',':
				if depth == 1 {
					commas = append(commas, i)
				}
			case '}':
				depth--
				if depth == 0 {
					if len(commas) == 0 {
						i = len(w) // no comma: not a group; look for the next "{"
						break
					}
					var out []string
					from := start + 1
					for _, c := range append(commas, i) {
						out = append(out, w[:start]+w[from:c]+w[i+1:])
						from = c + 1
					}
					return out, true
				}
			}
		}
	}
	return nil, false
}

// walker describes a program that goes through a whole folder tree: named
// with a folder, it opens or lists what is in it and below it.
type walker struct {
	// letters are the short options that make it do so, as in -rn. Empty:
	// it always does.
	letters string
	// here: given no folder, it starts in the one it runs in.
	here bool
	// patternFirst: its first operand is what to look for, not a folder.
	patternFirst bool
	// verbs are the commands of a program that has several, which make it do so.
	verbs []string
}

var walkers = map[string]walker{
	"find": {here: true}, "bfs": {here: true}, "tree": {here: true}, "du": {here: true}, "ncdu": {here: true},
	"fd": {here: true, patternFirst: true}, "fdfind": {here: true, patternFirst: true},
	"rg": {here: true, patternFirst: true}, "ag": {here: true, patternFirst: true},
	"ack": {here: true, patternFirst: true}, "ug": {here: true, patternFirst: true},
	"tar": {}, "bsdtar": {}, "gtar": {}, "7z": {}, "7za": {}, "7zz": {}, "rar": {}, "zip": {letters: "r"}, "gzip": {letters: "r"}, "zstd": {letters: "r"},
	"rsync": {}, "rclone": {}, "aws": {letters: never, verbs: []string{"sync"}}, "gsutil": {letters: "rR", verbs: []string{"rsync"}},
	"docker": {letters: never, verbs: []string{"cp"}}, "podman": {letters: never, verbs: []string{"cp"}}, "kubectl": {letters: never, verbs: []string{"cp"}},
	"python": {letters: never, verbs: []string{"zipfile", "tarfile"}}, "python3": {letters: never, verbs: []string{"zipfile", "tarfile"}},
	"diff": {letters: "r"}, "colordiff": {letters: "r"},
	"grep": {letters: "rR", here: true, patternFirst: true}, "egrep": {letters: "rR", here: true, patternFirst: true},
	"fgrep": {letters: "rR", here: true, patternFirst: true}, "zgrep": {letters: "rR", here: true, patternFirst: true},
	"ugrep": {letters: "rR", here: true, patternFirst: true}, "rgrep": {here: true, patternFirst: true},
	"ls": {letters: "R", here: true}, "dir": {letters: "R", here: true},
	"cp": {letters: "rRa"}, "scp": {letters: "r"},
	// PowerShell and cmd.exe, which take -Recurse (or a short form of it) and /s.
	"get-childitem": {letters: "rR", here: true}, "gci": {letters: "rR", here: true},
	"findstr":   {letters: never, here: true, patternFirst: true},
	"copy-item": {letters: "rR"}, "xcopy": {letters: never}, "robocopy": {letters: never},
}

// never stands for the letters of a program that has no short option for it.
const never = "\x00"

var treeOptions = []string{"--recursive", "--recurse-paths", "--archive", "--dereference-recursive", "--directories"}

// asksForTree reports whether an option asks a program to go through a tree.
// Many take a long name cut short: --rec for --recursive.
func (w walker) asksForTree(arg, next string) bool {
	long := strings.ToLower(arg)
	switch {
	case strings.HasPrefix(long, "--rec"), strings.HasPrefix(long, "--ar"), long == "-recurse", long == "/s", long == "/e":
		return true // --recursive, --recurse-paths, --archive
	case w.patternFirst && strings.HasPrefix(long, "--der"): // --dereference-recursive
		return true
	case w.patternFirst && strings.HasPrefix(long, "--di"): // --directories=recurse
		return strings.Contains(long, "=rec") || strings.HasPrefix(next, "rec")
	}
	// --$X and --rec$X: that may be the long name.
	if i := strings.IndexAny(long, "$`="); i >= 2 && long[i] != '=' && slices.ContainsFunc(treeOptions, func(name string) bool { return strings.HasPrefix(name, long[:i]) }) {
		return true
	}
	letters := shortOptions(arg)
	if strings.ContainsAny(letters, w.letters) || w.patternFirst && strings.HasSuffix(letters, "d") && strings.HasPrefix(next, "rec") {
		return true
	}
	// grep -$X: that may be any option.
	return len(arg) > 1 && arg[0] == '-' && w.letters != never && strings.IndexByte("$`", (arg + " ")[1+len(letters)]) >= 0 &&
		!(w.patternFirst && strings.ContainsAny(letters, grepValues))
}

// copies are the programs whose last operand is where they write to.
var copies = map[string]bool{
	"cp": true, "scp": true, "rsync": true, "rclone": true, "aws": true, "gsutil": true, "docker": true, "podman": true, "kubectl": true,
}

// namesFromInput reports whether a program is given the names of files by the
// command before it, or in a text: xargs grep -r x, tar -cT -.
func namesFromInput(words []string) bool {
	for i, w := range words {
		name := program(w)
		if name == "xargs" || name == "parallel" || w == "-@" || strings.HasPrefix(w, "--files-from") || strings.HasPrefix(w, "--files0-from") ||
			(name == "tar" || name == "bsdtar" || name == "gtar") && slices.ContainsFunc(words[i+1:], func(arg string) bool {
				return strings.Contains(shortOptions("-"+strings.TrimPrefix(arg, "-")), "T")
			}) {
			return true
		}
	}
	return false
}

// sources leaves out of the operands of a command the one that it writes to.
func sources(cmd, operands []string) []string {
	at := programAt(cmd)
	if at < 0 || len(operands) < 2 || !copies[program(cmd[at])] {
		return operands
	}
	for _, arg := range cmd[at+1:] {
		switch {
		case program(cmd[at]) != "cp":
		case strings.HasPrefix(arg, "--t"), strings.Contains(shortOptions(arg), "t"): // cp -t DIR FILE
			return operands
		case backslashes && strings.HasPrefix(strings.ToLower(arg), "-d"): // Copy-Item -Destination DIR -Path FILE
			return operands
		}
	}
	return operands[:len(operands)-1]
}

// wrappers are programs and shell words that run the program named after
// them. The value lists their short options that take a value of their own.
var wrappers = map[string]string{
	"sudo": "ugpChDRTUrt", "doas": "uC", "env": "uCS", "time": "fo", "nice": "n", "nohup": "", "command": "",
	"exec": "a", "builtin": "", "eval": "", ".": "", "source": "", // ". rgrep x ~" runs that script
	"coproc": "", "noglob": "", "nocorrect": "", "xargs": "IinPLdEsa", "timeout": "sk", "stdbuf": "ioe", "ionice": "cnp",
	"chrt": "p", "setsid": "", "strace": "oepsa", "ltrace": "oepsa", "watch": "nd", "parallel": "j",
	"busybox": "", "unbuffer": "", "then": "", "do": "", "else": "", "elif": "", "if": "", "while": "", "until": "", "!": "", "{": "",
	"-": "", // zsh
}

// program is the name a word would have as a program: without its folder,
// in lower case, without .exe, and without the "=" that zsh takes for "the
// program of this name".
func program(word string) string {
	word = strings.TrimPrefix(word, "=")
	if i := strings.LastIndexAny(word, "/\\"); i >= 0 {
		word = word[i+1:]
	}
	return strings.TrimSuffix(strings.ToLower(word), ".exe")
}

// programAt finds the program a simple command runs: the first word that is
// not a setting of a variable, a wrapper such as sudo, or one of a
// wrapper's own options. It returns the word's place, or -1.
func programAt(cmd []string) int {
	values := ""
	for i := 0; i < len(cmd); i++ {
		w := cmd[i]
		if _, _, ok := assignment(w); ok {
			continue
		}
		if values != "" || i > 0 {
			// Inside a wrapper's own words.
			if len(w) > 1 && w[0] == '-' {
				if len(w) == 2 && strings.IndexByte(values, w[1]) >= 0 {
					i++ // the option's value
				}
				continue
			}
			if w != "" && w[0] >= '0' && w[0] <= '9' {
				continue // a count or a time: timeout 5, nice 10
			}
		}
		opts, ok := wrappers[program(w)]
		if !ok {
			return i
		}
		values = opts + "\x00" // not empty: the words that follow belong to a wrapper
	}
	return -1
}

// evaluated returns the words that eval puts together and reads again, in the
// reading in which what is not known is empty.
func evaluated(words []string) (text string, ok bool) {
	for i, w := range words {
		name := program(w)
		if name == "eval" {
			return strings.Join(words[i+1:], " "), true
		}
		if _, wraps := wrappers[name]; !wraps {
			if _, _, set := assignment(w); !set {
				break
			}
		}
	}
	return "", false
}

// comparesPaths says of the words after "git diff" whether it compares two files
// or folders, whatever git knows of them, and not two versions of the project. It
// does so if it is told to, and by itself if one of two paths lies elsewhere.
func comparesPaths(args []string) bool {
	paths := 0
	for _, arg := range args {
		switch {
		case arg == "--no-index":
			return true
		case arg == "" || arg[0] == '-':
		case strings.IndexByte("/~.$`", arg[0]) >= 0, len(arg) > 1 && arg[1] == ':':
			paths++
		default: // the name of a version
			return false
		}
	}
	return paths == 2
}

// walks reports whether a simple command goes through a folder tree. It
// returns the words that may name the folders it starts in, and whether it
// starts in the folder it runs in when it names none.
func walks(cmd []string) (walk bool, operands []string, here bool) {
	at := programAt(cmd)
	if at < 0 {
		return false, nil, false
	}
	name, args := program(cmd[at]), cmd[at+1:]
	if name == "git" {
		// "git grep" reads every file git knows below the folder it runs in.
		for i := 0; i < len(args); i++ {
			switch {
			case args[i] == "-C" || args[i] == "-c":
				i++
			case strings.HasPrefix(args[i], "-"):
			case args[i] == "grep":
				name, args = "grep", append([]string{"-r"}, args[i+1:]...)
				i = len(args)
			case args[i] == "diff" && comparesPaths(args[i+1:]):
				name, args = "diff", append([]string{"-r"}, args[i+1:]...)
				i = len(args)
			default:
				return false, nil, false
			}
		}
	}
	w, ok := walkers[name]
	if !ok || strings.HasSuffix(name, "tar") && unpacks(args) {
		return false, nil, false
	}
	walk = w.letters == ""
	explicitPattern := false
	for i, arg := range args {
		if arg == "--" {
			break
		}
		next := ""
		if i+1 < len(args) {
			next = args[i+1]
		}
		letters := shortOptions(arg)
		walk = walk || w.asksForTree(arg, next) || slices.Contains(w.verbs, strings.TrimPrefix(arg, "-m"))
		// The pattern given by an option: -e KEY, -rne KEY, -rneKEY, --regexp=KEY,
		// which grep also takes cut short. "rg --files" lists names and takes no
		// pattern at all.
		if strings.HasPrefix(arg, "--reg") || strings.HasPrefix(arg, "--file=") || arg == "--file" || arg == "--files" || strings.ContainsAny(letters, "ef") {
			explicitPattern = true
		}
	}
	if !walk {
		return false, nil, false
	}
	skipPattern := w.patternFirst && !explicitPattern
	values := grepValues
	if name == "rg" {
		values = rgValues
	}
	options := true
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" && options {
			options = false
			continue
		}
		if name == "find" || name == "bfs" {
			// What follows the folders is a description of what to find.
			if len(arg) > 0 && (arg[0] == '-' || arg[0] == '(' || arg[0] == '!') {
				break
			}
		}
		// On Windows a short word that begins with a slash is a switch
		// ("dir /s"). A slash alone is none: it is the top folder.
		if arg == "" || backslashes && arg[0] == '/' && len(arg) > 1 && len(arg) <= 3 {
			skipPattern = skipPattern && arg != "" // grep -r "" DIR prints every line
			continue
		}
		if len(arg) > 1 && arg[0] == '-' && options {
			// An option of a search program that takes a value of its
			// own: -e PATTERN, -A 3, -g GLOB, --include GLOB.
			letters := shortOptions(arg)
			first := strings.IndexAny(letters, values) // what follows it in the word is its value
			switch {
			case !w.patternFirst:
			case strings.ContainsAny(arg, "$`"): // it may give the pattern as well
				skipPattern = false
			case arg == "--context" && name != "rg": // BSD's grep does not take the next word for its value
				skipPattern = false
			case valueOptions[arg] || first >= 0 && first == len(arg)-2:
				i++
				if name != "rg" && first >= 0 && strings.IndexByte("ABCm", letters[first]) >= 0 && i < len(args) && !digits(args[i]) {
					skipPattern = false
				}
			case first < 0 && letters != "" && name != "rg" && !strings.HasSuffix(name, "grep"):
				skipPattern = false // whether the next word belongs to it is not known
			}
			continue
		}
		if skipPattern {
			skipPattern = false
			continue
		}
		operands = append(operands, arg)
	}
	return true, operands, w.here
}

// unpacks reports whether a call of tar takes files out of an archive or lists
// it. It reads no folder then: the one behind -C is where it writes. tar
// refuses to do two such things at once, so one x or t is enough, as long as
// it is an option for certain: not what the word before it may take as its
// value ("--file -x"), and not behind a file name, where BSD's tar reads no
// options any more.
func unpacks(args []string) bool {
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") && !strings.ContainsAny(args[0], "$`") {
		// The old form: tar xzf FILE. GNU's tar reads no letter behind a dash in it,
		// so "tar cf-x - ~" packs.
		return strings.ContainsAny(args[0], "xt") && !strings.ContainsAny(args[0], "Acdru")
	}
	const (
		no = iota
		maybe
		yes
	)
	value := no // whether this word is the value of the one before it
	for _, arg := range args {
		next, sure := no, value == no
		switch {
		case arg == "--" || strings.ContainsAny(arg, "$`"):
			return false
		case strings.HasPrefix(arg, "--"):
			switch {
			case strings.Contains(arg, "="):
			case !sure:
				next = maybe
			case arg == "--extract" || arg == "--get" || arg == "--list":
				return true
			case arg == "--file" || arg == "--directory":
				next = yes
			default:
				next = maybe
			}
		case len(arg) > 1 && arg[0] == '-':
			for i, c := range shortOptions(arg) {
				if sure && (c == 'x' || c == 't') {
					return true
				}
				last := i == len(arg)-2
				if strings.ContainsRune("bCfITX", c) { // the rest of the word is its value, or the next word
					if last && sure {
						next = yes
					} else if last {
						next = maybe
					}
					break
				}
				if strings.ContainsRune("FgHKLNsVW", c) { // with a value for GNU's tar or for BSD's, but not for both
					sure = false
					if last {
						next = maybe
					}
				}
			}
		case value != yes:
			return false // a file name, for all that is known
		}
		if value == yes {
			next = no
		}
		value = next
	}
	return false
}

// grepValues and rgValues are the short options of grep and of rg that are
// followed by a value, in the same word or in one of its own; valueOptions are
// the long ones of both.
const (
	grepValues = "efABCmdD"
	rgValues   = "efABCEMTdgjmrt"
)

var valueOptions = map[string]bool{"--regexp": true, "--file": true, "--include": true, "--exclude": true,
	"--exclude-dir": true, "--glob": true, "--type": true, "--type-not": true, "--max-count": true,
	"--context": true, "--after-context": true, "--before-context": true, "--max-depth": true}

// shortOptions returns the letters and digits of short options that are written
// together:
// "rn" for -rn, "rA" for -rA3.
func shortOptions(arg string) string {
	if len(arg) < 2 || arg[0] != '-' {
		return ""
	}
	n := 1
	for n < len(arg) && (onlyLetters(arg[n:n+1]) || digits(arg[n:n+1])) {
		n++
	}
	return arg[1:n]
}

func onlyLetters(s string) bool {
	for i := 0; i < len(s); i++ {
		if !(s[i] >= 'a' && s[i] <= 'z' || s[i] >= 'A' && s[i] <= 'Z') {
			return false
		}
	}
	return true
}

// isName reports whether s can be the name of a shell variable.
func isName(s string) bool {
	if s == "" || s[0] >= '0' && s[0] <= '9' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c == '_' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z') {
			return false
		}
	}
	return true
}

// assignment reads a word of the form NAME=value.
func assignment(word string) (name, value string, ok bool) {
	i := strings.IndexByte(word, '=')
	if i <= 0 || !isName(word[:i]) {
		return "", "", false
	}
	return word[:i], word[i+1:], true
}

// places are the names of what stands behind a command line that a shell is
// given: sh -c '... "$1"' _ ~
const places = "@*0123456789"

// substitute writes the values of the variables it knows into a word:
// $NAME and ${NAME}, and in the same way $1 and $@. What it does not know stays
// as written.
func substitute(word string, vars map[string]string) string {
	if !strings.Contains(word, "$") {
		return word
	}
	var b strings.Builder
	for i := 0; i < len(word); i++ {
		if word[i] != '$' || i+1 == len(word) {
			b.WriteByte(word[i])
			continue
		}
		rest := word[i+1:]
		name, used := "", 0
		if rest[0] == '{' {
			if end := strings.IndexByte(rest, '}'); end > 0 {
				name, used = rest[1:end], end+1
			}
		} else {
			n := 0
			for n < len(rest) && isName(rest[:n+1]) {
				n++
			}
			if n == 0 && strings.IndexByte(places, rest[0]) >= 0 {
				n = 1
			}
			name, used = rest[:n], n
		}
		if val, ok := vars[name]; ok && name != "" {
			b.WriteString(val)
			i += used
			continue
		}
		b.WriteByte('$')
	}
	return b.String()
}
