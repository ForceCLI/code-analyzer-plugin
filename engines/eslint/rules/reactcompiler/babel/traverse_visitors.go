package babel

import (
	"slices"
	"strings"
)

// This file ports the visitor handling of @babel/traverse's visitors.js:
// explode, verify and merge.

// VisitFunc is a visitor function. state is the state passed to
// Traverse.
type VisitFunc func(path *NodePath, state any)

// Visitor is a visitor object of @babel/traverse: an ordered set of keys,
// each a node type, an alias, a virtual type or several of them joined by
// "|", with enter and exit functions. The order of the keys decides the
// order in which the functions of a node type run, as in Babel.
type Visitor struct {
	keys    []string
	entries map[string]*visitorEntry
	enter   []VisitFunc
	exit    []VisitFunc

	// ShouldSkip, NoScope and Denylist are the options of the same names.
	ShouldSkip func(*NodePath) bool
	NoScope    bool
	Denylist   []string

	exploded *explodedVisitor
}

type visitorEntry struct {
	enter []VisitFunc
	exit  []VisitFunc
}

// NewVisitor returns an empty visitor.
func NewVisitor() *Visitor {
	return &Visitor{entries: map[string]*visitorEntry{}}
}

func (v *Visitor) entry(key string) *visitorEntry {
	if v.entries == nil {
		v.entries = map[string]*visitorEntry{}
	}
	e := v.entries[key]
	if e == nil {
		e = &visitorEntry{}
		v.entries[key] = e
		v.keys = append(v.keys, key)
	}
	return e
}

// Enter adds enter functions for a key: { [key]: fn } or { [key]: {enter:
// fn} }.
func (v *Visitor) Enter(key string, fns ...VisitFunc) *Visitor {
	e := v.entry(key)
	e.enter = append(e.enter, fns...)
	return v
}

// Exit adds exit functions for a key: { [key]: {exit: fn} }.
func (v *Visitor) Exit(key string, fns ...VisitFunc) *Visitor {
	e := v.entry(key)
	e.exit = append(e.exit, fns...)
	return v
}

// EnterAll adds functions that run on entering every node: { enter: fn }.
func (v *Visitor) EnterAll(fns ...VisitFunc) *Visitor {
	v.enter = append(v.enter, fns...)
	return v
}

// ExitAll adds functions that run on leaving every node: { exit: fn }.
func (v *Visitor) ExitAll(fns ...VisitFunc) *Visitor {
	v.exit = append(v.exit, fns...)
	return v
}

// explodedVisitor is a visitor after explode: the functions of each node
// type.
type explodedVisitor struct {
	enter, exit []VisitFunc
	// types holds an entry for each node type with a key, even one with no
	// functions (TraversalContext.shouldVisit checks the key).
	types      map[string]*visitorEntry
	keys       []string
	shouldSkip func(*NodePath) bool
	noScope    bool
	denylist   []string
}

// orderedEntries is a JavaScript object of visitor entries: keys in
// insertion order, deletion moves nothing else.
type orderedEntries struct {
	keys []string
	m    map[string]*visitorEntry
}

func (o *orderedEntries) get(key string) *visitorEntry { return o.m[key] }

func (o *orderedEntries) set(key string, e *visitorEntry) {
	if _, ok := o.m[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.m[key] = e
}

func (o *orderedEntries) del(key string) {
	if _, ok := o.m[key]; !ok {
		return
	}
	delete(o.m, key)
	o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == key })
}

func (o *orderedEntries) snapshot() []string {
	return slices.Clone(o.keys)
}

// virtualTypes is path/lib/virtual-types.js: the node types of each
// virtual type, or nil for those that apply to every node.
var virtualTypes = map[string][]string{
	"ReferencedIdentifier":         {"Identifier", "JSXIdentifier"},
	"ReferencedMemberExpression":   {"MemberExpression"},
	"BindingIdentifier":            {"Identifier"},
	"Statement":                    {"Statement"},
	"Expression":                   {"Expression"},
	"Scope":                        {"Scopable", "Pattern"},
	"Referenced":                   nil,
	"BlockScoped":                  {"FunctionDeclaration", "ClassDeclaration", "VariableDeclaration"},
	"Var":                          {"VariableDeclaration"},
	"User":                         nil,
	"Generated":                    nil,
	"Pure":                         nil,
	"Flow":                         {"Flow", "ImportDeclaration", "ExportDeclaration", "ImportSpecifier"},
	"RestProperty":                 {"RestElement"},
	"SpreadProperty":               {"RestElement"},
	"ExistentialTypeParam":         {"ExistsTypeAnnotation"},
	"NumericLiteralTypeAnnotation": {"NumberLiteralTypeAnnotation"},
	"ForAwaitStatement":            {"ForOfStatement"},
}

// isValidVisitorKey reports whether a key is in t.TYPES after
// @babel/traverse added the virtual types to it.
func isValidVisitorKey(key string) bool {
	if Installed.IsNodeType(key) || Installed.IsAlias(key) {
		return true
	}
	if _, ok := Installed.deprecatedKeys[key]; ok {
		return true
	}
	_, ok := virtualTypes[key]
	return ok
}

// wrapCheck is wrapCheck of visitors.js: the function runs only when the
// path is of the virtual type.
func wrapCheck(virtualType string, fns []VisitFunc) []VisitFunc {
	out := make([]VisitFunc, len(fns))
	for i, fn := range fns {
		out[i] = func(path *NodePath, state any) {
			if path.Is(virtualType) {
				fn(path, state)
			}
		}
	}
	return out
}

func mergePair(dest, src *visitorEntry) {
	if src.enter != nil {
		dest.enter = append(slices.Clone(dest.enter), src.enter...)
	}
	if src.exit != nil {
		dest.exit = append(slices.Clone(dest.exit), src.exit...)
	}
}

// explode is explode of visitors.js. It panics with Babel's error for a key
// that is not a type.
func (v *Visitor) explode() *explodedVisitor {
	if v.exploded != nil {
		return v.exploded
	}
	o := &orderedEntries{m: map[string]*visitorEntry{}}
	for _, key := range v.keys {
		e := v.entries[key]
		o.set(key, &visitorEntry{enter: e.enter, exit: e.exit})
	}
	for _, nodeType := range o.snapshot() {
		parts := strings.Split(nodeType, "|")
		if len(parts) == 1 {
			continue
		}
		fns := o.get(nodeType)
		o.del(nodeType)
		for _, part := range parts {
			o.set(part, &visitorEntry{enter: fns.enter, exit: fns.exit})
		}
	}
	for _, nodeType := range o.keys {
		if !isValidVisitorKey(nodeType) {
			throwTraverse("You gave us a visitor for the node type " + nodeType + " but it's not a valid type in @babel/traverse 7.29.7")
		}
	}
	for _, nodeType := range o.snapshot() {
		types, isVirtual := virtualTypes[nodeType]
		if !isVirtual {
			continue
		}
		fns := o.get(nodeType)
		wrapped := &visitorEntry{}
		if fns.enter != nil {
			wrapped.enter = wrapCheck(nodeType, fns.enter)
		}
		if fns.exit != nil {
			wrapped.exit = wrapCheck(nodeType, fns.exit)
		}
		o.del(nodeType)
		if types != nil {
			for _, typ := range types {
				if o.get(typ) == nil {
					o.set(typ, &visitorEntry{})
				}
				mergePair(o.get(typ), wrapped)
			}
		} else {
			// mergePair(visitor, fns): the functions run for every node.
			if wrapped.enter != nil {
				v.enter = append(slices.Clone(v.enter), wrapped.enter...)
			}
			if wrapped.exit != nil {
				v.exit = append(slices.Clone(v.exit), wrapped.exit...)
			}
		}
	}
	for _, nodeType := range o.snapshot() {
		var aliases []string
		if deprecated, ok := Installed.deprecatedKeys[nodeType]; ok {
			aliases = []string{deprecated}
		} else {
			aliases = Installed.flippedAliasKeys[nodeType]
		}
		if aliases == nil {
			continue
		}
		fns := o.get(nodeType)
		o.del(nodeType)
		for _, alias := range aliases {
			if existing := o.get(alias); existing != nil {
				mergePair(existing, fns)
			} else {
				o.set(alias, &visitorEntry{enter: fns.enter, exit: fns.exit})
			}
		}
	}
	ev := &explodedVisitor{
		enter:      v.enter,
		exit:       v.exit,
		types:      map[string]*visitorEntry{},
		shouldSkip: v.ShouldSkip,
		noScope:    v.NoScope,
		denylist:   v.Denylist,
	}
	for _, key := range o.keys {
		ev.types[key] = o.m[key]
	}
	ev.keys = o.keys
	v.exploded = ev
	return ev
}

// MergeVisitors is visitors.merge(visitors) without states or a wrapper:
// one visitor that runs the functions of each visitor in turn.
func MergeVisitors(visitors ...*Visitor) *Visitor {
	ev := &explodedVisitor{types: map[string]*visitorEntry{}}
	for _, v := range visitors {
		e := v.explode()
		if e.enter != nil {
			ev.enter = append(slices.Clone(ev.enter), e.enter...)
		}
		if e.exit != nil {
			ev.exit = append(slices.Clone(ev.exit), e.exit...)
		}
		for _, key := range e.keys {
			dest := ev.types[key]
			if dest == nil {
				dest = &visitorEntry{}
				ev.types[key] = dest
				ev.keys = append(ev.keys, key)
			}
			mergePair(dest, e.types[key])
		}
	}
	return &Visitor{entries: map[string]*visitorEntry{}, exploded: ev}
}
