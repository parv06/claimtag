package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func hookNamed(t *testing.T, name string) gitHook {
	t.Helper()
	for _, h := range gitHooks {
		if h.name == name {
			return h
		}
	}
	t.Fatalf("no hook %q", name)
	return gitHook{}
}

// Every hook's lines go in after the first line of a hook that is there, can
// be put in twice without a change, and come out without a trace.
func TestEveryGitHookGoesInAndOut(t *testing.T) {
	for _, h := range gitHooks {
		block := h.block(false)
		if !strings.HasPrefix(block, h.begin+"\n") || !strings.HasSuffix(block, h.end+"\n") || !strings.Contains(block, h.scan+" || exit 1") {
			t.Errorf("%s: the block is\n%s", h.name, block)
		}
		if !strings.Contains(h.block(true), h.scan+" --require-vault || exit 1") {
			t.Errorf("%s: --require-vault is not in the command", h.name)
		}
		fresh, err := h.with("", block)
		if err != nil || !emptyHook(h.without(fresh)) {
			t.Errorf("%s: a new hook: %v, and without the block %q", h.name, err, h.without(fresh))
		}
		old := "#!/bin/sh\nset -e\nexec other-tool \"$@\"\n"
		in, err := h.with(old, block)
		if err != nil || !strings.HasPrefix(in, "#!/bin/sh\n"+h.begin) || h.without(in) != old {
			t.Errorf("%s: an existing hook: %v\n%s", h.name, err, in)
		}
		if again, _ := h.with(in, block); again != in {
			t.Errorf("%s: installing twice changed the hook", h.name)
		}
		if _, err := h.with("#!/usr/bin/env python3\n", block); err == nil || !strings.Contains(err.Error(), h.name) || !strings.Contains(err.Error(), "claimtag scan") {
			t.Errorf("%s: a hook in another language: %v", h.name, err)
		}
	}
	// The three blocks can share one file, as some hook managers have it.
	all := "#!/bin/sh\n"
	for _, h := range gitHooks {
		all, _ = h.with(all, h.block(false))
	}
	for _, h := range gitHooks {
		all = h.without(all)
	}
	if all != "#!/bin/sh\n" {
		t.Errorf("three blocks in one file leave %q behind", all)
	}
}

// runHook runs a hook file with a stand-in for the claimtag command, which
// writes down its arguments and its input and ends with the given status.
func runHook(t *testing.T, content, input string, status string, args ...string) (out, gotArgs, gotInput string, err error) {
	t.Helper()
	sh, lookErr := exec.LookPath("sh")
	if lookErr != nil {
		t.Skip("no sh here")
	}
	dir := t.TempDir()
	stub := "#!/bin/sh\nprintf '%s\\n' \"$*\" > '" + dir + "/args'\ncat > '" + dir + "/input'\nexit " + status + "\n"
	if err := os.WriteFile(filepath.Join(dir, "claimtag"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	hook := filepath.Join(dir, "hook")
	if err := os.WriteFile(hook, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(sh, append([]string{hook}, args...)...)
	cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	cmd.Stdin = strings.NewReader(input)
	raw, err := cmd.CombinedOutput()
	a, _ := os.ReadFile(filepath.Join(dir, "args"))
	i, _ := os.ReadFile(filepath.Join(dir, "input"))
	return string(raw), strings.TrimSpace(string(a)), string(i), err
}

// The pre-push hook gives the check what git wrote, and gives the same to
// the lines that follow it: another program's hook may be there.
func TestPrePushHookHandsItsInputOn(t *testing.T) {
	h := hookNamed(t, "pre-push")
	hook, err := h.with("#!/bin/sh\necho \"other hook for $1:\"\ncat\n", h.block(false))
	if err != nil {
		t.Fatal(err)
	}
	refs := "refs/heads/main " + strings.Repeat("a", 40) + " refs/heads/main " + strings.Repeat("b", 40) + "\n" +
		"refs/heads/$(touch oops)`x`'\"\\n " + strings.Repeat("c", 40) + " refs/heads/odd " + strings.Repeat("0", 40) + "\n"
	out, args, input, err := runHook(t, hook, refs, "0", "origin", "https://git.example.com/x.git")
	if err != nil || args != "scan --pushed origin" || input != refs {
		t.Errorf("the check got the arguments %q and the input\n%s(%v)", args, input, err)
	}
	if out != "other hook for origin:\n"+refs {
		t.Errorf("the lines after the block got\n%s", out)
	}
	// Nothing to push: the lines that follow get an empty input, as before.
	if out, _, input, err := runHook(t, hook, "", "0", "origin", "x"); err != nil || strings.TrimSpace(input) != "" || out != "other hook for origin:\n" {
		t.Errorf("with no input: %v, the check got %q, what follows printed %q", err, input, out)
	}
	// The check says no: nothing after it runs.
	if out, _, _, err := runHook(t, hook, refs, "1", "origin", "x"); err == nil || strings.Contains(out, "other hook") {
		t.Errorf("a refused push went on: %v\n%s", err, out)
	}
	// A push to an address in place of a name: the address may hold a
	// password, and must not get into the check's command line.
	_, args, _, err = runHook(t, hook, refs, "0", "https://me:FAKE-token@git.example.com/x.git", "https://me:FAKE-token@git.example.com/x.git")
	if err != nil || args != "scan --pushed -" {
		t.Errorf("with an address the check got the arguments %q (%v)", args, err)
	}
}

func TestCommitMessageHookNamesTheFile(t *testing.T) {
	h := hookNamed(t, "commit-msg")
	hook, _ := h.with("", h.block(false))
	if _, args, _, err := runHook(t, hook, "", "0", ".git/COMMIT EDITMSG"); err != nil || args != "scan --message .git/COMMIT EDITMSG" {
		t.Errorf("the check got the arguments %q (%v)", args, err)
	}
	if _, _, _, err := runHook(t, hook, "", "1", "m"); err == nil {
		t.Error("a refused message went on")
	}
}

// Without the claimtag command the hook stops, and says how to go on.
func TestHooksStopWithoutTheCommand(t *testing.T) {
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh here")
	}
	for _, h := range gitHooks {
		hook, _ := h.with("", h.block(false))
		cmd := exec.Command(sh, "-c", hook, "hook", "origin")
		cmd.Env = []string{"PATH=" + t.TempDir()}
		if h.keepInput { // the block reads its input with cat
			cat, err := exec.LookPath("cat")
			if err != nil {
				continue
			}
			dir := t.TempDir()
			if os.Symlink(cat, filepath.Join(dir, "cat")) != nil {
				continue
			}
			cmd.Env = []string{"PATH=" + dir}
		}
		out, err := cmd.CombinedOutput()
		if err == nil || !strings.Contains(string(out), "claimtag command was not found") || !strings.Contains(string(out), "--no-verify") {
			t.Errorf("%s: %v\n%s", h.name, err, out)
		}
	}
}

func TestChosenHooks(t *testing.T) {
	names := func(hs []gitHook) (out []string) {
		for _, h := range hs {
			out = append(out, h.name)
		}
		return out
	}
	if hs, err := chosenHooks(""); err != nil || len(hs) != 3 {
		t.Errorf("no list: %v %v", names(hs), err)
	}
	if hs, err := chosenHooks("pre-push, pre-commit"); err != nil || !reflect.DeepEqual(names(hs), []string{"pre-commit", "pre-push"}) {
		t.Errorf("two of them: %v %v", names(hs), err)
	}
	if _, err := chosenHooks("pre-commit,post-commit"); err == nil || !strings.Contains(err.Error(), "post-commit") {
		t.Errorf("an unknown hook: %v", err)
	}
}

func TestHgrc(t *testing.T) {
	block := hgrcBlock(false)
	if !strings.Contains(block, "\n[hooks]\npretxncommit.claimtag = claimtag scan --hg-commit\n") {
		t.Errorf("the block:\n%s", block)
	}
	if !strings.Contains(hgrcBlock(true), "claimtag scan --hg-commit --require-vault\n") {
		t.Error("--require-vault is not in the hook")
	}
	for _, old := range []string{
		"",
		"[paths]\ndefault = https://hg.example.com/x\n",
		"[hooks]\npretxncommit.other = other-tool\n\n[ui]\nusername = Me",
		"[ui]\r\nusername = Me\r\n",
	} {
		in := hgrcWith(old, block)
		if !strings.HasPrefix(in, old) || strings.Count(in, hgBegin) != 1 {
			t.Errorf("a line that was there changed: %q became\n%s", old, in)
		}
		if i := strings.Index(in, hgBegin); i > 0 && in[i-1] != '\n' {
			t.Errorf("the block does not start on a line of its own:\n%s", in)
		}
		if again := hgrcWith(in, block); again != in {
			t.Errorf("installing twice changed the file:\n%q\n%q", in, again)
		}
		if strict := hgrcWith(in, hgrcBlock(true)); strings.Count(strict, hgBegin) != 1 || !strings.Contains(strict, "--require-vault") || hgrcWithout(strict) != old {
			t.Errorf("replacing the block:\n%s", strict)
		}
		if out := hgrcWithout(in); out != old {
			t.Errorf("taking the block out of %q leaves %q", old, out)
		}
	}
	// Lines that somebody wrote below the block stay.
	below := hgrcWith("[ui]\nx = 1\n", block) + "[extensions]\nrebase =\n"
	if got := hgrcWithout(below); got != "[ui]\nx = 1\n[extensions]\nrebase =\n" {
		t.Errorf("lines below the block: %q", got)
	}
}

func TestParseReceived(t *testing.T) {
	a, b, zero := strings.Repeat("a", 40), strings.Repeat("b", 40), strings.Repeat("0", 40)
	in := a + " " + b + " refs/heads/main\n" + zero + " " + a + " refs/heads/new\r\n\n" + b + " " + zero + " refs/heads/gone\n"
	got, err := parseReceived(strings.NewReader(in))
	if err != nil || !reflect.DeepEqual(got, []string{b, a}) {
		t.Errorf("%v %v", got, err)
	}
	if revs := receivedRevs(got); !reflect.DeepEqual(revs, []string{b, a, "--not", "--all"}) {
		t.Errorf("revs: %v", revs)
	}
	if receivedRevs(nil) != nil {
		t.Error("a push that only deletes names has something to scan")
	}
	for _, bad := range []string{"x y z\n", a + " " + b + "\n", a + " --all refs/heads/main\n"} {
		if _, err := parseReceived(strings.NewReader(bad)); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}

func TestNamedRevs(t *testing.T) {
	if got, err := namedRevs(nil); err != nil || !reflect.DeepEqual(got, []string{"--all"}) {
		t.Errorf("nothing named: %v %v", got, err)
	}
	if got, err := namedRevs([]string{"v1..main", "HEAD~2"}); err != nil || !reflect.DeepEqual(got, []string{"v1..main", "HEAD~2", "--"}) {
		t.Errorf("two names: %v %v", got, err)
	}
	for _, bad := range []string{"--output=/tmp/x", "-n1", "", "a\nb"} {
		if _, err := namedRevs([]string{bad}); err == nil {
			t.Errorf("%q was taken as the name of a commit", bad)
		}
	}
}

func TestParseSvnlookChanged(t *testing.T) {
	out := "A   trunk/\nA   trunk/new file.txt\nU   trunk/changed.env\n_U  trunk/only-properties\nUU  trunk/both\nD   trunk/gone\nA + trunk/copied\n"
	got, err := parseSvnlookChanged([]byte(out))
	if err != nil || !reflect.DeepEqual(got, []string{"trunk/new file.txt", "trunk/changed.env", "trunk/both", "trunk/copied"}) {
		t.Errorf("%q %v", got, err)
	}
	for _, bad := range []string{"what is this\n", "A\n", "X   trunk/x\n"} {
		if _, err := parseSvnlookChanged([]byte(bad)); err == nil {
			t.Errorf("%q was taken", bad)
		}
	}
}
