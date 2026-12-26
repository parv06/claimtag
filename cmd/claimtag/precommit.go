package main

import (
	"errors"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

func init() {
	register("precommit", "precommit install | uninstall | status [--project DIR] [--require-vault] [--yes]",
		"check every commit for secrets with a git hook (the change is shown first)", cmdPrecommit)
}

const (
	hookBegin = "# >>> claimtag pre-commit >>>"
	hookEnd   = "# <<< claimtag pre-commit <<<"
)

// hookBlock is what goes into .git/hooks/pre-commit. It runs in whatever
// shell the hook file names, so it keeps to plain POSIX sh.
func hookBlock(requireVault bool) string {
	scan := "claimtag scan --staged"
	if requireVault {
		scan += " --require-vault"
	}
	return hookBegin + `
# Added by 'claimtag precommit install'. It stops a commit that holds a secret.
# To commit anyway: git commit --no-verify. To take this out: claimtag precommit uninstall.
if command -v claimtag >/dev/null 2>&1; then
  ` + scan + ` || exit 1
else
  echo "claimtag: the claimtag command was not found, so this commit was not checked." >&2
  echo "claimtag: install it, or commit with --no-verify." >&2
  exit 1
fi
` + hookEnd + "\n"
}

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

// hookWithBlock returns the hook file's new content: the block right after the
// first line of an existing shell script, or a new script. Putting it first
// matters, because a hook often ends by handing over to another program.
func hookWithBlock(old, block string) (string, error) {
	if strings.TrimSpace(old) == "" {
		return "#!/bin/sh\n" + block, nil
	}
	if strings.Contains(old, hookBegin) {
		old = hookWithoutBlock(old)
		if strings.TrimSpace(old) == "#!/bin/sh" || strings.TrimSpace(old) == "" {
			return "#!/bin/sh\n" + block, nil
		}
	}
	if !shellScript(old) {
		return "", errors.New("the existing pre-commit hook is not a shell script, so claimtag will not change it. Add this line to it by hand:\n\n    claimtag scan --staged || exit 1\n")
	}
	first, rest, _ := strings.Cut(old, "\n")
	return first + "\n" + block + rest, nil
}

// hookWithoutBlock takes the block out again.
func hookWithoutBlock(content string) string {
	i := strings.Index(content, hookBegin)
	j := strings.Index(content, hookEnd)
	if i < 0 || j < i {
		return content
	}
	j += len(hookEnd)
	if j < len(content) && content[j] == '\n' {
		j++
	}
	return content[:i] + content[j:]
}

// hookFile finds the pre-commit hook of the repository that holds dir. It
// follows core.hooksPath, which tools like husky set.
func hookFile(dir string) (string, error) {
	out, err := git(dir, 1<<16, "rev-parse", "--git-path", "hooks")
	if err != nil {
		return "", err
	}
	hooks := strings.TrimRight(string(out), "\r\n")
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(dir, hooks)
	}
	return filepath.Join(hooks, "pre-commit"), nil
}

func cmdPrecommit(args []string) error {
	fs := flag.NewFlagSet("precommit", flag.ContinueOnError)
	project := fs.String("project", ".", "the repository")
	requireVault := fs.Bool("require-vault", false, "stop the commit when the vault is locked or not running")
	yes := fs.Bool("yes", false, "write without asking")
	rest, err := parse(fs, args)
	if err != nil {
		return err
	}
	if len(rest) != 1 {
		return errors.New("usage: claimtag precommit install | uninstall | status [--project DIR] [--require-vault] [--yes]")
	}
	file, err := hookFile(*project)
	if err != nil {
		return err
	}
	raw, _ := os.ReadFile(file)
	old := string(raw)
	installed := strings.Contains(old, hookBegin)
	switch rest[0] {
	case "status":
		if installed {
			fmt.Println("installed: " + file)
			return nil
		}
		fmt.Println("not installed. 'claimtag precommit install' adds a check to " + file)
		return nil

	case "install":
		next, err := hookWithBlock(old, hookBlock(*requireVault))
		if err != nil {
			return err
		}
		if next == old {
			fmt.Println("already installed: " + file)
			return nil
		}
		summary := []string{"a new hook that runs 'claimtag scan --staged' before every commit"}
		if strings.TrimSpace(hookWithoutBlock(old)) != "" && strings.TrimSpace(hookWithoutBlock(old)) != "#!/bin/sh" {
			summary = []string{"the hook that is there is kept; these lines go in after its first line:"}
		}
		for _, line := range strings.Split(strings.TrimRight(hookBlock(*requireVault), "\n"), "\n") {
			summary = append(summary, "  "+line)
		}
		summary = append(summary, "", "A commit is stopped when a staged file holds a secret the vault knows,",
			"a string with the shape of a well-known key, or a secret-looking value in a .env file.",
			"The hook lives in this copy of the repository only: git does not share hooks.")
		return applyChanges([]change{{path: file, summary: summary, content: []byte(next), mode: 0o755, within: filepath.Dir(file)}}, *yes)

	case "uninstall":
		if !installed {
			fmt.Println("not installed: nothing to take out of " + file)
			return nil
		}
		next := hookWithoutBlock(old)
		if strings.TrimSpace(next) == "#!/bin/sh" || strings.TrimSpace(next) == "" {
			fmt.Println("\nclaimtag would delete " + file + " (it holds nothing but claimtag's check).")
			if !*yes && !confirm("\nDelete it? [y/N] ") {
				fmt.Println("Nothing was changed.")
				return nil
			}
			if err := os.Remove(file); err != nil {
				return err
			}
			fmt.Println("deleted " + file)
			return nil
		}
		return applyChanges([]change{{path: file, summary: []string{"claimtag's lines are taken out; the rest of the hook stays"}, content: []byte(next), mode: 0o755, within: filepath.Dir(file)}}, *yes)
	}
	return errors.New("usage: claimtag precommit install | uninstall | status")
}
