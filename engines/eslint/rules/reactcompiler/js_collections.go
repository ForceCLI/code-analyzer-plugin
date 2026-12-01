package reactcompiler

import "iter"

// JSMap is a JavaScript Map. Entries iterate in insertion order; setting an
// existing key keeps its position; an iteration in progress visits the
// entries added during it and skips the entries deleted before it reaches
// them, as a for...of over a Map does.
type JSMap[K comparable, V any] struct {
	entries []jsMapEntry[K, V]
	index   map[K]int
	live    int
	// iterating counts the iterations in progress; the entries are
	// compacted only when it is zero, so that the positions an iteration
	// holds stay valid.
	iterating int
}

type jsMapEntry[K comparable, V any] struct {
	key     K
	value   V
	deleted bool
}

// NewJSMap returns an empty map.
func NewJSMap[K comparable, V any]() *JSMap[K, V] {
	return &JSMap[K, V]{index: map[K]int{}}
}

// Get returns the value of key and whether the map has it.
func (m *JSMap[K, V]) Get(key K) (V, bool) {
	if i, ok := m.index[key]; ok {
		return m.entries[i].value, true
	}
	var zero V
	return zero, false
}

// Has reports whether the map has key.
func (m *JSMap[K, V]) Has(key K) bool {
	_, ok := m.index[key]
	return ok
}

// Set sets the value of key.
func (m *JSMap[K, V]) Set(key K, value V) {
	if i, ok := m.index[key]; ok {
		m.entries[i].value = value
		return
	}
	if m.index == nil {
		m.index = map[K]int{}
	}
	m.compact()
	m.index[key] = len(m.entries)
	m.entries = append(m.entries, jsMapEntry[K, V]{key: key, value: value})
	m.live++
}

// Delete removes key and reports whether the map had it.
func (m *JSMap[K, V]) Delete(key K) bool {
	i, ok := m.index[key]
	if !ok {
		return false
	}
	delete(m.index, key)
	var zero V
	m.entries[i].deleted = true
	m.entries[i].value = zero
	m.live--
	return true
}

// Clear removes every entry.
func (m *JSMap[K, V]) Clear() {
	for i := range m.entries {
		m.entries[i].deleted = true
	}
	m.index = map[K]int{}
	m.live = 0
	m.compact()
}

func (m *JSMap[K, V]) compact() {
	if m.iterating > 0 || len(m.entries)-m.live <= 16 || len(m.entries)-m.live < m.live {
		return
	}
	kept := make([]jsMapEntry[K, V], 0, m.live)
	for _, e := range m.entries {
		if !e.deleted {
			m.index[e.key] = len(kept)
			kept = append(kept, e)
		}
	}
	m.entries = kept
}

// Len is the number of entries (Map.prototype.size).
func (m *JSMap[K, V]) Len() int {
	return m.live
}

// All iterates over the entries in order.
func (m *JSMap[K, V]) All() iter.Seq2[K, V] {
	return func(yield func(K, V) bool) {
		m.iterating++
		defer func() { m.iterating-- }()
		for i := 0; i < len(m.entries); i++ {
			e := m.entries[i]
			if e.deleted {
				continue
			}
			if !yield(e.key, e.value) {
				return
			}
		}
	}
}

// Keys returns the keys in order.
func (m *JSMap[K, V]) Keys() []K {
	keys := make([]K, 0, m.live)
	for _, e := range m.entries {
		if !e.deleted {
			keys = append(keys, e.key)
		}
	}
	return keys
}

// Values returns the values in order.
func (m *JSMap[K, V]) Values() []V {
	values := make([]V, 0, m.live)
	for _, e := range m.entries {
		if !e.deleted {
			values = append(values, e.value)
		}
	}
	return values
}

// Clone is new Map(m).
func (m *JSMap[K, V]) Clone() *JSMap[K, V] {
	c := NewJSMap[K, V]()
	for k, v := range m.All() {
		c.Set(k, v)
	}
	return c
}

// JSSet is a JavaScript Set, with the iteration order and the behavior
// during iteration of JSMap.
type JSSet[T comparable] struct {
	m JSMap[T, struct{}]
}

// NewJSSet returns a set holding the given values in order.
func NewJSSet[T comparable](values ...T) *JSSet[T] {
	s := &JSSet[T]{m: JSMap[T, struct{}]{index: map[T]int{}}}
	for _, v := range values {
		s.Add(v)
	}
	return s
}

// Add adds v.
func (s *JSSet[T]) Add(v T) {
	s.m.Set(v, struct{}{})
}

// Has reports whether the set has v.
func (s *JSSet[T]) Has(v T) bool {
	return s.m.Has(v)
}

// Delete removes v and reports whether the set had it.
func (s *JSSet[T]) Delete(v T) bool {
	return s.m.Delete(v)
}

// Clear removes every value.
func (s *JSSet[T]) Clear() {
	s.m.Clear()
}

// Len is the number of values (Set.prototype.size).
func (s *JSSet[T]) Len() int {
	return s.m.Len()
}

// All iterates over the values in order.
func (s *JSSet[T]) All() iter.Seq[T] {
	return func(yield func(T) bool) {
		for k := range s.m.All() {
			if !yield(k) {
				return
			}
		}
	}
}

// Values returns the values in order.
func (s *JSSet[T]) Values() []T {
	return s.m.Keys()
}

// Clone is new Set(s).
func (s *JSSet[T]) Clone() *JSSet[T] {
	c := NewJSSet[T]()
	for v := range s.All() {
		c.Add(v)
	}
	return c
}
