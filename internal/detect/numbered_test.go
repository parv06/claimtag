package detect

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// numberings are the numbers that tools put before the lines of a file.
var numberings = map[string]string{
	"cat -n": "%6d\t", "a tab": "%d\t", "an arrow": "%6d→", "zeros and a bar": "%05d| ", "a bar": "%2d | ", "a bar alone": "%6d|",
	"a colon": "%d: ", "grep -n": "%d:", "a dot": "%d. ", "a letter": "L%d: ", "a word": "  Line %d: ", "a find": "> %d: ", "a box": "%4d │ ",
}

// withNumbers puts numbers before the lines of a text, from first on.
func withNumbers(form string, first int, text string) string {
	var b strings.Builder
	for line := range strings.Lines(text) {
		fmt.Fprintf(&b, form, first)
		b.WriteString(line)
		first++
	}
	return b.String()
}

// TestNumbersChangeNothing puts numbers before the lines of the texts that the
// other tests judge. The same has to be found, and a second look at what is left
// has to find nothing.
func TestNumbersChangeNothing(t *testing.T) {
	finds := func(text string, opt Options) (out []string) {
		for _, f := range Search([]byte(text), opt) {
			if f.Sure < Likely {
				continue
			}
			value := ""
			for line := range strings.Lines(text[f.Start:f.End]) {
				if _, begin, sign := lineNumbered([]byte(line)); value != "" && sign != 0 {
					line = strings.TrimPrefix(line[begin:], " ") // inside a key of several lines
				}
				value += line
			}
			out = append(out, value)
		}
		return out
	}
	few := false
	same := func(what, text string, opt Options) {
		opt.Depth = DefaultDepth
		want := finds(text, opt)
		for name, form := range numberings {
			if few && name != "cat -n" && name != "a bar" && name != "a colon" {
				continue
			}
			shown := withNumbers(form, 1, text)
			if got := finds(shown, opt); !slices.Equal(got, want) {
				t.Errorf("%s, numbers with %s: found %q, and %q without them, in %q", what, name, got, want, shown)
			}
			left := (&Hider{}).Text(shown, opt)
			if again := (&Hider{}).Text(left, opt); again != left {
				t.Errorf("%s, numbers with %s: a second look makes %q of %q", what, name, again, left)
			}
		}
	}
	for _, c := range found {
		same(c.what, c.text, Options{Name: c.file, Is: Whole})
		same(c.what+", in a message", c.text, Options{Is: Message})
	}
	for _, c := range quiet {
		same("nothing", c.text, Options{Name: c.file, Is: Whole})
	}
	if raced || testing.Short() {
		return
	}
	few = true
	eachMade(1, func(m maker, w way, v, text string) {
		same(w.what+", "+m.kind, text, Options{Name: w.file, Is: Whole})
	})
}

// A text that is one value is a file with a secret and nothing else, or what a
// command has printed. With a number before it, it is the same.
func TestNumberedSecrets(t *testing.T) {
	const w = "harborlantern"
	key := "Xk29dLmQ81z" + "FAKEqR7vTb"
	for name, form := range numberings {
		line := func(n int, text string) string { return fmt.Sprintf(form, n) + text + "\n" }
		for _, c := range []struct {
			what, text string
			opt        Options
			want       string
		}{
			{"a file for a token", line(1, w), Options{Name: "/home/a/.vault-token", Is: Whole}, w},
			{"no line break behind it", fmt.Sprintf(form, 1) + w, Options{Name: "/home/a/.vault-token", Is: Whole}, w},
			{"with an empty line", line(1, w) + line(2, ""), Options{Name: "/run/secrets/db", Is: Whole}, w},
			{"what a command printed", line(1, w) + line(2, "user: app"), Options{Is: Secret}, w},
			{"a key by itself", line(1, key), Options{Name: "notes/x", Is: Whole}, key},
			{"a key by itself, no name", line(1, key), Options{Is: Whole}, key},
			{"a key in the middle of a file for one", line(7, key), Options{Name: "/home/a/.vault-token", Is: Whole}, key},
			{"with a note of the tool", line(1, w) + "\n<note>\nRead this file with care.\n</note>\n", Options{Name: "/home/a/.vault-token", Is: Whole}, w},
			{"with the name of the file", "<path>/home/a/.vault-token</path>\n<type>file</type>\n<content>\n" + line(1, w) + "\n(End of file - total 1 lines)\n</content>", Options{Is: Whole}, w},
			{"with a comment behind it", line(1, "PORT=80") + line(2, "DB_PASSWORD="+w+" # rotate in May"), Options{Name: ".env", Is: Whole}, w},
			{"several words", line(1, "PORT=80") + line(2, "DB_PASSWORD=harbor lantern"), Options{Name: ".env", Is: Whole}, "harbor lantern"},
			{"a part of a file", line(120, "DB_PASSWORD=harbor lantern"), Options{Name: ".env", Is: Whole}, "harbor lantern"},

			{"a word in the middle of such a file", line(7, w), Options{Name: "/home/a/.vault-token", Is: Whole}, ""},
			{"a word in another file", line(1, w), Options{Name: "notes/x", Is: Whole}, ""},
			{"a commit", line(1, "da39a3ee5e6b4b0d3255bfef95601890afd80709"), Options{Is: Whole}, ""},
			{"an id", line(1, "6f1c2f3e-7c43-4b63-9d0e-0a7a4f1f6c11"), Options{Is: Whole}, ""},
			{"a version", line(1, "v1.27.5-rc1"), Options{Name: "VERSION", Is: Whole}, ""},
			{"a list", line(1, "Read the file") + line(2, "Change the password") + line(3, "Start again"), Options{Name: "README.md", Is: Whole}, ""},
		} {
			if !strings.ContainsAny(c.text, " \t") && !strings.HasPrefix(c.text, "1") {
				continue // 7:harborlantern may be the value itself
			}
			got := likely(c.text, c.opt)
			if c.want == "" && len(got) > 0 || c.want != "" && (len(got) != 1 || got[0] != c.want) {
				t.Errorf("%s, numbers with %s: found %q in %q, want %q", c.what, name, got, c.text, c.want)
			}
		}
	}
}

// What is no listing keeps its numbers: they may be a part of what is there.
func TestListings(t *testing.T) {
	for _, c := range []struct {
		what, text string
		named      bool
		want       string // the lines of each listing, without the numbers
	}{
		{"a file", "     1\ta\n     2\t b\n", true, "a| b"},
		{"no line break at the end", "1: a\n2: b", true, "a|b"},
		{"line breaks of Windows", "1: a\r\n2: b\r\n", true, "a\r|b\r"},
		{"empty lines", "1: a\n2:\n3: \n4: b\n", true, "a|||b"},
		{"lines of a search", "3:a\n17:b\n", false, "a|b"},
		{"the space of the file", "1:  a\n2:  b\n3:   c\n", true, " a| b|  c"},
		{"no space behind the sign on one line", "1: a\n2:b\n", true, " a|b"},
		{"text around it", "x\n1. a\n2. b\ny\n", false, "a|b"},
		{"two after each other", "8: a\n9: b\n1: c\n", false, "a|b / c"},
		{"another sign", "1: a\n2\tb\n3\tc\n", false, "a / b|c"},
		{"one line with number 1", "1: a\n", false, "a"},
		{"one line with another number", "12: a\n", false, ""},
		{"one line of a file", "12: a\n", true, "a"},
		{"one line that may be a value", "12:a\n", true, ""},
		{"rows with an id", "id | name\n---+-----\n 1 | a\n 2 | b\n(2 rows)\n", false, "a|b"},
		{"times", "12:30 a\n12:45 b\n", false, ""},
		{"a time", "12:30:15", false, ""},
		{"a number that is too long", "123456789:a\n123456790:b\n", true, ""},
		{"addresses in hexadecimal", "00000000: 4865 6c6c\n00000010: 6f20 776f\n", true, ""},
		{"numbers", "1\n2\n3\n", true, ""},
		{"amounts", "1.5 a\n2.5 b\n", true, ""},
		{"no numbers", "a: 1\nb: 2\n", true, ""},
		{"nothing", "", true, ""},
	} {
		var got []string
		for _, l := range listings([]byte(c.text), c.named) {
			var lines []string
			for _, line := range l.lines {
				lines = append(lines, strings.TrimSuffix(c.text[line.Start:line.End], "\n"))
			}
			got = append(got, strings.Join(lines, "|"))
		}
		if s := strings.Join(got, " / "); s != c.want {
			t.Errorf("%s: got %q, want %q", c.what, s, c.want)
		}
	}
}

// The names at the top of a table count for its rows, which may begin with a
// number of their own. So may other things.
func TestNumbersThatBelongToTheText(t *testing.T) {
	const w = "FakeHarbor84!"
	for _, c := range []struct{ what, file, text, want string }{
		{"rows with an id", "users.tsv", "id\tname\tpassword\n1\tanna\t" + w + "\n2\tben\t" + w + "2\n", w},
		{"the number of a bucket's key", ".passwd-s3fs", "123456:" + w + "\n", w},
		{"a token that begins with one", "bot.token", "123456:ABC-DEF1234ghIkl-" + "FAKE7W2v1u123ew11\n", "123456:ABC-DEF1234ghIkl-" + "FAKE7W2v1u123ew11"},
		{"a word that does", "/run/secrets/db", "12:harborlantern\n", "12:harborlantern"},
	} {
		if got := likely(c.text, Options{Name: c.file, Is: Whole}); len(got) == 0 || got[0] != c.want {
			t.Errorf("%s: found %q in %q", c.what, got, c.text)
		}
	}
}

// A note stands where a value was. It is no value, whatever is before its line
// and wherever a rule ends a value.
func TestNotesAreNoValues(t *testing.T) {
	const note = "[hidden by claimtag: a value (1)]"
	for _, c := range []struct{ file, text string }{
		{".env", "PORT=80\nDB_PASSWORD=" + note + "\nAPI_SECRET=\"" + note + "\" # rotate in May\nMAIL_PASSWORD=" + note + " # x\n"},
		{".npmrc", "//registry.shop.test/:_authToken=" + note + "\n"},
		{".netrc", "machine shop.test login app password " + note + "\n"},
		{".pgpass", "db:5432:*:app:" + note + "\n"},
		{"redis.conf", "requirepass " + note + "\n"},
		{"/home/a/.vault-token", note + "\n"},
		{"a.yaml", "db:\n  password: " + note + "\n"},
		{"a.sh", "mysql -u app -p" + note + " shop\ncurl -u app:" + note + " https://shop.test\n"},
		{"a.txt", "postgres://app:" + note + "@db/shop\nAuthorization: Bearer " + note + "\n"},
		{"", "config/.env:12:DB_PASSWORD=" + note + "\nconfig/.env:13: API_SECRET=" + note + "\n"},
	} {
		texts := map[string]string{"nothing": c.text}
		for name, form := range numberings {
			texts[name] = withNumbers(form, 1, c.text)
			texts[name+", and more"] = "Here it is:\n" + withNumbers(form, 8, c.text) + "\nThat was all.\n"
		}
		for before, text := range texts {
			for _, is := range []Extent{Whole, Message} {
				opt := Options{Name: c.file, Is: is, Depth: DefaultDepth}
				if got := (&Hider{}).Text(text, opt); got != text {
					t.Errorf("%q with %s before each line: %q became %q", c.file, before, text, got)
				}
			}
		}
	}
}

// The time may grow with the length of a text, and not faster, also where every
// line looks like the first one of a listing.
func TestTimeOfNumbers(t *testing.T) {
	if raced {
		t.Skip("the race detector changes the times")
	}
	rising := func(form string, size int) string {
		var b strings.Builder
		for i := 1; b.Len() < size; i++ {
			fmt.Fprintf(&b, form, i)
		}
		return b.String()
	}
	for what, form := range map[string]string{
		"numbers": "%d: A_B=1\n", "numbers and nothing else": "%d:\n", "ones": "%.0s1:\n", "ones in one line": "%.0s1:", "ones with a setting": "%.0s1: DB_PASSWORD=x\n",
		"zeros": "%.0s0", "spaces": "%.0s ", "finds": "%.0sa/.env:1:1\n> 1: A_B=1\n", "finds of ripgrep": "%.0sa/.env:3:1\n  4: A\n\n  2: A_B=1\n\n\n",
	} {
		for _, file := range []string{"", "/home/a/.vault-token", ".pgpass"} {
			took := func(size int) time.Duration {
				text := []byte(rising(form, size))
				best := time.Hour
				for range 3 {
					start := pace.Used()
					Search(text, Options{Name: file, Is: Whole, Depth: DefaultDepth})
					best = min(best, pace.Used()-start)
				}
				return best
			}
			small, large := took(1<<16), took(1<<18)
			t.Logf("%-26s %-22q 64 KiB %8v   256 KiB %8v", what, file, small.Round(10*time.Microsecond), large.Round(10*time.Microsecond))
			if large > 300*time.Millisecond && large > 9*small {
				t.Errorf("%s in %q: 64 KiB took %v and four times as much %v", what, file, small, large)
			}
		}
	}
}
