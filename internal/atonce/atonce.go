// Package atonce does a piece of work for many things at the same time.
package atonce

import (
	"sync"
	"sync/atomic"
)

// Each calls do for every number from 0 to n-1, up to most of them at a time,
// and returns when all calls have.
//
// A panic in do reaches the caller, as it would from a loop. The hooks and the
// gate answer for a fault in what they call. In a goroutine of its own the same
// fault would end the program, and with claimtagd the vault.
func Each(n, most int, do func(i int)) {
	var (
		next  atomic.Int64
		wg    sync.WaitGroup
		once  sync.Once
		fault any
	)
	for range min(n, most) {
		wg.Go(func() {
			defer func() {
				if r := recover(); r != nil {
					once.Do(func() { fault = r })
					next.Store(int64(n)) // what has not begun is left
				}
			}()
			for i := next.Add(1) - 1; i < int64(n); i = next.Add(1) - 1 {
				do(int(i))
			}
		})
	}
	wg.Wait()
	if fault != nil {
		panic(fault)
	}
}
