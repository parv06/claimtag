package hook

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"

	"claimtag/internal/detect"
)

// This file is about files that reach the model with no tool call, so that no
// hook sees their content: a file that a prompt names with "@", and the
// instruction files that a tool sends along with every request by itself.
// The prompt is the one place to stop them.

// Files says which files a tool puts into the conversation by itself. The
// names are those of the tool's own pages: docs/INTEGRATIONS.md lists them.
type Files struct {
	// Mentions is set for a tool that puts in the content of a file named
	// with "@" in a prompt.
	Mentions bool
	// Attached are files of which the tool says that they go with this prompt.
	Attached []string
	// Unmasked is set when no hook can change what a tool call returns. A
	// file with a secret in it is then not opened at all.
	Unmasked bool
	// Above are instruction files in the folder the tool works in and in the
	// folders above it, and Top files in that folder alone. A name that ends
	// in "/**.md" stands for every file with that ending below a folder.
	Above, Top []string
	// Rooted keeps Above within the repository.
	Rooted bool
	// Below is set for a tool that loads the Above files of a folder further
	// down as soon as it works on a file there.
	Below bool
	// Exact are instruction files with their full path.
	Exact []string
	// Hops is how far a file that such a file names with "@" is followed.
	Hops int
	// Linked is set for a tool that puts in a file named as @[label](path) in
	// such a file, and takes a plain @path for a reference.
	Linked bool
	// Commands are the folders with the texts behind "/name", relative to
	// the folders of Above or with their full path.
	Commands []string
	// Skills are the folders with skills, which a prompt calls with "$name".
	// The skill is named by its folder or by the first lines of its text.
	Skills []string
}

const (
	maxOwnFiles = 400     // instruction files looked at for one event
	maxOwnSize  = 4 << 20 // Claude Code skips a CLAUDE.md over 4 MiB
	maxUpward   = 40      // folders above the working folder
	maxInserted = 100     // files that one prompt puts into the conversation
	maxOpened   = 64      // files that one call opens
)

func newFileCheck(ev Event, v Vault, p Policy) *fileCheck {
	return &fileCheck{ev: ev, v: v, p: p, left: maxGuess, seen: map[string]bool{}}
}

// contents checks what a prompt would send besides its own text.
func contents(ev Event, v Vault, p Policy) Decision {
	r := newFileCheck(ev, v, p)
	stop := func(what, why string, d Decision) Decision {
		v.Note("block-prompt", "refused", what+" held "+batchLog(d))
		what = "this prompt"
		if ev.Compact {
			what = "the summary of the session"
		}
		d.Deny, d.Reason = true, "claimtag stopped "+what+", and nothing was sent: "+why
		return d
	}

	if s := ev.Session; s.Unmasked != nil {
		if tools, d := leftover(Event{Cwd: ev.Cwd, Calls: s.Unmasked()}, v, p); len(tools) > 0 {
			defer quiet(ev, d, v, p)
			return stop("output in this session that no hook could mask", fmt.Sprintf("%s stands in this session as it came, and it holds %s. Every request of this session would carry it. If the model has answered since then, it was sent: replace that secret where it was made. %s", whose(tools[0]), d.what(), s.Back), d)
		}
	}

	inserted := ev.Files.Attached
	if ev.Files.Mentions {
		for _, name := range mentions(ev.Prompt) {
			inserted = append(inserted, mentionedFile(p.absolute(name, ev.Cwd)))
		}
	}
	files := 0
	for _, file := range inserted {
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() {
			continue // a folder is put in as a list of names
		}
		if files++; files > maxInserted || r.left <= 0 {
			return stop("the files of the prompt were too many to be checked; the ones before", "it puts more files into the conversation than can be checked in time. Name fewer files at once.", Decision{})
		}
		if what, d := r.file(file); what != "" {
			advice := "Write the path without the @: the AI tool then reads the file with one of its tools, and what claimtag finds in it is masked."
			if ev.Files.Unmasked {
				advice = maskFirst
			}
			return stop("a file that goes with the prompt", fmt.Sprintf("it puts the file %s into the conversation as it is, and the file holds %s. %s", p.show(file), what, advice), d)
		}
	}

	for _, file := range append(r.command(commandName(ev.Prompt)), r.skills(ev.Prompt)...) {
		if what, d := r.file(file); what != "" {
			return stop("the text of a command or skill", fmt.Sprintf("the command puts the file %s into the conversation, and the file holds %s. %s", p.show(file), what, takeOut), d)
		}
	}
	for _, file := range r.own() {
		if what, d := r.file(file); what != "" {
			return stop("an instruction file", fmt.Sprintf("%s is an instruction file, which the AI tool sends along with every request, and it holds %s. %s Then start a new session, because the tool has read the file already.", p.show(file), what, takeOut), d)
		}
	}
	if r.left <= 0 {
		v.Note("block-prompt", "error", fmt.Sprintf("the instruction files are larger than %d MiB in all: not all of them were checked", maxGuess>>20))
	}
	return Decision{}
}

const (
	takeOut   = "Take it out of the file; if it is no secret, write " + detect.AllowWord + " on its line."
	maskFirst = "Put a mask in its place first: \"claimtag import\" does that for a .env file, \"claimtag add\" and \"claimtag mask-file\" for any other. If it is no secret, " + detect.AllowWord + " on its line says so."
)

// opened checks the files that a tool call brings into the conversation in a
// way that no later event can change: the instruction files that the tool
// loads for a folder further down, the text of a skill, and, where output
// cannot be masked, the files that the call opens.
func opened(ev Event, v Vault, p Policy) Decision {
	f := ev.Files
	if ev.Cwd == "" || !f.Unmasked && !f.Below && ev.Skill == "" {
		return Decision{}
	}
	r := newFileCheck(ev, v, p)
	stop := func(why string, d Decision) Decision {
		v.Note("deny-read", "refused", "a file that the call brings in held "+batchLog(d))
		d.Deny, d.Reason = true, "claimtag: "+why
		return d
	}
	for _, file := range r.command(ev.Skill) {
		if what, d := r.file(file); what != "" {
			return stop(fmt.Sprintf("this would put the file %s into the conversation, and the file holds %s. Ask the user to take it out; if it is no secret, %s on its line says so.", p.show(file), what, detect.AllowWord), d)
		}
	}
	var files []string
	for _, folder := range p.runsIn(ev) {
		files = append(files, printed(ev.Command, folder, p)...)
	}
	for _, name := range ev.Paths {
		files = append(files, p.absolute(name, ev.Cwd))
	}
	top := filepath.Clean(ev.Cwd)
	for _, at := range files[:min(len(files), maxOpened)] {
		if f.Unmasked && !changesFiles(ev.Tool) {
			if what, d := r.file(at); what != "" {
				return stop(fmt.Sprintf("%s holds %s, and what this call returns cannot be masked. Ask the user to put a mask in its place first: \"claimtag import\" does that for a .env file, \"claimtag add\" and \"claimtag mask-file\" for any other. If it is no secret, %s on its line says so. Do not try another way to read the file.", p.show(at), what, detect.AllowWord), d)
			}
		}
		if !f.Below {
			continue
		}
		for dir, n := filepath.Dir(at), 0; n < maxUpward && dir != top && under(dir, top); dir, n = filepath.Dir(dir), n+1 {
			for _, own := range f.Above {
				for _, file := range r.find(filepath.Join(dir, filepath.FromSlash(own))) {
					if file == at {
						continue // its content comes as the output of the call
					}
					if what, d := r.file(file); what != "" {
						return stop(fmt.Sprintf("with this call the tool would load the instruction file %s and send it along, and that file holds %s. Ask the user to take it out; if it is no secret, %s on its line says so.", p.show(file), what, detect.AllowWord), d)
					}
				}
			}
		}
	}
	return Decision{}
}

// changing are words in the name of a tool that writes to files.
var changing = regexp.MustCompile(`(?i)write|edit|create|replace|patch|delete|remove|move|rename|mkdir`)

func changesFiles(tool string) bool { return changing.MatchString(tool) }

// printers are the programs that print the files they are given.
var printers = map[string]bool{"cat": true, "tac": true, "nl": true, "head": true, "tail": true, "less": true, "more": true,
	"bat": true, "batcat": true, "sed": true, "awk": true, "gawk": true, "mawk": true, "grep": true, "egrep": true, "fgrep": true,
	"rg": true, "ag": true, "ack": true, "cut": true, "sort": true, "uniq": true, "paste": true, "column": true, "strings": true,
	"xxd": true, "od": true, "hexdump": true, "base64": true, "base32": true, "jq": true, "yq": true, "diff": true, "fold": true,
	"fmt": true, "rev": true, "pr": true, "zcat": true, "type": true, "get-content": true, "gc": true, "select-string": true,
	"sls": true, "findstr": true, "format-hex": true}

// printed returns the files that a command line prints, as far as its text
// names them.
func printed(command, cwd string, p Policy) []string { return printedIn(command, cwd, p, 0) }

func printedIn(command, at string, p Policy, depth int) []string {
	var out []string
	vars := map[string]string{"PWD": at}
	for _, cmd := range simpleCommands(command, 0) {
		var words []string
		for _, w := range cmd.words {
			if w.doc {
				continue // a text, and no name of a file
			}
			w := w.text
			words = append(words, braces(substitute(w, vars))...)
			if depth < maxNested && strings.ContainsAny(w, " \t\n;|&") { // sh -c '...'
				out = append(out, printedIn(w, at, p, depth+1)...)
			}
			if name, value, ok := assignment(w); ok && len(vars) < 64 && len(value) <= 4096 {
				vars[name] = value
			}
		}
		i := programAt(words)
		if i < 0 {
			continue
		}
		args := words[i+1:]
		switch name := program(words[i]); {
		case printers[name]:
			for _, w := range args {
				if w == "" || w[0] == '-' || len(w) > maxWord || len(out) >= maxOpened {
					continue
				}
				if file := p.absolute(w, at); hasMeta(w) {
					more, _ := filepath.Glob(file)
					out = append(out, more[:min(len(more), maxOpened)]...)
				} else {
					out = append(out, file)
				}
			}
		default:
			if to, ok := goesTo(words[i:], p.Home); ok && to != "" {
				if to = p.absolute(to, at); len(to) <= maxFolder {
					at = to
					vars["PWD"] = at
				}
			}
		}
	}
	return out
}

// commandName is the name in a prompt such as "/deploy staging", or "".
func commandName(prompt string) string {
	for _, line := range strings.SplitN(prompt, "\n", 64) {
		if name, ok := strings.CutPrefix(strings.TrimSpace(line), "/"); ok {
			name, _, _ = strings.Cut(name, " ")
			if name != "" && len(name) < 200 && !strings.ContainsAny(name, `/\`) {
				return name
			}
		}
	}
	return ""
}

// fileCheck reads files for one event.
type fileCheck struct {
	ev    Event
	v     Vault
	p     Policy
	left  int
	seen  map[string]bool
	files int
}

// each calls f for the folder the tool works in and those above it.
func (r *fileCheck) each(f func(dir string)) {
	if r.ev.Cwd == "" {
		return
	}
	dirs := []string{filepath.Clean(r.ev.Cwd)}
	for n := 0; n < maxUpward; n++ {
		last := dirs[len(dirs)-1]
		if r.ev.Files.Rooted {
			if _, err := os.Lstat(filepath.Join(last, ".git")); err == nil {
				break
			}
		}
		up := filepath.Dir(last)
		if isRoot(last) || isRoot(up) { // no tool looks in the top folder of the disk
			if r.ev.Files.Rooted {
				dirs = dirs[:1] // no repository: only the folder itself
			}
			break
		}
		dirs = append(dirs, up)
	}
	for _, dir := range dirs {
		f(dir)
	}
}

// own lists the instruction files that are there, with the files they name.
func (r *fileCheck) own() []string {
	f := r.ev.Files
	var out []string
	add := func(name string) {
		for _, file := range r.find(name) {
			out = append(append(out, file), r.imports(file, filepath.Dir(file), f.Hops)...)
		}
	}
	for _, name := range f.Exact {
		add(name)
	}
	if r.ev.Cwd != "" {
		for _, name := range f.Top {
			add(filepath.Join(r.ev.Cwd, filepath.FromSlash(name)))
		}
	}
	r.each(func(dir string) {
		for _, name := range f.Above {
			add(filepath.Join(dir, filepath.FromSlash(name)))
		}
	})
	return out
}

// command returns the files behind a slash command or a skill.
func (r *fileCheck) command(name string) []string {
	if name == "" || strings.Contains(name, "..") {
		return nil
	}
	var out []string
	look := func(folder string) {
		parts := strings.Split(name, ":") // a name in a folder of its own: /front:build
		for _, file := range []string{filepath.Join(append([]string{folder}, parts...)...) + ".md",
			filepath.Join(folder, parts[len(parts)-1]+".md"), filepath.Join(folder, name, "SKILL.md")} {
			for _, found := range r.find(file) {
				out = append(append(out, found), r.imports(found, r.ev.Cwd, 1)...)
			}
		}
	}
	for _, folder := range r.ev.Files.Commands {
		if filepath.IsAbs(folder) {
			look(folder)
			continue
		}
		r.each(func(dir string) { look(filepath.Join(dir, filepath.FromSlash(folder))) })
	}
	return out
}

var (
	skillCall = regexp.MustCompile(`\$([A-Za-z0-9][\w:.-]*)`)
	skillName = regexp.MustCompile(`(?m)^name[ \t]*:[ \t]*["']?([^"'\r\n]*?)["']?[ \t]*\r?$`)
)

// skills returns the texts of the skills that a prompt calls with "$name".
func (r *fileCheck) skills(prompt string) []string {
	if len(r.ev.Files.Skills) == 0 {
		return nil
	}
	called := map[string]bool{}
	for _, m := range skillCall.FindAllStringSubmatch(prompt, maxInserted) {
		called[strings.TrimRight(m[1], ".:-")] = true
	}
	if len(called) == 0 {
		return nil
	}
	var out []string
	look := func(folder string) {
		for _, pattern := range []string{"*", "*/*"} { // a folder of folders, such as .system
			files, _ := filepath.Glob(filepath.Join(folder, filepath.FromSlash(pattern), "SKILL.md"))
			for _, file := range files[:min(len(files), 10*maxOwnFiles)] {
				named := called[filepath.Base(filepath.Dir(file))]
				if !named {
					if m := skillName.FindSubmatch(readFile(file, 4096)); m != nil {
						name := string(m[1])
						_, short, _ := strings.Cut(name, ":")
						named = called[name] || called[short]
					}
				}
				if named {
					out = append(out, r.find(file)...)
				}
			}
		}
	}
	for _, folder := range r.ev.Files.Skills {
		if filepath.IsAbs(folder) {
			look(folder)
			continue
		}
		r.each(func(dir string) { look(filepath.Join(dir, filepath.FromSlash(folder))) })
	}
	return out
}

// find returns the regular files that a name stands for, each once.
func (r *fileCheck) find(name string) []string {
	var out []string
	take := func(file string) {
		if info, err := os.Stat(file); err != nil || !info.Mode().IsRegular() || r.seen[file] || r.files >= maxOwnFiles {
			return
		}
		r.seen[file] = true
		r.files++
		out = append(out, file)
	}
	dir, last := filepath.Split(name)
	ending, all := strings.CutPrefix(last, "**")
	if !all {
		take(name)
		return out
	}
	looked := 0
	filepath.WalkDir(dir, func(file string, d fs.DirEntry, err error) error {
		if looked++; looked > 10*maxOwnFiles {
			return filepath.SkipAll
		}
		if err == nil && !d.IsDir() && strings.HasSuffix(file, ending) {
			take(file)
		}
		return nil
	})
	return out
}

// inCode are the parts of a Markdown text in which "@" imports nothing.
var inCode = regexp.MustCompile("(?s)```.*?(?:```|$)|`[^`\n]*`")

// imports returns the files that an instruction file names with "@", read from
// the folder dir, and those that these name.
func (r *fileCheck) imports(file, dir string, hops int) []string {
	if hops <= 0 {
		return nil
	}
	var out []string
	named := mentions
	if r.ev.Files.Linked {
		named = linksIn
	}
	for i, name := range named(inCode.ReplaceAllString(string(readFile(file, maxOwnSize)), " ")) {
		if i == maxInserted {
			break
		}
		for _, next := range r.find(r.p.absolute(name, dir)) {
			out = append(append(out, next), r.imports(next, filepath.Dir(next), hops-1)...)
		}
	}
	return out
}

func readFile(name string, limit int) []byte {
	info, err := os.Stat(name)
	if err != nil || !info.Mode().IsRegular() {
		return nil // a pipe would keep the hook waiting
	}
	f, err := os.Open(name)
	if err != nil {
		return nil
	}
	defer f.Close()
	raw, _ := io.ReadAll(io.LimitReader(f, int64(limit)))
	return raw
}

// file reads a file and says what secrets it holds, or "".
func (r *fileCheck) file(name string) (what string, d Decision) {
	raw := readFile(name, min(r.left, maxGuess))
	if len(raw) == 0 {
		return "", d
	}
	return r.text(raw, name)
}

// text says what secrets a text holds that comes from the file name, or "". A
// text that comes from no file has no name.
func (r *fileCheck) text(raw []byte, name string) (what string, d Decision) {
	r.left -= len(raw)
	text, found, err := r.v.Mask(string(raw))
	if err != nil {
		text = string(raw)
	}
	d.Found = found
	var places []string
	if !r.p.KnownOnly && !setAside(Event{Cwd: r.ev.Cwd}, name) && bytes.IndexByte(raw[:min(len(raw), 8192)], 0) < 0 {
		allowed := detect.Allowed([]byte(text))
		more := 0
		for _, f := range detect.Search([]byte(text), detect.Options{Name: name, Depth: detect.DefaultDepth, Is: detect.Whole, Personal: r.p.Personal}) {
			if f.Sure < detect.Likely || allowed(f) || r.v.IsMask(text[f.Start:f.End]) {
				continue
			}
			d.Hidden = append(d.Hidden, detect.Hidden{Name: f.Name})
			if len(places) < 3 {
				places = append(places, fmt.Sprintf("%s in line %d", f.Name, f.Line))
			} else {
				more++
			}
		}
		if more > 0 {
			places = append(places, fmt.Sprintf("and %d more", more))
		}
	}
	var parts []string
	if len(found) > 0 {
		parts = append(parts, "the original of "+names(found))
	}
	if len(places) > 0 {
		parts = append(parts, "what looks like a secret and is not in the vault ("+strings.Join(places, ", ")+")")
	}
	return strings.Join(parts, ", and "), d
}

// lineRef is what an editor puts behind the path of a file to name lines of it.
var lineRef = regexp.MustCompile(`#L?[0-9]+(?:[-:]L?[0-9]+)?$`)

func mentionedFile(name string) string {
	if _, err := os.Stat(name); err != nil {
		if at := lineRef.FindStringIndex(name); at != nil {
			return name[:at[0]]
		}
	}
	return name
}

// mentions returns the paths that a text names with "@", as they are written.
func mentions(text string) []string {
	var out []string
	for i := 0; i < len(text); i++ {
		if text[i] != '@' {
			continue
		}
		// "@" starts a mention at the start of the text or after a space or
		// an opening mark; "name@host" is not one.
		if i > 0 && !strings.ContainsRune(" \t\r\n([{<\"'`,;:", rune(text[i-1])) {
			continue
		}
		rest := text[i+1:]
		var name string
		if strings.HasPrefix(rest, "\"") {
			end := strings.IndexByte(rest[1:], '"')
			if end < 0 {
				continue
			}
			name = rest[1 : 1+end]
		} else {
			end := 0
			for end < len(rest) && !strings.ContainsRune(" \t\r\n", rune(rest[end])) {
				if rest[end] == '\\' && !backslashes && end+1 < len(rest) && rest[end+1] == ' ' {
					end++ // a space that belongs to the name: My\ Documents
				}
				end++
			}
			// What follows a path in a sentence is not part of it.
			name = strings.TrimRight(rest[:end], ".,;:!?)]}>\"'`")
			if !backslashes {
				name = strings.ReplaceAll(name, `\ `, " ")
			}
		}
		if name != "" {
			out = append(out, name)
		}
	}
	return out
}

// The files of each tool, from its own pages (read on 27 December 2026).
// home is the home folder of the owner, and get reads the environment that
// the tool passed to the hook.

func claudeFiles(home, transcript string, get func(string) string) Files {
	f := Files{Below: true, Hops: 4,
		Above:    []string{"CLAUDE.md", ".claude/CLAUDE.md", "CLAUDE.local.md", "AGENTS.md", ".claude/AGENTS.md", ".claude/rules/**.md"},
		Exact:    []string{filepath.Join(ClaudeManagedDir(), "CLAUDE.md")},
		Commands: []string{".claude/commands", ".claude/skills"}}
	if config := claudeConfig(home, get); config != "" {
		f.Exact = append(f.Exact, filepath.Join(config, "CLAUDE.md"), filepath.Join(config, "rules", "**.md"))
		f.Commands = append(f.Commands, filepath.Join(config, "commands"), filepath.Join(config, "skills"))
	}
	if transcript != "" {
		// The notes that Claude Code keeps for the project lie beside the
		// transcript of the session.
		f.Exact = append(f.Exact, filepath.Join(filepath.Dir(transcript), "memory", "MEMORY.md"))
	}
	return f
}

func claudeConfig(home string, get func(string) string) string {
	if config := get("CLAUDE_CONFIG_DIR"); config != "" || home == "" {
		return config
	}
	return filepath.Join(home, ".claude")
}

// claudeMentions reports whether Claude Code puts the content of a file named
// with "@" into the conversation. With the switch NoFileMentions it puts in
// the path alone and then reads the file with its own tool, whose output is
// masked. A project's settings have no say in it, so the variable in the
// hook's environment proves nothing: the settings of the user and of the
// machine are looked at.
func claudeMentions(home string, get func(string) string) bool {
	settings, _ := filepath.Glob(filepath.Join(ClaudeManagedDir(), "managed-settings.d", "*.json"))
	settings = append(settings, filepath.Join(ClaudeManagedDir(), "managed-settings.json"))
	if config := claudeConfig(home, get); config != "" {
		settings = append(settings, filepath.Join(config, "settings.json"))
	}
	for _, name := range settings {
		var set struct {
			Env map[string]string `json:"env"`
		}
		if json.Unmarshal(readFile(name, maxOwnSize), &set) == nil && set.Env[NoFileMentions] == "1" {
			return false
		}
	}
	return true
}

// NoFileMentions is the variable that stops Claude Code from putting the
// content of a file named with "@" into the conversation.
const NoFileMentions = "CLAUDE_CODE_DISABLE_FILE_MENTIONS"

// ClaudeManagedDir is the folder of the settings and instructions that hold
// for every user of the machine.
func ClaudeManagedDir() string {
	switch runtime.GOOS {
	case "darwin":
		return "/Library/Application Support/ClaudeCode"
	case "windows":
		return `C:\Program Files\ClaudeCode`
	}
	return "/etc/claude-code"
}

func codexFiles(home string, get func(string) string) Files {
	config := get("CODEX_HOME")
	if config == "" && home != "" {
		config = filepath.Join(home, ".codex")
	}
	f := Files{Rooted: true, Above: []string{"AGENTS.override.md", "AGENTS.md"}, Skills: []string{".agents/skills"}}
	if runtime.GOOS != "windows" {
		f.Skills = append(f.Skills, "/etc/codex/skills")
	}
	if home != "" {
		f.Skills = append(f.Skills, filepath.Join(home, ".agents", "skills"))
	}
	if config != "" {
		f.Exact = []string{filepath.Join(config, "AGENTS.override.md"), filepath.Join(config, "AGENTS.md")}
		f.Commands = []string{filepath.Join(config, "prompts")}
		f.Skills = append(f.Skills, filepath.Join(config, "skills"))
	}
	return f
}

func geminiFiles(home string) Files {
	f := Files{Mentions: true, Below: true, Hops: 5, Above: []string{"GEMINI.md"}}
	if home != "" {
		f.Exact = []string{filepath.Join(home, ".gemini", "GEMINI.md")}
	}
	return f
}

// Grok Build lists the files and rules of a prompt in the event itself.
func grokFiles(attached []string) Files {
	return Files{Unmasked: true, Mentions: true, Attached: attached, Top: []string{"AGENTS.md"}}
}

// grokTerminalFiles are those of Grok Build's Terminal UI. It has no page that
// says what becomes of a file named with "@".
func grokTerminalFiles(home string) Files {
	names := []string{"AGENTS.md", "Agents.md", "AGENT.md", "CLAUDE.md", "Claude.md", "CLAUDE.local.md"}
	f := Files{Unmasked: true, Mentions: true, Rooted: true, Above: append(names, ".grok/rules/**.md", ".claude/rules/**.md", ".cursor/rules/**.md", ".cursor/rules/**.mdc")}
	for _, name := range names {
		f.Exact = append(f.Exact, ownFiles(home, ".grok/"+name)...)
	}
	return f
}

func windsurfFiles(home string) Files {
	f := Files{Unmasked: true, Top: []string{".devin/rules/**.md", ".devin/global_rules.md", ".windsurf/rules/**.md",
		".windsurf/global_rules.md", ".windsurfrules", "AGENTS.md"}}
	if home != "" {
		f.Exact = []string{filepath.Join(home, ".devin", "rules", "**.md"), filepath.Join(home, ".devin", "global_rules.md")}
	}
	return f
}

func kiroFiles(home string) Files {
	f := Files{Unmasked: true, Mentions: true, Top: []string{".kiro/steering/**.md", "AGENTS.md"}}
	if home != "" {
		f.Exact = []string{filepath.Join(home, ".kiro", "steering", "**.md")}
	}
	return f
}
