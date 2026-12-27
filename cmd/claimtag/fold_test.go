package main

import (
	"math/rand/v2"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestFold(t *testing.T) {
	for _, c := range []struct {
		text   string
		width  int
		folded string
	}{
		{"one two three four five six seven eight", 0, "one two three four five six seven eight"},
		{"one two three four five six seven eight", 37, "one two three four five six seven eight"}, // no room for columns
		{"one two three four five six seven eight", 38, "one two three four five six\n        seven eight"},
		{"Run 'claimtag agents install all' again.", 38, "Run\n        'claimtag agents install all'\n        again."},
		{"the user's own file, and a word 'more'", 38, "the user's own file, and a\n        word 'more'"},
		{"/a/path/that/is/longer/than/the/window/itself and more", 38, "/a/path/that/is/longer/than/the/window/itself\n        and more"},
		{"Größe prüfen: äöü äöü äöü äöü äöü", 38, "Größe prüfen: äöü äöü äöü äöü\n        äöü"},
	} {
		if got := fold(c.text, c.width, 8); got != c.folded {
			t.Errorf("%q in %d columns: %q", c.text, c.width, got)
		}
	}
	// Whatever the text: nothing is lost, and only what has no blank in it is
	// longer than the window.
	pieces := []string{"a", "word", "'claimtag init'", "'claimtag run --gate -- claude'", "it's", "'", "/home/dev/.claude/settings.json", "(see", "docs)", "ä", ""}
	r := rand.New(rand.NewPCG(1, 2))
	for range 20_000 {
		var words []string
		for range r.IntN(20) {
			words = append(words, pieces[r.IntN(len(pieces))])
		}
		text, width := strings.Join(words, " "), 30+r.IntN(90)
		got := fold(text, width, 11)
		if strings.ReplaceAll(got, "\n           ", " ") != text {
			t.Fatalf("%q in %d columns: %q", text, width, got)
		}
		for i, line := range strings.Split(got, "\n") {
			line = strings.TrimPrefix(line, "           ")
			if n := utf8.RuneCountInString(line); width >= 41 && n > width-11 && strings.Contains(line, " ") {
				t.Fatalf("%q in %d columns: line %d has %d", text, width, i, n)
			}
		}
	}
}
