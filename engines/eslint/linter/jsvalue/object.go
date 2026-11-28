package jsvalue

import (
	"sort"
	"strconv"
)

// Entry is a key and value of an Object.
type Entry struct {
	Key   string
	Value any
}

// Object is a JavaScript object whose keys keep their insertion order, as
// JSON.parse and object literals create them. OwnKeys gives the order in
// which JavaScript lists them.
type Object []Entry

// Get returns the value of key.
func (o Object) Get(key string) (any, bool) {
	for _, e := range o {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

// Set sets the value of key; a new key goes after the others.
func (o *Object) Set(key string, value any) {
	for i, e := range *o {
		if e.Key == key {
			(*o)[i].Value = value
			return
		}
	}
	*o = append(*o, Entry{Key: key, Value: value})
}

// Keys returns the keys in insertion order.
func (o Object) Keys() []string {
	keys := make([]string, len(o))
	for i, e := range o {
		keys[i] = e.Key
	}
	return keys
}

// OwnKeys orders keys as JavaScript orders the own properties of an
// object (Object.keys, for-in, JSON.stringify): the keys that are array
// indices in ascending numeric order, then the other keys in the order
// given.
func OwnKeys(keys []string) []string {
	var indices, others []string
	for _, k := range keys {
		if IsArrayIndex(k) {
			indices = append(indices, k)
		} else {
			others = append(others, k)
		}
	}
	if len(indices) == 0 {
		return keys
	}
	sort.SliceStable(indices, func(i, j int) bool {
		a, _ := strconv.ParseUint(indices[i], 10, 32)
		b, _ := strconv.ParseUint(indices[j], 10, 32)
		return a < b
	})
	return append(indices, others...)
}

// IsArrayIndex reports whether a property key is an array index: the
// canonical decimal form of an integer from 0 to 2^32-2.
func IsArrayIndex(key string) bool {
	if key == "" || len(key) > 10 || (len(key) > 1 && key[0] == '0') {
		return false
	}
	for i := 0; i < len(key); i++ {
		if key[i] < '0' || key[i] > '9' {
			return false
		}
	}
	n, err := strconv.ParseUint(key, 10, 64)
	return err == nil && n < 1<<32-1
}
