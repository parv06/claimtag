package rules

import (
	"encoding/json"
	"math/rand"
	"os"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

// examples holds a made-up key for each format. Only tests read it: a program
// that carried the examples would look like one with keys in it.
var examples = func() map[string]string {
	raw, err := os.ReadFile("examples.json")
	if err != nil {
		panic(err)
	}
	var d struct{ Examples map[string]string }
	if err := json.Unmarshal(raw, &d); err != nil {
		panic(err)
	}
	return d.Examples
}()

func TestEveryFormatMatchesItsExample(t *testing.T) {
	if len(examples) != len(Formats()) {
		t.Errorf("%d examples for %d formats", len(examples), len(Formats()))
	}
	if got := DetectJoined(formatsJSON); len(got) != 0 {
		t.Errorf("the list that every program carries looks like it holds keys: %+v", got)
	}
	if len(Formats()) == 0 {
		t.Fatal("no formats loaded")
	}
	for _, f := range Formats() {
		example := examples[f.ID]
		if !strings.Contains(example, "FAKE") && f.ID != "jwt" && f.ID != "private-key" {
			t.Errorf("%s: the example does not say FAKE", f.ID)
		}
		got := Detect([]byte("first line\nkey = " + example + "\nlast line"))
		if len(got) != 1 || got[0].ID != f.ID || got[0].Line != 2 {
			t.Errorf("%s: findings %+v", f.ID, got)
		}
	}
}

// Some providers have changed what their keys look like, and give out both
// kinds: the whole of the new one is found, too.
func TestTheOtherFormOfAKey(t *testing.T) {
	const part = "FAKEEXAMPLEFAKEEXAMPLE00"
	for id, key := range map[string]string{
		"github-token":       "ghs" + "_1234567_" + part + part + "." + part + "-" + part + "_." + part + part,
		"gitlab-pat":         "glpat" + "-" + part + part + ".01.0a1b2c3d4",
		"gitlab-other":       "glagent" + "-" + part + part,
		"slack-token":        "xoxd" + "-" + part + "%2B" + part + "%2Fa%3D%3D",
		"slack-webhook":      "https://hooks.slack.com" + "/triggers/T00FAKE00/1234567890123/" + part + part,
		"dropbox-token":      "sl" + ".u." + strings.Repeat(part, 6),
		"digitalocean-token": "dos" + "_v1_" + strings.Repeat("FAKE0000", 8),
		"aws-bedrock-key":    "bedrock-api-key" + "-" + strings.Repeat(part, 4) + "==",
		"azure-key":          strings.Repeat("FAKE", 13) + "JQQJ" + "9HBC" + part + "aZ==",
		"brevo-key":          "xsmtpsib" + "-" + strings.Repeat("FAKE0000", 8) + "-0000000000000000",
		"cloudflare-token":   "cfast" + "_" + strings.Repeat("FAKE00", 8),
	} {
		text := "x = \"" + key + "\", y"
		got := Detect([]byte(text))
		if len(got) != 1 || got[0].ID != id || text[got[0].Start:got[0].End] != key {
			t.Errorf("%s: findings %+v", id, got)
		}
	}
}

// The checksum tells the key of a wallet from any other text in base58.
func TestBase58Check(t *testing.T) {
	for _, id := range []string{"bitcoin-key", "wallet-master-key"} {
		key := []byte(examples[id])
		if !base58check(key) {
			t.Errorf("%s: its own example does not pass", id)
		}
		for i := range key {
			was := key[i]
			if key[i] = 'x'; was == 'x' {
				key[i] = 'y'
			}
			if base58check(key) {
				t.Errorf("%s: still right with another character at %d", id, i)
			}
			key[i] = was
		}
		if got := Detect([]byte("a " + examples[id][:len(key)-1] + "z b")); examples[id][len(key)-1] != 'z' && len(got) != 0 {
			t.Errorf("%s: findings in a text with a wrong checksum: %+v", id, got)
		}
	}
	// The first address there was: a version byte of zero is written as 1.
	if !base58check([]byte("1A1zP1eP5QGefi2DMPTfTL5SLmv7DivfNa")) || base58check(nil) || base58check([]byte("1111")) || base58check([]byte("0OIl")) {
		t.Error("base58check is wrong about an address or about a text that is none")
	}
}

// docs/FORMATS.md has a row for every format, and the documents that name their number name the right one.
func TestEveryFormatIsInTheDocument(t *testing.T) {
	raw, err := os.ReadFile("../docs/FORMATS.md")
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, f := range Formats() {
		if !strings.Contains(text, "| `"+f.ID+"` | "+f.Name+" | ") {
			t.Errorf("docs/FORMATS.md has no row for %s, or another name", f.ID)
		}
	}
	if n := strings.Count(text, "\n| `"); n != len(Formats()) {
		t.Errorf("docs/FORMATS.md has %d rows for %d formats", n, len(Formats()))
	}
	for _, name := range []string{"FORMATS.md", "DETECTION.md", "PERFORMANCE.md"} {
		raw, err := os.ReadFile("../docs/" + name)
		if err != nil {
			t.Fatal(err)
		}
		if want := strconv.Itoa(len(Formats())) + " kinds of "; !strings.Contains(string(raw), want) {
			t.Errorf("docs/%s does not say %q", name, want)
		}
	}
}

func TestOrdinaryTextGivesNoFinding(t *testing.T) {
	text := `package main // sk_test_ is a prefix, ghp_ too; AKIA alone is nothing
func main() { fmt.Println("hello", 0xdeadbeef, "ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa") }
commit 4f2a9c0d1e8b7a6f5c4d3e2b1a0f9e8d7c6b5a49 sha256:9f86d081884c7d659a2feaa0c55ad015a3bf4f1b2b0b822cd15d6c15b0f00a08
`
	if got := Detect([]byte(text)); len(got) != 0 {
		t.Fatalf("findings in ordinary text: %+v", got)
	}
}

// A key that ends in a row of x stands in a document where the real one belongs.
func TestAKeyThatIsCrossedOut(t *testing.T) {
	x := strings.Repeat("x", 40)
	for key, want := range map[string]int{
		"ghp_" + x[:36]: 0, "sk_" + "live_" + x[:24]: 0, "AKIA" + strings.ToUpper(x[:16]): 0, "xoxb-" + x[:24]: 0, "sk-ant-" + x: 0,
		"sk_" + "live_FAKEEXAMPLEFAKEEXAMPLE" + x[:2]: 1, "sk_" + "live_FAKE" + x[:16] + "FAKE": 1,
	} {
		if got := Detect([]byte("export KEY=" + key + "\n")); len(got) != want {
			t.Errorf("%s: %d findings, want %d", key, len(got), want)
		}
	}
}

func TestPublicPrefixLen(t *testing.T) {
	if n := PublicPrefixLen([]byte("sk_" + "test_FAKEEXAMPLE")); n != 8 {
		t.Errorf("sk_test_: %d", n)
	}
	if n := PublicPrefixLen([]byte("sk-ant-FAKEEXAMPLE")); n != 7 {
		t.Errorf("the longest prefix must win: %d", n)
	}
	if n := PublicPrefixLen([]byte("FAKE-password")); n != 0 {
		t.Errorf("no prefix: %d", n)
	}
}

// The texts worked out for a pattern let Detect skip it for a file that
// cannot match. They must never be wrong: a match that holds none of them
// would be a key that is missed without a word.
func TestNeeded(t *testing.T) {
	for pattern, want := range map[string]string{
		`\bxai-[0-9A-Za-z]{70,}\b`:                            "xai-",
		`\b[sr]k_(?:test|live)_[0-9A-Za-z]{20,}\b`:            "rk_live_ rk_test_ sk_live_ sk_test_",
		`\b(?:AKIA|ASIA)[0-9A-Z]{16}\b`:                       "AKIA ASIA",
		`\bgh[pousr]_[0-9A-Za-z]{36,}\b`:                      "gho_ ghp_ ghr_ ghs_ ghu_",
		`\b[0-9A-Za-z]{14}\.atlasv1\.[0-9A-Za-z_-]{60,}`:      ".atlasv1.",
		`\b\d{8,10}:AA[0-9A-Za-z_-]{33}`:                      ":AA",
		`\bsk-(?:proj-)?[0-9A-Za-z_-]{32,}`:                   "sk-",
		`\b(?:sb_secret_[0-9A-Za-z_-]{20,}|sbp_[0-9a-z]{40})`: "sb_secret_ sbp_",
		`\beyJ[0-9A-Za-z_-]{10,}\.eyJ[0-9A-Za-z_-]{10,}\.x`:   ".eyJ",
		`-----BEGIN (?:RSA |EC )?PRIVATE KEY`:                 "-----BEGIN ",
		`https://discord(?:app)?\.com/api/webhooks/\d{15,}`:   ".com/api/webhooks/",
		// Nothing useful can be said about these.
		`[0-9a-f]{32}`:     "",
		`ab?`:              "",
		`(?i)secret_[a-z]`: "",
		`a|[0-9]{40}`:      "",
		`\bx[a-z]*y`:       "",
	} {
		if got := strings.Join(needed(pattern), " "); got != want {
			t.Errorf("%s: needs %q, want %q", pattern, got, want)
		}
	}
}

// The same promise, tried by brute force: for small patterns, every text
// over a small alphabet that matches has to hold one of the needed texts.
func TestNeededIsNeverWrong(t *testing.T) {
	patterns := []string{
		`ab(?:c|d)a`, `a[bc]{2}d`, `(?:ab|cd)+a`, `a(?:b|cd)?dab`, `\babc`, `a{2}b{1,2}cd`, `(?:abc|d)(?:a|bcd)`,
		`[ab]c[cd]a`, `abc|bcd|cda`, `a*bcd`, `(?:a|b)(?:c|d)(?:a|d)c`, `abcd?`, `ab+cd`, `(?:abc)+`, `a(?:bc)*dab`,
		`d[a-c]{3}`, `(?:ab){2}`, `a.bcd`, `(?:a|bc)d{2}a`, `abc[cd]*|abd+`, `ab(?:cd+|d)a*`, `(?:abc+|abd)c`, `a(?:b+c|bd)`,
		`(?:a+b|c)dab`, `ab(?:c*d|a)`, `(?:ab|a)(?:cd|d)`, `a?bcd`, `(?:ab)?cda`, `abc(?:d|)`, `(?:|a)bcd`, `ab(?:c|d+)(?:a|b)`,
	}
	const alphabet = "abcd"
	var texts []string
	var build func(prefix string, left int)
	build = func(prefix string, left int) {
		texts = append(texts, prefix)
		if left == 0 {
			return
		}
		for _, c := range alphabet {
			build(prefix+string(c), left-1)
		}
	}
	build("", 7)
	for _, p := range patterns {
		needs := needed(p)
		if needs == nil {
			continue
		}
		re := regexp.MustCompile(p)
		matched := 0
	next:
		for _, text := range texts {
			if !re.MatchString(text) {
				continue
			}
			matched++
			for _, n := range needs {
				if strings.Contains(text, n) {
					continue next
				}
			}
			t.Fatalf("%s matches %q, which holds none of %q", p, text, needs)
		}
		if matched == 0 {
			t.Errorf("%s: no text was tried against it", p)
		}
	}
}

// Every format: its own example holds one of its needed texts, most formats
// have some, and all examples in one text are each found as what they are.
func TestFormatsAndTheirNeeds(t *testing.T) {
	starts, needs := 0, 0
	var all strings.Builder
	for _, f := range Formats() {
		m := f.re.FindString("key = " + examples[f.ID])
		if f.starts != nil {
			starts++
			if !slices.ContainsFunc(f.starts, func(s string) bool { return strings.HasPrefix(m[f.before:], s) }) {
				t.Errorf("%s: its own example has none of %q at %d", f.ID, f.starts, f.before)
			}
		}
		if f.needs != nil {
			needs++
			if !slices.ContainsFunc(f.needs, func(s string) bool { return strings.Contains(m, s) }) {
				t.Errorf("%s: its own example holds none of %q", f.ID, f.needs)
			}
		}
		all.WriteString("x = " + examples[f.ID] + "\n")
	}
	if n := len(Formats()); starts < n*9/10 || starts+needs < n {
		t.Errorf("of %d formats, %d have a known beginning and %d more a text they need", n, starts, needs)
	}
	got := Detect([]byte(all.String()))
	if len(got) != len(Formats()) {
		t.Fatalf("%d findings for %d examples", len(got), len(Formats()))
	}
	for i, f := range Formats() {
		if got[i].ID != f.ID || got[i].Line != i+1 {
			t.Errorf("line %d: found %s, want %s", i+1, got[i].ID, f.ID)
		}
	}
}

func BenchmarkDetect(b *testing.B) {
	text := []byte(strings.Repeat("func main() { fmt.Println(\"hello\", value, other) } // ordinary source text, nothing to find\n", 12000))
	b.SetBytes(int64(len(text)))
	for i := 0; i < b.N; i++ {
		Detect(text)
	}
}

// everywhere is the plain way to do what Detect does: every format is
// searched for in the whole text.
func everywhere(text []byte) []Finding {
	var out []Finding
	for i, f := range formats {
		for _, loc := range f.re.FindAllIndex(text, -1) {
			if f.holds(text[loc[0]:loc[1]]) {
				out = append(out, Finding{ID: f.ID, Name: f.Name, Start: loc[0], End: loc[1], rank: i})
			}
		}
	}
	return onePerPlace(text, out)
}

// Detect looks only where a key can begin. It has to find what a search of
// the whole text finds, in texts that are mixed from parts of keys.
func TestDetectMissesNothing(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	between := []string{" ", "\n", "\"", "=", "-", "_", ".", "/", "a", "Z9", "sk-", "eyJ", "é", ":", "\\n", "", "", ","}
	found := 0
	for round := 0; round < 3000; round++ {
		var b strings.Builder
		for i := 0; i < 1+rng.Intn(14); i++ {
			e := examples[formats[rng.Intn(len(formats))].ID]
			switch rng.Intn(6) { // most stay whole
			case 0: // the beginning of a key
				e = e[:rng.Intn(len(e)+1)]
			case 1: // the end of one
				e = e[rng.Intn(len(e)+1):]
			case 2: // one that goes on
				e += strings.Repeat("aB3", rng.Intn(400))
			}
			b.WriteString(e + between[rng.Intn(len(between))])
		}
		text := []byte(b.String())
		got, want := Detect(text), everywhere(text)
		if !reflect.DeepEqual(got, want) && len(got)+len(want) > 0 {
			t.Fatalf("round %d, a text of %d characters: %d findings, want %d", round, len(text), len(got), len(want))
		}
		found += len(got)
	}
	if found < 5000 {
		t.Errorf("only %d findings in all rounds: the texts test too little", found)
	}
}

// A text that begins a key over and over takes no longer than others.
func TestDetectOnATextMadeToBeSlow(t *testing.T) {
	for _, part := range []string{"-eyJaaaaaaaaaaa", "-sk-", "/xoxb-1", ".pat" + strings.Repeat("a", 14)} {
		text := []byte(strings.Repeat(part, 1<<20/len(part)))
		start := pace.Used()
		got := Detect(text)
		took := pace.Used() - start
		if want := everywhere(text); !reflect.DeepEqual(got, want) && len(got)+len(want) > 0 {
			t.Errorf("%q over and over: %d findings, want %d", part, len(got), len(want))
		}
		if took > 20*time.Second {
			t.Errorf("%q over and over: 1 MiB took %v", part, took)
		}
		t.Logf("%q: %v, %d finding(s)", part, took, len(got))
	}
}
