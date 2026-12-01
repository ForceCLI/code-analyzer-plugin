package reactcompiler

import (
	"iter"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is Utils/utils.ts. assertExhaustive becomes a panic at each
// switch's default; hasOwnProperty has no counterpart for Go values.

// RetainWhere keeps, in order, the elements of *array for which predicate
// returns true.
func RetainWhere[T any](array *[]T, predicate func(item T, index int) bool) {
	a := *array
	writeIndex := 0
	for readIndex := 0; readIndex < len(a); readIndex++ {
		item := a[readIndex]
		if predicate(item, readIndex) {
			a[writeIndex] = item
			writeIndex++
		}
	}
	var zero T
	for i := writeIndex; i < len(a); i++ {
		a[i] = zero
	}
	*array = a[:writeIndex]
}

// RetainWhereSet removes the items of the set for which predicate returns
// false.
func RetainWhereSet[T comparable](items *JSSet[T], predicate func(item T) bool) {
	for item := range items.All() {
		if !predicate(item) {
			items.Delete(item)
		}
	}
}

// GetOrInsertWith returns the value of key, first setting it to
// makeDefault() when the map does not have it.
func GetOrInsertWith[K comparable, V any](m *JSMap[K, V], key K, makeDefault func() V) V {
	if v, ok := m.Get(key); ok {
		return v
	}
	defaultValue := makeDefault()
	m.Set(key, defaultValue)
	return defaultValue
}

// GetOrInsertDefault returns the value of key, first setting it to
// defaultValue when the map does not have it.
func GetOrInsertDefault[K comparable, V any](m *JSMap[K, V], key K, defaultValue V) V {
	if v, ok := m.Get(key); ok {
		return v
	}
	m.Set(key, defaultValue)
	return defaultValue
}

// SetEqual reports whether two sets have the same items.
func SetEqual[T comparable](a, b *JSSet[T]) bool {
	if a.Len() != b.Len() {
		return false
	}
	for item := range a.All() {
		if !b.Has(item) {
			return false
		}
	}
	return true
}

// SetUnion returns a new set with the items of a and then those of b.
func SetUnion[T comparable](a, b *JSSet[T]) *JSSet[T] {
	union := a.Clone()
	for item := range b.All() {
		union.Add(item)
	}
	return union
}

// SetIntersect returns the items of the first set that are in every set,
// in the first set's order.
func SetIntersect[T comparable](sets []*JSSet[T]) *JSSet[T] {
	if len(sets) == 0 {
		return NewJSSet[T]()
	}
	for _, s := range sets {
		if s.Len() == 0 {
			return NewJSSet[T]()
		}
	}
	if len(sets) == 1 {
		return sets[0].Clone()
	}
	result := NewJSSet[T]()
outer:
	for e := range sets[0].All() {
		for i := 1; i < len(sets); i++ {
			if !sets[i].Has(e) {
				continue outer
			}
		}
		result.Add(e)
	}
	return result
}

// SetIsSuperset reports whether a has every item of b.
func SetIsSuperset[T comparable](a, b *JSSet[T]) bool {
	for v := range b.All() {
		if !a.Has(v) {
			return false
		}
	}
	return true
}

// IterableSome reports whether pred holds for an item of seq; it stops at
// the first such item.
func IterableSome[T any](seq iter.Seq[T], pred func(item T) bool) bool {
	for item := range seq {
		if pred(item) {
			return true
		}
	}
	return false
}

// SetFilter returns a new set with the items for which fn returns true.
func SetFilter[T comparable](source *JSSet[T], fn func(T) bool) *JSSet[T] {
	result := NewJSSet[T]()
	for entry := range source.All() {
		if fn(entry) {
			result.Add(entry)
		}
	}
	return result
}

// HasNode reports whether the path has a node.
func HasNode(path *babel.NodePath) bool {
	return path != nil && path.Node != nil
}
