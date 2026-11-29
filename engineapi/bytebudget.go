package engineapi

import "sync"

// ByteBudget is a weighted semaphore of bytes, with which an engine
// bounds the bytes of source it analyzes at the same time.  A request
// larger than the limit waits until nothing else is held.
type ByteBudget struct {
	mu    sync.Mutex
	cond  *sync.Cond
	limit int64
	held  int64
}

// NewByteBudget returns a budget of limit bytes.
func NewByteBudget(limit int64) *ByteBudget {
	b := &ByteBudget{limit: limit}
	b.cond = sync.NewCond(&b.mu)
	return b
}

// Acquire waits until n bytes fit in the budget, or until nothing is held,
// and holds them.
func (b *ByteBudget) Acquire(n int64) {
	b.mu.Lock()
	for b.held > 0 && b.held+n > b.limit {
		b.cond.Wait()
	}
	b.held += n
	b.mu.Unlock()
}

// Release gives back n bytes held by Acquire.
func (b *ByteBudget) Release(n int64) {
	b.mu.Lock()
	b.held -= n
	b.mu.Unlock()
	b.cond.Broadcast()
}
