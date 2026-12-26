package detect

import (
	"fmt"
	"reflect"
	"sync"
	"testing"
)

// A Hider with a memory finds what one without it finds, the first time and
// every time after that.
func TestMemory(t *testing.T) {
	texts := []string{"PORT=80\nDB_PASSWORD=harborlantern\n", "nothing", "", "the key is " + human, "API_KEY=" + human + " # " + AllowWord}
	opts := []Options{{Is: Message}, {Is: Whole, Depth: 2}, {Name: ".env", Is: Whole}, {Name: "a_test.go"}, {}}
	var m Memory
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for _, text := range texts {
				for _, opt := range opts {
					for _, name := range []string{"", "password", "note"} {
						plain, with := &Hider{}, &Hider{Memory: &m}
						plain.LookUnder(name, text, opt)
						with.LookUnder(name, text, opt)
						if a, b := plain.Hide(text), with.Hide(text); a != b || !reflect.DeepEqual(plain.Hidden, with.Hidden) {
							t.Errorf("%q under %q with %+v: %q, with a memory %q", text, name, opt, a, b)
						}
					}
				}
			}
		}()
	}
	wg.Wait()
	// It does not grow without end, and what it still needs stays in it.
	for i := range 3 * memorySize {
		m.search("", fmt.Sprint(i), Options{})
		m.search("", texts[0], Options{Is: Message})
	}
	if n := len(m.young) + len(m.old); n > 2*memorySize {
		t.Errorf("%d texts are kept", n)
	}
	if finds, _ := m.search("", texts[0], Options{Is: Message}); len(finds) != 1 || finds[0].Under != "" {
		t.Errorf("%+v", finds)
	}
}
