package engineapi

import (
	"sync"
	"sync/atomic"
	"testing"
)

func TestByteBudget_holds_at_most_its_limit_unless_one_request_exceeds_it(t *testing.T) {
	const limit = 100
	b := NewByteBudget(limit)
	sizes := []int64{40, 40, 40, 10, 250, 60, 30, 100, 5, 5}
	var held, maxHeld, maxAlone atomic.Int64
	var wg sync.WaitGroup
	for range 4 {
		for _, n := range sizes {
			wg.Add(1)
			go func() {
				defer wg.Done()
				b.Acquire(n)
				now := held.Add(n)
				if n > limit {
					if now != n {
						t.Errorf("a request of %d bytes was held with %d other bytes", n, now-n)
					}
					maxAlone.Store(max(maxAlone.Load(), n))
				} else {
					for {
						m := maxHeld.Load()
						if now <= m || maxHeld.CompareAndSwap(m, now) {
							break
						}
					}
				}
				held.Add(-n)
				b.Release(n)
			}()
		}
	}
	wg.Wait()
	if m := maxHeld.Load(); m > limit {
		t.Errorf("%d bytes held at once, limit %d", m, limit)
	}
	if maxAlone.Load() != 250 {
		t.Errorf("the request larger than the limit was not granted")
	}
}
