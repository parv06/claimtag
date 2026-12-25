package guard

import (
	"errors"
	"strings"
	"testing"
	"time"
)

func TestWithin(t *testing.T) {
	slots := make(chan struct{}, 2)
	if v, err := within(time.Second, slots, func() int { return 7 }); v != 7 || err != nil {
		t.Fatalf("a call that comes back: %d, %v", v, err)
	}
	// A fault inside is an answer of its own kind, and at once.
	start := time.Now()
	_, err := within(time.Second, slots, func() int { var m map[string]int; m["x"] = 1; return 1 })
	if err == nil || !strings.Contains(err.Error(), "fault") || time.Since(start) > 500*time.Millisecond {
		t.Errorf("a call that faults: %v after %v", err, time.Since(start))
	}
	if len(slots) != 0 {
		t.Fatalf("%d place(s) still taken after calls that ended", len(slots))
	}

	// Calls that do not come back are waited for no longer than said,
	// and no more of them are started than there are places.
	release := make(chan struct{})
	stuck := func() int { <-release; return 1 }
	for i := 0; i < 2; i++ {
		start = time.Now()
		if _, err := within(50*time.Millisecond, slots, stuck); !errors.Is(err, errLate) {
			t.Errorf("stuck call %d: %v", i, err)
		}
		if d := time.Since(start); d < 50*time.Millisecond || d > time.Second {
			t.Errorf("stuck call %d was waited for %v", i, d)
		}
	}
	ran := false
	start = time.Now()
	if _, err := within(time.Second, slots, func() int { ran = true; return 1 }); !errors.Is(err, errBusy) || ran {
		t.Errorf("with every place taken: %v, ran %v", err, ran)
	}
	if time.Since(start) > 100*time.Millisecond {
		t.Errorf("with every place taken the caller still waited %v", time.Since(start))
	}
	// They come back: the places are free again.
	close(release)
	deadline := time.Now().Add(5 * time.Second)
	for len(slots) != 0 {
		if time.Now().After(deadline) {
			t.Fatal("the places did not become free")
		}
		time.Sleep(5 * time.Millisecond)
	}
	if v, err := within(time.Second, slots, func() int { return 9 }); v != 9 || err != nil {
		t.Errorf("afterwards: %d, %v", v, err)
	}
}
