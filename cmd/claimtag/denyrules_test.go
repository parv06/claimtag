package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"claimtag/internal/hook"
)

// The rules for Claude Code name a folder in the home folder with ~. When
// the home folder is reached through a link they also name the real folder,
// because a tool may be handed either name.
func TestClaudeDenyRules(t *testing.T) {
	base := hook.Real(t.TempDir())
	home := filepath.Join(base, "home")
	os.MkdirAll(filepath.Join(home, ".ssh"), 0o700)
	keys := filepath.Join(base, "keys")
	os.MkdirAll(keys, 0o700)

	rules := strings.Join(claudeDenyRules(hook.NewPolicy(home, []string{keys})), "\n")
	for _, want := range []string{"Read(~/.ssh/**)", "Edit(~/.ssh/**)", "Read(~/.aws/**)", "Read(~/.config/gcloud/**)"} {
		if !strings.Contains(rules, want) {
			t.Errorf("no rule %s in:\n%s", want, rules)
		}
	}
	if strings.Contains(rules, filepath.ToSlash(home)) {
		t.Errorf("a folder of a home that is no link is named by its full path:\n%s", rules)
	}
	if !strings.Contains(rules, filepath.ToSlash(keys)[len(filepath.VolumeName(keys)):]+"/**)") {
		t.Errorf("no rule for the registered folder %s:\n%s", keys, rules)
	}

	link := filepath.Join(base, "link-to-home")
	if err := os.Symlink(home, link); err != nil {
		t.Skipf("this system gave the test no link: %v", err)
	}
	rules = strings.Join(claudeDenyRules(hook.NewPolicy(link, nil)), "\n")
	real := filepath.ToSlash(filepath.Join(home, ".ssh"))
	real = real[len(filepath.VolumeName(real)):]
	for _, want := range []string{"Read(~/.ssh/**)", "Edit(~/.ssh/**)", real + "/**)"} {
		if !strings.Contains(rules, want) {
			t.Errorf("home through a link: no rule with %s in:\n%s", want, rules)
		}
	}
}
