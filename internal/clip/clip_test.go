package clip

import (
	"bytes"
	"testing"
	"time"
)

func TestLatin1(t *testing.T) {
	for _, c := range []struct {
		utf8  string
		latin []byte
	}{
		{"plain", []byte("plain")},
		{"h\u00f6her \u00a3 \u00ff", []byte{'h', 0xf6, 'h', 'e', 'r', ' ', 0xa3, ' ', 0xff}},
		{"", []byte{}},
	} {
		got, ok := toLatin1([]byte(c.utf8))
		if !ok || !bytes.Equal(got, c.latin) || !isLatin1([]byte(c.utf8)) {
			t.Errorf("%q to Latin-1: % x, %v", c.utf8, got, ok)
		}
		if back := fromLatin1(c.latin); string(back) != c.utf8 {
			t.Errorf("% x from Latin-1: %q", c.latin, back)
		}
	}
	// Outside Latin-1, or not UTF-8 at all: there is no such form.
	for _, s := range []string{"\u20ac", "caf\u00e9 \u4e2d", "\xff\xfe"} {
		if _, ok := toLatin1([]byte(s)); ok || isLatin1([]byte(s)) {
			t.Errorf("%q was taken for Latin-1", s)
		}
	}
}

// A buffer that grows leaves no copy of what it held.
func TestGrowWipesTheOldBuffer(t *testing.T) {
	old := append(make([]byte, 0, 8), "original"...)
	bigger := grow(old, []byte("-more"))
	if string(bigger) != "original-more" {
		t.Fatalf("grown to %q", bigger)
	}
	if !bytes.Equal(old, make([]byte, 8)) {
		t.Errorf("the old buffer still holds %q", old)
	}
	// With room to spare nothing moves.
	roomy := append(make([]byte, 0, 64), "abc"...)
	if same := grow(roomy, []byte("def")); &same[0] != &roomy[0] || string(same) != "abcdef" {
		t.Error("a buffer with room was moved")
	}
}

// The same text swapped again and again is a program putting it back. Other
// text, or the same text at a human's pace, is not.
func TestComesBack(t *testing.T) {
	g := &Guard{again: map[uint32]*repeat{}, key: []byte("0123456789abcdef0123456789abcdef")}
	now := time.Now()
	const clipboard, primary = 1, 2
	for i := 1; i <= swapsAllowed; i++ {
		if g.comesBack(clipboard, []byte("the same text"), now.Add(time.Duration(i)*100*time.Millisecond)) {
			t.Fatalf("swap %d of the same text was already too many", i)
		}
	}
	// Another selection, and another text, are counted apart.
	if g.comesBack(primary, []byte("the same text"), now) {
		t.Error("the other selection was counted with this one")
	}
	if !g.comesBack(clipboard, []byte("the same text"), now.Add(700*time.Millisecond)) {
		t.Errorf("swap %d of the same text in under a second was let through", swapsAllowed+1)
	}
	if g.comesBack(clipboard, []byte("another text"), now.Add(800*time.Millisecond)) {
		t.Error("a different text was taken for the same one coming back")
	}
	// At a person's pace the same text can be copied as often as wanted.
	for i := 0; i < 20; i++ {
		if g.comesBack(clipboard, []byte("slow"), now.Add(time.Duration(i)*swapsWithin)) {
			t.Fatalf("copy %d of a text, one every %v, was taken for a program", i, swapsWithin)
		}
	}
	if plural(1, "known secret") != "1 known secret" || plural(3, "known secret") != "3 known secrets" {
		t.Error("plural")
	}
}
