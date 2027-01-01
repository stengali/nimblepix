package nimblepix

import (
	"runtime"
	"sync"
	"sync/atomic"
)

var maxProcs atomic.Int64

// SetMaxProcs limits how many processors one operation uses. Zero, the
// default, means all that the Go scheduler may use.
func SetMaxProcs(value int) { maxProcs.Store(int64(value)) }

// parallel runs fn on several goroutines. Each asks next for the numbers
// 0 to n-1 until they run out. A panic in fn reaches the caller.
func parallel(n int, fn func(next func() (int, bool))) {
	workers := runtime.GOMAXPROCS(0)
	if limit := int(maxProcs.Load()); limit > 0 {
		workers = min(workers, limit)
	}
	workers = min(workers, n)
	if workers < 1 {
		return
	}
	var counter atomic.Int64
	next := func() (int, bool) {
		i := int(counter.Add(1)) - 1
		return i, i < n
	}
	if workers == 1 {
		fn(next)
		return
	}
	var wg sync.WaitGroup
	var once sync.Once
	var failure any
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			defer func() {
				if p := recover(); p != nil {
					once.Do(func() { failure = p })
					counter.Store(int64(n)) // stop the others early
				}
			}()
			fn(next)
		}()
	}
	wg.Wait()
	if failure != nil {
		panic(failure)
	}
}
