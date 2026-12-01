// Package babel is the part of Babel that the port of the React Compiler
// (eslint-plugin-react-hooks 7.1.1) needs: Babel's AST, the tables and
// helpers of @babel/types, converters from skyfire's trees to the AST that
// hermes-parser and @babel/parser produce, @babel/traverse's paths and
// scopes, and @babel/code-frame.
//
// A Babel node is a JavaScript object whose properties depend on the parser
// that made it. Node keeps that model: the type, offsets and location are
// fields, and every other property is an entry of Props, in the order in
// which the parser added it.
package babel

// Position is a line (1-based) and column (0-based, in UTF-16 code units).
// Index is the offset in UTF-16 code units, which @babel/parser records and
// hermes-parser does not (HasIndex).
type Position struct {
	Line     int
	Column   int
	Index    int
	HasIndex bool
}

// SourceLocation is the loc property of a node. Filename is empty when the
// parser sets no filename (hermes-parser); IdentifierName is set for
// identifiers.
type SourceLocation struct {
	Start          Position
	End            Position
	Filename       string
	IdentifierName string
}

// Prop is a property of a node or of a plain object.
type Prop struct {
	Key   string
	Value any
}

// Node is a node of Babel's AST, or a comment (CommentLine, CommentBlock).
//
// The values of Props are nil (null), bool, float64, string, *Node,
// []*Node (an array of nodes, where nil elements are nulls), []any (an
// array with other values) or *Object.
type Node struct {
	Type string
	// Start and End are offsets in UTF-16 code units. A node built by a
	// builder has none (HasOffsets is false).
	Start      int
	End        int
	HasOffsets bool
	// Loc is nil when the node has no location.
	Loc   *SourceLocation
	Props []Prop
}

// Object is a plain object, such as the extra property or the value of a
// TemplateElement.
type Object struct {
	Props []Prop
}

// Get returns the value of a property and whether the object has it.
func (o *Object) Get(key string) (any, bool) {
	if o == nil {
		return nil, false
	}
	for _, p := range o.Props {
		if p.Key == key {
			return p.Value, true
		}
	}
	return nil, false
}

// Set sets a property, adding it at the end if the object does not have it.
func (o *Object) Set(key string, value any) {
	for i := range o.Props {
		if o.Props[i].Key == key {
			o.Props[i].Value = value
			return
		}
	}
	o.Props = append(o.Props, Prop{Key: key, Value: value})
}

// NewObject returns an object with the given keys and values, which
// alternate.
func NewObject(keyValues ...any) *Object {
	o := &Object{}
	for i := 0; i+1 < len(keyValues); i += 2 {
		o.Props = append(o.Props, Prop{Key: keyValues[i].(string), Value: keyValues[i+1]})
	}
	return o
}

// Get returns the value of a property and whether the node has it.
func (n *Node) Get(key string) (any, bool) {
	if n == nil {
		return nil, false
	}
	for _, p := range n.Props {
		if p.Key == key {
			return p.Value, true
		}
	}
	return nil, false
}

// Has reports whether the node has a property, even a null one.
func (n *Node) Has(key string) bool {
	_, ok := n.Get(key)
	return ok
}

// Set sets a property, adding it at the end if the node does not have it.
func (n *Node) Set(key string, value any) {
	for i := range n.Props {
		if n.Props[i].Key == key {
			n.Props[i].Value = value
			return
		}
	}
	n.Props = append(n.Props, Prop{Key: key, Value: value})
}

// Delete removes a property.
func (n *Node) Delete(key string) {
	for i := range n.Props {
		if n.Props[i].Key == key {
			n.Props = append(n.Props[:i], n.Props[i+1:]...)
			return
		}
	}
}

// Child returns the node held by a property, or nil.
func (n *Node) Child(key string) *Node {
	v, _ := n.Get(key)
	c, _ := v.(*Node)
	return c
}

// Children returns the nodes held by an array property, or nil.
func (n *Node) Children(key string) []*Node {
	v, _ := n.Get(key)
	c, _ := v.([]*Node)
	return c
}

// Str returns a string property, or "".
func (n *Node) Str(key string) string {
	v, _ := n.Get(key)
	s, _ := v.(string)
	return s
}

// Bool returns a boolean property, or false. A property that is absent or
// null is false, as JavaScript's truthiness gives for the boolean
// properties of nodes.
func (n *Node) Bool(key string) bool {
	v, _ := n.Get(key)
	b, _ := v.(bool)
	return b
}

// Num returns a number property, or 0.
func (n *Node) Num(key string) float64 {
	v, _ := n.Get(key)
	f, _ := v.(float64)
	return f
}

// Obj returns an object property, or nil.
func (n *Node) Obj(key string) *Object {
	v, _ := n.Get(key)
	o, _ := v.(*Object)
	return o
}

// Name returns the name property, which identifiers have.
func (n *Node) Name() string {
	return n.Str("name")
}

// Truthy reports whether a property value is truthy in JavaScript.
func Truthy(v any) bool {
	switch v := v.(type) {
	case nil:
		return false
	case bool:
		return v
	case float64:
		return v != 0 && v == v
	case string:
		return v != ""
	case *Node:
		return v != nil
	case *Object:
		return v != nil
	}
	return true
}
