package hook

import (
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
// backslash is part of a path.
func escapeByte() byte {
	if backslashes {
		return '`'
	}
	return '\\'
}

// shellCommands splits a command line into its simple commands, each a
// list of words. Operators such as ; | && ( ) and line breaks end a simple
// command; redirections end a word.
func shellCommands(text string) [][]string {
	var out [][]string
	for _, cmd := range simpleCommands(text, 0) {
		out = append(out, cmd.words)
	}
	return out
}

// simple is one simple command.
type simple struct {
	words []string
	// written says of each word whether it follows a ">": the shell itself
	// writes to that file, whatever the program does.
	written []bool
	// quoted says of each word whether every wildcard in it is in quotes. The
	// shell leaves such a word as it is, and the program is given the text.
	quoted []bool
}

func (c *simple) add(word string, written, quoted bool) {
	c.words, c.written, c.quoted = append(c.words, word), append(c.written, written), append(c.quoted, quoted)
}

// maxGroups is how deep groups in parentheses inside a word are read.
const maxGroups = 8

func simpleCommands(text string, depth int) []simple {
	var (
		cmds   []simple
		cmd    simple
		word   strings.Builder
		open   bool // a word is being read, even if it is empty so far ("")
		target bool // the next word follows a ">"
		// Wildcards of the word that are in quotes, and that are not.
		quoted, bare bool
		// Here-documents whose text begins on the next line, with the number
		// of the command that each belongs to.
		docs []hereDoc
	)
	esc := escapeByte()
	endWord := func() {
		if open {
			cmd.add(word.String(), target, quoted && !bare)
			word.Reset()
			open, target, quoted, bare = false, false, false, false
		}
	}
	inQuotes := func(s string) {
		word.WriteString(s)
		quoted = quoted || hasMeta(s)
	}
	endCmd := func() {
		endWord()
		if len(cmd.words) > 0 {
			cmds = append(cmds, cmd)
			cmd = simple{}
		}
	}
	for i := 0; i < len(text); i++ {
		c := text[i]
		switch {
		case c == esc && i+1 < len(text):
			i++
			if text[i] != '\n' { // an escaped line break joins two lines
				inQuotes(text[i : i+1])
				open = true
			}
		case c == '\'':
			open = true
			end := strings.IndexByte(text[i+1:], '\'')
			if end < 0 {
				inQuotes(text[i+1:])
				i = len(text)
				break
			}
			inQuotes(text[i+1 : i+1+end])
			i += end + 1
		case c == '$' && i+1 < len(text) && text[i+1] == '\'' && !backslashes:
			// $'...': the escapes of C, which a shell undoes.
			open = true
			end := i + 2
			for end < len(text) && text[end] != '\'' {
				if text[end] == '\\' && end+1 < len(text) {
					end++
				}
				end++
			}
			inQuotes(ansiC(text[i+2 : min(end, len(text))]))
			i = end
		case c == '"':
			open = true
			for i++; i < len(text) && text[i] != '"'; i++ {
				if text[i] == esc && i+1 < len(text) && strings.IndexByte("\"\\$`\n", text[i+1]) >= 0 {
					i++
					if text[i] == '\n' {
						continue
					}
				}
				inQuotes(text[i : i+1])
			}
		case c == ' ' || c == '\t' || c == '\r':
			endWord()
		case c == '(' && i > 0 && text[i-1] == '$' && i+1 < len(text) && text[i+1] == '(':
			// $((2 * 3)): a sum. What stands in it is text, not a pattern.
			end := strings.Index(text[i:], "))")
			if end < 0 {
				end = len(text) - i
			}
			inQuotes(text[min(i+2, i+end) : i+end])
			i += end + 1
		case c == '<' && strings.HasPrefix(text[i:], "<<") && !strings.HasPrefix(text[i:], "<<<"):
			endWord()
			var doc hereDoc
			doc, i = hereDocAt(text, i+2)
			doc.of = len(cmds)
			docs = append(docs, doc)
		case c == '<' && strings.HasPrefix(text[i:], "<<<"):
			endWord()
			i += 2
		case c == '\n' && len(docs) > 0:
			endWord()
			for _, doc := range docs {
				var body string
				body, i = doc.read(text, i)
				if doc.of < len(cmds) {
					cmds[doc.of].add(body, false, true)
				} else {
					cmd.add(body, false, true)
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
			}
			if w := word.String(); w != "" && strings.IndexByte("@+?!", w[len(w)-1]) >= 0 {
				word.Reset()
				word.WriteString(w[:len(w)-1])
			}
			word.WriteByte('*')
			if depth < maxGroups {
				cmds = append(cmds, simpleCommands(inner, depth+1)...)
			}
			i = end - 1
		case c == '\n' || c == ';' || c == '|' || c == '&' || c == '(' || c == ')' || c == '`' && !backslashes:
			endCmd()
			// ">|FILE" and ">&FILE" write to a file as well.
			target = target && i > 0 && text[i-1] == '>' && (c == '|' || c == '&')
		case c == '<' || c == '>':
			endWord()
			target = c == '>'
		default:
			word.WriteByte(c)
			open = true
			bare = bare || c == '*' || c == '?' || c == '['
		}
	}
	endCmd()
	return cmds
}

// hereDoc is a text that a command line gives to a program: "<<EOF", and all
// lines up to one that says EOF.
type hereDoc struct {
	end  string
	tabs bool // "<<-": the lines may be indented with tabs
	of   int  // the command it belongs to
}

// hereDocAt reads the word after "<<" and returns the place of its last
// character.
func hereDocAt(text string, i int) (hereDoc, int) {
	var doc hereDoc
	if i < len(text) && text[i] == '-' {
		doc.tabs = true
		i++
	}
	for i < len(text) && (text[i] == ' ' || text[i] == '\t') {
		i++
	}
	var word strings.Builder
	for quote := byte(0); i < len(text) && text[i] != '\n'; i++ {
		c := text[i]
		if quote == 0 && strings.IndexByte(" \t;|&<>()", c) >= 0 {
			break
		}
		switch {
		case c == quote:
			quote = 0
		case quote == 0 && (c == '\'' || c == '"'):
			quote = c
		case c != '\\' || quote == '\'':
			word.WriteByte(c)
		}
	}
	doc.end = word.String()
	return doc, i - 1
}

// read returns the text of the document, which begins after the line end at i,
// and the place of the line end before what follows it.
func (d hereDoc) read(text string, i int) (body string, end int) {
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
			return text[start:at], at + stop
		}
		at += stop + 1
	}
	return text[min(start, len(text)):], len(text)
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
}

var walkers = map[string]walker{
	"find": {here: true}, "bfs": {here: true}, "tree": {here: true}, "du": {here: true}, "ncdu": {here: true},
	"fd": {here: true, patternFirst: true}, "fdfind": {here: true, patternFirst: true},
	"rg": {here: true, patternFirst: true}, "ag": {here: true, patternFirst: true},
	"ack": {here: true, patternFirst: true}, "ug": {here: true, patternFirst: true},
	"tar": {}, "zip": {letters: "r"}, "7z": {}, "rsync": {},
	"grep": {letters: "rR", here: true, patternFirst: true}, "egrep": {letters: "rR", here: true, patternFirst: true},
	"fgrep": {letters: "rR", here: true, patternFirst: true}, "zgrep": {letters: "rR", here: true, patternFirst: true},
	"ugrep": {letters: "rR", here: true, patternFirst: true},
	"ls":    {letters: "R", here: true}, "dir": {letters: "R", here: true},
	"cp": {letters: "rRa"}, "scp": {letters: "r"},
	// PowerShell and cmd.exe, which take -Recurse (or a short form of it) and /s.
	"get-childitem": {letters: "rR", here: true}, "gci": {letters: "rR", here: true},
	"findstr":   {letters: "\x00", here: true, patternFirst: true},
	"copy-item": {letters: "rR"}, "xcopy": {letters: "\x00"}, "robocopy": {letters: "\x00"},
}

// longRecursive are the long options that ask a program to go through a tree.
var longRecursive = map[string]bool{
	"--recursive": true, "--dereference-recursive": true, "--archive": true, "--directories=recurse": true,
	"-recurse": true, "/s": true, "/e": true,
}

// wrappers are programs and shell words that run the program named after
// them. The value lists their short options that take a value of their own.
var wrappers = map[string]string{
	"sudo": "ugpChDRTUrt", "doas": "uC", "env": "uCS", "time": "fo", "nice": "n", "nohup": "", "command": "",
	"exec": "a", "builtin": "", "xargs": "IinPLdEsa", "timeout": "sk", "stdbuf": "ioe", "ionice": "cnp",
	"chrt": "p", "setsid": "", "strace": "oepsa", "ltrace": "oepsa", "watch": "nd", "parallel": "j",
	"busybox": "", "unbuffer": "", "then": "", "do": "", "else": "", "elif": "", "if": "", "while": "", "until": "", "!": "", "{": "",
}

// program is the name a word would have as a program: without its folder,
// in lower case, without .exe.
func program(word string) string {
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
			default:
				return false, nil, false
			}
		}
	}
	w, ok := walkers[name]
	if !ok {
		return false, nil, false
	}
	walk = w.letters == ""
	explicitPattern := false
	for _, arg := range args {
		switch {
		case longRecursive[strings.ToLower(arg)]:
			walk = true
		case len(arg) > 1 && arg[0] == '-' && arg[1] != '-' && onlyLetters(arg[1:]) && strings.ContainsAny(arg[1:], w.letters):
			walk = true // -r, -R, -rn, and -a of cp
		}
		// The pattern given by an option: -e KEY, -rne KEY, --regexp=KEY.
		// "rg --files" lists names and takes no pattern at all.
		if strings.HasPrefix(arg, "--regexp") || strings.HasPrefix(arg, "--file=") || arg == "--file" || arg == "--files" ||
			len(arg) > 1 && arg[0] == '-' && arg[1] != '-' && onlyLetters(arg[1:]) && strings.IndexByte("ef", arg[len(arg)-1]) >= 0 {
			explicitPattern = true
		}
	}
	if !walk {
		return false, nil, false
	}
	skipPattern := w.patternFirst && !explicitPattern
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if name == "find" || name == "bfs" {
			// What follows the folders is a description of what to find.
			if len(arg) > 0 && (arg[0] == '-' || arg[0] == '(' || arg[0] == '!') {
				break
			}
		}
		// On Windows a short word that begins with a slash is a switch
		// ("dir /s"). A slash alone is none: it is the top folder.
		if arg == "" || backslashes && arg[0] == '/' && len(arg) > 1 && len(arg) <= 3 {
			continue
		}
		if arg[0] == '-' {
			// An option of a search program that takes a value of its
			// own: -e PATTERN, -A 3, -g GLOB, --include GLOB.
			if w.patternFirst && (len(arg) > 1 && arg[1] != '-' && onlyLetters(arg[1:]) && strings.IndexByte(valueLetters, arg[len(arg)-1]) >= 0 || valueOptions[arg]) {
				i++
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

// valueLetters are the short options of grep, rg and their like that are
// followed by a value in a word of its own; valueOptions the long ones.
const valueLetters = "efABCmdDgtTjM"

var valueOptions = map[string]bool{"--regexp": true, "--file": true, "--include": true, "--exclude": true,
	"--exclude-dir": true, "--glob": true, "--type": true, "--type-not": true, "--max-count": true,
	"--context": true, "--after-context": true, "--before-context": true, "--max-depth": true}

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

// substitute writes the values of the variables it knows into a word:
// $NAME and ${NAME}. What it does not know stays as written.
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
