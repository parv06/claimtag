package scrub

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"math/rand"
	"reflect"
	"strings"
	"testing"

	"claimtag/internal/match"
)

// All values are made up.
const (
	jsonSecret  = "FAKE-json-secret-Zq8Lm2Xw9Tn4"
	jsonMask    = "ctag_jsonaaaaaaaaaaaaaaaaaaaaaa"
	oddSecret   = "FAKE \"quoted\" \\ back\nline two\tend"
	oddMask     = "ctag_oddbbbbbbbbbbbbbbbbbbbbbbb"
	digitSecret = "40041234567890123"
	digitMask   = "ctag_digitcccccccccccccccccccc"
)

func testMatcher(t testing.TB) *match.Matcher {
	t.Helper()
	var b match.Builder
	for _, s := range [][3]string{{"id-json", jsonMask, jsonSecret}, {"id-odd", oddMask, oddSecret}, {"id-digit", digitMask, digitSecret}} {
		if err := b.Add(s[0], s[1], []byte(s[2])); err != nil {
			t.Fatal(err)
		}
	}
	m := b.Build()
	t.Cleanup(m.Close)
	return m
}

// known is a Scrubber that goes by the vault alone.
func known(m *match.Matcher) *Scrubber {
	return &Scrubber{Known: m.TryMask, IsMask: func(v string) bool { return strings.HasPrefix(v, "ctag_") }, KnownOnly: true}
}

func quoted(t testing.TB, s string) string {
	t.Helper()
	raw, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func TestKnownInJSON(t *testing.T) {
	m := testMatcher(t)
	b64 := base64.StdEncoding.EncodeToString([]byte("key=" + jsonSecret + "\n"))
	cases := []struct {
		name, in, want string
		hits           int
	}{
		{"a value", `{"prompt":"use ` + jsonSecret + ` now"}`, `{"prompt":"use ` + jsonMask + ` now"}`, 1},
		{"nested, twice", `{"a":[{"b":{"c":"` + jsonSecret + `"}},"` + jsonSecret + `"]}`, `{"a":[{"b":{"c":"` + jsonMask + `"}},"` + jsonMask + `"]}`, 2},
		{"a key", `{"` + jsonSecret + `":1}`, `{"` + jsonMask + `":1}`, 1},
		{"the rest is kept byte for byte", "{ \"n\" : 12345678901234567890123 ,\n\t\"f\":1.0e+10, \"z\":-0.000,\"s\":\"" + jsonSecret + "\" , \"u\":\"\\u00e9\\/\" }",
			"{ \"n\" : 12345678901234567890123 ,\n\t\"f\":1.0e+10, \"z\":-0.000,\"s\":\"" + jsonMask + "\" , \"u\":\"\\u00e9\\/\" }", 1},
		{"an original that JSON writes with escapes", `{"t":` + quoted(t, "before "+oddSecret+" after") + `}`, `{"t":"before ` + oddMask + ` after"}`, 1},
		{"an original split by an escape of one of its letters", `{"t":"` + strings.Replace(jsonSecret, "-json-", `\u002djson\u002D`, 1) + `"}`, `{"t":"` + jsonMask + `"}`, 1},
		{"escapes around a find are written anew, and mean the same", `{"t":"a\u0041\n\"` + jsonSecret + `\\\ud83d\ude00"}`, `{"t":"aA\n\"` + jsonMask + `\\😀"}`, 1},
		{"a number", `{"card": ` + digitSecret + `}`, `{"card": "` + digitMask + `"}`, 1},
		{"inside a longer number", `[9` + digitSecret + `9]`, `["9` + digitMask + `9"]`, 1},
		{"base64 inside a string", `{"file":"` + b64 + `"}`, "", 1},
		{"a mask is left alone", `{"t":"` + jsonMask + `"}`, `{"t":"` + jsonMask + `"}`, 0},
		{"a tab and 'oken' is not the secret 'token…'", `{"t":"\tAKE-json-secret"}`, `{"t":"\tAKE-json-secret"}`, 0},
		{"no string at all", `[1,2.5,true,false,null,{}]`, `[1,2.5,true,false,null,{}]`, 0},
		{"a top-level string", `"` + jsonSecret + `"`, `"` + jsonMask + `"`, 1},
		{"a control character beside a find", `{"t":"\u0001` + jsonSecret + `\u001f"}`, `{"t":"\u0001` + jsonMask + `\u001f"}`, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if !json.Valid([]byte(c.in)) {
				t.Fatalf("the test's own input is not JSON: %s", c.in)
			}
			res, err := known(m).JSON([]byte(c.in))
			if err != nil {
				t.Fatal(err)
			}
			out, hits := res.Body, res.Known
			if len(hits) != c.hits {
				t.Errorf("%d find(s), want %d", len(hits), c.hits)
			}
			if !json.Valid(out) {
				t.Fatalf("what came out is not JSON: %s", out)
			}
			if c.want != "" && string(out) != c.want {
				t.Errorf("got  %s\nwant %s", out, c.want)
			}
			for _, s := range []string{jsonSecret, digitSecret, "quoted"} {
				if bytes.Contains(out, []byte(s)) {
					t.Errorf("an original is still there: %s", out)
				}
			}
			if _, left, _ := m.TryMask(out); len(left) > 0 {
				t.Errorf("the matcher still finds an original in what came out: %+v", left)
			}
		})
	}
}

// A document without an original is not written anew: the very same bytes
// come back.
func TestAnUntouchedDocumentIsReturnedItself(t *testing.T) {
	m := testMatcher(t)
	doc := []byte(`{"model":"m","messages":[{"role":"user","content":"nothing to see \"here\"\n"}],"max_tokens":1024}`)
	res, err := known(m).JSON(doc)
	if err != nil || res.Changed() != 0 {
		t.Fatalf("%v, %+v", err, res)
	}
	out := res.Body
	if &out[0] != &doc[0] || len(out) != len(doc) {
		t.Error("the document was copied although nothing was replaced")
	}
}

func TestBrokenJSON(t *testing.T) {
	m := testMatcher(t)
	for _, in := range []string{`"no end`, `{"a":"b\`, `"\`, `"\u12`, `-`, `"` + strings.Repeat(`\`, 9), `{} {}`, `{"a":1,}`} {
		if res, err := known(m).JSON([]byte(in)); err != ErrNotJSON || res.Body != nil {
			t.Errorf("%q: %v, %q", in, err, res.Body)
		}
	}
	for _, in := range []string{`"\ud83d"`, `"\ud83d\u0041"`, `""`, `{}`, `[]`, ` [ { } , [ ] ] `, `null`, `-1.5e+7`} {
		if res, err := known(m).JSON([]byte(in)); err != nil || string(res.Body) != in {
			t.Errorf("%q: %v, %q", in, err, res.Body)
		}
	}
	if got := string(unescape(nil, []byte(`a\ud83dZ\ude00\u00e9\uD83D\uDE00`))); got != "a\ufffdZ\ufffdé😀" {
		t.Errorf("halves of a pair: %q", got)
	}
}

// Many made-up documents: with no original in them they come back the same;
// with one laid into any string, they come back valid, without it, and
// meaning the same as the document with the mask written in by hand.
func TestManyDocuments(t *testing.T) {
	m := testMatcher(t)
	rng := rand.New(rand.NewSource(7))
	pieces := []string{"", "a", "é", "😀", "\"", "\\", "\n", "\t", "/", "\u0001", " ", "{", "}", "[", ",", ":", "\\n", "\\u0041", "ctag_", "FAKE", "0123456789", "\u2028"}
	var text func(secret string) string
	text = func(secret string) string {
		var sb strings.Builder
		at := rng.Intn(6)
		for i := 0; i < 6; i++ {
			if i == at {
				sb.WriteString(secret)
			}
			sb.WriteString(pieces[rng.Intn(len(pieces))])
		}
		return sb.String()
	}
	var build func(depth int, secret string) any
	build = func(depth int, secret string) any {
		switch k := rng.Intn(6); {
		case depth > 3 || k == 0:
			return text(secret)
		case k == 1:
			return rng.Float64() * 1e6
		case k == 2:
			return []any{build(depth+1, secret), rng.Intn(1000), nil, build(depth+1, "")}
		case k == 3:
			return map[string]any{text(""): build(depth+1, secret), "k" + fmt.Sprint(rng.Intn(9)): true}
		case k == 4:
			return map[string]any{text(secret): build(depth+1, "")}
		}
		return text(secret)
	}
	for i := 0; i < 400; i++ {
		for _, pair := range [][2]string{{"", ""}, {jsonSecret, jsonMask}, {oddSecret, oddMask}} {
			seed := rng.Int63()
			rng.Seed(seed)
			with := build(0, pair[0])
			rng.Seed(seed)
			byHand := build(0, pair[1])
			doc, err := json.Marshal(with)
			if err != nil {
				t.Fatal(err)
			}
			if i%2 == 1 { // as some clients write it: every character outside ASCII as an escape
				doc = asciiOnly(doc)
			}
			res, err := known(m).JSON(doc)
			if err != nil {
				t.Fatalf("%v: %s", err, doc)
			}
			out, hits := res.Body, res.Known
			if !json.Valid(out) {
				t.Fatalf("not JSON any more:\n in  %s\n out %s", doc, out)
			}
			if pair[0] == "" {
				if len(hits) != 0 || !bytes.Equal(out, doc) {
					t.Fatalf("a document without an original was changed:\n in  %s\n out %s", doc, out)
				}
				continue
			}
			var got, want any
			json.Unmarshal(out, &got)
			wantDoc, _ := json.Marshal(byHand)
			json.Unmarshal(wantDoc, &want)
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("the masked document does not mean what it should:\n in   %s\n out  %s\n want %s", doc, out, wantDoc)
			}
		}
	}
}

// asciiOnly writes every character outside ASCII as \uXXXX.
func asciiOnly(doc []byte) []byte {
	var out []byte
	for _, r := range string(doc) {
		switch {
		case r < 0x80:
			out = append(out, byte(r))
		case r > 0xffff:
			r -= 0x10000
			out = fmt.Appendf(out, "\\u%04x\\u%04x", 0xd800+(r>>10), 0xdc00+(r&0x3ff))
		default:
			out = fmt.Appendf(out, "\\u%04x", r)
		}
	}
	return out
}
