package reactcompiler

// OrderedMap is a JavaScript Map with string keys: it iterates in
// insertion order, and setting an existing key keeps the key's position.
type OrderedMap[V any] struct {
	keys   []string
	values map[string]V
}

// NewOrderedMap returns an empty map.
func NewOrderedMap[V any]() *OrderedMap[V] {
	return &OrderedMap[V]{values: map[string]V{}}
}

// Get returns the value of key and whether the map has it.
func (m *OrderedMap[V]) Get(key string) (V, bool) {
	v, ok := m.values[key]
	return v, ok
}

// Has reports whether the map has key.
func (m *OrderedMap[V]) Has(key string) bool {
	_, ok := m.values[key]
	return ok
}

// Set sets the value of key.
func (m *OrderedMap[V]) Set(key string, value V) {
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}
	m.values[key] = value
}

// Len is the number of entries.
func (m *OrderedMap[V]) Len() int {
	return len(m.keys)
}

// Keys returns the keys in order.
func (m *OrderedMap[V]) Keys() []string {
	return append([]string(nil), m.keys...)
}

// Each calls fn for each entry in order.
func (m *OrderedMap[V]) Each(fn func(key string, value V)) {
	for _, k := range m.keys {
		fn(k, m.values[k])
	}
}

// Clone is new Map(m): a copy of the entries.
func (m *OrderedMap[V]) Clone() *OrderedMap[V] {
	c := &OrderedMap[V]{keys: append([]string(nil), m.keys...), values: make(map[string]V, len(m.values))}
	for k, v := range m.values {
		c.values[k] = v
	}
	return c
}
