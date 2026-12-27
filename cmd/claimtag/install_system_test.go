package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// at puts the file for the whole machine into a folder of the test.
func at(t *testing.T, name, file string) {
	t.Helper()
	was := systemSetups[name]
	now := was
	now.file = func() string { return file }
	systemSetups[name] = now
	t.Cleanup(func() { systemSetups[name] = was })
}

func readDoc(t *testing.T, file string) map[string]any {
	t.Helper()
	raw, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("%s: %v", file, err)
	}
	return doc
}

// The settings for every user hold the same hooks as the plugin, and what a
// plugin cannot carry.
func TestSystemSettingsOfClaudeCode(t *testing.T) {
	file := filepath.Join(t.TempDir(), "claude-code", "managed-settings.d", "50-claimtag.json")
	at(t, "claude-code", file)
	changes, err := systemChanges("claude-code", "/usr/bin/claimtag")
	if err != nil || len(changes) != 4+1 || changes[4].path != file { // the module first, and then what names it
		t.Fatal(changes, err)
	}
	if err := applyChanges(changes, true); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" {
		public := []string{file, filepath.Dir(file), filepath.Dir(filepath.Dir(file))}
		for _, c := range changes[:4] {
			for p := c.path; p != filepath.Dir(filepath.Dir(file)); p = filepath.Dir(p) {
				public = append(public, p)
			}
		}
		for _, p := range public {
			if info, err := os.Stat(p); err != nil || info.Mode().Perm()&0o444 != 0o444 {
				t.Errorf("%s cannot be read by every user: %v %v", p, info.Mode(), err)
			}
		}
	}
	doc := readDoc(t, file)
	plugin := readDoc(t, filepath.Join("..", "..", "plugins", "claude-code", "hooks", "hooks.json"))

	// The program is named with its full path; all else is what the plugin says.
	raw, _ := json.Marshal(doc["hooks"])
	var hooks any
	json.Unmarshal([]byte(strings.ReplaceAll(string(raw), "/usr/bin/claimtag", "claimtag")), &hooks)
	if !reflect.DeepEqual(hooks, plugin["hooks"]) {
		t.Errorf("the hooks differ from the plugin's:\n%v\n%v", hooks, plugin["hooks"])
	}
	if env := doc["env"].(map[string]any); env["CLAUDE_CODE_DISABLE_FILE_MENTIONS"] != "1" {
		t.Errorf("env: %v", env)
	}
	if doc["respondToBashCommands"] != false {
		t.Errorf("respondToBashCommands: %v", doc["respondToBashCommands"])
	}
	deny := doc["permissions"].(map[string]any)["deny"].([]any)
	for _, want := range []string{"Read(~/.ssh/**)", "Edit(~/.aws/**)", "Read(~/.config/gcloud/**)"} {
		found := false
		for _, r := range deny {
			found = found || r == want
		}
		if !found {
			t.Errorf("no rule %s in %v", want, deny)
		}
	}

	if again, err := systemChanges("claude-code", "/usr/bin/claimtag"); err != nil || len(again) != 0 {
		t.Errorf("a second run would write again: %v %v", again, err)
	}
	// The settings and the module name the program.
	if moved, err := systemChanges("claude-code", "/usr/local/bin/claimtag"); err != nil || len(moved) != 2 {
		t.Errorf("a program in another place changes nothing: %v %v", moved, err)
	}
}

// Claude Code takes the module for the organisation's own only when each file
// leads to the next one: the settings to the marketplace, that to the plugin,
// and that to the module.
func TestModuleForEveryUser(t *testing.T) {
	top := filepath.Join(t.TempDir(), "claude-code")
	at(t, "claude-code", filepath.Join(top, "managed-settings.d", "50-claimtag.json"))
	changes, err := systemChanges("claude-code", "/usr/bin/claimtag")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := quiet(t, func() error { return applyChanges(changes, true) }); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	in := func(doc map[string]any, keys ...string) any {
		var v any = doc
		for _, k := range keys {
			m, ok := v.(map[string]any)
			if !ok {
				t.Fatalf("no %v in %v", keys, doc)
			}
			v = m[k]
		}
		return v
	}
	settings := readDoc(t, filepath.Join(top, "managed-settings.d", "50-claimtag.json"))
	source, _ := in(settings, "extraKnownMarketplaces", systemMarket, "source").(map[string]any)
	market, _ := source["path"].(string)
	if source["source"] != "directory" || !filepath.IsAbs(market) || filepath.Dir(market) != top {
		t.Fatalf("the marketplace is %v", source)
	}
	if in(settings, "enabledPlugins", systemPlugin+"@"+systemMarket) != true {
		t.Errorf("the plugin is not switched on: %v", settings["enabledPlugins"])
	}
	list := readDoc(t, filepath.Join(market, ".claude-plugin", "marketplace.json"))
	entry, _ := in(list, "plugins").([]any)[0].(map[string]any)
	rel, _ := entry["source"].(string)
	if list["name"] != systemMarket || entry["name"] != systemPlugin || !strings.HasPrefix(rel, "./") {
		t.Fatalf("the list says %v", list)
	}
	plugin := filepath.Join(market, filepath.FromSlash(rel))
	if doc := readDoc(t, filepath.Join(plugin, ".claude-plugin", "plugin.json")); doc["name"] != systemPlugin {
		t.Errorf("the plugin is called %v", doc["name"])
	}
	modules, _ := in(readDoc(t, filepath.Join(plugin, "hooks", "hooks.json")), "modules").([]any)
	if len(modules) != 1 {
		t.Fatalf("modules: %v", modules)
	}
	raw, err := os.ReadFile(filepath.Join(plugin, "hooks", filepath.FromSlash(modules[0].(string))))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(raw), "\nconst PROGRAM = \"/usr/bin/claimtag\"\n") != 1 || !strings.Contains(string(raw), "claimtag agents remove claude-code --system\n") {
		t.Errorf("the module begins\n%.600s", raw)
	}

	// Nothing of it stays, and what others have put beside it does.
	other := filepath.Join(top, "managed-settings.d", "60-other.json")
	os.WriteFile(other, []byte("{}\n"), 0o644)
	if out, err := quiet(t, func() error { return applyChanges(systemRemovals([]string{"claude-code"}), true) }); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	left := filesIn(t, top)
	if _, err := os.Stat(market); err == nil || len(left) != 1 {
		t.Errorf("left behind: %v (%v)", left, err)
	}
}

// Codex has one file for everybody's hooks: what is in it stays.
// The file is claimtag's own, but an administrator may have put something into
// it. An update wrote over that, and a removal deleted it, with the words
// "and nothing else".
func TestWhatOthersPutIntoTheSystemFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "managed-settings.d", "50-claimtag.json")
	at(t, "claude-code", file)
	set := func(program string) []change {
		t.Helper()
		changes, err := systemChanges("claude-code", program)
		if err != nil {
			t.Fatal(err)
		}
		if len(changes) == 0 {
			return nil
		}
		if out, err := quiet(t, func() error { return applyChanges(changes, true) }); err != nil {
			t.Fatalf("%v\n%s", err, out)
		}
		return changes
	}
	set("/opt/old/claimtag")
	raw, _ := os.ReadFile(file)
	for old, more := range map[string]string{
		"\"enabledPlugins\": {\n": "\"enabledPlugins\": {\n    \"ours@company\": true,\n",
		"{\n":                     "{\n  \"companyAnnouncements\": [\"hello\"],\n",
		"\"PreToolUse\": [\n":     "\"PreToolUse\": [\n      {\"hooks\": [{\"type\": \"command\", \"command\": \"/opt/audit\"}]},\n",
		"\"deny\": [\n":           "\"deny\": [\n      \"Read(/srv/**)\",\n",
	} {
		if !strings.Contains(string(raw), old) {
			t.Fatalf("no %q in %s", old, raw)
		}
		raw = []byte(strings.Replace(string(raw), old, more, 1))
	}
	os.WriteFile(file, raw, 0o644)
	if changes := set("/opt/old/claimtag"); len(changes) != 0 {
		t.Errorf("nothing is new, and it was written: %v", changes[0].summary)
	}
	set("/opt/new/claimtag")
	now, _ := os.ReadFile(file)
	if string(now) != strings.ReplaceAll(string(raw), "/opt/old/", "/opt/new/") {
		t.Errorf("an update changed more than the program:\n%s", now)
	}
	if _, err := quiet(t, func() error { return applyChanges(systemRemovals([]string{"claude-code"}), true) }); err != nil {
		t.Fatal(err)
	}
	now, _ = os.ReadFile(file)
	if text := string(now); strings.Contains(text, "claimtag") || strings.Count(text, "hello")+strings.Count(text, "/opt/audit")+strings.Count(text, "Read(/srv/**)")+strings.Count(text, "ours@company") != 4 {
		t.Errorf("after the removal:\n%s", now)
	}
}

func TestSystemHooksOfCodex(t *testing.T) {
	file := filepath.Join(t.TempDir(), "hooks.json")
	at(t, "codex", file)
	os.WriteFile(file, []byte(`{"description":"theirs","hooks":{"Stop":[{"hooks":[{"type":"command","command":"/opt/audit"}]}],"PreToolUse":[{"matcher":"^Bash$","hooks":[{"type":"command","command":"/opt/audit"}]}]}}`), 0o644)
	changes, err := systemChanges("codex", "/opt/our tools/claimtag")
	if err != nil || len(changes) != 2 { // the second is for the switches: see pins_test.go
		t.Fatal(changes, err)
	}
	if err := applyChanges(changes, true); err != nil {
		t.Fatal(err)
	}
	doc := readDoc(t, file)
	hooks := doc["hooks"].(map[string]any)
	var events []string
	for e := range hooks {
		events = append(events, e)
	}
	sort.Strings(events)
	if !reflect.DeepEqual(events, []string{"PostToolUse", "PreCompact", "PreToolUse", "SessionStart", "Stop", "SubagentStop", "UserPromptSubmit"}) || doc["description"] != "theirs" || len(hooks["PreToolUse"].([]any)) != 2 || len(hooks["Stop"].([]any)) != 2 {
		t.Fatalf("%v", doc)
	}
	raw, _ := json.Marshal(hooks)
	want := `'/opt/our tools/claimtag' hook --agent codex`
	if runtime.GOOS == "windows" {
		want = `\"/opt/our tools/claimtag\" hook --agent codex`
	}
	if strings.Count(string(raw), want) != 7 {
		t.Errorf("the command: %s", raw)
	}
	if again, err := systemChanges("codex", "/opt/our tools/claimtag"); err != nil || len(again) != 0 {
		t.Errorf("a second run would write again: %v %v", again, err)
	}
}

// Taking them out: claimtag's own file goes, and in the one that everybody
// shares the rest stays as it was, for the same readers.
func TestRemoveSystemHooks(t *testing.T) {
	dir := t.TempDir()
	claude, codex := filepath.Join(dir, "managed-settings.d", "50-claimtag.json"), filepath.Join(dir, "hooks.json")
	at(t, "claude-code", claude)
	at(t, "codex", codex)
	theirs := "{\n  \"hooks\": {\n    \"Stop\": [\n      {\n        \"hooks\": []\n      }\n    ]\n  }\n}\n"
	os.WriteFile(codex, []byte(theirs), 0o644)
	for _, name := range []string{"claude-code", "codex"} {
		changes, err := systemChanges(name, "/usr/bin/claimtag")
		if err != nil {
			t.Fatal(err)
		}
		quiet(t, func() error { return applyChanges(changes, true) })
	}
	if out, err := quiet(t, func() error { return removeSystem("all", false) }); err != nil || !strings.Contains(out, "delete this file") || !strings.Contains(out, "Nothing was written") {
		t.Errorf("without a yes: %v\n%s", err, out)
	}
	if _, err := os.Stat(claude); err != nil {
		t.Error("the file went without a yes")
	}
	if _, err := quiet(t, func() error { return removeSystem("all", true) }); err != nil {
		t.Error(err)
	}
	if _, err := os.Stat(claude); err == nil {
		t.Error("the file of Claude Code is still there")
	}
	raw, _ := os.ReadFile(codex)
	info, err := os.Stat(codex)
	if string(raw) != theirs || err != nil || runtime.GOOS != "windows" && info.Mode().Perm() != 0o644 {
		t.Errorf("the file of Codex: %v %v\n%s", info.Mode(), err, raw)
	}
	if out, err := quiet(t, func() error { return removeSystem("codex", true) }); err != nil || !strings.Contains(out, "Nothing to take out") {
		t.Errorf("a second time: %v\n%s", err, out)
	}
	if err := removeSystem("kiro", true); err == nil {
		t.Error("a tool without such a file")
	}
}

// A program in one user's home folder is of no use to the others.
func TestProgramForEverybody(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	inside := filepath.Join(home, "bin", "claimtag")
	os.MkdirAll(filepath.Dir(inside), 0o755)
	os.WriteFile(inside, nil, 0o755)
	if _, err := forEverybody(inside); err == nil || !strings.Contains(err.Error(), "home folder of one user") {
		t.Errorf("a program in the home folder: %v", err)
	}
	if err := installSystem("kiro", true); err == nil || !strings.Contains(err.Error(), "claude-code and codex") {
		t.Errorf("a tool without such a file: %v", err)
	}
}

// doctor says when the hooks for everybody start a program that is gone:
// Claude Code stops every prompt then.
func TestDoctorOnSystemHooks(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "50-claimtag.json")
	at(t, "claude-code", file)
	d := &doctor{home: dir, project: dir}
	if d.systemHooks("claude-code", "Claude Code") || len(d.checks) != 0 {
		t.Fatalf("nothing is there: %v", d.checks)
	}
	program := filepath.Join(dir, "claimtag")
	changes, err := systemChanges("claude-code", program)
	if err != nil {
		t.Fatal(err)
	}
	applyChanges(changes, true)
	if !d.systemHooks("claude-code", "Claude Code") || d.checks[0].Level != "fail" {
		t.Errorf("the program is gone: %v", d.checks)
	}
	os.WriteFile(program, nil, 0o755)
	d.checks = nil
	if !d.systemHooks("claude-code", "Claude Code") || d.checks[0].Level != "ok" {
		t.Errorf("all is there: %v", d.checks)
	}
}
