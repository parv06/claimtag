package main

import "testing"

func TestStrayWords(t *testing.T) {
	for _, c := range []struct {
		rest           []string
		word           string
		found, version bool
	}{
		{nil, "", false, false},
		{[]string{"version"}, "", false, true},
		{[]string{"status"}, "status", true, false},
		{[]string{"version", "--socket"}, "--socket", true, false},
		{[]string{"run", "version"}, "run", true, false},
		{[]string{""}, "", true, false}, // an empty word is a word too
	} {
		word, found, version := stray(c.rest)
		if word != c.word || found != c.found || version != c.version {
			t.Errorf("%q: word %q, found %v, version %v; want %q, %v, %v", c.rest, word, found, version, c.word, c.found, c.version)
		}
	}
}
