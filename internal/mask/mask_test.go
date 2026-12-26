package mask

import (
	"errors"
	"regexp"
	"strings"
	"testing"
)

var standard = regexp.MustCompile(`^ctag_[a-z2-7]{26}$`)

func TestNewIsWellFormedAndUnique(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 2000; i++ {
		m, err := New()
		if err != nil {
			t.Fatal(err)
		}
		if !standard.MatchString(m) || !IsStandard(m) {
			t.Fatalf("malformed mask %q", m)
		}
		if seen[m] {
			t.Fatalf("mask repeated after %d draws", i)
		}
		seen[m] = true
	}
}

func TestNewUsesEveryCharacterInEveryPosition(t *testing.T) {
	// A crude check that no position is stuck: over many draws, each of the 26
	// positions must show many different characters.
	var seen [bodyLen]map[byte]bool
	for i := range seen {
		seen[i] = map[byte]bool{}
	}
	for i := 0; i < 3000; i++ {
		m, _ := New()
		for j := 0; j < bodyLen; j++ {
			seen[j][m[len(Prefix)+j]] = true
		}
	}
	for j, s := range seen {
		if len(s) < 30 {
			t.Errorf("position %d shows only %d of 32 characters", j, len(s))
		}
	}
}

func TestIsStandardRejectsLookalikes(t *testing.T) {
	good, _ := New()
	for _, bad := range []string{"", "ctag_", good[:len(good)-1], good + "a", "CTAG_" + good[5:], good[:10] + "1" + good[11:], good[:10] + "A" + good[11:]} {
		if IsStandard(bad) {
			t.Errorf("IsStandard(%q) = true", bad)
		}
	}
}

func TestShapeKeepsLengthAndClasses(t *testing.T) {
	orig := []byte("sk_" + "test_FAKEabcDEF123456ghiJKL7890mnoPQR12") // fake
	for i := 0; i < 200; i++ {
		m, err := Shape(orig, 0)
		if err != nil {
			t.Fatal(err)
		}
		if len(m) != len(orig) {
			t.Fatalf("length %d, want %d", len(m), len(orig))
		}
		if m == string(orig) {
			t.Fatal("mask equals the original")
		}
		for j := range orig {
			if class(orig[j]) != class(m[j]) {
				t.Fatalf("class changed at %d", j)
			}
			if class(orig[j]) == "" && orig[j] != m[j] {
				t.Fatalf("punctuation changed at %d", j)
			}
		}
	}
}

func TestShapeKeepsOnlyTheGivenPrefix(t *testing.T) {
	orig := []byte("sk_" + "test_FAKEabcDEF123456ghiJKL7890mnoPQR12")
	m, err := Shape(orig, 8)
	if err != nil {
		t.Fatal(err)
	}
	if m[:8] != "sk_test_" {
		t.Fatalf("prefix not kept: %q", m[:8])
	}
	// The rest must not be a copy: with 34 random positions an equal tail is impossible in practice.
	if m[8:] == string(orig[8:]) {
		t.Fatal("tail copied from the original")
	}
}

func TestShapeDoesNotLeakOriginalCharacters(t *testing.T) {
	// If Shape copied characters, positions would agree far more often than chance.
	orig := []byte("abcdefghijklmnopqrstuvwxyzabcdefghijklmnopqrstuvwxyz")
	same, total := 0, 0
	for i := 0; i < 400; i++ {
		m, _ := Shape(orig, 0)
		for j := range orig {
			total++
			if m[j] == orig[j] {
				same++
			}
		}
	}
	// Chance is 1 in 26, about 3.8%. Fail above 6%.
	if float64(same)/float64(total) > 0.06 {
		t.Fatalf("%d of %d positions equal the original", same, total)
	}
}

func TestShapeRefusesWeakValues(t *testing.T) {
	for _, weak := range []string{"", "hunter2", "1234567890123456", "short-pass-FAKE", "----------------------------------------"} {
		if _, err := Shape([]byte(weak), 0); !errors.Is(err, ErrShapeTooWeak) {
			t.Errorf("Shape(%q) error = %v, want ErrShapeTooWeak", weak, err)
		}
	}
	// A long prefix can also leave too little room.
	if _, err := Shape([]byte("sk_"+"test_FAKEabcDEF123456ghiJKL7890"), 20); !errors.Is(err, ErrShapeTooWeak) {
		t.Errorf("long prefix: error = %v, want ErrShapeTooWeak", err)
	}
}

func TestLen(t *testing.T) {
	if Len != 31 {
		t.Errorf("Len = %d: a standard mask is ctag_ and 26 characters, 31 in all", Len)
	}
	m, err := New()
	if err != nil || len(m) != Len {
		t.Errorf("New() = %q, %v: want %d characters", m, err, Len)
	}
}

func TestShapeRefusesAPrefixOutsideTheValue(t *testing.T) {
	value := []byte("FAKEabcdefghijklmnopqrstuvwxyzABCDEFGHIJ")
	for _, keep := range []int{-1, len(value) + 1} {
		if _, err := Shape(value, keep); err == nil || errors.Is(err, ErrShapeTooWeak) {
			t.Errorf("Shape(value, %d) error = %v, want a refusal of the prefix length", keep, err)
		}
	}
	// The whole value kept: nothing random is left.
	if _, err := Shape(value, len(value)); !errors.Is(err, ErrShapeTooWeak) {
		t.Errorf("Shape with everything kept: error = %v, want ErrShapeTooWeak", err)
	}
}

func TestShapeNeeds128Bits(t *testing.T) {
	// A small letter is worth log2(26) = 4.70 bits: 27 of them are 126.9
	// bits, 28 are 131.6. A digit is worth 3.32 bits: 38 are 126.2, 39 are 129.6.
	for _, c := range []struct {
		value string
		ok    bool
	}{
		{strings.Repeat("a", 27), false},
		{strings.Repeat("a", 28), true},
		{strings.Repeat("7", 38), false},
		{strings.Repeat("7", 39), true},
		{"keep-" + strings.Repeat("a", 28), true}, // the hyphen is copied and counts for nothing
		{strings.Repeat("-", 100) + strings.Repeat("a", 27), false},
	} {
		_, err := Shape([]byte(c.value), 0)
		if c.ok && err != nil {
			t.Errorf("Shape of %d characters %q...: %v", len(c.value), c.value[:1], err)
		}
		if !c.ok && !errors.Is(err, ErrShapeTooWeak) {
			t.Errorf("Shape of %d characters %q...: error = %v, want ErrShapeTooWeak", len(c.value), c.value[:1], err)
		}
	}
	// The kept prefix does not count.
	if _, err := Shape([]byte(strings.Repeat("a", 30)), 3); !errors.Is(err, ErrShapeTooWeak) {
		t.Errorf("30 letters with 3 kept leave 27: error = %v, want ErrShapeTooWeak", err)
	}
	if _, err := Shape([]byte(strings.Repeat("a", 30)), 2); err != nil {
		t.Errorf("30 letters with 2 kept leave 28: %v", err)
	}
}

func TestShapeDrawsEveryCharacterOfAClass(t *testing.T) {
	original := []byte(strings.Repeat("a", 20) + strings.Repeat("A", 20) + strings.Repeat("0", 20))
	seen := make([]map[byte]bool, len(original))
	for i := range seen {
		seen[i] = map[byte]bool{}
	}
	for n := 0; n < 1500; n++ {
		m, err := Shape(original, 0)
		if err != nil {
			t.Fatal(err)
		}
		for i := range original {
			seen[i][m[i]] = true
		}
	}
	// A given character is missing from 1500 draws once in 10^25 runs at most.
	for i, s := range seen {
		want := 26
		if i >= 40 {
			want = 10
		}
		if len(s) != want {
			t.Errorf("position %d took %d different characters in 1500 masks, want all %d of its class", i, len(s), want)
		}
	}
}
