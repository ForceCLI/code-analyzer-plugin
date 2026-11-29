// Package flatconfig evaluates ESLint flat configuration files without
// running them. It reads a file with skyfire's parser and interprets the
// part of JavaScript that configuration files use to build their data:
// literals, arrays, objects, spreads, top-level bindings, imports of the
// packages it knows and a few helper functions. Any other construct makes
// Evaluate return an *UnsupportedError that names the construct and where
// it is, and nothing in the file runs.
package flatconfig

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// Value is a JavaScript value of a configuration file: Undefined, nil
// (null), bool, float64, string, *Object, *Array, *Plugin or *Function.
type Value = any

// Undefined is JavaScript's undefined.
var Undefined = jsvalue.Undefined

// Object is a JavaScript object. Its keys keep JavaScript's order of own
// properties: array indices in ascending order first, then the other keys
// in insertion order.
type Object struct {
	keys  []string
	props map[string]Value
}

// NewObject returns an empty object.
func NewObject() *Object {
	return &Object{props: map[string]Value{}}
}

// Get returns the value of a property and whether the object has it.
func (o *Object) Get(key string) (Value, bool) {
	v, ok := o.props[key]
	return v, ok
}

// Has reports whether the object has a property.
func (o *Object) Has(key string) bool {
	_, ok := o.props[key]
	return ok
}

// Set sets a property. A new key goes after the others; an existing key
// keeps its position.
func (o *Object) Set(key string, value Value) {
	if _, ok := o.props[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.props[key] = value
}

// Delete removes a property.
func (o *Object) Delete(key string) {
	if _, ok := o.props[key]; !ok {
		return
	}
	delete(o.props, key)
	for i, k := range o.keys {
		if k == key {
			o.keys = append(o.keys[:i:i], o.keys[i+1:]...)
			break
		}
	}
}

// Keys returns the keys as Object.keys orders them.
func (o *Object) Keys() []string {
	return jsvalue.OwnKeys(o.keys)
}

// Len returns the number of properties.
func (o *Object) Len() int {
	return len(o.keys)
}

// Clone returns a shallow copy, as the spread {...o} makes.
func (o *Object) Clone() *Object {
	c := NewObject()
	for _, k := range o.Keys() {
		c.Set(k, o.props[k])
	}
	return c
}

// Array is a JavaScript array.
type Array struct {
	Elements []Value
}

// Plugin is the default export of an ESLint plugin package that the port
// knows, or of @eslint/js, which configurations also register as a plugin.
type Plugin struct {
	// Package is the npm package name.
	Package string
	// Version is the version in the package's package.json.
	Version string
	// Namespace is the plugin namespace that Code Analyzer's base
	// configuration gives the plugin; empty for @eslint/js.
	Namespace string
	// Configs are the configurations the port can give for the plugin's
	// configs property; nil when it gives none.
	Configs *Object
}

// Function is a function of a known package, such as defineConfig of
// eslint/config.
type Function struct {
	Name string
	call func(e *evaluator, args []Value, at position) (Value, error)
}

// IsObject reports whether v is a JavaScript object (typeof v ===
// "object" and v !== null).
func IsObject(v Value) bool {
	switch v.(type) {
	case *Object, *Array, *Plugin:
		return true
	}
	return false
}
