package buildinfo

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"testing"
)

// Every part of the project carries the version of the release it belongs
// to: the programs, the two editor plugins, the browser extension and the
// two plugins for AI tools. They are released together, so they must agree.
// A part that lags behind would be shipped under an old number, and a user
// could not tell which release a file came from.
func TestEveryPartCarriesTheSameVersion(t *testing.T) {
	root := filepath.Join("..", "..")
	read := func(parts ...string) string {
		t.Helper()
		raw, err := os.ReadFile(filepath.Join(append([]string{root}, parts...)...))
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	inJSON := func(parts ...string) string {
		t.Helper()
		var m struct {
			Version string `json:"version"`
		}
		if err := json.Unmarshal([]byte(read(parts...)), &m); err != nil {
			t.Fatalf("%s: %v", filepath.Join(parts...), err)
		}
		return m.Version
	}
	find := func(pattern string, parts ...string) string {
		t.Helper()
		m := regexp.MustCompile(pattern).FindStringSubmatch(read(parts...))
		if m == nil {
			t.Fatalf("%s: no line like %s", filepath.Join(parts...), pattern)
		}
		return m[1]
	}

	// The programs say "-dev" between releases; a release build sets the number.
	programs := find(`(?m)^var Version = "([^"]+)"$`, "internal", "daemon", "daemon.go")
	m := regexp.MustCompile(`^(\d+\.\d+\.\d+)-dev$`).FindStringSubmatch(programs)
	if m == nil {
		t.Fatalf("the programs' version is %q, want a number followed by -dev", programs)
	}
	want := m[1]

	for name, got := range map[string]string{
		"the file-open guard (cmd/claimtag-guard)":       find(`(?m)^var version = "([^"]+)"$`, "cmd", "claimtag-guard", "main_linux.go"),
		"the browser extension (extension/package.json)": inJSON("extension", "package.json") + "-dev",
		"the VS Code plugin":                             inJSON("editors", "vscode", "package.json") + "-dev",
		"the JetBrains plugin":                           find(`(?m)^version = "([^"]+)"$`, "editors", "jetbrains", "build.gradle.kts") + "-dev",
		"the Claude Code plugin":                         inJSON("plugins", "claude-code", ".claude-plugin", "plugin.json") + "-dev",
		"the Codex plugin":                               inJSON("plugins", "codex", ".codex-plugin", "plugin.json") + "-dev",
		"the packages that make builds by default":       find(`(?m)^\s+version = sys\.argv\[1\] if len\(sys\.argv\) > 1 else "([^"]+)"$`, "packaging", "build-packages.py") + "-dev",
		"the Makefile's packages":                        find(`build-packages\.py \$\(or \$\(VERSION\),([0-9.]+)\)`, "Makefile") + "-dev",
	} {
		if got != want+"-dev" {
			t.Errorf("%s carries %q, the programs carry %q", name, got, want+"-dev")
		}
	}
	// The scripts that build from source name the Go that go.mod asks for.
	goVersion := find(`(?m)^go (\d+\.\d+(?:\.\d+)?)$`, "go.mod")
	for _, script := range []string{"install.sh", "install.ps1"} {
		for _, m := range regexp.MustCompile(`Go (\d+\.\d+\.\d+) or newer`).FindAllStringSubmatch(read("scripts", script), -1) {
			if m[1] != goVersion {
				t.Errorf("scripts/%s asks for Go %s, go.mod for %s", script, m[1], goVersion)
			}
		}
		if !regexp.MustCompile(`Go (is needed|\d)`).MatchString(read("scripts", script)) {
			t.Errorf("scripts/%s no longer says which Go it needs", script)
		}
	}
	// The npm package's file in the tree is a form: the build fills in the
	// number. It must not look like a release.
	if got := inJSON("packaging", "npm", "package.json"); got != "0.0.0" {
		t.Errorf("packaging/npm/package.json carries %q; the build sets the number, the file says 0.0.0", got)
	}
}
