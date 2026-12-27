package hook

import "strings"

// Some words of a command are texts that no program takes for the name of a
// file: the message of a commit, what grep looks for, what echo prints. A
// protected name in such a text opens nothing. They are not compared with the
// protected list, because a guard that refuses
//
//	git commit -m "docs: say what ~/.ssh/config is for"
//
// is one that people switch off.
//
// Each way out of the check is one that could be used to get past it. So a word
// counts as a text only where that is known for certain: the program, all its
// options and the way its words are quoted are ones that are listed here.
// Everything else is compared as before.

// role is what becomes of a word that a program is given.
type role int

const (
	named role = iota // it may be the name of a file, or a program
	kept              // it is kept as it is, like the message of a commit
	shown             // it comes out again, or decides what comes out
)

// markTexts marks the texts in the commands of one line, and returns the line
// without them if there were any.
//
// A text that comes out again can be a name for another command (echo
// ~/.ssh/id | xargs cat), or be run by it. So it counts as a text only when no
// command of the line runs what it reads or opens a file whose name was worked
// out. For a text that is kept, that has to hold for the commands after it.
func markTexts(cmds []simple) (rest string, some bool) {
	roles, noisy := make([][]role, len(cmds)), -1 // the last command that is not quiet
	calm, plain := true, true
	for i, cmd := range cmds {
		var quiet bool
		if roles[i], quiet = cmd.roles(); !quiet || cmd.cut {
			calm, noisy = false, i
		}
		plain = plain && (len(cmd.words) == 0 || !control[cmd.words[0].text])
	}
	var b strings.Builder
	for i, cmd := range cmds {
		for n, w := range cmd.words {
			r := roles[i][n]
			if !plain && (w.doc || strings.Contains(w.text, "<<")) {
				// Where a "fi" or "done" is out of place, a shell that somebody
				// types into runs the text of a here-document. Whether they are in
				// place is not looked into.
				r = named
			}
			if r == kept && noisy <= i || r == shown && calm {
				cmd.words[n].plain, some = true, true
			} else {
				b.WriteString(w.text + " ")
			}
		}
		b.WriteByte('\n')
	}
	return b.String(), some
}

var (
	keywords = set("if", "then", "else", "elif", "do", "while", "until", "!", "{", "time")
	control  = set("if", "then", "else", "elif", "fi", "for", "foreach", "select", "while", "until", "repeat", "do", "done", "end", "case", "esac", "in",
		"function", "coproc", "nocorrect", "{", "}", "[[", "]]", "declare", "export", "float", "integer", "local", "readonly", "typeset")
	prints = set("echo", "printf", "write-output", "write-host")
	// These read no file.
	opensNothing = set("true", "false", ":", "test", "[", "[[", "pwd", "date", "sleep", "cd", "pushd", "popd", "mkdir", "rmdir", "touch", "chmod", "tee",
		"basename", "dirname", "exit", "wait", "clear", "for", "done", "fi", "}")
	// These read the files that are named in their words, and no others.
	opensNamed = set("cat", "head", "tail", "wc", "sort", "uniq", "cut", "tr", "nl", "ls", "stat", "diff", "cmp", "column", "fold", "rm", "cp", "mv")
	grepLike   = set("grep", "egrep", "fgrep", "zgrep", "rg")
	// These are given names by a pipe in PowerShell.
	takesNames = set("cat", "ls", "cp", "mv", "rm", "diff", "cd", "pushd", "mkdir")

	// What git does with these runs no text and opens no file by a name that
	// it reads somewhere.
	gitCalm = set("commit", "tag", "merge", "notes", "stash", "add", "push", "pull", "fetch", "status", "log", "shortlog", "show", "diff", "grep",
		"branch", "checkout", "switch", "restore", "reset", "rm", "mv", "init", "rev-parse", "remote", "describe", "ls-files", "cherry-pick", "revert")
	gitMessages = set("commit", "tag", "merge", "notes", "stash")
	gitSearches = set("log", "show", "diff")

	// gh and glab.
	forgeThings = set("pr", "mr", "issue", "release", "run", "label", "search")
	forgeVerbs  = set("create", "new", "edit", "update", "comment", "note", "review", "merge", "close", "reopen")
	forgeTexts  = set("-t", "--title", "-b", "--body", "-n", "--notes", "-m", "--message", "--subject", "--description", "--comment")
	forgeFiles  = set("-F", "--body-file", "--notes-file")
	forgeFlags  = set("-d", "--draft", "-f", "--fill", "-w", "--web", "-p", "--prerelease", "--latest", "--generate-notes", "-s", "--squash",
		"-r", "--rebase", "--merge", "--auto", "--delete-branch", "-a", "--approve", "--request-changes", "-y", "--yes")

	// harmless are the long options that only change what a program looks for or
	// how it prints it. Programs take such a name cut short ("--files0=-" for
	// "--files0-from=-"), so a list of the others would have holes.
	harmless = set("--abbrev-commit", "--abbrev-ref", "--abort", "--after", "--after-context", "--all", "--allow-empty", "--almost-all", "--amend",
		"--annotate", "--author", "--before", "--before-context", "--branch", "--brief", "--bytes", "--cached", "--characters", "--chars", "--color",
		"--colour", "--context", "--count", "--date", "--decorate", "--delete", "--delimiter", "--dry-run", "--exclude", "--exclude-dir",
		"--extended-regexp", "--ff-only", "--fields", "--files-with-matches", "--files-without-match", "--first-parent", "--fixed-strings", "--follow",
		"--force", "--force-with-lease", "--format", "--glob", "--graph", "--grep", "--hard", "--heading", "--hidden", "--human-numeric-sort",
		"--human-readable", "--iglob", "--ignore-case", "--include", "--include-untracked", "--invert-match", "--line-number", "--line-regexp",
		"--lines", "--long", "--max-columns", "--max-count", "--max-depth", "--merges", "--message", "--mixed", "--multiline", "--name-only",
		"--name-status", "--no-color", "--no-edit", "--no-ff", "--no-filename", "--no-gpg-sign", "--no-heading", "--no-ignore", "--no-line-number",
		"--no-merges", "--no-messages", "--no-rebase", "--no-verify", "--null", "--number", "--numeric-sort", "--numstat", "--oneline",
		"--only-matching", "--parents", "--patch", "--pcre2", "--perl-regexp", "--porcelain", "--pretty", "--prune", "--quiet", "--rebase",
		"--recursive", "--regexp", "--reverse", "--set-upstream", "--short", "--shortstat", "--show-current", "--show-toplevel", "--side-by-side",
		"--signoff", "--silent", "--since", "--smart-case", "--soft", "--sort", "--source", "--squash", "--staged", "--stat", "--tags", "--text",
		"--track", "--trailer", "--type", "--type-not", "--unified", "--unique", "--until", "--untracked-files", "--verbose", "--version-sort",
		"--with-filename", "--word-diff", "--word-regexp", "--words", "--worktree")
)

func set(names ...string) map[string]bool {
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}

// use is one use of a program: the words that it is given, and what becomes of
// each. Redirections are not among them.
type use struct {
	args []word
	as   []*role
	docs []*role // the here-documents whose text is known
}

func (u use) from(n int) use {
	n = min(n, len(u.args))
	return use{u.args[n:], u.as[n:], u.docs}
}

// mark gives a word a role, unless a command in it is still to be run.
func (u use) mark(i int, r role) {
	if i < len(u.args) && !u.args[i].runs {
		*u.as[i] = r
	}
}

func (u use) markDocs(r role) {
	for _, doc := range u.docs {
		*doc = r
	}
}

// keep marks a message. AI tools write one of several lines as the output of a
// command: "$(cat <<'EOF' ... EOF)".
func (u use) keep(i int) {
	if u.mark(i, kept); i < len(u.args) && isDocument(u.args[i].text) {
		*u.as[i] = kept
	}
}

func isDocument(text string) bool {
	if _, value, ok := strings.Cut(text, "=$("); ok && strings.HasPrefix(text, "--") {
		text = "$(" + value
	}
	if !strings.HasPrefix(text, "$(") || !strings.HasSuffix(text, ")") {
		return false
	}
	l := lexer{comments: true}
	cmds := l.commands(text[2:len(text)-1], 0)
	if len(cmds) != 1 || cmds[0].cut || len(cmds[0].words) != 2 || l.unclosed {
		return false
	}
	program, doc := cmds[0].words[0], cmds[0].words[1]
	return program.text == "cat" && !program.written && !program.given && doc.doc && !doc.runs
}

// roles says what becomes of each word of a command, and whether the command is
// quiet: it runs no text, and opens no file but those that it names.
func (c simple) roles() (roles []role, quiet bool) {
	roles, quiet = make([]role, len(c.words)), true
	var u use
	for i, w := range c.words {
		switch {
		case w.doc && !w.runs:
			u.docs = append(u.docs, &roles[i])
		case !w.doc && !w.written && !w.given:
			u.args, u.as = append(u.args, w), append(u.as, &roles[i])
		}
	}
	for len(u.args) > 0 && keywords[u.args[0].text] {
		u = u.from(1)
	}
	for len(u.args) > 0 {
		if _, _, ok := assignment(u.args[0].text); !ok {
			break
		}
		u, quiet = u.from(1), false // it can name another echo (PATH), or a program that git starts
	}
	name, opens, writes := "", true, false
	if len(u.args) > 0 {
		name = strings.TrimSuffix(strings.ToLower(u.args[0].text), ".exe") // with its folder: ./echo is some other program
		u = u.from(1)
	}
	switch {
	case name == "": // a redirection alone
	case prints[name] || name[0] == '#': // a comment, or in zsh a program that does not exist
		opens = false
		for i := range u.args {
			u.mark(i, shown)
		}
	case opensNothing[name]:
		opens, writes = false, name == "tee"
		u.markDocs(shown)
	case opensNamed[name]:
		u.markDocs(shown)
		writes = name == "cp" || name == "mv"
		quiet = quiet && u.known()
	case grepLike[name]:
		quiet = u.patterns(name) && quiet
	case name == "git":
		quiet = u.git() && quiet
	case name == "gh" || name == "glab":
		quiet = u.forge() && quiet
	default:
		return roles, false
	}
	if backslashes && c.piped && takesNames[name] {
		quiet = false
	}
	for i, w := range c.words {
		if roles[i] == named && (w.runs || w.varies && !w.written && (opens || w.given) || (writes || w.written) && steers(w.text)) {
			quiet = false
		}
	}
	return roles, quiet
}

// steers reports whether a file says what git or a tool that git starts has to
// run. A text that is written to it is run by the next commit.
func steers(path string) bool {
	parts := splitPath(norm(path))
	for _, part := range parts {
		if part == ".git" || part == "hooks" || part == ".githooks" || part == ".husky" {
			return true
		}
	}
	if len(parts) == 0 {
		return false
	}
	name := parts[len(parts)-1]
	return name == "config" || name == "package.json" || strings.Contains(name, "lefthook") || strings.HasPrefix(name, ".pre-commit") ||
		strings.HasPrefix(name, ".git") && name != ".gitignore" && name != ".gitkeep"
}

// known reports whether every long option is a harmless one.
func (u use) known() bool {
	for _, w := range u.args {
		if w.text == "--" {
			break
		}
		if name, _, _ := strings.Cut(w.text, "="); strings.HasPrefix(name, "--") && !harmless[name] {
			return false
		}
	}
	return true
}

// option reads short options that are written together, as in -rne, up to the
// first that takes a value: the rest of the word or, if that is empty, the next
// one. ok is false when one of them is not known.
func option(w, plain, values string) (letter byte, value string, ok bool) {
	for i := 1; i < len(w); i++ {
		switch {
		case strings.IndexByte(values, w[i]) >= 0:
			return w[i], w[i+1:], true
		case strings.IndexByte(plain, w[i]) < 0 && !digits(w[i:i+1]):
			return 0, "", false
		}
	}
	return 0, "", true
}

// patterns marks what a search program looks for: its first operand, or what
// follows -e. When it is not certain which word that is, none is marked.
func (u use) patterns(program string) (quiet bool) {
	plain, values := "EFGHILPTUVWZabchilnopqrsuvwxyzR", grepValues
	if program == "rg" {
		plain, values = "FHILNPSUVabchilnopqsuvwxz.", rgValues
	}
	quiet = u.known()
	u.markDocs(shown)
	first := -1    // the first operand, which is the pattern
	given := false // unless an option gives one, also behind it: grep FILE -e PATTERN
	defer func() {
		if !given && first >= 0 {
			u.mark(first, shown)
		}
	}()
	for i := 0; i < len(u.args); i++ {
		w := u.args[i].text
		name, _, glued := strings.Cut(w, "=")
		switch {
		case w == "--":
			if first < 0 {
				first = i + 1
			}
			return quiet
		case name == "--regexp":
			if given = true; !glued {
				i++
			}
			u.mark(i, shown)
		case strings.HasPrefix(w, "--"):
			// GNU's grep takes the next word for the value of --context, BSD's
			// does not.
			value := valueOptions[name] && !glued
			doubt := value && name == "--context" && program != "rg"
			if given = given || !harmless[name] || doubt; value && !doubt {
				i++
			}
		case len(w) > 1 && w[0] == '-':
			letter, value, ok := option(w, plain, values)
			switch {
			case !ok:
				quiet, given = false, true
			case letter == 'e':
				if given = true; value == "" {
					i++
				}
				u.mark(i, shown)
			case letter == 'f':
				given = true
			case letter != 0 && value == "":
				i++
				given = given || program != "rg" && strings.IndexByte("ABCm", letter) >= 0 && i < len(u.args) && !digits(u.args[i].text)
			}
		case first < 0:
			first = i
		}
	}
	return quiet
}

// git marks the texts in the words of git.
func (u use) git() (quiet bool) {
	quiet = true
	for len(u.args) > 0 && strings.HasPrefix(u.args[0].text, "-") {
		switch u.args[0].text {
		case "-C":
			u = u.from(2)
		case "-c": // it can name a program that git starts
			u, quiet = u.from(2), false
		case "-P", "--no-pager":
			u = u.from(1)
		default:
			return false
		}
	}
	if len(u.args) == 0 {
		return false
	}
	sub := u.args[0].text
	u = u.from(1)
	switch {
	case sub == "grep":
		return u.patterns(sub) && quiet
	case gitMessages[sub]:
		u.gitMessage()
	case gitSearches[sub]:
		for i := 0; i < len(u.args) && u.args[i].text != "--"; i++ {
			w := u.args[i].text
			if name, _, glued := strings.Cut(w, "="); w == "-S" || w == "-G" || name == "--grep" && !glued {
				i++
				u.mark(i, shown)
			} else if name == "--grep" || strings.HasPrefix(w, "-S") || strings.HasPrefix(w, "-G") {
				u.mark(i, shown)
			}
		}
	}
	return quiet && gitCalm[sub] && u.known()
}

// gitMessage marks the message of a commit, a tag or a note.
func (u use) gitMessage() {
	for i := 0; i < len(u.args) && u.args[i].text != "--"; i++ {
		w := u.args[i].text
		name, value, glued := strings.Cut(w, "=")
		var letter byte
		switch {
		case name == "--message":
			letter = 'm'
		case name == "--file":
			letter = 'F'
		case len(w) > 1 && w[0] == '-' && w[1] != '-':
			letter, value, _ = option(w, "aefiknopqsuv", "mFCct")
			glued = value != ""
		}
		if letter == 0 {
			continue
		}
		if !glued {
			if i++; i < len(u.args) {
				value = u.args[i].text
			}
		}
		if letter == 'm' {
			u.keep(i)
		} else if letter == 'F' && value == "-" {
			u.markDocs(kept)
		}
	}
}

// forge marks the titles and texts that gh and glab are given.
func (u use) forge() (quiet bool) {
	if len(u.args) < 2 || !forgeThings[u.args[0].text] {
		return false
	}
	if !forgeVerbs[u.args[1].text] {
		return true
	}
	u = u.from(2)
	taken := false // the word before is an option that may take this one as its value
	for i := 0; i < len(u.args) && u.args[i].text != "--"; i++ {
		w := u.args[i].text
		name, value, glued := strings.Cut(w, "=")
		option := len(w) > 1 && w[0] == '-'
		glued = glued && strings.HasPrefix(w, "--")
		switch {
		case taken && option:
			taken = false
		case forgeTexts[name] && (glued || name == w):
			if !glued {
				i++
			}
			u.keep(i)
		case forgeFiles[name] && (glued || name == w):
			if !glued {
				if i++; i < len(u.args) {
					value = u.args[i].text
				}
			}
			if value == "-" {
				u.markDocs(kept)
			}
		default:
			taken = option && !glued && !forgeFlags[w]
		}
	}
	return true
}
