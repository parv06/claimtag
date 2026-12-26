package detect

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// What people paste and what tools attach. The passwords are words, as bad
// ones are: outside a .env file nothing in them says that they are secret.
func TestPastedLoginFiles(t *testing.T) {
	const w, w2 = "harborlantern", "nutmegviolin"
	file := "PORT=80\n# the shop\nDB_PASSWORD=" + w + "\n\nAPP_SECRET=\"" + w2 + "\"\n"
	yaml := "db:\n  user: app\n  password: " + w + "\n"
	for _, c := range []struct {
		name, text string
		is         Extent
		want       string
	}{
		{"a block in a question", "this does not start, why?\n\n" + file, Message, w + " " + w2},
		{"a block that a command printed", file, Whole, w + " " + w2},
		{"a block in a field of an answer", file, Piece, w + " " + w2},
		{"one line in a message", "DB_PASSWORD=" + w, Message, w},
		{"one line in a field", "DB_PASSWORD=" + w, Piece, ""},
		{"in a sentence", "my DB_PASSWORD=" + w + " in .env does not work", Message, w},
		{"in a sentence, in quotes", `I set DB_PASSWORD="` + w + `", and nothing.`, Message, w},
		{"at the start of a sentence", "DB_PASSWORD=" + w + ", is that right?", Message, w},
		{"exported in a shell", "$ export PORT=80\n$ export DB_PASSWORD=" + w + "\n", Whole, w},
		{"with the numbers of a reader", "     1\tPORT=80\n     2\tDB_PASSWORD=" + w + "\n", Whole, w},
		{"with the arrows of a reader", "     1→PORT=80\n     2→DB_PASSWORD=" + w + "\n", Whole, w},
		{"with bars", " 1 | PORT=80\n 2 | DB_PASSWORD=" + w + "\n", Whole, w},
		{"in a diff", "@@ -1 +1,2 @@\n-PORT=80\n+PORT=81\n+DB_PASSWORD=" + w + "\n", Whole, w},
		{"in an answer to a mail", "> PORT=80\n> DB_PASSWORD=" + w + "\n", Message, w},
		{"of Docker", "ENV PORT=80\nENV DB_PASSWORD=" + w + "\n", Message, w},
		{"with the line ends of Windows", "PORT=80\r\nDB_PASSWORD=" + w + "\r\n", Whole, w},
		{"a value with spaces", "PORT=80\nDB_PASSWORD=harbor lantern\n", Whole, "harbor lantern"},

		{"a file in a tag", "look at this\n<file_content path=\"config/secrets.yml\">\n" + yaml + "</file_content>\nwhy?", Message, w},
		{"a file in a tag with more", "<document index=\"1\" source=\"config/secrets.yml\">\n" + yaml + "</document>", Piece, w},
		{"a file with its name in a tag", "<file><path>config/secrets.yml</path>\n<content lines=\"1-3\">\n 1 | db:\n 2 |   user: app\n 3 |   password: " + w + "\n</content></file>", Message, w},
		{"a file after its name", "config/secrets.yml:\n```yaml\n" + yaml + "```\nwhy?", Message, w},
		{"a file after its name in bold", "**`config/secrets.yml`**\n\n```\n" + yaml + "```\n", Message, w},
		{"a file in a fence with its name", "```yaml config/secrets.yml\n" + yaml + "```\n", Message, w},
		{"a file in a fence with name and lines", "```config/secrets.yml (1-3)\n" + yaml + "```\n", Message, w},
		{"a file after a mention", "--- Content from referenced files ---\nContent from @config/secrets.yml:\n" + yaml + "--- End of content ---", Message, w},
		{"a file under a banner", "--- config/secrets.yml ---\n\n" + yaml + "\n--- src/x.go ---\npassword := first\n", Message, w},
		{"the passwords of PostgreSQL", "<file path=\"/home/a/.pgpass\">\ndb.shop.test:5432:shop:app:" + w + "\n</file>", Message, w},

		// Nothing of a login file, or nothing that was filled in.
		{"an example", "PORT=80\nDB_PASSWORD=changeme\nAPP_SECRET=\nAPI_KEY=<your key>\n", Whole, ""},
		{"what says what belongs there", "PORT=80\nPRIVATE_KEY=HEX_KEY\nAPI_TOKEN=YOUR_TOKEN_HERE\n", Whole, ""},
		{"what points elsewhere", "DB_PASSWORD=$OTHER\nAPP_SECRET=${APP_SECRET}\nAPI_TOKEN=op://shop/api/token\n", Whole, ""},
		{"settings", "LOG_LEVEL=verbose\nPASSWORD_MIN_LENGTH=12345678\nTOKEN_URL=https://a.test/token\nPUBLIC_KEY=somewhere\n", Message, ""},
		{"an example file in a tag", "<file path=\".env.example\">\ndb_password=" + w + "\n</file>", Message, ""},
		{"a program", "const MAX_TOKENS = limit;\nif (API_KEY == other) return;\nTOKEN_KIND=1\n", Whole, ""},
		{"names of constants", "SECRET_KEY=SECRET_KEY\nAUTH_TOKEN=auth_token\n", Whole, ""},
		{"the parts of an address", "https://a.test/?PORT=80&DB_PASSWORD=" + w, Message, ""}, // another rule looks at those
		{"code after a sentence that names a file", "I changed .env and now this fails:\n```py\npassword = harborlantern\n```\n", Message, ""},
		{"a word before a fence", "credentials\n\nsome text\npassword = harborlantern\n", Message, ""},
	} {
		if got := strings.Join(likely(c.text, Options{Is: c.is, Depth: DefaultDepth}), " "); got != c.want {
			t.Errorf("%s: found %q, want %q", c.name, got, c.want)
		}
	}
	// A file whose name is known is judged by that name alone.
	if got := likely(file, Options{Name: "README.md", Is: Whole}); len(got) != 0 {
		t.Errorf("in README.md: %q", got)
	}
	// Lines are counted in the text, not in the part.
	for _, f := range Search([]byte("a\nb\n\n"+file), Options{Is: Message}) {
		if f.Sure >= Likely && f.Under == "DB_PASSWORD" && f.Line != 6 {
			t.Errorf("the line is %d", f.Line)
		}
	}
}

// Texts made to be slow take no longer than others.
func TestTimeOfPastedParts(t *testing.T) {
	if raced {
		t.Skip("the race detector changes the times")
	}
	const n = 1 << 20
	for name, unit := range map[string]string{
		"settings": "A_B=1\n", "signs": "=", "names": "A", "capitals and signs": "AAA=", "comments": "A_B=1\n#\n#\n#\n",
		"tags": "<file path=\".env\">\n", "names on lines": ".env\n", "fences": ".env\n```\n", "banners": "--- .env ---\n",
		"empty lines": "A_B=1\n\n", "tags without an end": "<file aaaa=\"", "mentions": "Content from @.env:\n",
	} {
		text := strings.Repeat(unit, n/len(unit))
		start := time.Now()
		Search([]byte(text), Options{Is: Message})
		if took := time.Since(start); took > 3*time.Second {
			t.Errorf("%s: %v for 1 MiB", name, took)
		} else if testing.Verbose() {
			fmt.Printf("%-20s %v\n", name, took.Round(time.Millisecond))
		}
	}
}
