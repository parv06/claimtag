package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

const precommitUsage = "precommit install | uninstall | status [--project DIR] [--hooks LIST] [--require-vault] [--yes]"

func init() {
	register("precommit", precommitUsage,
		"check every commit and push for secrets with hooks of git or Mercurial (each change is shown first)", cmdPrecommit)
}

const (
	hookBegin = "# >>> claimtag pre-commit >>>"
	hookEnd   = "# <<< claimtag pre-commit <<<"
)

// hookBlock is what goes into .git/hooks/pre-commit: see gitHook.block.
func hookBlock(requireVault bool) string { return gitHooks[0].block(requireVault) }

// shellScript says whether a hook file is a shell script that a block of sh
// can be put into.
func shellScript(content string) bool {
	first, _, _ := strings.Cut(content, "\n")
	if !strings.HasPrefix(first, "#!") {
		return false
	}
	for _, sh := range []string{"/sh", "/bash", "/dash", "/zsh", "/ksh", "env sh", "env bash", "env zsh"} {
		if strings.Contains(first, sh) {
			return true
		}
	}
	return false
}

// hookWithBlock returns the pre-commit hook's new content: see gitHook.with.
func hookWithBlock(old, block string) (string, error) { return gitHooks[0].with(old, block) }

// hookWithoutBlock takes the block out again.
func hookWithoutBlock(content string) string { return gitHooks[0].without(content) }

// hooksDir finds the hooks folder of the git repository that holds dir. It
// follows core.hooksPath, which tools like husky set.
func hooksDir(dir string) (string, error) {
	out, err := git(dir, 1<<16, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	hooks := strings.TrimRight(string(out), "\r\n")
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(dir, hooks)
	}
	return hooks, nil
}

// chosenHooks are the hooks that --hooks names; all of them when it is not
// given.
func chosenHooks(list string) ([]gitHook, error) {
	if strings.TrimSpace(list) == "" {
		return gitHooks, nil
	}
	var out []gitHook
	want := map[string]bool{}
	for _, name := range strings.Split(list, ",") {
		want[strings.TrimSpace(name)] = true
	}
	var names []string
	for _, h := range gitHooks {
		names = append(names, h.name)
		if want[h.name] {
			out = append(out, h)
			delete(want, h.name)
		}
	}
	for name := range want {
		return nil, fmt.Errorf("--hooks: %q is not one of %s", name, strings.Join(names, ", "))
	}
	return out, nil
}

// notRun says why git passes over a hook file that is there, or "". On
// Windows there is no such mark on a file, and git runs it.
func notRun(file string) string {
	info, err := os.Stat(file)
	if err != nil || runtime.GOOS == "windows" || info.Mode().Perm()&0o111 != 0 {
		return ""
	}
	return "git does not run it: the file is not marked as a program. chmod +x " + file
}

func cmdPrecommit(args []string) error {
	fs := flag.NewFlagSet("precommit", flag.ContinueOnError)
	project := fs.String("project", ".", "the repository")
	list := fs.String("hooks", "", "git: which of pre-commit, commit-msg and pre-push, separated by commas (default: all three)")
	requireVault := fs.Bool("require-vault", false, "stop the commit when the vault is locked or not running")
	yes := fs.Bool("yes", false, "write without asking")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 1 || rest[0] != "install" && rest[0] != "uninstall" && rest[0] != "status" {
		return errors.New("usage: claimtag " + precommitUsage)
	}
	chosen, err := chosenHooks(*list)
	if err != nil {
		return err
	}
	switch kind, root := findVCS(*project); kind {
	case "hg":
		if *list != "" {
			return errors.New("--hooks is for git. A Mercurial repository gets one hook, which sees the files and the message of a commit")
		}
		return precommitHg(rest[0], root, *requireVault, *yes)
	case "svn":
		return errors.New("this is a working copy of Subversion, whose command has no hooks on your side.\n" +
			"  Before a commit:   claimtag scan --changed && svn commit\n" +
			"  On the server:     a pre-commit hook checks every commit of everybody: docs/VCS.md, \"Subversion\"")
	}
	hooks, err := hooksDir(*project)
	if err != nil {
		return err
	}
	switch rest[0] {
	case "status":
		return precommitStatus(hooks, chosen)
	case "install":
		return precommitInstall(hooks, chosen, *requireVault, *yes)
	}
	return precommitUninstall(hooks, chosen, *yes)
}

func precommitStatus(hooks string, chosen []gitHook) error {
	missing := false
	for _, h := range chosen {
		file := filepath.Join(hooks, h.name)
		raw, _ := os.ReadFile(file)
		if !strings.Contains(string(raw), h.begin) {
			fmt.Printf("not installed: %s (%s)\n", file, h.checks)
			missing = true
			continue
		}
		fmt.Printf("installed: %s (%s)\n", file, h.checks)
		if why := notRun(file); why != "" {
			fmt.Println("    " + why)
		}
	}
	if missing {
		fmt.Println("'claimtag precommit install' adds what is missing.")
	}
	return nil
}

func precommitInstall(hooks string, chosen []gitHook, requireVault, yes bool) error {
	var changes []change
	var byHand []error
	for _, h := range chosen {
		file := filepath.Join(hooks, h.name)
		raw, err := os.ReadFile(file)
		if err != nil && !os.IsNotExist(err) {
			return err
		}
		old, block := string(raw), h.block(requireVault)
		next, err := h.with(old, block)
		if err != nil {
			byHand = append(byHand, err)
			continue
		}
		if next == old {
			fmt.Println("already installed: " + file)
			if why := notRun(file); why != "" {
				fmt.Println("    " + why)
			}
			continue
		}
		summary := []string{"a new hook that checks " + h.checks + ":"}
		if !emptyHook(h.without(old)) {
			summary = []string{"the hook that is there is kept; these lines go in after its first line and check " + h.checks + ":"}
			if why := notRun(file); why != "" {
				summary = append(summary, "Note: "+why)
			}
		}
		for _, line := range strings.Split(strings.TrimRight(block, "\n"), "\n") {
			summary = append(summary, "  "+line)
		}
		changes = append(changes, change{path: file, summary: summary, content: []byte(next), mode: 0o755, within: hooks})
	}
	for _, err := range byHand {
		fmt.Println("\nNOT changed by claimtag: " + err.Error())
	}
	if len(changes) == 0 {
		if len(byHand) > 0 {
			return errNotWritten
		}
		return nil
	}
	last := &changes[len(changes)-1]
	last.summary = append(last.summary, "", "A commit or a push is stopped when it holds a secret the vault knows,",
		"a string with the shape of a well-known key, or a secret-looking value in a .env file.",
		"The hooks live in this copy of the repository only: git does not share hooks.")
	if err := applyChanges(changes, yes); err != nil {
		return err
	}
	if len(byHand) > 0 {
		return errNotWritten
	}
	return nil
}

func precommitUninstall(hooks string, chosen []gitHook, yes bool) error {
	var changes []change
	var whole []string // files that hold nothing but the check
	for _, h := range chosen {
		file := filepath.Join(hooks, h.name)
		raw, _ := os.ReadFile(file)
		old := string(raw)
		if !strings.Contains(old, h.begin) {
			fmt.Println("not installed: nothing to take out of " + file)
			continue
		}
		next := h.without(old)
		if emptyHook(next) {
			whole = append(whole, file)
			continue
		}
		changes = append(changes, change{path: file, summary: []string{"claimtag's lines are taken out; the rest of the hook stays"}, content: []byte(next), mode: 0o755, within: hooks})
	}
	if len(whole) > 0 {
		fmt.Println()
		for _, file := range whole {
			fmt.Println("claimtag would delete " + file + " (it holds nothing but claimtag's check).")
		}
		if !yes && !confirm("\nDelete? [y/N] ") {
			fmt.Println("Nothing was changed.")
			return nil
		}
		for _, file := range whole {
			if err := os.Remove(file); err != nil {
				return err
			}
			fmt.Println("deleted " + file)
		}
	}
	if len(changes) == 0 {
		return nil
	}
	return applyChanges(changes, yes)
}

// precommitHg is the same for a repository of Mercurial, whose hooks are
// lines in its settings file.
func precommitHg(action, root string, requireVault, yes bool) error {
	file := filepath.Join(root, ".hg", "hgrc")
	raw, err := os.ReadFile(file)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	old := string(raw)
	installed := strings.Contains(old, hgBegin)
	write := func(next string, summary ...string) error {
		return applyChanges([]change{{path: file, summary: summary, content: []byte(next), mode: 0o644, within: filepath.Join(root, ".hg")}}, yes)
	}
	switch action {
	case "status":
		if installed {
			fmt.Println("installed: " + file + " (the files and the message of every commit)")
			return nil
		}
		fmt.Println("not installed: " + file + "\n'claimtag precommit install' adds a check of every commit.")
		return nil
	case "install":
		block := hgrcBlock(requireVault)
		next := hgrcWith(old, block)
		if next == old {
			fmt.Println("already installed: " + file)
			return nil
		}
		summary := []string{"these lines go to the end of the file; nothing else in it changes:"}
		for _, line := range strings.Split(strings.TrimRight(block, "\n"), "\n") {
			summary = append(summary, "  "+line)
		}
		return write(next, append(summary, "", "A commit is taken back when it holds a secret the vault knows,",
			"a string with the shape of a well-known key, or a secret-looking value in a .env file.",
			"The setting lives in this copy of the repository only.")...)
	}
	if !installed {
		fmt.Println("not installed: nothing to take out of " + file)
		return nil
	}
	return write(hgrcWithout(old), "claimtag's lines are taken out; the rest of the file stays")
}
