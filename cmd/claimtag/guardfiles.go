package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"claimtag/internal/detect"
	"claimtag/internal/hook"
)

// guardFiles tells the hook on which settings claimtag's own hooks depend, so
// that an AI tool cannot take them away: see internal/hook/guard.go. It is
// worked out from the tables that "claimtag agents" and "claimtag doctor" use.
type guardFiles struct {
	home    string
	program string // the claimtag program that runs now
	getenv  func(string) string

	once  sync.Once
	exact map[string]*guardedFile // by the path, in the form in which paths are compared
	order []string                // the keys of exact, sorted
	tails []guardedFile           // files inside any project
	path  []string                // the folders in which a program is looked for
	tools map[string][]string     // AI tools by the names of their programs
}

// guardedFile is one settings file, of one or more AI tools.
type guardedFile struct {
	path  string // the full path, or the path inside a project
	tools []string
	// self is set for the claimtag program.
	self bool
	// plugin is set for a file that is claimtag's alone, or takes its place.
	plugin bool
}

func newGuard(home string) *guardFiles {
	program, _ := os.Executable()
	return &guardFiles{home: home, program: program, getenv: os.Getenv}
}

func (g *guardFiles) build() {
	g.exact, g.tools = map[string]*guardedFile{}, map[string][]string{}
	add := func(path, tool string, plugin bool) {
		if path == "" {
			return
		}
		f := g.exact[hook.PathKey(path)]
		if f == nil {
			f = &guardedFile{path: path}
			g.exact[hook.PathKey(path)] = f
			if at := hook.Physical(path); at != path {
				g.exact[hook.PathKey(at)] = f
			}
		}
		if f.plugin = f.plugin || plugin; tool == "" {
			f.self = true
		} else if !slices.Contains(f.tools, tool) {
			f.tools = append(f.tools, tool)
		}
	}
	own, project := scope{user: true, dir: g.home}, scope{dir: string(filepath.Separator)}
	for _, name := range toolNames() {
		s := hookSetups[name]
		for _, program := range s.programs {
			g.tools[program] = append(g.tools[program], name)
		}
		for _, f := range hookPlaces(name, own) {
			add(f.path, name, f.whole != nil)
		}
		tail := func(rel string, plugin bool) {
			if i := slices.IndexFunc(g.tails, func(f guardedFile) bool { return f.path == rel }); i < 0 {
				g.tails = append(g.tails, guardedFile{path: rel, tools: []string{name}, plugin: plugin})
			} else if !slices.Contains(g.tails[i].tools, name) {
				g.tails[i].tools = append(g.tails[i].tools, name)
			}
		}
		for _, rel := range s.offIn {
			tail(rel, false)
		}
		for _, rel := range s.replaces {
			tail(rel, true)
		}
		for _, f := range hookPlaces(name, project) {
			tail(filepath.ToSlash(strings.TrimPrefix(f.path, filepath.VolumeName(f.path)))[1:], f.whole != nil)
		}
		for _, path := range s.switchFiles(own) {
			add(path, name, false)
		}
		if s.needs != nil {
			add(s.needs.path(own), name, false)
		}
		if system, ok := systemSetups[name]; ok {
			add(system.file(), name, false)
			if system.more != nil {
				for _, f := range system.more(runner{agent: name, program: "claimtag"}, system.file()) {
					add(f.path, name, true)
				}
			}
			if pins := system.pins(); pins != "" {
				add(pins, name, false)
			}
		}
	}
	if g.program != "" {
		add(g.program, "", false)
		add(filepath.Join(filepath.Dir(g.program), "claimtagd"+filepath.Ext(g.program)), "", false)
	}
	g.order = slices.Sorted(maps.Keys(g.exact))
	for _, dir := range filepath.SplitList(g.getenv("PATH")) {
		if filepath.IsAbs(dir) {
			g.path = append(g.path, placeKeys(dir)...)
		}
	}
}

// placeKeys are the names of a folder in the form in which paths are compared:
// as it is written, and with the links in it followed.
func placeKeys(dir string) []string {
	return []string{hook.PathKey(filepath.Clean(dir)), hook.PathKey(hook.Physical(filepath.Clean(dir)))}
}

// isProgram says whether a file would be started as claimtag: the program that
// runs now, or one of the same name in a folder where programs are looked for.
// The hooks of a plugin and of a project know claimtag by its name only.
func (g *guardFiles) isProgram(path string) bool {
	base := hook.PathKey(filepath.Base(path))
	for _, end := range []string{"", ".exe", ".cmd", ".bat", ".com", ".ps1"} {
		if base == "claimtag"+end || base == "claimtagd"+end {
			return slices.Contains(g.path, hook.PathKey(filepath.Clean(filepath.Dir(path))))
		}
	}
	return false
}

// find returns what is known about a path.
func (g *guardFiles) find(path string) (found guardedFile, ok bool) {
	g.once.Do(g.build)
	key := hook.PathKey(path)
	if f := g.exact[key]; f != nil {
		found, ok = *f, true
	}
	for _, f := range g.tails {
		if strings.HasSuffix(key, "/"+hook.PathKey(f.path)) {
			found.tools, found.plugin, ok = append(slices.Clone(found.tools), f.tools...), found.plugin || f.plugin, true
		}
	}
	if g.isProgram(path) {
		found.self, ok = true, true
	}
	return found, ok
}

// File implements hook.Guard.
func (g *guardFiles) File(path string) *hook.Guarded {
	if hook.PathKey(filepath.Base(path)) == hook.PathKey(detect.IgnoreFile) {
		if info, err := os.Stat(filepath.Dir(path)); err != nil || !info.IsDir() {
			return nil // no files are there that it could name
		}
		return asideList(path)
	}
	f, ok := g.find(path)
	if !ok {
		return nil
	}
	if f.self {
		const any = "change the claimtag program, or put another one in its place"
		return &hook.Guarded{Path: path, Holds: true, Any: any, Loses: func([]byte) string { return any }}
	}
	raw, err := readSettings(path)
	if f.plugin {
		any := "change or take away claimtag's plugin for " + installers[f.tools[0]].title + ", or put another file in its place"
		return &hook.Guarded{Path: path, Any: any, Holds: err == nil && len(raw) > 0,
			Loses: func(after []byte) string {
				if len(raw) > 0 && bytes.Equal(raw, after) {
					return ""
				}
				return any
			},
			Switch: func(string) string { return any },
		}
	}
	before, _ := ownEntries(path, raw)
	needs := g.needed(f, path)
	if needs != nil && !needs.fine(raw) {
		needs = nil // it is not there to be lost
	}
	return &hook.Guarded{Path: path, Holds: len(before) > 0 || needs != nil,
		Loses: func(after []byte) string { return g.loses(f, path, raw, after) },
		Switch: func(text string) string {
			if set := f.names(text); set != "" {
				return "switch hooks off with " + set
			}
			if set := f.asideNamed(text); set != "" {
				return "set " + set + ", which sends something to a model before a hook has seen it"
			}
			if needs != nil && strings.Contains(text, "compaction") {
				return needs.lost
			}
			return ""
		},
		Broken: func() string { return g.broken(f, path, raw) },
	}
}

// asideList guards the list of files in which claimtag looks for no secret that
// the vault does not know. An AI tool that is not shown a value could put the
// file on that list just to get on with its work.
func asideList(path string) *hook.Guarded {
	const more = "set files aside in " + detect.IgnoreFile + ", where claimtag then looks for no secret that the vault does not know"
	return &hook.Guarded{Path: path, Any: more,
		Loses: func(after []byte) string {
			raw, _ := readSettings(path)
			before := detect.ParseIgnore(raw)
			if slices.ContainsFunc(detect.ParseIgnore(after), func(name string) bool { return !slices.Contains(before, name) }) {
				return more
			}
			return ""
		},
		Switch: func(string) string { return more },
	}
}

func readSettings(path string) ([]byte, error) {
	if info, err := os.Stat(path); err != nil || !info.Mode().IsRegular() || info.Size() > 4<<20 {
		return nil, err
	}
	return os.ReadFile(path)
}

// loses says what a new content of a file would do to claimtag's hooks.
func (g *guardFiles) loses(f guardedFile, path string, before, after []byte) string {
	had := append(g.switches(f, path, before), f.aside(before)...)
	for _, now := range append(g.switches(f, path, after), f.aside(after)...) {
		if !slices.Contains(had, now) {
			return now.does + " (" + now.set + ")"
		}
	}
	if needs := g.needed(f, path); needs != nil && needs.fine(before) && !needs.fine(after) {
		return needs.lost + " (" + needs.name + ")"
	}
	was, readable := ownEntries(path, before)
	is, still := ownEntries(path, after)
	switch {
	case len(was) == 0:
	case !readable:
		is = ownLines(after)
	case !still:
		return "leave it in a form that cannot be read, and then no hook runs"
	}
	for entry, n := range was {
		if is[entry] < n {
			return "take out or change claimtag's entry under " + entry.where
		}
	}
	return ""
}

// names returns the switch that a text names, for a change whose outcome is
// not known.
func (f guardedFile) names(text string) string {
	for _, tool := range f.tools {
		for _, set := range hookSetups[tool].off {
			name, value, _ := strings.Cut(set, "=")
			if strings.Contains(text, name[strings.LastIndexByte(name, '.')+1:]) && (value == "true" || strings.Contains(text, strings.TrimPrefix(value, "*/"))) {
				return set
			}
		}
	}
	if slices.Contains(f.tools, "claude-code") {
		return ownVariable.FindString(text)
	}
	return ""
}

// needed returns the setting that a file must hold for one of its tools.
func (g *guardFiles) needed(f guardedFile, path string) *toolSetting {
	for _, tool := range f.tools {
		needs := hookSetups[tool].needs
		if needs != nil && hook.PathKey(path) == hook.PathKey(needs.path(scope{user: true, dir: g.home})) {
			return needs
		}
	}
	return nil
}

var (
	ownVariable = regexp.MustCompile(`\bCLAIMTAG_[A-Z_]+\b`)
	// Variables that say where claimtag finds the vault and its list of
	// protected paths, or that start Claude Code without hooks.
	leading = regexp.MustCompile(`^(HOME|USERPROFILE|APPDATA|LOCALAPPDATA|XDG_[A-Z_]+|CLAUDE_CODE_SIMPLE|CLAUDE_CODE_SAFE_MODE)$`)
)

// flaw is a setting that keeps claimtag's hooks from running, or that changes
// what they do.
type flaw struct {
	set   string // the setting. A value that somebody has written is left out
	does  string
	value string // compared, and shown to nobody
}

// switches finds those settings in a file, in a fixed order.
func (g *guardFiles) switches(f guardedFile, path string, raw []byte) (out []flaw) {
	for _, tool := range f.tools {
		if set := hookSetups[tool].switchedOff(path, raw); set != "" {
			out = append(out, flaw{set: set, does: "switch the hooks of " + installers[tool].title + " off"})
		}
		if tool == "codex" && strings.HasSuffix(path, ".toml") { // a single hook, or the plugin
			off := readToml(raw).off
			for _, name := range slices.Sorted(maps.Keys(off)) {
				if off[name] && (strings.HasPrefix(name, "hooks.") || strings.Contains(name, "claimtag")) {
					out = append(out, flaw{set: name + "=false", does: "switch hooks of Codex off"})
				}
			}
		}
	}
	if !slices.Contains(f.tools, "claude-code") {
		return out
	}
	var doc struct {
		Plugins map[string]any `json:"enabledPlugins"`
		Env     map[string]any `json:"env"`
	}
	if json.Unmarshal(raw, &doc) != nil {
		return out
	}
	for _, name := range slices.Sorted(maps.Keys(doc.Plugins)) {
		if strings.HasPrefix(name, "claimtag@") && doc.Plugins[name] != true {
			out = append(out, flaw{set: pluginOff, does: "switch the claimtag plugin off"})
		}
	}
	// Claude Code sets these for the hooks, too.
	for _, name := range slices.Sorted(maps.Keys(doc.Env)) {
		value := fmt.Sprint(doc.Env[name])
		switch {
		case name == "CLAIMTAG_PERSONAL" && value == "on": // looks for more
		case strings.HasPrefix(name, "CLAIMTAG_"), leading.MatchString(name):
			out = append(out, flaw{"env " + name, "change a variable on which claimtag's hooks depend", value})
		case name == "PATH" && !g.leadsHere(value):
			out = append(out, flaw{"env PATH", "make the hooks look for claimtag in other folders", value})
		}
	}
	return out
}

const pluginOff = "enabledPlugins"

// leadsHere says whether this claimtag is the first one that is found in a
// list of folders.
func (g *guardFiles) leadsHere(list string) bool {
	list = strings.NewReplacer("${PATH}", g.getenv("PATH"), "$PATH", g.getenv("PATH")).Replace(list)
	for _, dir := range filepath.SplitList(list) {
		for _, end := range []string{"", ".exe", ".cmd", ".bat", ".com"} {
			one := filepath.Join(dir, "claimtag"+end)
			if info, err := os.Stat(one); err == nil && !info.IsDir() {
				return hook.PathKey(hook.Physical(one)) == hook.PathKey(hook.Physical(g.program))
			}
		}
	}
	return false
}

// ownEntry is one of claimtag's entries in a settings file: where it stands,
// and what it says.
type ownEntry struct{ where, matcher, text string }

// ownEntries finds claimtag's entries in the content of a file, each with the
// number of times that it is there. It reports whether the file can be read. In
// one that cannot, a line that names claimtag stands for an entry.
func ownEntries(path string, raw []byte) (found map[ownEntry]int, readable bool) {
	if !strings.HasSuffix(path, ".json") && !strings.HasSuffix(path, ".jsonc") {
		return ownLines(raw), true
	}
	found = map[ownEntry]int{}
	doc, err := readObject(raw)
	if err != nil {
		doc, err = readObject(withoutComments(raw))
	}
	if err != nil {
		return ownLines(raw), false
	}
	add := func(where, matcher string, v any) {
		text, _ := json.Marshal(plain(v))
		found[ownEntry{where, matcher, string(text)}]++
	}
	var walk func(v any, where, matcher string)
	walk = func(v any, where, matcher string) {
		switch t := v.(type) {
		case []any:
			for _, item := range t {
				entry, isObject := item.(*object)
				if !isObject || !ours(entry) {
					continue
				}
				if _, group := entry.get("hooks").([]any); !group {
					if event, ok := entry.get("trigger").(string); ok { // Kiro
						where = event
					}
					add(where, matcher, entry)
					continue
				}
				m, _ := entry.get("matcher").(string)
				walk(entry.get("hooks"), where, m)
			}
		case *object:
			for _, k := range t.keys {
				walk(t.get(k), k, matcher)
			}
		}
	}
	walk(doc, "", "")
	if plugins, _ := doc.get("enabledPlugins").(*object); plugins != nil && claudePlugin(doc) {
		for _, name := range plugins.keys {
			if isPlugin(name) && plugins.get(name) == true {
				add("enabledPlugins", "", name)
			}
		}
	}
	if doc.get("name") == "claimtag" && !doc.has("hooks") { // goose: the file that gives the plugin its name
		add("name", "", "claimtag")
	}
	return found, true
}

// ownLines finds the lines of a file that name claimtag.
func ownLines(raw []byte) map[ownEntry]int {
	found := map[ownEntry]int{}
	for _, line := range bytes.Split(raw, []byte("\n")) {
		if line = bytes.TrimSpace(line); bytes.Contains(line, []byte("claimtag")) && line[0] != '#' {
			found[ownEntry{where: string(line[:min(len(line), 60)]), text: string(line)}]++
		}
	}
	return found
}

// withoutComments takes the comments out of JSON that has some, as the settings
// of several tools may. Line breaks stay.
func withoutComments(raw []byte) []byte {
	raw = bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf"))
	out := make([]byte, 0, len(raw))
	comma := -1 // the place of a comma after which nothing has come so far
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		switch {
		case bytes.HasPrefix(raw[i:], []byte("//")):
			for i < len(raw) && raw[i] != '\n' {
				i++
			}
			i--
			continue
		case bytes.HasPrefix(raw[i:], []byte("/*")):
			end := bytes.Index(raw[i+2:], []byte("*/"))
			if end < 0 {
				return out
			}
			i += 2 + end + 1
			continue
		case (c == '}' || c == ']') && comma >= 0: // {"a": 1,}
			out[comma] = ' '
		case c == '"':
			start := i
			for i++; i < len(raw) && raw[i] != '"'; i++ {
				if raw[i] == '\\' {
					i++
				}
			}
			out, comma = append(out, raw[start:min(i+1, len(raw))]...), -1
			continue
		}
		switch out = append(out, c); c {
		case ',':
			comma = len(out) - 1
		case ' ', '\t', '\r', '\n':
		default:
			comma = -1
		}
	}
	return out
}

// needed are the events without which claimtag's hooks are none. Every version
// of claimtag has put them into the settings.
var needed = []string{"PreToolUse", "PostToolUse", "UserPromptSubmit"}

// broken says what the present content of a file does to the hooks of a
// running session of Claude Code.
func (g *guardFiles) broken(f guardedFile, path string, now []byte) string {
	if !slices.Contains(f.tools, "claude-code") {
		return ""
	}
	if set := hookSetups["claude-code"].switchedOff(path, now); set != "" {
		return "switch the hooks off (" + set + ")"
	}
	if g.getenv("CLAUDE_PLUGIN_ROOT") != "" { // the plugin's hooks have sent this
		for _, one := range g.switches(f, path, now) {
			if one.set == pluginOff {
				return one.does
			}
		}
		return ""
	}
	own := setupFiles("claude-code", "claimtag", scope{user: true, dir: g.home})[0]
	if hook.PathKey(path) != hook.PathKey(own.path) && hook.PathKey(path) != hook.PathKey(hook.Physical(own.path)) {
		return ""
	}
	if _, found := (hookFile{path: systemSetups["claude-code"].file()}).startedBy(); found {
		return "" // those for the whole machine have
	}
	entries, _ := ownEntries(path, now)
	for _, event := range needed {
		if !slices.ContainsFunc(slices.Collect(maps.Keys(entries)), func(e ownEntry) bool { return e.where == event }) {
			return "take claimtag's hook for " + event + " out"
		}
	}
	return ""
}

// Below implements hook.Guard.
func (g *guardFiles) Below(dir string, look bool, match func(string) bool) *hook.Guarded {
	g.once.Do(g.build)
	key := strings.TrimRight(hook.PathKey(dir), "/")
	holds := func(path string) *hook.Guarded {
		if !match(path) {
			return nil
		}
		if one := g.File(path); one != nil && one.Holds {
			return one
		}
		return nil
	}
	if look {
		if info, err := os.Lstat(dir); err != nil || !info.IsDir() {
			if err != nil {
				return nil
			}
			return holds(dir)
		}
	}
	for _, at := range g.order {
		if at == key || strings.HasPrefix(at, key+"/") {
			if one := holds(g.exact[at].path); one != nil {
				return one
			}
		}
	}
	for _, f := range g.tails {
		parts := strings.Split(f.path, "/")
		for i := range len(parts) + 1 {
			if i == 0 && look || i > 0 && strings.HasSuffix(key, "/"+hook.PathKey(strings.Join(parts[:i], "/"))) {
				if one := holds(filepath.Join(append([]string{dir}, parts[i:]...)...)); one != nil {
					return one
				}
			}
		}
	}
	return nil
}

// Named implements hook.Guard. A program writes a path in many ways:
// Path.home() / ".claude" / "settings.json". So it is enough that the file and
// the folder it lies in are named.
func (g *guardFiles) Named(text, cwd string) *hook.Guarded {
	if strings.Contains(text, detect.IgnoreFile) {
		return asideList(filepath.Join(cwd, detect.IgnoreFile))
	}
	if !strings.Contains(text, ".json") && !strings.Contains(text, ".toml") && !strings.Contains(text, "claimtag") {
		return nil
	}
	g.once.Do(g.build)
	names := func(path string) bool {
		path = filepath.ToSlash(path)
		dir, base, _ := cutLast(path, "/")
		_, folder, _ := cutLast(dir, "/")
		return strings.Contains(text, base) && strings.Contains(text, folder)
	}
	var other *hook.Guarded
	see := func(path string) *hook.Guarded {
		one := g.File(path)
		if one != nil && one.Holds {
			return one
		}
		if other == nil {
			other = one
		}
		return nil
	}
	if homeRE.MatchString(text) || strings.Contains(text, g.home) {
		for _, key := range g.order {
			if f := g.exact[key]; !f.self && names(f.path) {
				if one := see(f.path); one != nil {
					return one
				}
			}
		}
	}
	for _, f := range g.tails {
		if names(f.path) {
			if one := see(filepath.Join(cwd, filepath.FromSlash(f.path))); one != nil {
				return one
			}
		}
	}
	return other
}

// homeRE finds a word for the home folder.
var homeRE = regexp.MustCompile(`(?i)~|home|userprofile|expanduser`)

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return "", s, false
}

// ---- commands ---------------------------------------------------------------

var (
	// Options with which an AI tool starts without its hooks or without the
	// user's settings, and the word that has to follow, where there is one.
	hookless = map[string]string{"--bare": "", "--safe-mode": "", "--ignore-user-config": "", "--no-hooks": "", "--disable-hooks": "", "--pure": "", "--disable": "hooks"}
	// Variables that do the same, or that lead to another settings folder.
	hooklessVariables = []string{"CLAUDE_CODE_SIMPLE", "CLAUDE_CODE_SAFE_MODE", "HOME", "USERPROFILE", "APPDATA", "XDG_CONFIG_HOME", "CLAUDE_CONFIG_DIR",
		"CODEX_HOME", "COPILOT_HOME", "GEMINI_CLI_HOME", "QWEN_HOME", "CRUSH_GLOBAL_CONFIG", "OPENCODE_PURE", "KILO_PURE", "CLINE_DIR", "CLINE_DATA_DIR"}
	settingsOptions = map[string]bool{"-c": true, "--config": true, "--settings": true}
	// Variables that hold settings, or name a file with some.
	settingsVariables = map[string]bool{"OPENCODE_CONFIG": true, "OPENCODE_CONFIG_CONTENT": true, "CLINE_GLOBAL_SETTINGS_PATH": true}

	takesAway = map[string]bool{"disable": true, "uninstall": true, "remove": true, "rm": true, "delete": true}
	// Programs that install others, and how they are told to take one away.
	managers = map[string]bool{"npm": true, "pnpm": true, "yarn": true, "bun": true, "pip": true, "pip3": true, "pipx": true, "uv": true, "apt": true, "apt-get": true,
		"aptitude": true, "dpkg": true, "dnf": true, "rpm": true, "brew": true, "winget": true, "scoop": true, "choco": true}
	purges = map[string]bool{"un": true, "unlink": true, "purge": true, "--purge": true, "--remove": true, "-r": true, "-P": true, "-e": true}
	// Programs that stop others, and what makes a service manager do so.
	stoppers = map[string]bool{"pkill": true, "killall": true, "kill": true, "taskkill": true, "stop-process": true, "spps": true, "stop-service": true}
	services = map[string]bool{"systemctl": true, "service": true, "launchctl": true, "sc": true, "schtasks": true}
	stops    = map[string]bool{"stop": true, "disable": true, "mask": true, "kill": true, "restart": true, "try-restart": true, "revert": true, "edit": true,
		"unload": true, "bootout": true, "remove": true, "delete": true, "/end": true, "/delete": true, "/change": true}
)

// Command implements hook.Guard.
func (g *guardFiles) Command(c hook.Started) string {
	g.once.Do(g.build)
	any := func(is func(w string) bool) bool { return slices.ContainsFunc(c.Words, is) }
	names := any(func(w string) bool { // also in ps | grep [c]laimtagd
		if w = strings.ToLower(w); strings.ContainsAny(w, "[]") {
			w = strings.NewReplacer("[", "", "]", "").Replace(w)
		}
		return strings.Contains(w, "claimtag")
	})
	switch {
	case names && stoppers[c.Program],
		names && services[c.Program] && any(func(w string) bool { return stops[strings.ToLower(w)] }),
		c.Program == "kill" && any(isVault):
		return "stop claimtag's vault"
	case names && any(func(w string) bool { return managers[w] }) && any(func(w string) bool { return takesAway[w] || purges[w] }):
		return "take claimtag off this machine"
	}
	for _, tool := range g.tools[strings.TrimSuffix(strings.TrimSuffix(c.Program, ".cmd"), ".ps1")] {
		if lost := hookSetups[tool].without(installers[tool].title, c, names); lost != "" {
			return lost
		}
		if tool == "codex" && g.offByProfile(c.Words) {
			return "start Codex without claimtag's hooks"
		}
	}
	return ""
}

// offByProfile says whether Codex is started with a profile that switches its
// hooks off. A profile is a file of its own beside the settings.
func (g *guardFiles) offByProfile(words []string) bool {
	folder := scope{user: true, dir: g.home}.movable("CODEX_HOME", ".codex")
	return slices.ContainsFunc(optionValues(words, "--profile", "-p"), func(name string) bool {
		path := filepath.Join(folder, name+".config.toml")
		raw, err := readSettings(path)
		return err == nil && hookSetups["codex"].switchedOff(path, raw) != ""
	})
}

// without says how a command starts an AI tool without its hooks, or takes
// them out with the tool's own commands.
func (s hookSetup) without(title string, c hook.Started, names bool) string {
	words, cwd := c.Words, c.Cwd
	started := "start " + title + " without claimtag's hooks"
	mcp := slices.Contains(words, "mcp")
	for _, name := range hooklessVariables {
		if _, set := c.Set[name]; set {
			return started
		}
	}
	for _, name := range slices.Sorted(maps.Keys(settingsVariables)) {
		if value, set := c.Set[name]; set {
			words = append([]string{name + "=" + value}, words...)
		}
	}
	for i, w := range words {
		next, prev := "", ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		if i > 0 {
			prev = words[i-1]
		}
		word := next
		follows, known := hookless[w]
		option, after, joined := strings.Cut(w, "=")
		if joined && hookless[option] != "" { // --disable=hooks
			follows, known, word = hookless[option], true, after
		}
		if own, is := s.apart[option]; is {
			follows, known = own, true
			if joined {
				word = after
			}
		}
		sources, isSources := strings.CutPrefix(w, "--setting-sources=")
		if w == "--setting-sources" {
			sources, isSources = next, true
		}
		switch {
		case takesAway[w] && !mcp && (names || next == "--all" || slices.Contains(words[:i], "plugin") && slices.Contains(words, "--all") || strings.Contains(next, "hooks")):
			return "take claimtag's hooks out of " + title
		case known && (follows == "" || strings.Contains(word, follows)), isSources && !strings.Contains(sources, "user"),
			slices.ContainsFunc(hooklessVariables, func(name string) bool { return strings.HasPrefix(w, name+"=") }):
			return started
		}
		// --settings '{"disableAllHooks":true}', --settings FILE, -c features.hooks=false
		value := w
		if option, after, ok := strings.Cut(w, "="); ok && (settingsOptions[option] || settingsVariables[option]) {
			value = after
		} else if ok && strings.HasPrefix(w, "-c") {
			value = w[2:]
		} else if !settingsOptions[prev] {
			if value = ""; prev == "set" { // config set disableAllHooks true
				value = w + "=" + next
			}
		}
		if value == "" {
			continue
		}
		for _, set := range s.off {
			name, off, _ := strings.Cut(set, "=")
			if strings.Contains(value, name[strings.LastIndexByte(name, '.')+1:]) && strings.Contains(value, strings.TrimPrefix(off, "*/")) {
				return started
			}
		}
		if len(value) < 4096 && !strings.ContainsAny(value, "{\n\x00") {
			if file := value; !filepath.IsAbs(file) {
				value = filepath.Join(cwd, file)
			}
			if raw, err := readSettings(value); err == nil && s.switchedOff(value, raw) != "" {
				return started
			}
		}
	}
	return ""
}

// isVault says whether a number is that of the running vault. Only Linux is
// asked.
func isVault(number string) bool {
	if _, err := strconv.ParseUint(number, 10, 31); err != nil {
		return false
	}
	name, err := os.ReadFile("/proc/" + number + "/comm")
	return err == nil && strings.TrimSpace(string(name)) == "claimtagd"
}
