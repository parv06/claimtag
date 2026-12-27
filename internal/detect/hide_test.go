package detect

import (
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"testing"
	"time"

	"claimtag/internal/pace"
)

func TestHide(t *testing.T) {
	key := "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
	github := "ghp_" + strings.Repeat("FAKEEXAMPLE", 3) + "0000"
	for _, c := range []struct{ what, file, text, want string }{
		{"nothing", "a.yaml", "port: 80\nname: shop\n", "port: 80\nname: shop\n"},
		{"a name", "a.yaml", "port: 80\npassword: Nutmeg84!FAKE\nname: shop\n", "port: 80\npassword: [hidden by claimtag: a value (1)]\nname: shop\n"},
		{"a format", "", "token " + github + " works\n", "token [hidden by claimtag: GitHub token (1)] works\n"},
		{"the same value twice, and another", "a.sh", "export API_KEY=" + key + "\ncurl -H 'X-Api-Key: " + key + "' x\nexport DB_PASSWORD=Nutmeg84!FAKE\n",
			"export API_KEY=[hidden by claimtag: a value (1)]\ncurl -H 'X-Api-Key: [hidden by claimtag: a value (1)]' x\nexport DB_PASSWORD=[hidden by claimtag: a value (2)]\n"},
		{"an address", "a.txt", "postgres://app:" + key + "@db.shop.test/shop", "postgres://app:[hidden by claimtag: a password inside an address (1)]@db.shop.test/shop"},
		{"a longer key than its format", "", "ghp_" + strings.Repeat("FAKEEXAMPLE", 5) + "&x=1", "[hidden by claimtag: GitHub token (1)]&x=1"},
		{"the allow word", "a.yaml", "password: Nutmeg84!FAKE # claimtag:allow\ntoken: " + key + "\n", "password: Nutmeg84!FAKE # claimtag:allow\ntoken: [hidden by claimtag: a value (1)]\n"},
		{"only possible", "a_test.go", "var password = \"Nutmeg84!FAKE\"\n", "var password = \"Nutmeg84!FAKE\"\n"},
		{"a mask", ".env", "DB_PASSWORD=ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa\n", "DB_PASSWORD=ctag_aaaaaaaaaaaaaaaaaaaaaaaaaa\n"},
		{"a stand-in", ".env", "DB_PASSWORD=[hidden by claimtag: a value (1)]\n", "DB_PASSWORD=[hidden by claimtag: a value (1)]\n"},
	} {
		h := &Hider{}
		if got := h.Text(c.text, Options{Name: c.file, Depth: DefaultDepth}); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.what, got, c.want)
		}
		if got := HoldsStandIn(c.want); got != strings.Contains(c.want, "[hidden") {
			t.Errorf("%s: HoldsStandIn is %v", c.what, got)
		}
		again := &Hider{}
		if got := again.Text(c.want, Options{Name: c.file, Depth: DefaultDepth}); got != c.want {
			t.Errorf("%s: a second time changes it: %q", c.what, got)
		}
	}
	// Every copy goes, also one in an encoding or under a name that says
	// nothing, before or after the place that gave the value away, and in
	// another text.
	h := &Hider{}
	h.Look("token: "+key+"\nPIN_SECRET=847392\n", Options{Name: ".env"})
	b64 := base64.StdEncoding.EncodeToString([]byte("user:" + key))
	for text, want := range map[string]string{
		"x=" + key + "\n": "x=[hidden by claimtag: a value (1)]\n",
		"a" + key + "b":   "a[hidden by claimtag: a value (1)]b",
		"hex " + hex.EncodeToString([]byte(key)) + ".":    "hex [hidden by claimtag: a value (1)].",
		"pin 847392, id 18473925, 847392":                 "pin [hidden by claimtag: a value (2)], id 18473925, [hidden by claimtag: a value (2)]",
		"nothing here":                                    "nothing here",
		"https://x.test/?t=" + key + "&u=" + key + "#top": "https://x.test/?t=[hidden by claimtag: a value (1)]&u=[hidden by claimtag: a value (1)]#top",
	} {
		if got := h.Hide(text); got != want {
			t.Errorf("a copy in %q:\n got %q\nwant %q", text, got, want)
		}
	}
	if got := h.Hide("Basic " + b64); strings.Contains(got, b64[8:]) || !strings.Contains(got, "(1)]") {
		t.Errorf("a copy in base64: %q", got)
	}
	// What is found later is hidden too, and gets a number of its own.
	h.Look("password: Nutmeg84!FAKE\n", Options{Name: "a.yaml"})
	if got := h.Hide("Nutmeg84!FAKE and " + key); got != "[hidden by claimtag: a value (3)] and [hidden by claimtag: a value (1)]" {
		t.Errorf("after a second look: %q", got)
	}
	// A block of several lines leaves as many lines behind.
	text := "a: 1\nkey: |\n  " + strings.ReplaceAll(pem, "\n", "\n  ") + "\nport: 80\n"
	h = &Hider{}
	got := h.Text(text, Options{Name: "a.yaml", Depth: DefaultDepth})
	if strings.Count(got, "\n") != strings.Count(text, "\n") || strings.Contains(got, "MII") || strings.Contains(got, "-----") || !strings.HasSuffix(got, "\nport: 80\n") {
		t.Errorf("a private key: %q", got)
	}
	// What the caller keeps stays: a mask in the shape of a key.
	h = &Hider{Keep: func(v string) bool { return v == github }}
	if text := "a=" + github; h.Text(text, Options{}) != text || h.Places != 0 {
		t.Error("the kept value was hidden")
	}
}

// Hiding a secret leaves nothing of it, and what stands in its place is no
// find: a second look at the same text changes nothing. A hook of an AI tool
// that looks twice relies on that.
func TestHidingLeavesNothing(t *testing.T) {
	n := 6
	if raced {
		n = 1
	}
	all, bad := 0, 0
	eachMade(n, func(m maker, w way, v, text string) {
		opt := Options{Name: w.file, Depth: DefaultDepth}
		h := &Hider{}
		got := h.Text(text, opt)
		if len(h.Hidden) == 0 {
			return // counted by TestHowMuchIsFound
		}
		all++
		if left := strings.TrimSuffix(got, "\n"); strings.Contains(left, v) || h.Places == 0 {
			if bad++; bad < 20 {
				t.Errorf("%s, %s: still there\n %q\n %q", w.what, m.kind, text, got)
			}
			return
		}
		again := &Hider{}
		if twice := again.Text(got, opt); twice != got {
			if bad++; bad < 20 {
				t.Errorf("%s, %s: a second look changes it\n %q\n %q\n %q", w.what, m.kind, text, got, twice)
			}
		}
	})
	if all < 100 || bad > 0 {
		t.Errorf("%d texts, %d wrong", all, bad)
	}
}

// How far the search for copies of a value goes depends on the value.
func TestWhereCopiesAreHidden(t *testing.T) {
	const note = "[hidden by claimtag: a value (1)]"
	for _, c := range []struct{ what, value, other, want string }{
		{"a random value", "Zq7Lk2FAKEXw9Rt4", "a/Zq7Lk2FAKEXw9Rt4/b xZq7Lk2FAKEXw9Rt4x", "a/" + note + "/b x" + note + "x"},
		{"an ordinary word", "supersecret", "image: supersecret:16, a supersecret plan", "image: supersecret:16, a supersecret plan"},
		{"a word with a capital letter", "Supersecret", "Supersecret is a word", "Supersecret is a word"},
		{"a long number", "84739201", "pin 84739201 id 1847392011 (84739201)", "pin " + note + " id 1847392011 (" + note + ")"},
		{"a short password", "p4s!w9", "with p4s!w9 and xp4s!w9x", "with " + note + " and xp4s!w9x"},
		{"three words", "harbor nutmeg lantern", "say: harbor nutmeg lantern!", "say: " + note + "!"},
	} {
		h := &Hider{}
		file := "DB_PASSWORD=" + c.value + "\n"
		h.Look(file, Options{Name: ".env"})
		if got := h.Hide(file); got != "DB_PASSWORD="+note+"\n" {
			t.Errorf("%s: where it was found: %q", c.what, got)
		}
		if got := h.Hide(c.other); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.what, got, c.want)
		}
	}
	// Two values that overlap go together, and a value inside a layer of
	// JSON inside base64 goes with it.
	h := &Hider{}
	h.Look("A_SECRET=Zq7Lk2FAKEXw9\nB_SECRET=FAKEXw9Rt4Vn8\n", Options{Name: ".env"})
	if got := h.Hide("<Zq7Lk2FAKEXw9Rt4Vn8>"); got != "<"+note+">" {
		t.Errorf("two that overlap: %q", got)
	}
	inner := b64(`{"k":"` + b64("user:Zq7Lk2FAKEXw9:") + `"}`)
	if got := h.Hide("x " + inner + " y"); strings.Contains(got, inner[12:]) || !strings.Contains(got, note) || !strings.HasPrefix(got, "x ") || !strings.HasSuffix(got, " y") {
		t.Errorf("two layers: %q", got)
	}
}

// A text with more secrets than are worth taking out one by one goes as a
// whole. None of them may stay because a list was full.
func TestHidingALongList(t *testing.T) {
	var b strings.Builder
	b.WriteString("name,password\n")
	for i := 0; i < 25000; i++ {
		fmt.Fprintf(&b, "user%d,FAKE%dxQ!%d\n", i, i*7919, i)
	}
	h := &Hider{}
	at := pace.Used()
	got := h.Text(b.String(), Options{})
	if got != "[hidden by claimtag: a list of many secrets (1)]" || !HoldsStandIn(got) {
		t.Errorf("a long list: %.200s", got)
	}
	if got := h.Hide("another text"); got != "another text" {
		t.Errorf("another text: %q", got)
	}
	// Many small texts: the same limit counts for all of them together.
	h = &Hider{}
	var texts []string
	for i := 0; i < 12000; i++ {
		texts = append(texts, fmt.Sprintf("password: FAKE%dxQ!%d\n", i*7919, i))
		h.Look(texts[i], Options{Name: "a.yaml"})
	}
	for _, text := range texts {
		if got := h.Hide(text); strings.Contains(got, "xQ!") {
			t.Fatalf("one of many small texts: %q", got)
		}
	}
	if took := pace.Used() - at; took > 5*time.Second && !raced {
		t.Errorf("it took %v", took)
	}
}

// A value that was read from JSON already stands apart from its name.
func TestSearchUnder(t *testing.T) {
	key := "Zq7Lk2" + "FAKE" + "Xw9Rt4Vn8Pc3Bh6Md"
	for _, c := range []struct {
		name, value, file string
		want              Sure
	}{
		{"password", "Nutmeg84!FAKE", "", Likely},
		{"apiKey", key, "", Likely},
		{"api_key", key + "\n", "", Likely},
		{"tokenGithub", key, "", Likely},
		{"title", key, "", 0},
		{"password", "changeme", "", 0},
		{"password", "nutmegharbor", "", Possible},
		{"DB_PASSWORD", "supersecret", ".env", Likely},
		{"password", "Nutmeg84!FAKE", "login_test.json", Possible},
		{"body", "the password is Nutmeg84!FAKE", "", Likely},
		{"password", "", "", 0},
		{"password", "Your password must have 8 characters", "", 0},
		{"integrity", "sha512-" + strings.Repeat(key, 3), "", 0},
	} {
		got := SearchUnder(c.name, c.value, Options{Name: c.file, Depth: DefaultDepth})
		var most Sure
		for _, f := range got {
			most = max(most, f.Sure)
		}
		if most != c.want || len(got) > 1 {
			t.Errorf("%s=%q in %q: %+v, want %v", c.name, c.value, c.file, got, c.want)
		}
		if most > 0 && strings.TrimSpace(c.value) == c.value && c.name != "body" && (got[0].Start != 0 || got[0].End != len(c.value)) {
			t.Errorf("%s=%q: the find covers %d to %d", c.name, c.value, got[0].Start, got[0].End)
		}
	}
	for name, want := range map[string]bool{".env": true, "a/.env.production": true, ".npmrc": true, "~/.aws/credentials": true, ".env.example": false, "main.go": false, "": false} {
		if MadeForLogins(name) != want {
			t.Errorf("MadeForLogins(%q) is %v", name, !want)
		}
	}
}
