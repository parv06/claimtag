package edits

import (
	"reflect"
	"strings"
	"testing"
	"unicode/utf16"
)

func TestToUTF16(t *testing.T) {
	text := "aé€😀-SECRET-😀x"
	at := strings.Index(text, "SECRET")
	list := []Edit{
		{Start: at, End: at + 6},
		{Start: 0, End: 1},
		{Start: len(text) - 1, End: len(text)},
		{Start: strings.Index(text, "€") + 1, End: strings.Index(text, "😀") + 2}, // both inside a character
	}
	ToUTF16(text, list)
	units := utf16.Encode([]rune(text))
	var got []string
	for _, e := range list {
		got = append(got, string(utf16.Decode(units[e.Start:e.End])))
	}
	if want := []string{"SECRET", "a", "x", "€😀"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestToUTF16Edges(t *testing.T) {
	list := []Edit{{Start: 0, End: 4}, {Start: 4, End: 4}}
	ToUTF16("abcd", list)
	if list[0] != (Edit{Start: 0, End: 4}) || list[1] != (Edit{Start: 4, End: 4}) {
		t.Fatalf("%+v", list)
	}
	ToUTF16("", nil)
	// Bytes that are no text count as one unit each, as when they were read.
	list = []Edit{{Start: 2, End: 3}}
	ToUTF16("\xff\xfeA", list)
	if list[0].Start != 2 || list[0].End != 3 {
		t.Fatalf("%+v", list)
	}
}
