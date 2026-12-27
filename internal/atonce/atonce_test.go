package atonce

import (
	"sync/atomic"
	"testing"
	"time"
)

func TestEach(t *testing.T) {
	for _, n := range []int{0, 1, 3, 4, 5, 1000} {
		done := make([]atomic.Int32, n)
		var now, peak atomic.Int32
		Each(n, 4, func(i int) {
			for v := now.Add(1); ; {
				if p := peak.Load(); v <= p || peak.CompareAndSwap(p, v) {
					break
				}
			}
			done[i].Add(1)
			now.Add(-1)
		})
		for i := range done {
			if got := done[i].Load(); got != 1 {
				t.Errorf("n = %d: number %d was done %d times", n, i, got)
			}
		}
		if peak.Load() > 4 {
			t.Errorf("n = %d: %d at a time", n, peak.Load())
		}
	}
}

// One call waits for another, so this ends only if they run at the same time.
func TestEachRunsAtTheSameTime(t *testing.T) {
	met := make(chan struct{})
	Each(2, 2, func(int) {
		select {
		case met <- struct{}{}:
		case <-met:
		case <-time.After(20 * time.Second):
			t.Error("the second call waits for the first")
		}
	})
}

func TestAFaultReachesTheCaller(t *testing.T) {
	var calls atomic.Int32
	fault := func() (r any) {
		defer func() { r = recover() }()
		Each(100_000, 4, func(i int) {
			if calls.Add(1); i == 10 {
				panic("a fault")
			}
		})
		return nil
	}()
	if fault != "a fault" {
		t.Errorf("the caller got %v", fault)
	}
	if calls.Load() == 100_000 {
		t.Error("the work went on to the end after a fault")
	}
}
