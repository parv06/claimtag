package literal

import (
	"bytes"
	"fmt"
	"math/rand"
	"reflect"
	"sort"
	"strings"
	"testing"
)

type place struct{ text, start int }

func all(s *Set, data []byte) []place {
	var out []place
	s.Each(data, func(text, start int) bool {
		out = append(out, place{text, start})
		return true
	})
	return out
}

func sorted(p []place) []place {
	sort.Slice(p, func(i, j int) bool {
		if p[i].start != p[j].start {
			return p[i].start < p[j].start
		}
		return p[i].text < p[j].text
	})
	return p
}

func TestEachFindsWhatPlainSearchFinds(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for round := 0; round < 400; round++ {
		letters := "abAB_-é"[:2+rng.Intn(6)]
		word := func(max int) string {
			b := make([]byte, 1+rng.Intn(max))
			for i := range b {
				b[i] = letters[rng.Intn(len(letters))]
			}
			return string(b)
		}
		var texts []string
		for i := 0; i < 1+rng.Intn(12); i++ {
			texts = append(texts, word(5))
		}
		data := []byte(word(300))
		fold := round%2 == 1
		lower := func(s string) string {
			if !fold {
				return s
			}
			return strings.Map(func(r rune) rune {
				if r >= 'A' && r <= 'Z' {
					return r + 32
				}
				return r
			}, s)
		}
		var want []place
		for i, text := range texts {
			for at := 0; at+len(text) <= len(data); at++ {
				// Byte for byte: the data may be cut inside a letter.
				same := true
				for k := 0; k < len(text); k++ {
					a, b := data[at+k], text[k]
					if fold {
						a, b = lower(string(rune(a)))[0], lower(string(rune(b)))[0]
						if data[at+k] >= 0x80 || text[k] >= 0x80 {
							a, b = data[at+k], text[k]
						}
					}
					if a != b {
						same = false
						break
					}
				}
				if same {
					want = append(want, place{i, at})
				}
			}
		}
		got := sorted(all(New(texts, fold), data))
		if !reflect.DeepEqual(got, sorted(want)) {
			t.Fatalf("round %d, fold %v, texts %q in %q:\n got %v\nwant %v", round, fold, texts, data, got, want)
		}
	}
}

func TestEachGoesByTheEndAndStops(t *testing.T) {
	s := New([]string{"he", "she", "his", "hers"}, false)
	want := []place{{1, 1}, {0, 2}, {3, 2}}
	if got := all(s, []byte("ushers")); !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	n := 0
	s.Each([]byte("he he he"), func(int, int) bool { n++; return n < 2 })
	if n != 2 {
		t.Errorf("went on %d times after being told to stop at 2", n)
	}
}

func BenchmarkEach(b *testing.B) {
	var texts []string
	for i := 0; i < 200; i++ {
		texts = append(texts, fmt.Sprintf("k%02dx_live_", i))
	}
	s := New(texts, false)
	data := bytes.Repeat([]byte("func main() { fmt.Println(\"hello\", value, other) } // ordinary source text, nothing to find\n"), 12000)
	b.SetBytes(int64(len(data)))
	for i := 0; i < b.N; i++ {
		s.Each(data, func(int, int) bool { return true })
	}
}
