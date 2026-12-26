package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// The table of completions is written by hand. This test reads the
// program's own source and its list of commands, and fails when the table
// names a command, a second word or an option that the program does not
// have, or leaves one out.
func TestCompletionTableMatchesTheProgram(t *testing.T) {
	// Every command is in the table, and nothing else.
	for name := range commands {
		if _, ok := completions[name]; !ok {
			t.Errorf("the command %q is missing from the completions", name)
		}
	}
	for name := range completions {
		if _, ok := commands[name]; !ok {
			t.Errorf("the completions name %q, which is no command", name)
		}
	}

	// The second words are those the usage line gives as alternatives.
	word := regexp.MustCompile(`^[a-z][a-z-]*$`)
	for name, cmd := range commands {
		var subs []string
		for _, alt := range strings.Split(strings.TrimPrefix(cmd.usage, name), " | ") {
			if f := strings.Fields(alt); len(f) > 0 && word.MatchString(strings.TrimPrefix(f[0], "[")) {
				subs = append(subs, strings.TrimPrefix(f[0], "["))
			}
		}
		if got := completions[name].subs; got != strings.Join(subs, " ") {
			t.Errorf("%s: second words %q in the completions, %q in the usage line %q", name, got, strings.Join(subs, " "), cmd.usage)
		}
	}

	// The options are those the source defines after the command's
	// flag.NewFlagSet, the two shared ones included.
	newSet := regexp.MustCompile(`flag\.NewFlagSet\("([a-z-]+)`)
	define := regexp.MustCompile(`\.(?:Bool|String|Int|Duration)\("([A-Za-z0-9-]+)"|\.(?:BoolVar|StringVar|IntVar|DurationVar|Var)\([^,]+, "([A-Za-z0-9-]+)"`)
	inSource := map[string]map[string]bool{}
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) < 10 {
		t.Fatalf("the source files: %v, %v", files, err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		raw, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		current := ""
		for _, line := range strings.Split(string(raw), "\n") {
			if m := newSet.FindStringSubmatch(line); m != nil {
				current = m[1]
				if inSource[current] == nil {
					inSource[current] = map[string]bool{}
				}
				continue
			}
			if current == "" {
				continue
			}
			for _, m := range define.FindAllStringSubmatch(line, -1) {
				inSource[current][m[1]+m[2]] = true
			}
			if strings.Contains(line, "passFlag(") {
				inSource[current]["passphrase-fd"] = true
			}
			if strings.Contains(line, "pipeFlag(") {
				inSource[current]["allow-pipe"] = true
			}
		}
	}
	for name := range completions {
		var want []string
		for f := range inSource[name] {
			if len(f) == 1 {
				want = append(want, "-"+f)
			} else {
				want = append(want, "--"+f)
			}
		}
		got := strings.Fields(completions[name].flags)
		sort.Strings(want)
		sort.Strings(got)
		if strings.Join(got, " ") != strings.Join(want, " ") {
			t.Errorf("%s: options in the completions:\n  %s\nin the source:\n  %s", name, strings.Join(got, " "), strings.Join(want, " "))
		}
	}
	for name := range inSource {
		if _, ok := completions[name]; !ok {
			t.Errorf("the source defines options for %q, which the completions do not know", name)
		}
	}
}

// The package installs the two scripts as files. They are kept in the
// repository, so that building a package runs no program, and this test
// fails when they are not what the program prints now.
func TestCompletionFilesAreCurrent(t *testing.T) {
	for file, want := range map[string]string{
		"claimtag.bash": bashCompletion(),
		"_claimtag":     zshCompletion(),
	} {
		path := filepath.Join("..", "..", "packaging", "completions", file)
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		// A checkout on Windows may hold the file with other line ends.
		if strings.ReplaceAll(string(got), "\r\n", "\n") != want {
			shell := "bash"
			if file == "_claimtag" {
				shell = "zsh"
			}
			t.Errorf("%s is out of date: run  go run ./cmd/claimtag completion %s > packaging/completions/%s", path, shell, file)
		}
	}
}

// The bash script is run by bash: what it offers for a few lines.
func TestBashCompletionOffersTheRightWords(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil {
		t.Skip("no bash here")
	}
	script := filepath.Join(t.TempDir(), "claimtag.bash")
	if err := os.WriteFile(script, []byte(bashCompletion()), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(bash, "-n", script).CombinedOutput(); err != nil {
		t.Fatalf("bash does not accept the script: %v\n%s", err, out)
	}
	// Loading the script tells bash which function completes the command.
	out, err := exec.Command(bash, "-c", `source "$1"; complete -p claimtag`, "bash", script).CombinedOutput()
	if err != nil || strings.TrimSpace(string(out)) != "complete -o default -F _claimtag claimtag" {
		t.Fatalf("after loading, bash says: %q, %v", out, err)
	}
	for _, c := range []struct{ line, want string }{
		{"claimtag clip", "clipboard"},
		{"claimtag ma", "mask-file"},
		{"claimtag he", "help"},
		{"claimtag clipboard ", "watch copy install uninstall status"},
		{"claimtag tpm b", "bind"},
		{"claimtag bind NAME --al", "--alias --allow-private"},
		{"claimtag mask-file --w", "--whole-blocks"},
		{"claimtag log -", "-n --json"},
		{"claimtag add ", ""},            // a name: nothing to offer
		{"claimtag clipboard copy ", ""}, // the third word is a name as well
	} {
		words := strings.Split(c.line, " ")
		prog := `source "$1"; shift; COMP_WORDS=("$@"); COMP_CWORD=$((${#COMP_WORDS[@]}-1)); _claimtag; echo "${COMPREPLY[*]}"`
		out, err := exec.Command(bash, append([]string{"-c", prog, "bash", script}, words...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v\n%s", c.line, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != c.want {
			t.Errorf("%q: bash offers %q, want %q", c.line, got, c.want)
		}
	}
}

// The zsh script is read by zsh, and its function is run with the three
// completion commands replaced by ones that print what they were given.
func TestZshCompletionOffersTheRightWords(t *testing.T) {
	zsh, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("no zsh here")
	}
	script := filepath.Join(t.TempDir(), "_claimtag")
	if err := os.WriteFile(script, []byte(zshCompletion()), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(zsh, "-n", script).CombinedOutput(); err != nil {
		t.Fatalf("zsh does not accept the script: %v\n%s", err, out)
	}
	for _, c := range []struct{ line, want string }{
		{"claimtag ", "commands " + itoa(len(completions))},
		{"claimtag clipboard ", "watch copy install uninstall status"},
		{"claimtag tpm ", "status bind unbind"},
		{"claimtag bind NAME --", completions["bind"].flags},
		{"claimtag mask-file ", "files"},
		{"claimtag clipboard copy ", "files"},
	} {
		words := strings.Split(c.line, " ")
		prog := `compdef() { : }
compadd() { [[ $1 == -a ]] && print -- ${(P)2} }
_describe() { print -- commands ${#${(P)4}} }
_files() { print -- files }
script=$1; shift
words=("$@"); CURRENT=$#words
source $script
_claimtag`
		out, err := exec.Command(zsh, append([]string{"-f", "-c", prog, "zsh", script}, words...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("%q: %v\n%s", c.line, err, out)
		}
		if got := strings.TrimSpace(string(out)); got != c.want {
			t.Errorf("%q: zsh offers %q, want %q", c.line, got, c.want)
		}
	}
	// zsh's own completion system must take the script both ways: read as a
	// file of a folder on fpath, where the first line names the command, and
	// loaded with "source".
	dir := filepath.Dir(script)
	for how, prog := range map[string]string{
		"from fpath": `fpath=($1 $fpath); autoload -Uz compinit; compinit -u -D; print -- $_comps[claimtag]`,
		"sourced":    `autoload -Uz compinit; compinit -u -D; source $1/_claimtag; print -- $_comps[claimtag]`,
	} {
		out, err := exec.Command(zsh, "-f", "-c", prog, "zsh", dir).CombinedOutput()
		if err != nil || strings.TrimSpace(string(out)) != "_claimtag" {
			t.Errorf("%s: zsh completes claimtag with %q, want _claimtag (%v)", how, strings.TrimSpace(string(out)), err)
		}
	}
	// A help line with a quote or a colon must not end the list early.
	if got := zshText(`it's a: test\`); got != `it'\''s a\: test\\` {
		t.Errorf("zshText: %q", got)
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}
