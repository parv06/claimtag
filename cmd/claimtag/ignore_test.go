package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"claimtag/internal/detect"
	"claimtag/internal/hook"
)

// ignoreProject is an empty project, with a home folder and a folder for the
// vault that belong to the test.
func ignoreProject(t *testing.T) (project, vault string) {
	t.Helper()
	atHome(t)
	vault = t.TempDir()
	t.Setenv("CLAIMTAG_HOME", vault)
	project, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return project, vault
}

func TestIgnoreFilesTable(t *testing.T) {
	plain := regexp.MustCompile(`^\.[a-z]+$`)
	var names, kinds []string
	for _, f := range ignoreFiles {
		if !plain.MatchString(f.name) || slices.Contains(names, f.name) || f.tool == "" {
			t.Errorf("%q, for %q: not a file at the top of a project, there twice, or for no tool", f.name, f.tool)
		}
		names = append(names, f.name)
		if len(kinds) == 0 || kinds[len(kinds)-1] != f.keeps {
			if slices.Contains(kinds, f.keeps) {
				t.Errorf("%s stands apart from the others that are %q", f.name, f.keeps)
			}
			kinds = append(kinds, f.keeps)
		}
	}
	// Files in which the key files must not be listed. In claimtag's own list
	// claimtag itself would guess at nothing in them. The next two are read by
	// git and by the owner's search programs. With the last, Kilo Code asks
	// less than without it: see the comment at the table.
	for _, name := range []string{detect.IgnoreFile, ".gitignore", ".ignore", ".kilocodeignore"} {
		if slices.Contains(names, name) {
			t.Errorf("%s is in the table", name)
		}
	}
}

func TestIgnoreSync(t *testing.T) {
	project, vault := ignoreProject(t)
	// One protected path lies in the project. One file is there already, with
	// an older block and with lines of the owner above and below it.
	os.WriteFile(filepath.Join(vault, "protected-paths"), []byte(filepath.Join(project, "deploy-keys")+"\n"), 0o600)
	mine := filepath.Join(project, ".geminiignore")
	os.WriteFile(mine, []byte("node_modules/\n"+blockStart+"\n*.old\n"+blockEnd+"\n!tests/cert.pem\n"), 0o644)
	sync := func(args ...string) string {
		t.Helper()
		out, err := quiet(t, func() error { return cmdIgnore(append([]string{"sync", "--project", project}, args...)) })
		if err != nil {
			t.Fatal(err)
		}
		return out
	}

	// The change is shown first: each file once, with its tool, below what
	// becomes of the files it lists.
	out := sync()
	if !strings.Contains(out, "Nothing was written") || len(filesIn(t, project)) != 1 {
		t.Errorf("without a yes: %s", out)
	}
	for _, f := range ignoreFiles {
		at, under := strings.Index(out, "\n    "+f.name+" "), strings.Index(out, "\n  "+f.keeps+"\n")
		if at < 0 || under < 0 || under > at || strings.Count(out, f.keeps) != 1 || !strings.Contains(out[at:], " "+f.tool) {
			t.Errorf("%s, for %s, is not shown below %q", f.name, f.tool, f.keeps)
		}
	}
	if !strings.Contains(out, ".geminiignore   Gemini CLI; your lines in it stay\n") {
		t.Errorf("the file that is there is shown like a new one: %s", out)
	}

	sync("--yes")
	written := filesIn(t, project)
	if len(written) != len(ignoreFiles) {
		t.Errorf("%d files were written, %d are in the table", len(written), len(ignoreFiles))
	}
	for _, f := range ignoreFiles {
		text := written[f.name]
		if strings.Count(text, blockStart) != 1 || !strings.Contains(text, "\n*.pem\n") || !strings.Contains(text, "\n/deploy-keys/\n") || strings.Contains(text, "*.old") {
			t.Errorf("%s does not hold the block of today, once: %q", f.name, text)
		}
		// It holds masks, and the tools have to read it.
		if strings.Contains(text, "\n.env\n") {
			t.Errorf("%s lists .env", f.name)
		}
	}
	if text := written[".geminiignore"]; !strings.HasPrefix(text, "node_modules/\n"+blockStart) || !strings.HasSuffix(text, "\n"+blockEnd+"\n!tests/cert.pem\n") {
		t.Errorf("the owner's lines moved: %q", text)
	}
	if out := sync("--yes"); !strings.Contains(out, "Nothing to write") {
		t.Errorf("a second run wrote again: %s", out)
	}
}

// An ignore file is for the tool that reads it. claimtag looks into a file
// that is listed there as into any other; its own list alone sets files aside.
func TestIgnoreFilesSetNothingAside(t *testing.T) {
	project, _ := ignoreProject(t)
	file, word := filepath.Join(project, "config.yaml"), "Nutmeg"+"84!FAKE"
	content := "db:\n  password: " + word + "\n"
	os.WriteFile(file, []byte(content), 0o600)
	raw, _ := json.Marshal(map[string]any{"hook_event_name": "PostToolUse", "cwd": project, "tool_name": "Read", "tool_input": map[string]any{"file_path": file},
		"tool_response": map[string]any{"type": "text", "file": map[string]any{"filePath": file, "content": content, "numLines": 2}}})
	// What a scan of the project finds, and whether the hook hides the
	// password from a tool that reads the file.
	look := func() (found int, hidden bool) {
		t.Helper()
		s := &scanner{vault: "absent", names: map[string]string{}}
		if err := s.project(project, readIgnore(project, nil)); err != nil {
			t.Fatal(err)
		}
		for _, f := range s.findings {
			if f.Path == "config.yaml" {
				found++
			}
		}
		out := string(hook.Run("claude-code", raw, hook.Hint{}, &quietVault{}, policy()).Stdout)
		return found, strings.Contains(out, "[hidden by claimtag: a value (1)]") && !strings.Contains(out, word)
	}

	for _, f := range ignoreFiles {
		os.WriteFile(filepath.Join(project, f.name), []byte("*\n"), 0o644)
	}
	if found, hidden := look(); found != 1 || !hidden || detect.SetAside(file) {
		t.Errorf("listed in the files of every tool: %d findings, hidden %v", found, hidden)
	}
	os.WriteFile(filepath.Join(project, detect.IgnoreFile), []byte("*\n"), 0o644)
	if found, hidden := look(); found != 0 || hidden || !detect.SetAside(file) {
		t.Errorf("listed in claimtag's own file: %d findings, hidden %v", found, hidden)
	}
}

// The document says of each file what it stops and what it does not.
func TestIgnoreFilesAreInTheDocument(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "docs", "INTEGRATIONS.md"))
	if err != nil {
		t.Fatal(err)
	}
	_, section, _ := strings.Cut(string(raw), "\n## Ignore files\n")
	section, _, _ = strings.Cut(section, "\n## ")
	for _, f := range ignoreFiles {
		if !strings.Contains(section, "\n| `"+f.name+"` | "+f.tool+" | ") {
			t.Errorf("the section has no row for %s, or another tool in it than %q", f.name, f.tool)
		}
	}
	if n := strings.Count(section, "\n| `."); n != len(ignoreFiles) {
		t.Errorf("the section has %d rows for %d files", n, len(ignoreFiles))
	}
}
