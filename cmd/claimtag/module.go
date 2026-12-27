package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"claimtag/plugins"
)

// The plugin for Claude Code brings a module, a file of JavaScript that Claude
// Code shows every request which it sends itself. Hooks in a settings file have
// no place for one. So it goes with them in a small plugin that holds nothing
// else, and there are two places for that.
//
// With --user it is a folder in ~/.claude/skills. Claude Code loads a plugin
// that lies there by itself. It has the name of the plugin that people install,
// and of two plugins with one name Claude Code loads the installed one, so the
// module never runs twice.
//
// With --system it is a folder beside the settings of the administrator, which
// name it. Where there are such settings, Claude Code shows its own requests to
// no other module: one in the user's settings, or in the plugin, is not asked.
//
// Sources, as read on 27 December 2026:
// https://code.claude.com/docs/en/plugins/loading (skills folder, names),
// https://code.claude.com/docs/en/plugins/mods/admin (whose module is asked) and
// https://code.claude.com/docs/en/plugins/mods/reference (http.fetch).
const (
	systemMarket = "claimtag-system"
	systemPlugin = "claimtag-requests"
	// userModule is what Claude Code calls the one in ~/.claude/skills.
	userModule = "claimtag@skills-dir"
	// moduleSays begins what each JSON file of such a plugin says about itself.
	// A file that does not say it is somebody else's.
	moduleSays = "claimtag: "
	moduleDoes = moduleSays + "looks at every request that Claude Code itself sends to a model, and takes the secrets out of it"
)

// moduleMaker writes the module so that it starts the given program. remove is
// the command that takes it out again.
func moduleMaker(program, remove string) func() ([]byte, error) {
	return func() ([]byte, error) {
		const line = "const PROGRAM = \"claimtag\"\n"
		before, after, _ := strings.Cut(strings.ReplaceAll(plugins.ClaudeModule, "\r\n", "\n"), line)
		return []byte(pluginMark + " To take it out of Claude Code, run: " + remove + "\n//\n" +
			before + "const PROGRAM = " + scriptText(program) + "\n" + after), nil
	}
}

// moduleFiles are the files of the plugin in dir. top is the folder that
// claimtag makes for it. The file that gives the plugin its name comes last:
// without it Claude Code takes the rest for no plugin.
func moduleFiles(dir, top, name, program, remove string) []hookFile {
	file := func(rel, says string, whole func() ([]byte, error)) hookFile {
		return hookFile{path: filepath.Join(dir, filepath.FromSlash(rel)), folder: top, says: says, whole: whole}
	}
	return []hookFile{
		file("hooks/register.js", "new file: claimtag's module. Claude Code shows it every request that it sends itself, also those about which it asks no hook (/rename, /btw, /subtask, a recap). The secrets in one are taken out before it leaves", moduleMaker(program, remove)),
		file("hooks/hooks.json", "new file: tells Claude Code of the module", inJSONFile(obj("description", moduleDoes, "modules", []any{"./register.js"}))),
		file(".claude-plugin/plugin.json", "new file: gives the module its name", inJSONFile(obj("name", name, "version", "1.0.0", "description", moduleDoes, "author", obj("name", "claimtag"), "license", "MIT"))),
	}
}

func inJSONFile(o *object) func() ([]byte, error) {
	return func() ([]byte, error) { return writeObject(o, nil) }
}

// moduleOfUser is the module beside the hooks in the user's own settings.
func moduleOfUser(r runner, at scope) []hookFile {
	dir := filepath.Join(at.movable("CLAUDE_CONFIG_DIR", ".claude"), "skills", "claimtag")
	return moduleFiles(dir, dir, "claimtag", r.program, "claimtag agents remove claude-code --user")
}

// moduleOfSystem is the module for every user of the machine. Claude Code finds
// a plugin through a marketplace, and here that is a folder. settings is the
// file of the administrator that names it.
func moduleOfSystem(r runner, settings string) []hookFile {
	dir := systemModuleDir(settings)
	market := hookFile{path: filepath.Join(dir, ".claude-plugin", "marketplace.json"), folder: dir, says: "new file: the list in which Claude Code finds the module",
		whole: inJSONFile(obj("name", systemMarket, "description", moduleSays+"what it brings for every user of this machine", "owner", obj("name", "claimtag"),
			"plugins", []any{obj("name", systemPlugin, "source", "./requests", "description", moduleDoes)}))}
	return append(moduleFiles(filepath.Join(dir, "requests"), dir, systemPlugin, r.program, "claimtag agents remove claude-code --system"), market)
}

// systemModuleDir lies in the folder of the administrator's settings, where
// nobody else can write.
func systemModuleDir(settings string) string {
	return filepath.Join(filepath.Dir(filepath.Dir(settings)), "claimtag")
}

// moduleSettings are the settings of the administrator with which the module is
// one of the organisation's own. The guard that Claude Code puts before the
// modules of users stays as it is.
func moduleSettings(settings string) *object {
	return obj(
		"extraKnownMarketplaces", obj(systemMarket, obj("source", obj("source", "directory", "path", systemModuleDir(settings)))),
		"enabledPlugins", obj(systemPlugin+"@"+systemMarket, true),
	)
}

// withoutModule takes these settings out of a file that holds more than
// claimtag's part.
func withoutModule(doc *object) (gone bool) {
	own := moduleSettings("")
	for _, k := range own.keys {
		all, _ := doc.get(k).(*object)
		if all == nil {
			continue
		}
		for _, name := range own.get(k).(*object).keys {
			if all.has(name) {
				all.drop(name)
				gone = true
			}
		}
		if len(all.keys) == 0 {
			doc.drop(k)
		}
	}
	return gone
}

// isOurs says whether claimtag wrote a file that is to be its own alone.
func (f hookFile) isOurs(raw []byte) bool {
	if !strings.HasSuffix(f.path, ".json") {
		_, ours := pluginProgram(raw)
		return ours
	}
	var doc struct{ Description string }
	return json.Unmarshal(bytes.TrimPrefix(raw, []byte("\xef\xbb\xbf")), &doc) == nil && strings.HasPrefix(doc.Description, moduleSays)
}

// ---- doctor -----------------------------------------------------------------

const (
	moduleSees  = "what /rename, /btw, /subtask and a recap send"
	moduleWorks = "looks at every request that Claude Code itself sends, also at " + moduleSees
	// What cannot be seen in a file.
	moduleUnless = ". Not so with a Team or Enterprise login: Claude Code then asks only a module that is set up with 'claimtag agents install claude-code --system', and where an organisation sends its settings from a server, only one that the organisation has set up"
)

// claudeModule says whether anything looks at the requests of which Claude Code
// tells no hook. settings are the user's own; plugin, user and system are the
// ways in which claimtag is set up here.
func (d *doctor) claudeModule(settings map[string]any, plugin, user, system bool) (looks bool) {
	const nobody = ". So nobody looks at " + moduleSees
	const flawed = "Claude Code: claimtag's module is not there, is not the one of this version, or starts a program that is gone ("
	file := systemSetups["claude-code"].file()
	by := claudeManaged(filepath.Dir(filepath.Dir(file)))
	on, _ := settings["enabledPlugins"].(map[string]any)
	switch {
	case system:
		if path := moduleFlaw(func(r runner) []hookFile { return moduleOfSystem(r, file) }); path != "" {
			d.add("warn", flawed+path+")"+nobody, "Run 'claimtag agents install claude-code --system' again.")
		} else {
			d.add("ok", "Claude Code: claimtag's module "+moduleWorks+" ("+systemModuleDir(file)+")", "")
			return true
		}
	case !plugin && !user:
	case by != "":
		d.add("warn", "Claude Code: this machine has settings of an administrator ("+by+"), and with them Claude Code asks no module of yours about its own requests"+nobody,
			"Set claimtag up for every user of this machine: claimtag agents install claude-code --system")
	case plugin:
		d.add("ok", "Claude Code: the module of the plugin "+moduleWorks+moduleUnless, "")
		return true
	case on[userModule] == false:
		d.add("warn", "Claude Code: claimtag's module is switched off in your settings"+nobody, "Take "+userModule+" out of enabledPlugins in that file.")
	default:
		if path := moduleFlaw(func(r runner) []hookFile { return moduleOfUser(r, scope{user: true, dir: d.home}) }); path != "" {
			d.add("warn", flawed+path+")"+nobody, "Run 'claimtag agents install claude-code --user' again.")
		} else {
			d.add("ok", "Claude Code: claimtag's module "+moduleWorks+moduleUnless, "")
			return true
		}
	}
	return false
}

// moduleFlaw names the first file of the module with which something is wrong.
func moduleFlaw(files func(r runner) []hookFile) string {
	first := files(runner{})[0]
	program, _ := first.startedBy()
	if _, err := os.Stat(program); err != nil && filepath.IsAbs(program) {
		return first.path
	}
	if changes := changesFor(files(runner{program: program}), scope{user: true}); len(changes) > 0 {
		return changes[0].path
	}
	return ""
}

// claudeManaged names a file in the administrator's folder with which this
// machine counts as managed.
func claudeManaged(dir string) string {
	files, _ := filepath.Glob(filepath.Join(dir, "managed-settings.d", "*.json"))
	for _, path := range append([]string{filepath.Join(dir, "managed-settings.json"), filepath.Join(dir, "managed-mcp.json")}, files...) {
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}
