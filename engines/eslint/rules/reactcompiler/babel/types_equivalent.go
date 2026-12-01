package babel

// absent stands for a property that a node does not have (undefined).
var absent any = undefined{}

func nodeProp(n *Node, key string) any {
	switch key {
	case "type":
		return n.Type
	case "start":
		if n.HasOffsets {
			return float64(n.Start)
		}
		return absent
	case "end":
		if n.HasOffsets {
			return float64(n.End)
		}
		return absent
	case "loc":
		if n.Loc != nil {
			return n.Loc
		}
		return absent
	}
	if v, ok := n.Get(key); ok {
		return v
	}
	return absent
}

// nodeKeys returns Object.keys(node) as the AST keeps it.
func nodeKeys(n *Node) []string {
	keys := []string{"type"}
	if n.HasOffsets {
		keys = append(keys, "start", "end")
	}
	if n.Loc != nil {
		keys = append(keys, "loc")
	}
	for _, p := range n.Props {
		keys = append(keys, p.Key)
	}
	return keys
}

// strictEqual is JavaScript's === on values of the AST: primitives by
// value, objects and arrays by identity.
func strictEqual(a, b any) bool {
	switch a := a.(type) {
	case undefined:
		return isUndefined(b)
	case nil:
		return b == nil
	case bool:
		bb, ok := b.(bool)
		return ok && a == bb
	case float64:
		bf, ok := b.(float64)
		return ok && a == bf
	case string:
		bs, ok := b.(string)
		return ok && a == bs
	case *Node:
		bn, ok := b.(*Node)
		return ok && a == bn
	case *Object:
		bo, ok := b.(*Object)
		return ok && a == bo
	case *SourceLocation:
		bl, ok := b.(*SourceLocation)
		return ok && a == bl
	case []*Node:
		// Go cannot tell whether two empty slices are the same array, so
		// empty arrays are taken to be different objects.
		bn, ok := b.([]*Node)
		return ok && len(a) == len(bn) && len(a) > 0 && &a[0] == &bn[0]
	case []any:
		ba, ok := b.([]any)
		return ok && len(a) == len(ba) && len(a) > 0 && &a[0] == &ba[0]
	}
	return false
}

// IsNodesEquivalent is isNodesEquivalent of @babel/types (the same in both
// copies): whether two values are equal nodes, comparing the fields of
// NODE_FIELDS of the node type recursively, and other objects by the
// identity of their properties.
func (t *Types) IsNodesEquivalent(a, b any) bool {
	an, aIsNode := a.(*Node)
	bn, bIsNode := b.(*Node)
	if typeOf(a) != "object" || typeOf(b) != "object" || isNullish(a) || isNullish(b) {
		return strictEqual(a, b)
	}
	if !aIsNode || !bIsNode {
		// A node and another object have different types. For two objects
		// that are not nodes (two arrays), JavaScript reaches
		// Object.keys(undefined) and throws a TypeError; no caller compares
		// such values, and the port answers false.
		return false
	}
	if an.Type != bn.Type {
		return false
	}
	fields, known := t.fields[an.Type]
	var names []string
	if known {
		for _, f := range fields {
			names = append(names, f.name)
		}
	}
	// For an unknown type Object.keys(a.type) gives the indices of the type
	// string, which nodes do not have as properties: such nodes are
	// equivalent.
	visitorKeys := t.visitorKeys[an.Type]
	for _, field := range names {
		va, vb := nodeProp(an, field), nodeProp(bn, field)
		if typeOf(va) != typeOf(vb) {
			return false
		}
		if isNullish(va) && isNullish(vb) {
			continue
		} else if isNullish(va) || isNullish(vb) {
			return false
		}
		if la, ok := arrayElems(va); ok {
			lb, ok := arrayElems(vb)
			if !ok || len(la) != len(lb) {
				return false
			}
			for i := range la {
				if !t.IsNodesEquivalent(la[i], lb[i]) {
					return false
				}
			}
			continue
		}
		if typeOf(va) == "object" && !contains(visitorKeys, field) {
			for _, k := range objectKeys(va) {
				if !strictEqual(property(va, k), property(vb, k)) {
					return false
				}
			}
			continue
		}
		if !t.IsNodesEquivalent(va, vb) {
			return false
		}
	}
	return true
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func arrayElems(v any) ([]any, bool) {
	switch a := v.(type) {
	case []*Node:
		out := make([]any, len(a))
		for i, n := range a {
			if n == nil {
				out[i] = nil
			} else {
				out[i] = n
			}
		}
		return out, true
	case []any:
		return a, true
	}
	return nil, false
}

func objectKeys(v any) []string {
	switch o := v.(type) {
	case *Node:
		return nodeKeys(o)
	case *Object:
		keys := make([]string, len(o.Props))
		for i, p := range o.Props {
			keys[i] = p.Key
		}
		return keys
	case *SourceLocation:
		keys := []string{"start", "end"}
		if o.Filename != "" {
			keys = append(keys, "filename")
		}
		if o.IdentifierName != "" {
			keys = append(keys, "identifierName")
		}
		return keys
	}
	return nil
}

func property(v any, key string) any {
	switch o := v.(type) {
	case *Node:
		return nodeProp(o, key)
	case *Object:
		if x, ok := o.Get(key); ok {
			return x
		}
	case *SourceLocation:
		switch key {
		case "filename":
			if o.Filename != "" {
				return o.Filename
			}
		case "identifierName":
			if o.IdentifierName != "" {
				return o.IdentifierName
			}
		}
		// start and end are objects, compared by identity: the positions
		// of two locations are different objects.
		if key == "start" || key == "end" {
			return &Object{}
		}
	}
	return absent
}

// IsNodesEquivalent is t.isNodesEquivalent(a, b) of the copy of
// @babel/types that the compiler calls.
func IsNodesEquivalent(a, b any) bool {
	return Bundled.IsNodesEquivalent(a, b)
}
