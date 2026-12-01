package reactcompiler

// This file is Utils/DisjointSet.ts.

// DisjointSet holds items that form disjoint sets. Each item maps to its
// parent; a root maps to itself. Entries keep their insertion order, which
// ForEach and BuildSets follow.
type DisjointSet[T comparable] struct {
	entries *JSMap[T, T]
}

func NewDisjointSet[T comparable]() *DisjointSet[T] {
	return &DisjointSet[T]{entries: NewJSMap[T, T]()}
}

// Union puts the items into one set, whose root is the root of the first
// item (or the first item if it is new).
func (s *DisjointSet[T]) Union(items []T) {
	Invariant(len(items) > 0, InvariantOptions{Reason: "Expected set to be non-empty", Loc: GeneratedSource})
	first := items[0]
	root, ok := s.Find(first)
	if !ok {
		root = first
		s.entries.Set(first, first)
	}
	for _, item := range items[1:] {
		itemParent, ok := s.entries.Get(item)
		if !ok {
			s.entries.Set(item, root)
			continue
		} else if itemParent == root {
			continue
		}
		current := item
		for itemParent != root {
			s.entries.Set(current, root)
			current = itemParent
			itemParent, _ = s.entries.Get(current)
		}
	}
}

// Find returns the root of the item's set, caching it for every item on
// the path to the root, and false if the item is in no set.
func (s *DisjointSet[T]) Find(item T) (T, bool) {
	parent, ok := s.entries.Get(item)
	if !ok {
		var zero T
		return zero, false
	}
	if parent == item {
		return item, true
	}
	root, _ := s.Find(parent)
	s.entries.Set(item, root)
	return root, true
}

func (s *DisjointSet[T]) Has(item T) bool {
	return s.entries.Has(item)
}

// Canonicalize maps each item to the root of its set.
func (s *DisjointSet[T]) Canonicalize() *JSMap[T, T] {
	entries := NewJSMap[T, T]()
	for _, item := range s.entries.Keys() {
		root, _ := s.Find(item)
		entries.Set(item, root)
	}
	return entries
}

// ForEach calls fn with each item and the root of its set, in the order in
// which the items were added.
func (s *DisjointSet[T]) ForEach(fn func(item, group T)) {
	for item := range s.entries.All() {
		group, _ := s.Find(item)
		fn(item, group)
	}
}

// BuildSets returns the sets, in the order of their first items.
func (s *DisjointSet[T]) BuildSets() []*JSSet[T] {
	ids := NewJSMap[T, int]()
	sets := NewJSMap[int, *JSSet[T]]()
	s.ForEach(func(identifier, groupIdentifier T) {
		id, ok := ids.Get(groupIdentifier)
		if !ok {
			id = ids.Len()
			ids.Set(groupIdentifier, id)
		}
		set, ok := sets.Get(id)
		if !ok {
			set = NewJSSet[T]()
			sets.Set(id, set)
		}
		set.Add(identifier)
	})
	return sets.Values()
}

func (s *DisjointSet[T]) Size() int {
	return s.entries.Len()
}
