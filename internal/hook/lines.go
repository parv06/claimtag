package hook

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
)

// A search that starts above a file with the logins of another program goes on,
// because claimtag hides the lines of that file in what the search prints: see
// shown.go. That works as long as each line says which file it is from. This
// file finds the command lines in which it does not:
//
//	grep -rh token ~/.cargo                    the search leaves the names out
//	grep -rn token ~/.cargo | cut -d: -f3-     another program takes them away
//	find ~/.cargo -type f | xargs cat          the files are opened one by one
//	cat $(find ~/.cargo -type f)
//	tar cz ~/.cargo                            all that is there goes along
//
// They are refused, and the answer says which form is let through.

// carriers take what they find in a folder somewhere else, unlike the programs
// that print it.
var carriers = set("cp", "scp", "rsync", "rclone", "aws", "gsutil", "docker", "podman", "kubectl", "tar", "bsdtar", "gtar", "7z", "7za", "7zz", "rar", "zip",
	"gzip", "zstd", "python", "python3", "copy-item", "xcopy", "robocopy", "diff", "colordiff")

// openers open the files whose names they are given, and what they print or make
// does not say which file it is from.
var openers = set("cat", "tac", "nl", "head", "tail", "less", "more", "bat", "batcat", "sed", "awk", "gawk", "mawk", "cut", "tr", "base64", "base32", "xxd", "od",
	"hexdump", "strings", "jq", "yq", "curl", "wget", "nc", "openssl", "gpg", "sh", "bash", "dash", "zsh", "ksh", "fish", "node", "perl", "ruby", "php", "tee", "dd",
	"sort", "uniq", "paste", "join", "cmp", "mv", "ln", "install", "split", "get-content", "gc", "type")

// grepper is what the options of a search program mean for what it prints.
type grepper struct {
	quiet    string // the letters for names or numbers alone
	nameless string // for lines without the name, or in a form that is not read
	headed   string // for the name above the lines
	values   string // that are followed by a value
}

var greppers = map[string]grepper{
	"grep": {"lLcq", "hzZ", "", grepValues}, "egrep": {"lLcq", "hzZ", "", grepValues}, "fgrep": {"lLcq", "hzZ", "", grepValues},
	"zgrep": {"lLcq", "hzZ", "", grepValues}, "rgrep": {"lLcq", "hzZ", "", grepValues}, "git": {"lLcq", "hz", "", grepValues},
	"ug": {"lLcq", "h0XW", "", grepValues}, "ugrep": {"lLcq", "h0XW", "", grepValues},
	"rg": {"lcq", "I0", "p", rgValues}, "ag": {"lLcg", "h0", "H", "ABCmGpW"}, "ack": {"lLcfg", "h", "", "ABCm"},
	"findstr": {}, "select-string": {}, "sls": {},
}

// output is what a search prints.
type output struct {
	lines    bool // lines, and not only names or numbers
	nameless bool // without the name of their file, or in a form that is not read
	headed   bool // the name stands above them
	named    bool // the name is there also when one file alone is searched
	parts    bool // not whole lines
}

// long says whether an option is one with a long name, or that name cut short.
// at is how many letters it takes to be sure.
func long(arg, name string, at int) bool {
	arg, _, _ = strings.Cut(arg, "=")
	return len(arg) >= at && strings.HasPrefix(name, arg)
}

// listing reads the options of a search. ok is false for any other program.
func listing(words []string) (out output, ok bool) {
	at := programAt(words)
	if at < 0 {
		return output{}, false
	}
	name, args := program(words[at]), words[at+1:]
	g, ok := greppers[name]
	if name == "git" {
		verb := slices.Index(args, "grep")
		if verb < 0 {
			return output{}, false
		}
		args = args[verb+1:]
	}
	if !ok {
		return output{}, false
	}
	out.lines = true
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		letters := shortOptions(arg)
		if first := strings.IndexAny(letters, g.values); first >= 0 {
			if first == len(arg)-2 {
				i++ // the next word is its value
			}
			out.parts = out.parts || name == "rg" && letters[first] == 'r' // --replace
			letters = letters[:first]
		} else if valueOptions[arg] {
			i++
		}
		lower := strings.ToLower(arg)
		powershell := name == "select-string" || name == "sls"
		switch {
		case strings.ContainsAny(letters, g.quiet) && g.quiet != "",
			strings.HasPrefix(arg, "--files"), long(arg, "--count", 5), arg == "--count-matches", long(arg, "--quiet", 5), long(arg, "--silent", 5),
			name == "findstr" && lower == "/m", powershell && lower == "-quiet":
			out.lines = false
		case strings.ContainsAny(letters, g.nameless) && g.nameless != "",
			long(arg, "--no-filename", 6), arg == "--nofilename", strings.HasPrefix(arg, "--nul"), arg == "--print0", arg == "--ackmate",
			arg == "--json", arg == "--csv", arg == "--xml", arg == "--cpp", strings.HasPrefix(arg, "--hex"), arg == "--with-hex",
			strings.HasPrefix(arg, "--format"), strings.HasPrefix(arg, "--output"), strings.HasPrefix(arg, "--field-"), strings.HasPrefix(arg, "--path-sep"),
			powershell && len(lower) > 2 && strings.HasPrefix("-raw", lower):
			out.nameless = true
		case strings.ContainsAny(letters, g.headed) && g.headed != "", arg == "--heading", arg == "--group", arg == "--pretty":
			out.headed = true
		}
		out.named = out.named || name != "ag" && strings.Contains(letters, "H") || long(arg, "--with-filename", 7)
		out.parts = out.parts || strings.Contains(letters, "o") || long(arg, "--only-matching", 4) || strings.HasPrefix(arg, "--replace")
	}
	return out, true
}

// passesOn says what a program does to the lines that it is given through a
// pipe: whether each stays whole, and whether they stay below their heading.
func passesOn(words []string) (whole, together bool) {
	at := programAt(words)
	if at < 0 {
		return true, true
	}
	args := words[at+1:]
	switch program(words[at]) {
	case "cat", "head", "less", "more", "wc", "nl", "tee", "measure-object", "out-null", "out-host", "out-string":
		return true, true
	case "tail":
		return !slices.ContainsFunc(args, func(arg string) bool {
			return strings.Contains(shortOptions(arg), "c") || strings.HasPrefix(arg, "--b")
		}), false
	case "sort", "uniq", "tac", "shuf", "sort-object", "get-unique":
		return true, false
	case "select-object", "select": // -First 10
		return !slices.ContainsFunc(args, func(arg string) bool {
			lower := strings.ToLower(arg)
			return !digits(arg) && lower != "-first" && lower != "-last" && lower != "-skip" && lower != "-unique"
		}), false
	case "cut": // -c1-200
		for _, arg := range args {
			if !strings.HasPrefix(arg, "-c1-") && !strings.HasPrefix(arg, "-b1-") && !strings.HasPrefix(arg, "-c-") && !strings.HasPrefix(arg, "-b-") {
				return false, false
			}
		}
		return len(args) > 0, len(args) > 0
	}
	if out, ok := listing(words); ok {
		return !out.lines || !out.parts, !out.lines
	}
	return false, false
}

// takesAlong says whether a program that goes through a folder makes something
// of what lies there that does not say which file it is from.
func takesAlong(words []string) bool {
	at := programAt(words)
	if at < 0 {
		return false
	}
	args := words[at+1:]
	switch name := program(words[at]); name {
	case "find", "bfs", "fd", "fdfind":
		return slices.ContainsFunc(args, runsProgram)
	case "diff", "colordiff":
		return !slices.ContainsFunc(args, func(arg string) bool { // which files differ, and no more
			return strings.Contains(shortOptions(arg), "q") || arg == "--brief"
		})
	default:
		out, _ := listing(words)
		return carriers[name] || out.lines && out.nameless
	}
}

func runsProgram(arg string) bool {
	return strings.HasPrefix(arg, "-exec") || strings.HasPrefix(arg, "-ok") || arg == "-x" || arg == "-X" || strings.HasPrefix(arg, "--exec")
}

// loginBelow returns a login that lies in the folder that a command goes
// through, unless the command is told to pass over files of that name.
func (p Policy) loginBelow(dir string, words []string) string {
	for _, login := range p.Logins {
		if under(login, dir) && !passesOver(words, login) {
			return login
		}
	}
	return ""
}

// passesOver says whether a search looks only at files with other names than a
// login has: find -name '*.md', grep --include='*.md'.
func passesOver(words []string, login string) bool {
	at := programAt(words)
	if at < 0 {
		return false
	}
	base := strings.ToLower(filepath.Base(login))
	fits := func(pattern string) bool { // in doubt it does
		return slices.ContainsFunc(braces(strings.ToLower(pattern)), func(one string) bool {
			ok, err := path.Match(goPattern(one[strings.LastIndexByte(one, '/')+1:]), base)
			return ok || err != nil || strings.ContainsAny(one, "{}$`")
		})
	}
	name, args := program(words[at]), words[at+1:]
	other := false
	switch name {
	case "find", "bfs":
	look:
		for i, arg := range args {
			switch lower := strings.ToLower(arg); {
			case runsProgram(arg): // it runs before what is asked behind it
				break look
			case lower == "-o", lower == "-or", lower == ",", lower == "!", lower == "-not", lower == `\!`:
				return false
			case lower == "-name" || lower == "-iname":
				other = other || i+1 < len(args) && !fits(args[i+1])
			}
		}
	case "grep", "egrep", "fgrep", "zgrep", "rgrep", "ug", "ugrep", "rg":
		some, one := false, false // one of several has to fit
		include := func(pattern string) {
			if !strings.HasPrefix(pattern, "!") {
				some, one = true, one || fits(pattern)
			}
		}
		for i := 0; i < len(args) && args[i] != "--"; i++ {
			arg, next := args[i], ""
			if i+1 < len(args) {
				next = args[i+1]
			}
			letters := shortOptions(arg)
			option, value, joined := strings.Cut(arg, "=")
			first := strings.IndexAny(letters, greppers[name].values)
			switch {
			case option == "--include" && name != "rg", (option == "--glob" || option == "--iglob") && name == "rg":
				if !joined {
					value = next
					i++
				}
				include(value)
			case name == "rg" && first >= 0 && letters[first] == 'g':
				if value = arg[first+2:]; value == "" {
					value = next
					i++
				}
				include(strings.TrimPrefix(value, "="))
			case first >= 0 && first == len(arg)-2, valueOptions[arg]:
				i++
			}
		}
		other = some && !one
	}
	if !other {
		return false
	}
	info, err := os.Stat(login)
	return err == nil && !info.IsDir() // what is in a folder has names of its own
}

// handling is what is found out about the commands of one line that open files by
// names that other commands give them, or change what others print.
type handling struct {
	login, folder string // a command goes through this folder, and the login is in it
	lines, headed bool   // it prints lines of files, below the names of those
	opens         bool   // a command opens files whose names are known when it runs
	changes       bool   // a command takes lines through a pipe and makes others of them
	sorts         bool   // or puts them in another order
}

// loses returns the login of which lines may be printed that nobody can tell
// from others.
func (h handling) loses() (login, folder string) {
	if h.opens || h.lines && (h.changes || h.headed && h.sorts) {
		return h.login, h.folder
	}
	return "", ""
}

// note looks at one command. A name that is known only when the line runs may be
// any name in its folder: cat ~/.cargo/$f
func (r *reader) note(cmd simple, words []string, origin []word, at string) (login string) {
	words, origin = withProgram(words, origin)
	if cmd.piped {
		whole, together := passesOn(words)
		r.line.changes, r.line.sorts = r.line.changes || !whole, r.line.sorts || !together
	}
	first := programAt(words)
	if first < 0 || len(r.p.Logins) == 0 {
		return ""
	}
	name := program(words[first])
	out, grep := listing(words)
	opens := openers[name] || carriers[name] || grep && out.lines && !out.named
	given := opens && namesFromInput(words)
	unknown := opens && cmd.cut || given
	if given {
		login = r.p.mayName("*", at)
	}
	for i, w := range words {
		varies := (origin[i].varies || origin[i].runs) && strings.ContainsAny(w, "$`")
		if i <= first || !varies && !(given && strings.Contains(w, "{}")) || !opens && !origin[i].given {
			continue
		}
		unknown = true
		if login == "" && len(w) <= maxWord && r.disk(at) {
			login = r.p.mayName(strings.ReplaceAll(w, "{}", "*"), at)
		}
	}
	r.line.opens = r.line.opens || unknown
	return login
}

// mayName returns a login that a word can name when its variables may hold any
// name.
func (p Policy) mayName(w, at string) string {
	for _, one := range braces(shorter(filled(w, "*"))) {
		abs := p.absolute(one, at)
		vol := filepath.VolumeName(abs)
		parts := splitPath(abs[len(vol):])
		n := 0
		for n < len(parts) && !hasMeta(parts[n]) {
			n++
		}
		dir := p.physical(vol + string(filepath.Separator) + strings.Join(parts[:n], string(filepath.Separator)))
		if prot := p.loginAt(dir, tidy(parts[n:]), reading{shell: true, hidden: true}); prot != "" {
			return prot
		}
	}
	return ""
}

// loginAt returns a login below dir that the rest of a pattern can name.
func (p Policy) loginAt(dir string, tail []string, how reading) string {
	for _, login := range p.Logins {
		if !under(login, dir) || how.home && p.logins.usual[login] && !how.code {
			continue
		}
		rel := splitPath(login[len(dir):])
		if how.canMatch(tail, rel) && !p.sweeps(dir, tail[:min(len(tail), len(rel))]) {
			return login
		}
	}
	return ""
}

// loop reads "for f in a b c": the variable, and the words as {a,b,c}, which is
// "" when they are not known.
func loop(words []string, cut bool) (name, list string, ok bool) {
	at := programAt(words)
	if at < 0 || words[at] != "for" || at+2 >= len(words) || words[at+2] != "in" || !isName(words[at+1]) {
		return "", "", false
	}
	all := words[at+3:]
	if cut || len(all) == 0 || len(all) > maxList || slices.ContainsFunc(all, unlisted) {
		return words[at+1], "", true
	}
	return words[at+1], anyOf(all), true
}

const maxList = 32 // words that a variable may stand for

func unlisted(w string) bool { return w == "" || strings.ContainsAny(w, ",{}$`") }

// anyOf writes words as {a,b,c}.
func anyOf(words []string) string {
	if len(words) == 1 {
		return words[0]
	}
	return "{" + strings.Join(words, ",") + "}"
}

// fromInput does the same for words that come from another command, or that stand
// behind a command line for a shell. It is "" when no path and no option is among
// them, and of a long list it takes only those.
func fromInput(words []string) string {
	var all, some []string
	for _, w := range words {
		if unlisted(w) {
			continue
		}
		if len(all) <= maxList && !slices.Contains(all, w) {
			all = append(all, w)
		}
		if (w[0] == '-' || pathLike(w)) && len(some) < maxList && !slices.Contains(some, w) {
			some = append(some, w)
		}
	}
	if len(some) == 0 {
		return ""
	}
	if len(all) <= maxList {
		return anyOf(all)
	}
	return anyOf(some)
}

// readInto returns the variables that "read" fills from its input.
func readInto(words []string) (names []string) {
	at := programAt(words)
	if at < 0 || words[at] != "read" {
		return nil
	}
	for _, w := range words[at+1:] {
		if isName(w) {
			names = append(names, w)
		}
	}
	if names == nil {
		return []string{"REPLY"}
	}
	return names
}

// onlyInput says whether a command is no more than the end of a loop or a group,
// with what is said there about its input and output: "done <<< ~".
func onlyInput(words []string, origin []word) bool {
	words, _ = ownWords(words, origin)
	return len(words) == 0 || len(words) == 1 && slices.Contains([]string{"done", "}", "fi", "esac"}, words[0])
}

// xargs says whether one of these words runs what follows with the words of its
// input, and which mark it puts them in the place of, if it does so.
func xargs(words []string) (runs bool, mark string) {
	for i, w := range words {
		if name := program(w); name == "parallel" {
			return true, "{}"
		} else if name != "xargs" && name != "gxargs" {
			continue
		}
		for i++; i < len(words) && strings.HasPrefix(words[i], "-"); i++ {
			switch w := words[i]; {
			case w == "-I" || w == "-J":
				if i++; i < len(words) {
					mark = words[i]
				}
			case strings.HasPrefix(w, "-I") || strings.HasPrefix(w, "-J"):
				mark = w[2:]
			case w == "-i" || w == "--replace":
				mark = "{}"
			case strings.HasPrefix(w, "-i"):
				mark = w[2:]
			case strings.HasPrefix(w, "--replace="):
				mark = strings.TrimPrefix(w, "--replace=")
			case len(w) == 2 && strings.IndexByte("nPLsEda", w[1]) >= 0:
				i++ // the option's value
			}
		}
		return true, mark
	}
	return false, ""
}

// forTheShell returns a command line that is the word at in a command, and the
// variables that a shell finds when it runs that line: what stands behind it, and
// what xargs adds to it or puts in the place of its mark.
func forTheShell(words []string, at int, typed []string) (text string, vars map[string]string) {
	text = words[at]
	behind := words[at+1:]
	if runs, mark := xargs(words[:at]); runs {
		behind = append(behind[:len(behind):len(behind)], typed...)
		if list := fromInput(typed); mark != "" && list != "" && strings.Contains(text, mark) {
			text, vars = strings.ReplaceAll(text, mark, "${"+theMark+"}"), map[string]string{theMark: list}
		}
	}
	if list := fromInput(behind); list != "" && strings.Contains(text, "$") {
		if vars == nil {
			vars = map[string]string{}
		}
		for _, name := range places {
			vars[string(name)] = list
		}
	}
	return text, vars
}

const theMark = "mark.of.xargs" // no variable has such a name

// loginReason tells the model why a command was stopped that may print or take
// along a login without saying so, and what to do instead.
func loginReason(from, login string) string {
	return fmt.Sprintf("claimtag: %s is on the protected list and lies below %s. This command may print what is in it, or take it along, without saying which file it is from. A plain search is fine (grep -rn TEXT %s, rg TEXT %s): claimtag then keeps the lines of that file out of the output. Leave out what drops or cuts the file names (grep -h, rg -I, --json, cut, sed, awk) and what opens or copies every file (xargs cat, -exec, cp -r), or name the folders you need. Do not try another way to read %s.", login, from, from, from, login)
}
