package main

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestPluginFile(t *testing.T) {
	modules := regexp.MustCompile(`^import .* from 'node:(child_process|fs|os|path|zlib)';$`)
	for tool := range pluginTools {
		for _, strict := range []bool{false, true} {
			for _, program := range []string{"claimtag", `C:\Program Files\claimtag\claimtag.exe`, "/it's \"odd\"\\n\n\u2028*/</script>/claimtag"} {
				raw, err := pluginFile(tool, program, strict)
				if err != nil {
					t.Fatal(err)
				}
				text := string(raw)
				if !strings.HasPrefix(text, pluginMark+" ") || strings.Contains(text, "\r") || !strings.HasSuffix(text, "}\n") {
					t.Errorf("%s: the file does not begin or end as it should", tool)
				}
				value := func(name string) string {
					_, rest, _ := strings.Cut(text, "\nconst "+name+" = ")
					line, _, _ := strings.Cut(rest, ";\n")
					return line
				}
				var gotProgram, gotTool string
				if json.Unmarshal([]byte(value("PROGRAM")), &gotProgram) != nil || gotProgram != program {
					t.Errorf("%s: PROGRAM is %s", tool, value("PROGRAM"))
				}
				if json.Unmarshal([]byte(value("AGENT")), &gotTool) != nil || gotTool != tool {
					t.Errorf("%s: AGENT is %s", tool, value("AGENT"))
				}
				if value("STRICT") != fmt.Sprint(strict) {
					t.Errorf("%s: STRICT is %s", tool, value("STRICT"))
				}
				remove := "run: claimtag agents remove " + tool + "\n"
				if strict {
					remove = "run: claimtag agents remove " + tool + " --user\n"
				}
				if !strings.Contains(text, remove) {
					t.Errorf("%s: the file does not say how to take it out", tool)
				}
				// Nothing but a few of Node's own modules, all named at the top,
				// and nothing that talks to a network.
				top := true
				for n, line := range strings.Split(text, "\n") {
					switch imported := strings.HasPrefix(line, "import "); {
					case imported && (!top || !modules.MatchString(line)):
						t.Errorf("%s:%d: %s", tool, n+1, line)
					case !imported && line != "" && !strings.HasPrefix(line, "//"):
						top = false
					}
				}
				for _, word := range []string{"import(", "require(", "fetch(", "eval(", "XMLHttpRequest", "WebSocket("} {
					if strings.Contains(text, word) {
						t.Errorf("%s: the file has %s", tool, word)
					}
				}
				if n := strings.Count(text, "\nexport default "); n != 1 {
					t.Errorf("%s: %d default exports", tool, n)
				}
				if again, _ := pluginFile(tool, program, strict); string(again) != text {
					t.Errorf("%s: the same arguments give another file", tool)
				}
			}
		}
	}
	for _, c := range []struct{ tool, program string }{{"claude-code", "claimtag"}, {"", "claimtag"}, {"amp", ""}, {"amp", "/opt/\xff/claimtag"}} {
		if raw, err := pluginFile(c.tool, c.program, true); err == nil || raw != nil {
			t.Errorf("%q with the program %q gives a file", c.tool, c.program)
		}
	}
}

// The plugin files run in Node, in the hands of imitated AI tools and with a
// program that stands in for claimtag. See pluginfiles/test.
func TestPluginFilesInNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("there is no node")
	}
	// Older ones take a .js file for a module only next to a package.json.
	version, _ := exec.Command(node, "--version").Output()
	var major, minor int
	fmt.Sscanf(string(version), "v%d.%d", &major, &minor)
	if major < 22 || major == 22 && minor < 7 {
		t.Skipf("node %s is too old for these tests", strings.TrimSpace(string(version)))
	}

	dir := t.TempDir()
	bin := filepath.Join(dir, "it's here")
	program := filepath.Join(bin, "claimtag")
	if runtime.GOOS == "windows" {
		program += ".exe"
	}
	if out, err := exec.Command("go", "build", "-o", program, "./pluginfiles/test/standin.go").CombinedOutput(); err != nil {
		t.Fatalf("the program that stands in for claimtag: %v\n%s", err, out)
	}

	write := func(name, tool, program string, strict bool, changes ...string) {
		raw, err := pluginFile(tool, program, strict)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		for i := 0; i < len(changes); i += 2 {
			if strings.Count(text, changes[i]) != 1 {
				t.Fatalf("the plugin file for %s does not say %q", tool, changes[i])
			}
			text = strings.Replace(text, changes[i], changes[i+1], 1)
		}
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for tool := range pluginTools {
		// How long the plugin waits. On a busy computer the answer that is
		// meant to come needs its time.
		var patient []string
		hasty := []string{"const QUICK = 10_000;", "const QUICK = 400;", "const LONG = 20_000;", "const LONG = 400;"}
		if tool == "cline" {
			patient, hasty = []string{"const LIMIT = 2_500;", "const LIMIT = 60_000;"}, nil
		}
		for _, strict := range []bool{false, true} {
			name, by := tool+".open", "claimtag"
			if strict {
				name, by = tool+".strict", program
			}
			write(name+".works.js", tool, by, strict, patient...)
			write(name+".slow.js", tool, by, strict, hasty...)
			write(name+".missing.js", tool, filepath.Join(dir, "gone", "claimtag"), strict)
			write(name+".absent.js", tool, "claimtag-of-nobody", strict)
		}
	}
	const last = "\nexport default "
	inside := "\nexport { check, find, json, noted, run, take };\n" + last
	write("core.strict.works.js", "amp", program, true, last, inside)
	write("core.open.works.js", "amp", program, false, last, inside)

	home := filepath.Join(dir, "home")
	if err := os.Mkdir(home, 0o700); err != nil {
		t.Fatal(err)
	}
	tests, _ := filepath.Glob("pluginfiles/test/*.test.mjs")
	if len(tests) < 4 {
		t.Fatalf("the tests in JavaScript are not all here: %v", tests)
	}
	cmd := exec.Command(node, append([]string{"--test"}, tests...)...)
	cmd.Env = append(os.Environ(), "CLAIMTAG_PLUGIN_FILES="+dir, "HOME="+home, "USERPROFILE="+home,
		"PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.WaitDelay = 5 * time.Second
	timer := time.AfterFunc(5*time.Minute, func() { cmd.Process.Kill() })
	defer timer.Stop()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Errorf("%v\n%s", err, out)
	}
}
