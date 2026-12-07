package fonts

import (
	"sync"
	"testing"
	"time"
)

func TestLockAllTakesTurnsWithoutDeadlock(t *testing.T) {
	a, b, c := NewFontConfiguration(), NewFontConfiguration(), NewFontConfiguration()
	sets := [][]*FontConfiguration{{a, b, c}, {c, b, a}, {b, nil, b, a}, {a, c, a}}
	done := make(chan struct{})
	go func() {
		defer close(done)
		var wg sync.WaitGroup
		for i := range 64 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				unlock := LockAll(sets[i%len(sets)])
				time.Sleep(time.Millisecond)
				unlock()
			}()
		}
		wg.Wait()
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("goroutines locking the same configurations in other orders wait forever")
	}
	// Everything was unlocked.
	for _, fc := range []*FontConfiguration{a, b, c} {
		if !fc.use.TryLock() {
			t.Error("a configuration stayed locked")
		}
	}
}
