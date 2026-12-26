package main

import (
	"encoding/csv"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"testing"

	"claimtag/internal/hook"
)

// tree makes files in a folder; a name that ends in a slash is a folder.
func tree(t *testing.T, files ...string) string {
	t.Helper()
	top := hook.Real(t.TempDir())
	for _, name := range files {
		name, text, _ := strings.Cut(name, "=")
		path := filepath.Join(top, filepath.FromSlash(name))
		if strings.HasSuffix(name, "/") {
			os.MkdirAll(path, 0o755)
			continue
		}
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return top
}

func TestContainerCommand(t *testing.T) {
	c := container{image: "img", uid: 1000, gid: 100, project: "/work/a b", env: []string{"HOME=/h", "KEY=ctag_x"}, line: []string{"claimtag", "run", "--gate", "--", "claude", "-p", "it's"},
		binds: []bind{{from: "/work/a b", to: "/work/a b", writable: true}, {from: `/x,"y"`, to: "/run/claimtag"}}}
	want := []string{"docker", "run", "--rm", "--init", "--interactive", "--network", "none", "--user", "1000:100", "--cap-drop", "ALL", "--security-opt", "no-new-privileges",
		"--read-only", "--tmpfs", "/tmp:rw,exec,nosuid,nodev,mode=1777", "--pids-limit", "4096", "--log-driver", "none", "--workdir", "/work/a b",
		"--mount", "type=bind,src=/work/a b,dst=/work/a b", "--mount", `type=bind,"src=/x,""y""",dst=/run/claimtag,readonly`, "--env", "HOME=/h", "--env", "KEY=ctag_x",
		"img", "claimtag", "run", "--gate", "--", "claude", "-p", "it's"}
	if got := c.command(); !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
	if fields, err := csv.NewReader(strings.NewReader(c.binds[1].text())).Read(); err != nil || fields[1] != `src=/x,"y"` {
		t.Errorf("Docker would read %q (%v)", fields, err)
	}
	c.terminal = true
	if got := c.command(); !slices.Contains(got, "--tty") {
		t.Errorf("without a terminal: %q", got)
	}
	shown := c.String()
	if !strings.HasPrefix(shown, "docker run \\\n    --rm \\\n") || !strings.Contains(shown, "\n    --workdir '/work/a b' \\\n") || !strings.HasSuffix(shown, `img claimtag run --gate -- claude -p 'it'\''s'`) {
		t.Errorf("for a shell:\n%s", shown)
	}
}

func TestProjectFolder(t *testing.T) {
	top := tree(t, "home/.ssh/id=x", "home/.aws/", "home/work/app/main.go=x", "home/work/keys/prod=x", "home/other/", "elsewhere/")
	p := hook.NewPolicy(filepath.Join(top, "home"), []string{filepath.Join(top, "home/work/keys")})
	for dir, problem := range map[string]string{
		"home/work/app":  "",
		"home/other":     "",
		"elsewhere":      "",
		"home/work":      "work/keys, which is protected",
		"home":           "which is protected",
		".":              "which is protected",
		"home/.ssh":      "is a protected place",
		"home/work/keys": "is a protected place",
	} {
		got, err := projectFolder(p, filepath.Join(top, dir))
		switch {
		case problem == "" && (err != nil || got != filepath.Join(top, dir)):
			t.Errorf("%s: %q %v", dir, got, err)
		case problem != "" && (err == nil || !strings.Contains(filepath.ToSlash(err.Error()), problem)):
			t.Errorf("%s: %v", dir, err)
		}
	}
	// Without a single protected place the home folder is refused all the same.
	p.Protected = nil
	for _, dir := range []string{"home", "."} {
		if _, err := projectFolder(p, filepath.Join(top, dir)); err == nil || !strings.Contains(err.Error(), "home folder") {
			t.Errorf("%s: %v", dir, err)
		}
	}
	if err := os.Symlink(filepath.Join(top, "home/.ssh"), filepath.Join(top, "elsewhere/link")); err == nil {
		if _, err := projectFolder(p, filepath.Join(top, "elsewhere/link")); err != nil {
			t.Errorf("a link to a folder that is not protected: %v", err)
		}
		p = hook.NewPolicy(filepath.Join(top, "home"), nil)
		if _, err := projectFolder(p, filepath.Join(top, "elsewhere/link")); err == nil {
			t.Error("a link to a protected folder")
		}
	}
}

func TestGitPlaces(t *testing.T) {
	top := tree(t, ".git/config=x", ".git/modules/lib/config=x", "lib/.git=gitdir: ../.git/modules/lib", "a/b/c/.git/HEAD=x", "a/b/c/d/e/.git/HEAD=x", "node_modules/x/.git/config=x", "src/main.go=x")
	var got []string
	for _, g := range gitPlaces(top) {
		rel, _ := filepath.Rel(top, g)
		got = append(got, filepath.ToSlash(rel))
	}
	if want := []string{".git", "a/b/c/.git", "lib/.git"}; !slices.Equal(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestSelfStarting(t *testing.T) {
	top := tree(t, ".git/config=a", ".git/index=1", ".git/hooks/pre-commit=a", ".vscode/tasks.json=a", ".vscode/settings.json=a", "src/main.go=a", ".envrc=a", ".claude/worktrees/x/.vscode/tasks.json=a", "gone/.husky/pre-push=a")
	was := selfStarting(top)
	write := func(name, text string) {
		path := filepath.Join(top, filepath.FromSlash(name))
		os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if now := newerThan(was, selfStarting(top)); len(now) != 0 {
		t.Errorf("nothing was changed, and it names %q", now)
	}
	write(".git/index", "2")
	write(".git/hooks/pre-commit.sample", "b")
	write("src/main.go", "b")
	write(".claude/worktrees/x/.vscode/tasks.json", "b")
	write("node_modules/x/.vscode/tasks.json", "b")
	if now := newerThan(was, selfStarting(top)); len(now) != 0 {
		t.Errorf("none of these runs by itself: %q", now)
	}
	os.RemoveAll(filepath.Join(top, "gone"))
	write(".git/config", "b")
	write(".git/hooks/post-checkout", "b")
	write(".vscode/tasks.json", "b")
	write(".envrc", "b")
	write(".mcp.json", "b")
	write("deep/in/it/.git/HEAD", "b")
	write("deep/.claude/settings.json", "b")
	want := []string{".envrc", ".git/config", ".git/hooks/post-checkout", ".mcp.json", ".vscode/tasks.json", "deep/.claude/settings.json", "deep/in/it/.git"}
	now := newerThan(was, selfStarting(top))
	for i := range now {
		now[i] = filepath.ToSlash(now[i])
	}
	if !slices.Equal(now, want) {
		t.Errorf("got  %q\nwant %q", now, want)
	}
}

func TestPackageFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("--isolated is for Linux")
	}
	// Somebody's home folder with a package.json must never be taken for one.
	top := tree(t, "home/package.json={}", "home/.local/bin/codex=\x7fELF", "opt/codex/0.1/bin/codex=\x7fELF", "opt/codex/0.1/codex-package.json={}")
	for path, want := range map[string]string{
		"/usr/lib/node_modules/@google/gemini-cli/bundle/gemini.js":          "/usr/lib/node_modules/@google/gemini-cli",
		"/usr/lib/node_modules/tool/bin/tool.js":                             "/usr/lib/node_modules/tool",
		"/usr/lib/node_modules/@a/b/node_modules/@openai/codex/bin/codex.js": "/usr/lib/node_modules/@a/b/node_modules/@openai/codex",
		"/usr/lib/node_modules/tool":                                         "",
		top + "/home/.local/bin/codex":                                       "",
		top + "/opt/codex/0.1/bin/codex":                                     top + "/opt/codex/0.1",
		"/usr/bin/claude":                                                    "",
	} {
		if got := packageFolder(path); got != want {
			t.Errorf("%s: %q, want %q", path, got, want)
		}
	}
	single := top + "/home/.local/bin/codex"
	if b, start, err := installed("codex", single); err != nil || start != "codex" || b != (bind{from: single, to: "/usr/local/bin/codex"}) {
		t.Errorf("one program file: %+v %q %v", b, start, err)
	}
	if b, start, err := installed("codex", top+"/opt/codex/0.1/bin/codex"); err != nil || start != "/opt/codex/bin/codex" || b.from != top+"/opt/codex/0.1" || b.writable {
		t.Errorf("a package: %+v %q %v", b, start, err)
	}
	if b, start, err := installed("gemini", "/usr/lib/node_modules/@google/gemini-cli/bundle/gemini.js"); err != nil || start != "/opt/gemini/bundle/gemini.js" || toolName(start) != "gemini" {
		t.Errorf("from npm: %+v %q %v", b, start, err)
	}
	for tool, path := range map[string]string{"aider": single, "claude": top + "/home/package.json"} {
		if _, _, err := installed(tool, path); err == nil || !strings.Contains(err.Error(), "--image") {
			t.Errorf("%s: %v", tool, err)
		}
	}
}

func TestIsolatedHome(t *testing.T) {
	data := t.TempDir()
	t.Setenv("XDG_DATA_HOME", data)
	mask := "ctag_" + strings.Repeat("a", 6) + strings.Repeat("b", 20)
	home, passwd, err := isolatedHome("claude", []string{"ANTHROPIC_API_KEY=" + mask}, 1234, 99, true)
	if _, there := os.Stat(home); err != nil || there == nil || home != filepath.Join(data, "claimtag-isolated", "claude") {
		t.Errorf("only shown: %q %v %v", home, err, there)
	}
	if home, passwd, err = isolatedHome("claude", []string{"ANTHROPIC_API_KEY=" + mask}, 1234, 99, false); err != nil {
		t.Fatal(err)
	}
	if users, _ := os.ReadFile(passwd); !strings.Contains(string(users), "isolated:x:1234:99::/home/isolated:/bin/bash\n") || !strings.Contains(string(users), "root:x:0:0:") {
		t.Errorf("the users: %s", users)
	}
	state := filepath.Join(home, ".claude.json")
	var first struct {
		HasCompletedOnboarding bool
		CustomApiKeyResponses  struct{ Approved []string }
	}
	raw, _ := os.ReadFile(state)
	if err := json.Unmarshal(raw, &first); err != nil || !first.HasCompletedOnboarding || !slices.Equal(first.CustomApiKeyResponses.Approved, []string{strings.Repeat("b", 20)}) {
		t.Errorf("the first settings: %s %v", raw, err)
	}
	if fi, err := os.Stat(home); err != nil || runtime.GOOS != "windows" && fi.Mode().Perm() != 0o700 {
		t.Errorf("the home folder: %v %v", fi, err)
	}
	// What the tool has written there since then stays.
	os.WriteFile(state, []byte("later"), 0o600)
	if _, _, err := isolatedHome("claude", nil, 1234, 99, false); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(state); string(raw) != "later" {
		t.Errorf("the tool's settings were written over: %s", raw)
	}
	if home, _, err := isolatedHome("..", nil, 1, 1, false); err != nil || filepath.Base(home) != "tool" {
		t.Errorf("a name that leads elsewhere: %q %v", home, err)
	}
}

func TestForContainer(t *testing.T) {
	const sandbox, web = `-c sandbox_mode="danger-full-access" `, `-c web_search="disabled" `
	home := tree(t, "mine/.codex/config.toml=web_search = \"live\"\n", "other/.codex/config.toml=[a]\nweb_search = \"live\"\n")
	for line, want := range map[string]string{
		"codex": sandbox + web, "codex exec hi": sandbox + web, "codex exec --sandbox read-only hi": web, "codex -s read-only": web, "codex --sandbox=read-only": web,
		"codex -c sandbox_mode=\"read-only\"": web, "codex -csandbox_mode=\"read-only\"": web, "codex --dangerously-bypass-approvals-and-sandbox": web, "codex --yolo": web,
		"codex --search": sandbox, "codex -c web_search=\"live\"": sandbox, "codex --yolo -c web_search=\"indexed\"": "", "codex exec about web_search": sandbox,
	} {
		tool, rest, _ := strings.Cut(line, " ")
		if got := strings.Join(forContainer("codex", strings.Fields(line), home), " "); got != strings.TrimSpace(tool+" "+want+rest) {
			t.Errorf("%s: %s", line, got)
		}
	}
	if got := strings.Join(forContainer("codex", []string{"codex"}, home+"/mine"), " "); got != strings.TrimSpace("codex "+sandbox) {
		t.Errorf("with settings of its own: %s", got)
	}
	if got := strings.Join(forContainer("codex", []string{"codex"}, home+"/other"), " "); got != strings.TrimSpace("codex "+sandbox+web) {
		t.Errorf("with a word of the same name elsewhere: %s", got)
	}
	if got := forContainer("claude", []string{"claude", "-p"}, home); len(got) != 2 {
		t.Errorf("another tool: %q", got)
	}
}
