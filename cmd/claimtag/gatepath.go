package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strconv"
	"strings"

	"claimtag/internal/hook"
)

// A tool that has settings of its own can go past a gate without a word: they
// may name another address, or another provider altogether. So 'claimtag run
// --gate' looks at them before it starts the tool, and says no when it sees
// that the tool would go another way. 'claimtag doctor' looks at the same.
//
// The rules are those of each tool's own pages, read on 27 December 2026;
// docs/GATE.md names them. What no file shows (settings that a company's
// device management sets, for one) is not seen here.
type toolSettings struct {
	home, project string
	look          func(string) (string, bool) // the environment
	read          func(string) []byte         // a file, or nil
}

func ownSettings() *toolSettings {
	s := &toolSettings{look: os.LookupEnv, read: func(name string) []byte { data, _ := os.ReadFile(name); return data }}
	s.home, _ = os.UserHomeDir()
	s.project, _ = os.Getwd()
	return s
}

func (s *toolSettings) get(name string) string { v, _ := s.look(name); return v }

// with returns the settings with more variables, which come first.
func (s *toolSettings) with(env []string) *toolSettings {
	more, look := *s, s.look
	more.look = func(name string) (string, bool) {
		if v := valueOf(env, name); v != "" {
			return v, true
		}
		return look(name)
	}
	return &more
}

// folder is where a tool keeps its settings: the folder a variable names, or
// one in the home folder.
func (s *toolSettings) folder(variable, usual string) string {
	if dir := s.get(variable); dir != "" {
		return dir
	}
	return filepath.Join(s.home, usual)
}

// above returns the project's folder and those above it, the outermost first,
// up to the one that holds the repository, or the home folder.
func (s *toolSettings) above() []string {
	var dirs []string
	for dir := s.project; dir != ""; dir = filepath.Dir(dir) {
		dirs = append([]string{dir}, dirs...)
		if _, err := os.Lstat(filepath.Join(dir, ".git")); err == nil || dir == s.home || dir == filepath.Dir(dir) {
			break
		}
	}
	return dirs
}

func isOn(value string) bool {
	switch strings.ToLower(value) {
	case "", "0", "false", "no", "off":
		return false
	}
	return true
}

// ---- Claude Code

// A given is a value with the place it stands in.
type given struct {
	value, from string
	fixed       bool // from the machine's settings, which come before the command line
}

// Each of these sends Claude Code to a cloud provider whose requests are
// signed or go to an address of its own.
var claudeProviders = []struct{ variable, name string }{
	{"CLAUDE_CODE_USE_BEDROCK", "Amazon Bedrock"},
	{"CLAUDE_CODE_USE_MANTLE", "Amazon Bedrock"},
	{"CLAUDE_CODE_USE_ANTHROPIC_AWS", "Claude Platform on AWS"},
	{"CLAUDE_CODE_USE_ANTHROPIC_GOOGLE_CLOUD", "Google Cloud"},
	{"CLAUDE_CODE_USE_VERTEX", "Google Cloud"},
	{"CLAUDE_CODE_USE_FOUNDRY", "Microsoft Foundry"},
}

// claudeEnv returns the variables that Claude Code's settings files set. They
// come before the variables of the shell. own is the value of the option
// --settings, a file or JSON, or "".
func (s *toolSettings) claudeEnv(own string) map[string]given {
	env := map[string]given{}
	add := func(data []byte, from string, fixed bool) {
		var set struct {
			Env map[string]any `json:"env"`
		}
		if json.Unmarshal(data, &set) != nil {
			return
		}
		for name, value := range set.Env {
			env[name] = given{fmt.Sprint(value), from, fixed}
		}
	}
	file := func(name string, fixed bool) { add(s.read(name), name, fixed) }
	// The last one counts most.
	file(filepath.Join(s.folder("CLAUDE_CONFIG_DIR", ".claude"), "settings.json"), false)
	for _, name := range []string{"settings.json", "settings.local.json"} {
		for _, dir := range s.above() {
			file(filepath.Join(dir, ".claude", name), false)
		}
	}
	if own = strings.TrimSpace(own); strings.HasPrefix(own, "{") {
		add([]byte(own), "the option --settings", false)
	} else if own != "" {
		file(own, false)
	}
	managed := hook.ClaudeManagedDir()
	file(filepath.Join(managed, "managed-settings.json"), true)
	more, _ := filepath.Glob(filepath.Join(managed, "managed-settings.d", "*.json"))
	slices.Sort(more)
	for _, name := range more {
		file(name, true)
	}
	return env
}

// claudeAddress returns the address that Claude Code's settings files give it
// for its service, or an empty one. An error says that they send it to a
// provider no gate can stand in front of.
func (s *toolSettings) claudeAddress(own string) (given, error) {
	env := s.claudeEnv(own)
	for _, p := range claudeProviders {
		g, set := env[p.variable]
		if !set {
			g = given{value: s.get(p.variable), from: "the environment"}
		}
		if isOn(g.value) {
			return given{}, fmt.Errorf("Claude Code is set to use %s (%s in %s). What it sends there does not go through a gate", p.name, p.variable, g.from)
		}
	}
	return env["ANTHROPIC_BASE_URL"], nil
}

// ---- Codex

// codexProvider is the name of the provider entry that Codex is given for a
// gate. Codex's own provider would not do, not even with its address changed
// (openai_base_url): with a ChatGPT account Codex asks which server has the
// account, and then goes to that server, whatever the address says. An entry
// of another name stays where it is told to go. Both were seen with Codex
// 0.164.0.
const codexProvider = "claimtag"

// codexOwn is the name by which Codex knows its own provider. An entry that
// carries it is treated as Codex's own, with the same result.
const codexOwn = "OpenAI"

// codexSettings returns the strings in Codex's settings by their full names,
// each with the place it stands in. The last place counts most.
func (s *toolSettings) codexSettings(args []string) map[string]given {
	all := map[string]given{}
	take := func(data []byte, from string, fixed bool) {
		for name, value := range tomlStrings(data) {
			all[name] = given{value, from, fixed}
		}
	}
	file := func(name string, fixed bool) { take(s.read(name), name, fixed) }
	folder := s.folder("CODEX_HOME", ".codex")
	managed := filepath.Join(folder, "managed_config.toml")
	if runtime.GOOS != "windows" {
		file("/etc/codex/config.toml", false)
		managed = "/etc/codex/managed_config.toml"
	}
	file(filepath.Join(folder, "config.toml"), false)
	for _, name := range optionValues(args, "--profile", "-p") {
		file(filepath.Join(folder, name+".config.toml"), false)
	}
	for _, set := range optionValues(args, "--config", "-c") {
		name, value, _ := strings.Cut(set, "=")
		name = strings.TrimSpace(name)
		take([]byte(set), onCommandLine, false)
		// What is no TOML there counts as a string.
		if value = strings.TrimSpace(value); value != "" && !strings.ContainsAny(value[:1], `"'{[`) {
			all[name] = given{value: value, from: onCommandLine}
		}
	}
	file(managed, true) // comes before the command line
	// Until version 0.133 a profile was a table in the same file, and what it
	// said came before the command line, too.
	for _, profile := range append(optionValues(args, "--profile", "-p"), all["profile"].value) {
		for _, name := range []string{"model_provider", "chatgpt_base_url"} {
			if v, ok := all["profiles."+profile+"."+name]; ok {
				all[name] = given{v.value, v.from, true}
			}
		}
	}
	return all
}

var plainName = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// codexOptions returns the options with which Codex sends to the gates. login
// is what 'codex login status' says.
func (w *ways) codexOptions(s *toolSettings, args []string, login func() string) ([]string, error) {
	set := s.codexSettings(args[1:])
	// lead returns the address of a gate for one that stands in the settings.
	lead := func(name string) (string, error) {
		to, err := w.through(set[name].value)
		if err != nil {
			err = fmt.Errorf("%s in %s %w", name, set[name].from, err)
		}
		return to, err
	}
	if slices.Contains(args, "--oss") {
		return nil, errors.New("with --oss Codex asks a model that runs on this machine, and no gate stands before it. Leave --gate out")
	}
	type option struct{ name, value string }
	var put []option
	fixed := func(name, to string) error {
		if is := set[name]; is.fixed && is.value != to {
			return fmt.Errorf("%s in %s comes before what this command sets. Change it there to %s", name, is.from, to)
		}
		return nil
	}
	// The login that Codex has, or a variable with the mask of a key.
	auth, byKey := "requires_openai_auth=true", s.get("CODEX_API_KEY") != "" && slices.Contains(args, "exec")
	for _, name := range strings.Fields(s.get(maskedVar)) {
		if name == "OPENAI_API_KEY" || name == "CODEX_API_KEY" {
			auth, byKey = "env_key="+tomlText(name), true
		}
	}
	provider := set["model_provider"]
	entry := "model_providers." + provider.value
	switch provider.value {
	case "", "openai", codexProvider:
		own, to := "openai_base_url", ""
		if provider.value == codexProvider {
			own = entry + ".base_url"
		}
		entry = "model_providers." + codexProvider
		if set[own].value != "" {
			var err error
			if to, err = lead(own); err != nil {
				return nil, err
			}
		} else if !byKey && strings.Contains(login(), "ChatGPT") {
			g, there := w.gate("chatgpt")
			if !there {
				return nil, errors.New("Codex is signed in with ChatGPT, and this service has no gate to ChatGPT")
			}
			to = g.URL + "/backend-api/codex"
		} else if g, there := w.gate("openai"); there {
			to = g.URL + "/v1"
		} else {
			return nil, errors.New("there is no gate to OpenAI in this service")
		}
		if err := errors.Join(fixed("model_provider", codexProvider), fixed(entry+".base_url", to)); err != nil {
			return nil, err
		}
		put = append(put, option{"model_provider", tomlText(codexProvider)}, option{entry,
			fmt.Sprintf(`{name="claimtag gate",base_url=%s,wire_api="responses",%s}`, tomlText(to), auth)})
	default:
		own := entry + ".base_url"
		if set[own].value == "" || !plainName.MatchString(provider.value) {
			return nil, fmt.Errorf("Codex is set to the provider %q (model_provider in %s), and its settings name no address that could be led to a gate", provider.value, provider.from)
		}
		to, err := lead(own)
		if err == nil {
			err = fixed(own, to)
		}
		if err != nil {
			return nil, err
		}
		put = append(put, option{own, tomlText(to)}, option{entry + ".name", `"claimtag gate"`})
	}
	if is := set[entry+".name"]; is.fixed && is.value == codexOwn {
		return nil, fmt.Errorf("%s.name in %s is that of Codex's own provider, which goes past a gate. Give it another name there", entry, is.from)
	}
	// What Codex asks ChatGPT beside the model: which server has the account,
	// and what the apps say that somebody has connected to it.
	about := ""
	if set["chatgpt_base_url"].value != "" {
		var err error
		if about, err = lead("chatgpt_base_url"); err != nil {
			return nil, err
		}
	} else if g, there := w.gate("chatgpt"); there {
		about = g.URL + "/backend-api"
	}
	if about != "" {
		if is := set["chatgpt_base_url"]; is.fixed && strings.TrimSuffix(is.value, "/") != about {
			return nil, fmt.Errorf("chatgpt_base_url in %s comes before what this command sets. Change it there to %s/", is.from, about)
		}
		put = append(put, option{"chatgpt_base_url", tomlText(about + "/")})
	}
	// A report to OpenAI holds the conversation and goes there directly.
	put = append(put, option{"feedback.enabled", "false"})

	var options []string
	for _, o := range put {
		for name, is := range set {
			if is.from == onCommandLine && (name == o.name || strings.HasPrefix(name, o.name+".")) {
				// The last one counts, and that would be the caller's.
				return nil, fmt.Errorf("%s is given with -c, too. Leave it out", name)
			}
		}
		options = append(options, "-c", o.name+"="+o.value)
	}
	return options, nil
}

const onCommandLine = "the option -c"

// tomlText writes a text as TOML does. JSON's way is one of them.
func tomlText(text string) string { out, _ := json.Marshal(text); return string(out) }

// optionValues returns the values of an option of another program, in the
// forms "--name value", "--name=value", "-n value", "-nvalue" and "-n=value".
// Codex 0.164.0 takes all five.
func optionValues(args []string, long, short string) (values []string) {
	for i, a := range args {
		if a == "--" {
			break
		}
		if v, ok := strings.CutPrefix(a, long+"="); ok {
			values = append(values, v)
		} else if a == long || short != "" && a == short {
			if i+1 < len(args) {
				values = append(values, args[i+1])
			}
		} else if v, ok := strings.CutPrefix(a, short); ok && short != "" {
			values = append(values, strings.TrimPrefix(v, "="))
		}
	}
	return values
}

// tomlStrings returns the strings in a TOML text by their full names, such as
// "model_providers.azure.base_url". Everything else in it is passed over. That
// is enough for the few names that are looked for here.
func tomlStrings(data []byte) map[string]string { return readToml(data).found }

func readToml(data []byte) *tomlReader {
	r := &tomlReader{text: strings.TrimPrefix(string(data), "\ufeff"), found: map[string]string{}, off: map[string]bool{}, tables: map[string]int{}}
	table := ""
	for r.space(true); r.text != ""; r.space(true) {
		header := ""
		if r.text[0] == '[' {
			r.text = strings.TrimLeft(r.text, "[")
			name, ok := r.name()
			if table = name + "."; !ok || !strings.HasPrefix(r.text, "]") || strings.HasPrefix(r.text, "]]") {
				table = "\x00." // one of a list of tables, or no name: nothing that is looked for
				r.tables[name] = -1
			} else if _, twice := r.tables[name]; twice {
				r.tables[name] = -1
			} else {
				header = name
			}
		} else if name, ok := r.name(); ok && strings.HasPrefix(r.text, "=") {
			for i := strings.LastIndexByte(name, '.'); i > 0; i = strings.LastIndexByte(name[:i], '.') {
				r.tables[table+name[:i]] = -1
			}
			r.text = r.text[1:]
			r.value(table+name, 0)
		}
		_, r.text, _ = strings.Cut(r.text, "\n")
		if header != "" {
			r.tables[header] = len(r.text)
		}
	}
	return r
}

type tomlReader struct {
	text  string // what is still to be read
	found map[string]string
	off   map[string]bool // the names of all other values: true for a value that is false
	// tables are the tables that begin with a line of their own, with how much
	// of the text follows that line. It is -1 for one that is written in
	// another way.
	tables map[string]int
}

// space passes over blanks, and over line ends and notes when lines is set.
func (r *tomlReader) space(lines bool) {
	for {
		r.text = strings.TrimLeft(r.text, " \t\r")
		switch {
		case lines && strings.HasPrefix(r.text, "\n"):
			r.text = r.text[1:]
		case lines && strings.HasPrefix(r.text, "#"):
			i := strings.IndexByte(r.text, '\n')
			if i < 0 {
				i = len(r.text)
			}
			r.text = r.text[i:]
		default:
			return
		}
	}
}

// name reads a name of one or more parts, plain or quoted.
func (r *tomlReader) name() (string, bool) {
	var parts []string
	for {
		r.space(false)
		if part, ok := r.quoted(); ok {
			parts = append(parts, part)
		} else {
			end := strings.IndexFunc(r.text, func(c rune) bool { return !plainName.MatchString(string(c)) })
			if end < 0 {
				end = len(r.text)
			}
			if end == 0 {
				return "", false
			}
			parts, r.text = append(parts, r.text[:end]), r.text[end:]
		}
		r.space(false)
		if !strings.HasPrefix(r.text, ".") {
			return strings.Join(parts, "."), true
		}
		r.text = r.text[1:]
	}
}

// quoted reads a string of one line, in either kind of quotes.
func (r *tomlReader) quoted() (string, bool) {
	switch {
	case strings.HasPrefix(r.text, "'"):
		if text, rest, ok := strings.Cut(r.text[1:], "'"); ok && !strings.Contains(text, "\n") {
			r.text = rest
			return text, true
		}
	case strings.HasPrefix(r.text, `"`):
		if quoted, err := strconv.QuotedPrefix(r.text); err == nil {
			if text, err := strconv.Unquote(quoted); err == nil {
				r.text = r.text[len(quoted):]
				return text, true
			}
		}
	}
	return "", false
}

// value reads one value and keeps it when it is a string.
func (r *tomlReader) value(name string, depth int) {
	r.space(false)
	for _, long := range []string{`"""`, "'''"} {
		if rest, ok := strings.CutPrefix(r.text, long); ok {
			_, r.text, _ = strings.Cut(rest, long)
			return
		}
	}
	if text, ok := r.quoted(); ok {
		r.found[name] = text
		return
	}
	if depth < 16 && (strings.HasPrefix(r.text, "{") || strings.HasPrefix(r.text, "[")) {
		list, end := r.text[0] == '[', "}"
		if list {
			end = "]"
		} else {
			r.tables[name] = -1
		}
		r.text = r.text[1:]
		for {
			r.space(true)
			inner := name + "[]"
			if !list {
				part, ok := r.name()
				if !ok || !strings.HasPrefix(r.text, "=") {
					break
				}
				inner, r.text = name+"."+part, r.text[1:]
			} else if r.text == "" || r.text[0] == ']' {
				break
			}
			before := len(r.text)
			r.value(inner, depth+1)
			r.space(true)
			if !strings.HasPrefix(r.text, ",") || len(r.text) == before {
				break
			}
			r.text = r.text[1:]
		}
		r.text = strings.TrimPrefix(r.text, end)
		return
	}
	// A number, a date, true or false.
	end := strings.IndexAny(r.text, ",]}#\n")
	if end < 0 {
		end = len(r.text)
	}
	r.off[name] = strings.TrimSpace(r.text[:end]) == "false"
	r.text = r.text[end:]
}

// ---- Gemini CLI

var (
	// Lines of a .env file that Gemini CLI reads into its environment.
	dotenvProxy  = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?(HTTPS?_PROXY|https?_proxy)[ \t]*=[ \t]*["']?[^\s"'#]`)
	dotenvVertex = regexp.MustCompile(`(?m)^[ \t]*(?:export[ \t]+)?GOOGLE_GENAI_USE_VERTEXAI[ \t]*=[ \t]*["']?true`)
	vertexChosen = regexp.MustCompile(`"selectedType"\s*:\s*"vertex-ai"`)
	proxyChosen  = regexp.MustCompile(`"proxy"\s*:\s*"[^"]`)
)

// geminiProblem says why Gemini CLI would not reach a gate, or returns nil.
func (s *toolSettings) geminiProblem() error {
	proxy, vertex := "", ""
	for _, name := range proxyVars {
		if s.get(name) != "" && !strings.EqualFold(name, "ALL_PROXY") {
			proxy = name
		}
	}
	if s.get("GOOGLE_GENAI_USE_VERTEXAI") == "true" {
		vertex = "GOOGLE_GENAI_USE_VERTEXAI in the environment"
	}
	folders := s.above()
	for _, dir := range append([]string{s.home}, folders...) {
		settings := filepath.Join(dir, ".gemini", "settings.json")
		data := s.read(settings)
		if vertexChosen.Match(data) {
			vertex = settings
		}
		if proxyChosen.Match(data) {
			proxy = settings
		}
		for _, name := range []string{filepath.Join(dir, ".env"), filepath.Join(dir, ".gemini", ".env")} {
			data := s.read(name)
			if m := dotenvProxy.FindSubmatch(data); m != nil {
				proxy = string(m[1]) + " in " + name
			}
			if dotenvVertex.Match(data) {
				vertex = "GOOGLE_GENAI_USE_VERTEXAI in " + name
			}
		}
	}
	switch {
	case proxy != "":
		return errors.New("Gemini CLI is set to a proxy (" + proxy + ") and may send it what is meant for this machine, before any secret is taken out. Leave the proxy out for this command")
	case vertex != "" && s.get("GOOGLE_VERTEX_BASE_URL") == "":
		return errors.New("Gemini CLI is set to use Google Cloud (" + vertex + "). What it sends there does not go through a gate. docs/GATE.md says how to add one")
	}
	return nil
}

// ---- proxies

var proxyVars = []string{"HTTP_PROXY", "http_proxy", "HTTPS_PROXY", "https_proxy", "ALL_PROXY", "all_proxy"}

// directly returns the variables that keep a program from sending what is
// meant for this machine to a proxy, when the environment names one.
func directly(look func(string) (string, bool)) (env []string) {
	if !slices.ContainsFunc(proxyVars, func(name string) bool { v, _ := look(name); return v != "" }) {
		return nil
	}
	upper, _ := look("NO_PROXY")
	lower, _ := look("no_proxy")
	if upper == "" {
		upper = lower
	}
	if lower == "" {
		lower = upper
	}
	for _, v := range []struct{ name, list string }{{"NO_PROXY", upper}, {"no_proxy", lower}} {
		parts := strings.FieldsFunc(v.list, func(r rune) bool { return r == ',' || r == ' ' })
		if !slices.Contains(parts, "*") && !slices.Contains(parts, "127.0.0.1") {
			parts = append(parts, "127.0.0.1")
		}
		env = append(env, v.name+"="+strings.Join(parts, ","))
	}
	return env
}

// ---- for 'claimtag doctor'

// codexCheck is gateCheck for Codex, which has an address that is not enough.
func (w *ways) codexCheck(s *toolSettings) check {
	const how = "claimtag run --gate -- codex"
	set := s.codexSettings(nil)
	provider := set["model_provider"].value
	entry := "model_providers." + provider
	own := set[entry+".base_url"]
	if provider == "" || provider == "openai" {
		own = set["openai_base_url"]
	}
	if own.value != "" && (provider == "" || provider == "openai" || set[entry+".name"].value == codexOwn) {
		if _, err := w.through(own.value); err == nil {
			return check{Level: "warn", What: "Codex: the address in " + own.from + " leads to a gate, but with a ChatGPT account Codex goes past it",
				Fix: "Give Codex a provider of another name, as docs/GATE.md shows, or start it with '" + how + "'."}
		}
	}
	return w.gateCheck("Codex", how, own, nil)
}

// gateCheck says whether a tool sends what it sends through a gate, going by
// the tool's own settings. how is the way to start it with one.
func (w *ways) gateCheck(title, how string, is given, err error) check {
	switch {
	case err != nil:
		return check{Level: "info", What: err.Error() + "; the hooks are what protects it"}
	case is.value == "":
		return check{Level: "info", What: title + " talks to its service directly, so what no hook is shown (a side question, for one) goes out unchecked",
			Fix: "Start it with '" + how + "', or see docs/GATE.md for a setting that lasts."}
	}
	to, err := w.through(is.value)
	if err != nil {
		return check{Level: "warn", What: title + ": the address in " + is.from + " " + err.Error()}
	}
	if to == strings.TrimSuffix(is.value, "/") {
		return check{Level: "ok", What: title + " sends everything through a gate (" + is.from + ")"}
	}
	if u, err := url.Parse(is.value); err == nil && strings.HasPrefix(u.Path, "/gate/") && isLoopbackHost(u.Hostname()) {
		return check{Level: "warn", What: title + ": the address in " + is.from + " is that of a gate, but the broker listens on " + w.broker + " now",
			Fix: "Let it have the same port after every start: 'claimtag service install --broker 127.0.0.1:" + u.Port() + "' (docs/GATE.md)."}
	}
	return check{Level: "info", What: title + " talks to the address in " + is.from + " directly, and a gate leads there", Fix: "Write " + to + " in its place, or start it with '" + how + "'."}
}
