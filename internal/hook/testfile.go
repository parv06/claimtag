package hook

import (
	"strings"

	"claimtag/internal/detect"
)

// testShown returns a file made for tests, or an example such as .env.example,
// when a command shows such files and does nothing else: "cat auth.test.ts",
// "nl -ba tests/login.py | sed -n 1,80p", "git show HEAD:.env.example". What it
// prints is judged like the file itself then, where a password is mostly made
// up. What a test prints when it runs is not, and neither is a command with any
// other file in it.
func testShown(command string) (file string) {
	l := lexer{comments: true}
	for _, c := range l.commands(command, 0) {
		if c.cut || len(c.words) == 0 {
			return ""
		}
		name, words := strings.ToLower(c.words[0].text), c.words[1:]
		old := name == "git" && len(words) > 0 && words[0].text == "show"
		if old {
			words = words[1:]
		} else if !showsFiles[name] && !showsNone[name] {
			return ""
		}
		script := name == "sed" // its first word is no file, but which lines to print
		for i, w := range words {
			text := w.text
			switch {
			case w.runs || w.varies || w.written || w.given || w.doc:
				return ""
			case strings.HasPrefix(text, "-"), showsNone[name], i > 0 && strings.EqualFold(words[i-1].text, "-Encoding"):
				continue
			case old: // REVISION:FILE, and without a file it is a commit
				_, text, _ = strings.Cut(text, ":")
			case strings.Trim(text, "+,:0123456789") == "":
				continue
			case script && strings.Trim(text, "0123456789,$;pq ") == "":
				script = false
				continue
			}
			if !detect.MadeForTests(text) {
				return ""
			}
			if file == "" {
				file = text
			}
		}
	}
	if l.unclosed {
		return ""
	}
	return file
}

var (
	showsFiles = set("cat", "head", "tail", "nl", "bat", "batcat", "less", "more", "sed", "get-content", "gc", "type")
	showsNone  = set("echo", "cd", "set-location", "select-object", "select")
)
