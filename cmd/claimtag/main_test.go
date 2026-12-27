package main

import "testing"

func TestSpelled(t *testing.T) {
	for word, want := range map[string]string{"-h": "help", "--help": "help", "help": "help", "-V": "version", "--version": "version", "version": "version", "scan": "scan", "": ""} {
		if got := spelled(word); got != want {
			t.Errorf("%q is taken for %q", word, got)
		}
	}
	if _, ok := commands[spelled("--version")]; !ok {
		t.Error("there is no command that prints the version")
	}
}
