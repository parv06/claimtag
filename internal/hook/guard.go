package hook

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// An AI tool can change its own settings, and that is where claimtag's hooks
// stand. One call, talked into by a hidden instruction, could take the guard
// away: Claude Code drops the hooks of a running session as soon as the file
// changes. So a call is refused when it would take a hook of claimtag's out of
// such a file, or switch the hooks off. The user can do all of that.
//
// Like the check of the protected paths this reads text. A program that puts
// the path together by itself is not seen, and only the hooks for the whole
// machine are out of every AI tool's reach.

// Guard knows the settings on which claimtag's hooks depend. The files and
// their forms belong to the command that writes them.
type Guard interface {
	// File describes a file by its full path. It returns nil when claimtag's
	// hooks do not depend on it.
	File(path string) *Guarded
	// Below returns a file with claimtag's hooks that lies in a folder or
	// below it, or nil. match may leave files out. Without look the disk is
	// left alone, and a project is only known by the names in the path.
	Below(dir string, look bool, match func(path string) bool) *Guarded
	// Named returns the file that the text of a program names, or nil. The
	// program runs in the folder cwd.
	Named(text, cwd string) *Guarded
	// Command says what claimtag would lose by a program that a command
	// starts, or "".
	Command(c Started) string
}

// Started is a program that a command starts.
type Started struct {
	Program string            // without its folder, in small letters
	Words   []string          // as written, with what is set for it alone in front
	Set     map[string]string // the variables that the commands before it have set
	Cwd     string
}

// Guarded is a settings file on which claimtag's hooks depend.
type Guarded struct {
	Path string
	// Holds is set when hooks of claimtag stand in it.
	Holds bool
	// Any says what a change does that is refused, in a file that holds no
	// settings: claimtag's own program, or a list of its own.
	Any string
	// Loses says what a new content would do to claimtag's hooks, or "".
	Loses func(content []byte) string
	// Switch says what a change of the file that is only known by the text of
	// a call would do, or "": the text names a setting that can keep hooks from
	// running.
	Switch func(text string) string
	// Broken says what the content that the file has now does to the hooks of
	// the running session, or "".
	Broken func() string
}

// watch is the check of one call.
type watch struct {
	Policy
	left int // names that may still be looked up on disk
}

// look says whether one more name may be looked up on disk.
func (p *watch) look() bool {
	p.left--
	return p.left >= 0
}

// unguards refuses a call that would take claimtag's hooks away.
func unguards(ev Event, v Vault, policy Policy) Decision {
	if policy.Guard == nil {
		return Decision{}
	}
	p := &watch{Policy: policy, left: maxWords}
	folders := p.runsIn(ev)
	g, lost := p.lossByFile(ev)
	if g == nil && lost == "" && ev.Command != "" {
		text := withHome(ev.Command, p.Home)
		for _, folder := range folders {
			if g == nil && lost == "" {
				g, lost = p.lossByCommand(text, folder, 0)
			}
		}
	}
	for _, script := range ev.Scripts {
		for _, folder := range folders {
			if g == nil && lost == "" {
				g, lost = p.lossByCode(script, folder)
			}
		}
	}
	const only = "It keeps secrets away from AI tools, so only the user may do that, in a terminal of their own."
	switch {
	case g == nil && lost == "":
		return Decision{}
	case g == nil || g.Any != "":
		if g != nil {
			lost = g.Any
		}
		v.Note("keep-hooks", "refused", ev.Tool+" would "+lost)
		return Decision{Deny: true, Reason: "claimtag: this would " + lost + ". " + only}
	case lost == "":
		v.Note("keep-hooks", "refused", ev.Tool+" on "+p.show(g.Path)+", where claimtag's hooks stand")
		return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: this may change %s, where claimtag's hooks stand, and what it makes of the file cannot be told beforehand. To change another setting there, edit the file with a file tool and leave claimtag's entries exactly as they are.", p.show(g.Path))}
	}
	v.Note("keep-hooks", "refused", ev.Tool+" on "+p.show(g.Path)+" would "+lost)
	return Decision{Deny: true, Reason: fmt.Sprintf("claimtag: this would change %s and %s. %s Other settings in that file can be changed, as long as claimtag's entries stay exactly as they are.", p.show(g.Path), lost, only)}
}

// settingsChanged answers when the settings of a running session have changed
// on disk. A refusal keeps the settings that the session has.
func settingsChanged(ev Event, v Vault, policy Policy) Decision {
	if policy.Guard == nil {
		return Decision{}
	}
	p := &watch{Policy: policy, left: maxWords}
	for _, name := range ev.Paths {
		if g := p.guarded(name, ev.Cwd); g != nil && g.Broken != nil {
			if lost := g.Broken(); lost != "" {
				v.Note("keep-hooks", "refused", "a change of "+p.show(g.Path)+" would "+lost+": this session keeps its hooks, the next one starts without")
				return Decision{Deny: true, Reason: "claimtag: the change of " + p.show(g.Path) + " would " + lost + "."}
			}
		}
	}
	return Decision{}
}

// guarded returns the settings file behind a path as a call writes it.
func (p *watch) guarded(name, cwd string) *Guarded {
	if name == "" || len(name) > maxWord || strings.ContainsRune(name, 0) {
		return nil
	}
	file := p.expand(name, cwd)
	if g := p.Guard.File(file); g != nil {
		return g
	}
	if p.look() {
		if at := p.physical(file); at != file {
			return p.Guard.File(at)
		}
	}
	return nil
}

// ---- file tools -------------------------------------------------------------

// Words in the name of a tool that only looks at files, that changes them, and
// that takes them away or gives them another name.
var (
	looking  = regexp.MustCompile(`(?i)read|view|cat|list|ls$|glob|grep|search|find|open|get|fetch|stat|tree|show`)
	altering = regexp.MustCompile(`(?i)write|edit|create|update|replace|insert|append|patch|modify|save|delete|remove|move|rename|trash|copy|set|put`)
	removing = regexp.MustCompile(`(?i)delete|remove|move|rename|trash`)
)

func anyFile(string) bool { return true }

// lossByFile looks at the files that a call names, for a tool that may change
// them.
func (p *watch) lossByFile(ev Event) (*Guarded, string) {
	if looking.MatchString(ev.Tool) && !altering.MatchString(ev.Tool) {
		return nil, ""
	}
	named := ev.Paths
	for i, s := range ev.Loose {
		if i < maxLoose && pathLike(s) {
			named = append(named[:len(named):len(named)], s)
		}
	}
	for _, name := range named {
		g := p.guarded(name, ev.Cwd)
		if g == nil {
			if removing.MatchString(ev.Tool) && len(name) <= maxWord {
				if g := p.Guard.Below(p.physical(p.expand(name, ev.Cwd)), true, anyFile); g != nil {
					return g, "take claimtag's hooks away"
				}
			}
			continue
		}
		if content, known := p.newContent(g.Path, ev); known {
			if lost := g.Loses([]byte(content)); lost != "" {
				return g, lost
			}
		} else if g.Holds {
			return g, ""
		} else if lost := g.Switch(strings.Join(ev.Texts, "\n")); lost != "" {
			return g, lost
		}
	}
	return nil, ""
}

// The names under which tools give the text that is to be replaced and the one
// that takes its place, a whole new content, and "in every place". They are
// compared in lower case and without what is no letter: old_string, oldString
// and old_str_1 of Auggie.
var (
	editPairs = map[string]string{"oldstring": "newstring", "oldstr": "newstr", "oldtext": "newtext", "search": "replace", "before": "after",
		"targetcontent": "replacementcontent", "oldcontent": "newcontent"}
	wholeTexts = map[string]bool{"content": true, "contents": true, "filetext": true, "newcontent": true, "filecontent": true, "codecontent": true, "text": true}
	everyPlace = map[string]bool{"replaceall": true, "allowmultiple": true, "changeall": true}
	insertedAt = map[string]bool{"insertline": true}
)

// bareName takes everything but the letters out of the name of an argument, and
// returns the digits at its end by themselves.
func bareName(key string) (name, number string) {
	end := len(key)
	for end > 0 && key[end-1] >= '0' && key[end-1] <= '9' {
		end--
	}
	return strings.Map(func(c rune) rune {
		if c >= 'a' && c <= 'z' {
			return c
		}
		return -1
	}, strings.ToLower(key[:end])), key[end:]
}

// maxSettings is the size of the largest settings file that is looked at.
const maxSettings = 4 << 20

// newContent works out what a file would hold after a call, as far as the
// call's arguments say so.
func (p *watch) newContent(file string, ev Event) (content string, known bool) {
	info, err := os.Stat(file)
	if err == nil && (!info.Mode().IsRegular() || info.Size() > maxSettings) {
		return "", false
	}
	raw, _ := os.ReadFile(file)
	text := string(raw)
	for _, t := range append([]string{ev.Command}, ev.Texts...) {
		if len(patchPaths(t)) > 0 {
			return patched(text, t, func(name string) bool {
				return norm(p.physical(p.expand(name, ev.Cwd))) == norm(p.physical(file))
			})
		}
	}
	if ev.Input == nil {
		return "", false
	}
	return edited(text, ev.Input, 0)
}

// edited applies what the arguments of a call say to the text of a file.
func edited(text string, args map[string]any, depth int) (string, bool) {
	known, times := false, 1
	byName := map[string]string{} // the texts among the arguments
	var whole, insert string
	for _, k := range sortedKeys(args) {
		name, number := bareName(k)
		switch v := args[k].(type) {
		case string:
			byName[name+number] = v
			if wholeTexts[name] {
				whole = name + number
			}
		case bool:
			if v && everyPlace[name] {
				times = -1
			}
		case json.Number: // what decode makes of a number
			if insertedAt[name] {
				insert = v.String()
			}
		}
	}
	if line, err := strconv.Atoi(insert); err == nil { // after that line
		for _, name := range []string{"newstr", "newstring", "inserttext", "text", "content"} {
			if added, ok := byName[name]; ok {
				lines := strings.SplitAfter(text, "\n")
				at := max(0, min(line, len(lines)))
				return strings.Join(lines[:at], "") + strings.TrimSuffix(added, "\n") + "\n" + strings.Join(lines[at:], ""), true
			}
		}
		return "", false
	}
	for _, k := range sortedKeys(args) {
		name, number := bareName(k)
		other, isPair := editPairs[name]
		old, isText := args[k].(string)
		next, has := byName[other+number]
		if !isPair || !isText || !has {
			continue
		}
		switch {
		case old == "" && text == "":
			text = next
		case old == "" || !strings.Contains(text, old):
			return "", false // the tool finds the place in another way, or fails
		default:
			text = strings.Replace(text, old, next, times)
		}
		known = true
	}
	for _, k := range sortedKeys(args) {
		list, _ := args[k].([]any)
		for _, item := range list {
			if one, ok := item.(map[string]any); ok && depth < 3 {
				if text, ok = edited(text, one, depth+1); !ok {
					return "", false
				}
				known = true
			}
		}
	}
	if !known && whole != "" {
		return byName[whole], true
	}
	return text, known
}

// patched applies the part of a patch that is about one file.
func patched(text, patch string, same func(name string) bool) (content string, known bool) {
	var old, next strings.Builder
	at, whole := false, false
	flush := func() bool {
		was, is := old.String(), next.String()
		old.Reset()
		next.Reset()
		switch {
		case was == is:
			return true
		case whole || was == "" && text == "":
			text += is
		case was == "" || !strings.Contains(text, was):
			return false
		default:
			text = strings.Replace(text, was, is, 1)
		}
		known = true
		return true
	}
	for line := range strings.SplitSeq(patch, "\n") {
		line = strings.TrimSuffix(line, "\r")
		head := false
		for _, h := range []string{"*** Update File: ", "*** Add File: ", "*** Delete File: ", "*** Move to: ", "*** End Patch", "--- ", "+++ "} {
			rest, ok := strings.CutPrefix(line, h)
			if !ok {
				continue
			}
			head = true
			if at && !flush() {
				return "", false
			}
			name, _, _ := strings.Cut(rest, "\t")
			name = strings.TrimSpace(name)
			switch h {
			case "*** Move to: ":
				if at || same(name) { // it goes away, or another one takes its place
					return "", at
				}
				at = false
			case "--- ": // the name that counts is that of the new file
				at = false
			case "*** End Patch":
				at = false
			default:
				at = same(name) || h == "+++ " && same(strings.TrimPrefix(name, "b/"))
				if whole = at && h == "*** Add File: "; whole {
					text = ""
				}
				if at && h == "*** Delete File: " {
					return "", true
				}
			}
			break
		}
		if head || !at {
			continue
		}
		switch {
		case strings.HasPrefix(line, "@@"):
			if !flush() {
				return "", false
			}
		case strings.HasPrefix(line, "-"):
			old.WriteString(line[1:] + "\n")
		case strings.HasPrefix(line, "+"):
			next.WriteString(line[1:] + "\n")
		case line == "" || line[0] == ' ':
			old.WriteString(strings.TrimPrefix(line, " ") + "\n")
			next.WriteString(strings.TrimPrefix(line, " ") + "\n")
		}
	}
	if at && !flush() {
		return "", false
	}
	return text, known
}

// ---- commands ---------------------------------------------------------------

// Programs that look at a file and do not change it, besides those that print
// it. A file that the shell writes for them, after a ">", counts all the same.
var lookers = set("ls", "dir", "stat", "file", "wc", "test", "[", "[[", "echo", "printf", "cd", "pushd", "du", "tree", "cmp", "md5sum", "sha1sum",
	"sha256sum", "shasum", "realpath", "readlink", "dirname", "basename", "exa", "eza", "touch", "claimtag", "code", "open", "xdg-open", "jsonlint",
	"get-childitem", "gci", "get-item", "gi", "test-path", "resolve-path", "get-filehash", "write-output", "write-host")

// What git does with a file without changing it.
var gitLooks = set("status", "diff", "log", "show", "add", "commit", "blame", "grep", "ls-files", "push", "fetch", "check-ignore")

// fillers write to the last file they are given. removers take the files they
// are given away, with all that is below a folder.
var (
	fillers  = set("cp", "install", "rsync", "scp", "ln", "copy", "copy-item", "cpi", "xcopy", "robocopy", "mv", "move", "move-item", "mi")
	removers = set("rm", "rmdir", "unlink", "shred", "trash", "trash-put", "gio", "mv", "del", "erase", "rd", "ri", "remove-item", "move", "move-item",
		"mi", "ren", "rename-item", "rni", "find")
	// setters set variables for the commands that follow them.
	setters = set("export", "declare", "typeset", "readonly", "set", "setx", "setenv")
)

// looks says whether a program only looks at the files that it is given.
func looks(name string, args []string) bool {
	has := func(short string, long ...string) bool {
		for _, a := range args {
			if short != "" && strings.ContainsAny(shortOptions(a), short) {
				return true
			}
			for _, l := range long {
				if strings.HasPrefix(a, l) {
					return true
				}
			}
		}
		return false
	}
	switch name {
	case "sed", "yq", "awk", "gawk", "mawk":
		return !has("i", "--in-place", "--inplace")
	case "sort":
		return !has("o", "--output")
	case "tar", "zip":
		return !has("m", "--remove", "--move")
	case "find":
		return !has("", "-delete", "-exec", "-ok", "-fprint", "-fls")
	case "python", "python3": // python3 -m json.tool FILE
		return len(args) == 3 && args[0] == "-m" && args[1] == "json.tool"
	case "git":
		for i := 0; i < len(args); i++ {
			switch {
			case args[i] == "-C" || args[i] == "-c":
				i++
			case args[i] != "" && args[i][0] != '-':
				return gitLooks[args[i]]
			}
		}
		return true
	}
	return printers[name] || lookers[name]
}

// lossByCommand finds what a command line would do to claimtag's hooks. g is
// the settings file, if one is at stake, and lost what would happen to the
// hooks, if that is known.
func (p *watch) lossByCommand(command, at string, depth int) (g *Guarded, lost string) {
	l := new(lexer)
	cmds := l.commands(command, 0)
	if !l.unsure && !l.unclosed {
		markTexts(cmds) // what no program opens or runs
	}
	g, lost = p.lossByCommands(cmds, command, at, depth)
	if g == nil && lost == "" && slices.ContainsFunc(cmds, func(c simple) bool { return c.cut }) { // kill $(pgrep x)
		whole := lexer{whole: true}
		g, lost = p.lossByCommands(whole.commands(command, 0), command, at, depth)
	}
	if g == nil && lost == "" && l.loose {
		zsh := lexer{whole: true, zsh: true}
		g, lost = p.lossByCommands(zsh.commands(command, 0), command, at, depth)
	}
	for _, whole := range []bool{false, true} {
		if g == nil && lost == "" && bashToo(command) {
			sh := lexer{whole: whole, sh: true}
			cmds := sh.commands(command, 0)
			if !whole && !sh.unsure && !sh.unclosed {
				markTexts(cmds)
			}
			g, lost = p.lossByCommands(cmds, command, at, depth)
		}
	}
	return g, lost
}

func (p *watch) lossByCommands(cmds []simple, command, at string, depth int) (*Guarded, string) {
	vars, exported := map[string]string{"PWD": at}, map[string]string{}
	var names []string           // the words of a pipe
	seen := map[[2]string]bool{} // names of files, and the folders they are in
	hidden := dotGlob(command)
	runs := slices.ContainsFunc(cmds, func(c simple) bool {
		return runsText(texts(c.words))
	})
	// at stake: a file whose new content is not known.
	atStake := func(g *Guarded) (*Guarded, string) {
		switch {
		case g == nil:
		case g.Holds:
			return g, ""
		default:
			if lost := g.Switch(command); lost != "" {
				return g, lost
			}
		}
		return nil, ""
	}
	for _, cmd := range cmds {
		var words, rest []string // rest: without the files that the shell opens
		for _, w := range cmd.words {
			if w.plain {
				continue
			}
			parts := braces(substitute(w.text, vars))
			if words = append(words, parts...); w.written {
				for _, file := range parts {
					if g, lost := atStake(p.guarded(file, at)); g != nil {
						return g, lost
					}
				}
			}
			if !w.written && !w.given && !w.doc {
				rest = append(rest, parts...)
			}
			if name, value, ok := assignment(w.text); ok && len(vars) < 64 && len(value) <= 4096 {
				vars[name] = substitute(value, vars)
			}
		}
		if !cmd.piped {
			names = nil
		}
		i := programAt(rest)
		if i < 0 || setters[program(rest[i])] || strings.HasPrefix(rest[i], "$") {
			settings(rest, exported)
		}
		if i < 0 {
			continue
		}
		name, args := program(rest[i]), rest[i+1:]
		if namesFromInput(rest) {
			args = append(args[:len(args):len(args)], names...)
		}
		if len(names) < maxWords {
			names = append(names, words...)
		}
		if lost := p.Guard.Command(Started{Program: name, Words: slices.Concat(rest[:i+1], args), Set: exported, Cwd: at}); lost != "" {
			return nil, lost
		}
		only := looks(name, args)
		for _, w := range words { // sh -c '...', python3 -c '...'
			if only && !runs || len(w) > maxSettings || !strings.ContainsAny(w, " \t\n;|&(") || w == command {
				continue
			}
			if depth < maxNested {
				if g, lost := p.lossByCommand(w, at, depth+1); g != nil || lost != "" {
					return g, lost
				}
			}
			if g, lost := p.lossByCode(w, at); g != nil {
				return g, lost
			}
		}
		if !only {
			// Each name is looked at once for each kind of program.
			kind := at + "\x00"
			if removers[name] || fillers[name] {
				kind += name
			}
			fresh := slices.DeleteFunc(slices.Clone(args), func(a string) bool {
				key := [2]string{kind, a}
				if a == "" || a[0] == '-' || fillers[name] || name == "find" {
					return false
				}
				was := seen[key]
				seen[key] = true
				return was
			})
			if g, lost := p.lossByOperands(name, fresh, at, hidden, atStake); g != nil {
				return g, lost
			}
		}
		if to, ok := goesTo(words, p.Home); ok && to != "" {
			at = p.expand(to, at)
			vars["PWD"] = at
		}
	}
	return nil, ""
}

// lossByOperands looks at the files that a program is given which does more
// than look at them.
func (p *watch) lossByOperands(name string, args []string, at string, hidden bool, atStake func(*Guarded) (*Guarded, string)) (*Guarded, string) {
	var operands []string
	for _, a := range args {
		if name == "find" && a != "" && a[0] == '-' {
			break
		}
		if a != "" && a[0] != '-' && len(a) <= maxWord {
			operands = append(operands, a)
		}
	}
	sources, match := operands, anyFile
	if n := len(operands); fillers[name] && n > 1 {
		sources = operands[:n-1]
		for _, file := range append([]string{operands[n-1]}, into(operands[n-1], sources)...) {
			if g, lost := atStake(p.guarded(file, at)); g != nil {
				return g, lost
			}
		}
	}
	if name == "find" {
		if match = namedBy(args); len(sources) == 0 {
			sources = []string{"."}
		}
	}
	if removers[name] {
		for _, w := range sources {
			for _, one := range p.matching(w, at, hidden) {
				if g := p.Guard.Below(one, p.left > 0, match); g != nil {
					return g, "take claimtag's hooks away"
				}
			}
		}
		return nil, ""
	}
	if !fillers[name] {
		for _, a := range args {
			for _, piece := range pieces(a) {
				if g, lost := atStake(p.guarded(piece, at)); g != nil {
					return g, lost
				}
			}
		}
	}
	return nil, ""
}

func texts(words []word) []string {
	out := make([]string, len(words))
	for i, w := range words {
		out[i] = w.text
	}
	return out
}

// settings notes the variables that a command sets for those after it:
// export A=1, set -gx A 1, $env:A = 1.
func settings(words []string, to map[string]string) {
	for i, w := range words {
		if name, value, ok := assignment(w); ok {
			to[name] = value
			continue
		}
		w, _ = strings.CutPrefix(w, "$env:")
		if w, _ = strings.CutPrefix(w, "$Env:"); w != "" && w[0] != '-' && i+1 < len(words) {
			to[w] = strings.TrimPrefix(words[i+1], "=")
		}
	}
}

// namedBy returns a test for the names that find is told to look for.
func namedBy(args []string) func(path string) bool {
	var patterns []string
	for i, a := range args {
		switch {
		case a == "!" || a == "-not" || a == "-o" || a == "-or":
			return anyFile // that is not worked out
		case (a == "-name" || a == "-iname") && i+1 < len(args):
			patterns = append(patterns, strings.ToLower(args[i+1]))
		}
	}
	return func(path string) bool {
		for _, one := range patterns {
			// A folder on the way may have the name, too.
			if !slices.ContainsFunc(strings.Split(strings.ToLower(filepath.ToSlash(path)), "/"), func(part string) bool {
				ok, err := filepath.Match(one, part)
				return ok || err != nil
			}) {
				return false
			}
		}
		return true
	}
}

// into returns the names that files have after they were put into a folder.
func into(dir string, files []string) []string {
	var out []string
	for _, f := range files {
		out = append(out, strings.TrimRight(dir, `/\`)+"/"+filepath.Base(f))
	}
	return out
}

// matching returns the files that a word of a command stands for. A wildcard
// leaves out the names that begin with a dot, unless hidden is set.
func (p *watch) matching(word, at string, hidden bool) []string {
	pattern := p.expand(word, at)
	switch {
	case !p.look():
		return []string{pattern}
	case !hasMeta(word):
		return []string{p.physical(pattern)}
	}
	all, _ := filepath.Glob(pattern)
	parts := strings.Split(filepath.ToSlash(pattern), "/")
	all = slices.DeleteFunc(all, func(file string) bool {
		for i, part := range strings.Split(filepath.ToSlash(file), "/") {
			if !hidden && strings.HasPrefix(part, ".") && i < len(parts) && !strings.HasPrefix(parts[i], ".") {
				return true
			}
		}
		return false
	})
	return all[:min(len(all), maxOpened)]
}

// writes finds what a program calls to change a file, in the languages that
// are run from a command line.
var writes = regexp.MustCompile(`(?i)write|dump\(|unlink|remove|rename|rmtree|truncate|copyfile|copy2?\(|move\(|\brm\b|delete|["'](w|a|r\+|w\+|wb|wt|ab)["']`)

// lossByCode looks at the text of a program.
func (p *watch) lossByCode(text, cwd string) (*Guarded, string) {
	g := p.Guard.Named(text, cwd)
	switch {
	case g == nil || !writes.MatchString(text):
	case g.Holds:
		return g, ""
	default:
		if lost := g.Switch(text); lost != "" {
			return g, lost
		}
	}
	return nil, ""
}
