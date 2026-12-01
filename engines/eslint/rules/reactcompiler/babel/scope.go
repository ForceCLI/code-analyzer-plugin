package babel

import (
	"slices"
	"sync"
)

// This file ports Scope of @babel/traverse 7.29.7 (scope/index.js).

// orderedNames is a JavaScript object keyed by names: the keys in
// insertion order and a value for each.
type orderedNames[V any] struct {
	keys []string
	m    map[string]V
}

func newOrderedNames[V any]() *orderedNames[V] {
	return &orderedNames[V]{m: map[string]V{}}
}

// Get returns the value of a name.
func (o *orderedNames[V]) Get(name string) (V, bool) {
	v, ok := o.m[name]
	return v, ok
}

// Set sets the value of a name, adding the name at the end if it is new.
func (o *orderedNames[V]) Set(name string, v V) {
	if _, ok := o.m[name]; !ok {
		o.keys = append(o.keys, name)
	}
	o.m[name] = v
}

// Delete removes a name.
func (o *orderedNames[V]) Delete(name string) {
	if _, ok := o.m[name]; !ok {
		return
	}
	delete(o.m, name)
	o.keys = slices.DeleteFunc(o.keys, func(k string) bool { return k == name })
}

// Keys returns the names in the order of Object.keys.
func (o *orderedNames[V]) Keys() []string {
	return o.keys
}

// Bindings are the bindings of a scope by name, in insertion order. A name
// can hold a nil binding: the scope of a class declaration holds the
// binding of the class name that its parent scope has, which is undefined
// when the parent has none.
type Bindings = orderedNames[*Binding]

// Scope is a Scope of @babel/traverse.
type Scope struct {
	UID   int
	Path  *NodePath
	Block *Node
	// Labels are the labeled statements of the scope, by label.
	Labels   *orderedNames[*NodePath]
	inited   bool
	crawling bool
	// Bindings, References, Globals, Uids and Data are the objects of the
	// same names; References and Uids hold booleans.
	Bindings   *Bindings
	References *orderedNames[bool]
	Globals    *orderedNames[*Node]
	Uids       *orderedNames[bool]
	Data       map[string]any
}

// newScope is the Scope constructor: it returns the cached scope of the
// node when that scope has the same path.
func newScope(path *NodePath) *Scope {
	node := path.Node
	if cached := path.cache.scopes[node]; cached != nil && cached.Path == path {
		return cached
	}
	s := &Scope{
		UID:        path.cache.nextScope,
		Block:      node,
		Path:       path,
		Labels:     newOrderedNames[*NodePath](),
		References: newOrderedNames[bool](),
		Uids:       newOrderedNames[bool](),
	}
	path.cache.nextScope++
	path.cache.scopes[node] = s
	return s
}

// Parent is scope.parent: the scope of the nearest ancestor path that is a
// scope, skipping the method of a key or decorator.
func (s *Scope) Parent() *Scope {
	var parent *NodePath
	path := s.Path
	for {
		shouldSkip := path.ListKey == "" && path.Key == "key" || path.ListKey == "decorators"
		path = path.ParentPath
		if shouldSkip && path != nil && path.Is("Method") {
			path = path.ParentPath
		}
		if path != nil && path.IsScope() {
			parent = path
		}
		if path == nil || parent != nil {
			break
		}
	}
	if parent == nil {
		return nil
	}
	return parent.Scope
}

func resetScope(s *Scope) {
	s.References = newOrderedNames[bool]()
	s.Uids = newOrderedNames[bool]()
	s.Bindings = newOrderedNames[*Binding]()
	s.Globals = newOrderedNames[*Node]()
}

func (s *Scope) init() {
	if !s.inited {
		s.inited = true
		s.crawl()
	}
}

// crawlState is the state of the collector visitor.
type crawlState struct {
	references         []*NodePath
	constantViolations []*NodePath
	assignments        []*NodePath
}

// getScopeVisitor returns the visitor of a crawl: the collector visitor
// after a visitor that resets each scope it enters.
func getScopeVisitor() *Visitor {
	scopeVisitorOnce.Do(func() {
		reset := NewVisitor().Enter("Scope", func(path *NodePath, _ any) { resetScope(path.Scope) })
		scopeVisitor = MergeVisitors(reset, collectorVisitor())
	})
	return scopeVisitor
}

var (
	scopeVisitorOnce sync.Once
	scopeVisitor     *Visitor
)

// crawl is scope.crawl().
func (s *Scope) crawl() {
	path := s.Path
	resetScope(s)
	s.Data = map[string]any{}
	scope := s
	for {
		if scope.crawling {
			return
		}
		if scope.Path.Is("Program") {
			break
		}
		scope = scope.Parent()
		if scope == nil {
			break
		}
	}
	programParent := scope
	state := &crawlState{}
	s.crawling = true
	visitor := getScopeVisitor()
	if path.Type != "Program" {
		if e := visitor.exploded.types[path.Type]; e != nil {
			for _, visit := range e.enter {
				visit(path, state)
			}
		}
	}
	path.Traverse(visitor, state)
	s.crawling = false
	for _, path := range state.assignments {
		ids := path.GetAssignmentIdentifiers()
		for _, name := range ids.Names {
			if path.Scope.GetBinding(name) != nil {
				continue
			}
			programParent.addGlobal(ids.Ids[name])
		}
		path.Scope.registerConstantViolation(path)
	}
	for _, ref := range state.references {
		if binding := ref.Scope.GetBinding(ref.Node.Name()); binding != nil {
			binding.Reference(ref)
		} else {
			programParent.addGlobal(ref.Node)
		}
	}
	for _, path := range state.constantViolations {
		path.Scope.registerConstantViolation(path)
	}
}

// collectorVisitor is the collectorVisitor of scope/index.js.
func collectorVisitor() *Visitor {
	v := NewVisitor()
	v.Enter("ForStatement", func(path *NodePath, _ any) {
		declar := path.Get("init")
		if declar.Is("Var") {
			scope := path.Scope
			parentScope := scope.GetFunctionParent()
			if parentScope == nil {
				parentScope = scope.GetProgramParent()
			}
			parentScope.registerBinding("var", declar, declar)
		}
	})
	v.Enter("Declaration", func(path *NodePath, _ any) {
		if path.Is("BlockScoped") || path.Is("ImportDeclaration") || path.Is("ExportDeclaration") {
			return
		}
		parent := path.Scope.GetFunctionParent()
		if parent == nil {
			parent = path.Scope.GetProgramParent()
		}
		parent.registerDeclaration(path)
	})
	v.Enter("ImportDeclaration", func(path *NodePath, _ any) {
		path.Scope.GetBlockParent().registerDeclaration(path)
	})
	v.Enter("TSImportEqualsDeclaration", func(path *NodePath, _ any) {
		path.Scope.GetBlockParent().registerDeclaration(path)
	})
	v.Enter("ReferencedIdentifier", func(path *NodePath, state any) {
		if Installed.Is("TSQualifiedName", path.Parent) && path.Parent.Child("right") == path.Node {
			return
		}
		if path.ParentPath.Is("TSImportEqualsDeclaration") {
			return
		}
		st := state.(*crawlState)
		st.references = append(st.references, path)
	})
	v.Enter("ForXStatement", func(path *NodePath, state any) {
		left := path.Get("left")
		if left.Is("Pattern") || left.Is("Identifier") {
			st := state.(*crawlState)
			st.constantViolations = append(st.constantViolations, path)
		} else if left.Is("Var") {
			scope := path.Scope
			parentScope := scope.GetFunctionParent()
			if parentScope == nil {
				parentScope = scope.GetProgramParent()
			}
			parentScope.registerBinding("var", left, left)
		}
	})
	v.Exit("ExportDeclaration", func(path *NodePath, _ any) {
		node, scope := path.Node, path.Scope
		if Installed.Is("ExportAllDeclaration", node) {
			return
		}
		declar := node.Child("declaration")
		if Installed.Is("ClassDeclaration", declar) || Installed.Is("FunctionDeclaration", declar) {
			id := declar.Child("id")
			if id == nil {
				return
			}
			if binding := scope.GetBinding(id.Name()); binding != nil {
				binding.Reference(path)
			}
		} else if Installed.Is("VariableDeclaration", declar) {
			for _, decl := range declar.Children("declarations") {
				ids := Installed.GetBindingIdentifiers(decl, false, false)
				for _, name := range ids.Names {
					if binding := scope.GetBinding(name); binding != nil {
						binding.Reference(path)
					}
				}
			}
		}
	})
	v.Enter("LabeledStatement", func(path *NodePath, _ any) {
		path.Scope.GetBlockParent().registerDeclaration(path)
	})
	v.Enter("AssignmentExpression", func(path *NodePath, state any) {
		st := state.(*crawlState)
		st.assignments = append(st.assignments, path)
	})
	v.Enter("UpdateExpression", func(path *NodePath, state any) {
		st := state.(*crawlState)
		st.constantViolations = append(st.constantViolations, path)
	})
	v.Enter("UnaryExpression", func(path *NodePath, state any) {
		if path.Node.Str("operator") == "delete" {
			st := state.(*crawlState)
			st.constantViolations = append(st.constantViolations, path)
		}
	})
	v.Enter("BlockScoped", func(path *NodePath, _ any) {
		scope := path.Scope
		if scope.Path == path {
			scope = scope.Parent()
		}
		parent := scope.GetBlockParent()
		parent.registerDeclaration(path)
		if path.Is("ClassDeclaration") && path.Node.Child("id") != nil {
			name := path.Node.Child("id").Name()
			path.Scope.Bindings.Set(name, path.Scope.Parent().GetBinding(name))
		}
	})
	v.Enter("CatchClause", func(path *NodePath, _ any) {
		path.Scope.registerBinding("let", path, path)
	})
	v.Enter("Function", func(path *NodePath, _ any) {
		for _, param := range path.GetList("params") {
			path.Scope.registerBinding("param", param, param)
		}
		if path.Is("FunctionExpression") && path.Node.Child("id") != nil {
			path.Scope.registerBinding("local", path.Get("id"), path)
		}
	})
	v.Enter("ClassExpression", func(path *NodePath, _ any) {
		if path.Node.Child("id") != nil {
			path.Scope.registerBinding("local", path.Get("id"), path)
		}
	})
	v.Enter("TSTypeAnnotation", func(path *NodePath, _ any) {
		path.Skip()
	})
	return v
}

// Traverse is scope.traverse(node, visitor, state).
func (s *Scope) Traverse(node *Node, v *Visitor, state any) {
	traverse(s.Path.cache, node, v, s, state, s.Path)
}

// GetProgramParent is scope.getProgramParent(). It panics with Babel's
// error when there is no Program.
func (s *Scope) GetProgramParent() *Scope {
	for scope := s; scope != nil; scope = scope.Parent() {
		if scope.Path.Is("Program") {
			return scope
		}
	}
	throwTraverse("Couldn't find a Program")
	return nil
}

// GetFunctionParent is scope.getFunctionParent(), or nil.
func (s *Scope) GetFunctionParent() *Scope {
	for scope := s; scope != nil; scope = scope.Parent() {
		if scope.Path.Is("FunctionParent") {
			return scope
		}
	}
	return nil
}

// GetBlockParent is scope.getBlockParent().
func (s *Scope) GetBlockParent() *Scope {
	for scope := s; scope != nil; scope = scope.Parent() {
		if scope.Path.Is("BlockParent") {
			return scope
		}
	}
	throwTraverse("We couldn't find a BlockStatement, For, Switch, Function, Loop or Program...")
	return nil
}

// HasLabel is scope.hasLabel(name).
func (s *Scope) HasLabel(name string) bool {
	return s.GetLabel(name) != nil
}

// GetLabel is scope.getLabel(name).
func (s *Scope) GetLabel(name string) *NodePath {
	p, _ := s.Labels.Get(name)
	return p
}

func (s *Scope) registerLabel(path *NodePath) {
	s.Labels.Set(path.Node.Child("label").Name(), path)
}

// registerDeclaration is scope.registerDeclaration(path).
func (s *Scope) registerDeclaration(path *NodePath) {
	switch {
	case path.Is("LabeledStatement"):
		s.registerLabel(path)
	case path.Is("FunctionDeclaration"):
		s.registerBinding("hoisted", path.Get("id"), path)
	case path.Is("VariableDeclaration"):
		declarations := path.GetList("declarations")
		kind := path.Node.Str("kind")
		if kind == "using" || kind == "await using" {
			kind = "const"
		}
		for _, declar := range declarations {
			s.registerBinding(kind, declar, declar)
		}
	case path.Is("ClassDeclaration"):
		if path.Node.Bool("declare") {
			return
		}
		s.registerBinding("let", path, path)
	case path.Is("ImportDeclaration"):
		importKind := path.Node.Str("importKind")
		isTypeDeclaration := importKind == "type" || importKind == "typeof"
		for _, specifier := range path.GetList("specifiers") {
			specifierKind := specifier.Node.Str("importKind")
			isTypeSpecifier := isTypeDeclaration || specifier.Is("ImportSpecifier") && (specifierKind == "type" || specifierKind == "typeof")
			kind := "module"
			if isTypeSpecifier {
				kind = "unknown"
			}
			s.registerBinding(kind, specifier, specifier)
		}
	case path.Is("ExportDeclaration"):
		declar := path.Get("declaration")
		if declar.Is("ClassDeclaration") || declar.Is("FunctionDeclaration") || declar.Is("VariableDeclaration") {
			s.registerDeclaration(declar)
		}
	default:
		s.registerBinding("unknown", path, path)
	}
}

func (s *Scope) registerConstantViolation(path *NodePath) {
	ids := path.GetAssignmentIdentifiers()
	for _, name := range ids.Names {
		if binding := s.GetBinding(name); binding != nil {
			binding.Reassign(path)
		}
	}
}

// registerBinding is scope.registerBinding(kind, path, bindingPath).
func (s *Scope) registerBinding(kind string, path, bindingPath *NodePath) {
	if path.Is("VariableDeclaration") {
		for _, declar := range path.GetList("declarations") {
			s.registerBinding(kind, declar, declar)
		}
		return
	}
	parent := s.GetProgramParent()
	ids := path.GetOuterBindingIdentifiers()
	for _, name := range ids.Names {
		parent.References.Set(name, true)
		for _, id := range ids.Ids[name] {
			local := s.GetOwnBinding(name)
			if local != nil {
				if local.Identifier == id {
					continue
				}
				s.checkBlockScopedCollisions(local, kind, name)
			}
			if local != nil {
				local.Reassign(bindingPath)
			} else {
				s.Bindings.Set(name, newBinding(id, s, bindingPath, kind))
			}
		}
	}
}

// checkBlockScopedCollisions panics with Babel's "Duplicate declaration"
// error.
func (s *Scope) checkBlockScopedCollisions(local *Binding, kind, name string) {
	if kind == "param" || local.Kind == "local" {
		return
	}
	duplicate := kind == "let" || local.Kind == "let" || local.Kind == "const" || local.Kind == "module" ||
		local.Kind == "param" && kind == "const"
	if duplicate {
		hub := s.Path.Hub
		if hub == nil {
			hub = &Hub{}
		}
		panic(hub.buildError(`Duplicate declaration "` + name + `"`))
	}
}

func (s *Scope) addGlobal(node *Node) {
	s.Globals.Set(node.Name(), node)
}

// HasUid is scope.hasUid(name).
func (s *Scope) HasUid(name string) bool {
	for scope := s; scope != nil; scope = scope.Parent() {
		if v, _ := scope.Uids.Get(name); v {
			return true
		}
	}
	return false
}

// HasGlobal is scope.hasGlobal(name).
func (s *Scope) HasGlobal(name string) bool {
	for scope := s; scope != nil; scope = scope.Parent() {
		if v, _ := scope.Globals.Get(name); v != nil {
			return true
		}
	}
	return false
}

// HasReference is scope.hasReference(name).
func (s *Scope) HasReference(name string) bool {
	v, _ := s.GetProgramParent().References.Get(name)
	return v
}

// GetBinding is scope.getBinding(name), or nil.
func (s *Scope) GetBinding(name string) *Binding {
	var previousPath *NodePath
	for scope := s; scope != nil; scope = scope.Parent() {
		binding := scope.GetOwnBinding(name)
		if binding != nil {
			if previousPath != nil && previousPath.Is("Pattern") && binding.Kind != "param" && binding.Kind != "local" {
				// Babel ignores the binding and goes on with the parent.
			} else {
				return binding
			}
		} else if name == "arguments" && scope.Path.Is("Function") && !scope.Path.Is("ArrowFunctionExpression") {
			break
		}
		previousPath = scope.Path
	}
	return nil
}

// GetOwnBinding is scope.getOwnBinding(name), or nil.
func (s *Scope) GetOwnBinding(name string) *Binding {
	b, _ := s.Bindings.Get(name)
	return b
}

// GetBindingIdentifier is scope.getBindingIdentifier(name), or nil.
func (s *Scope) GetBindingIdentifier(name string) *Node {
	if b := s.GetBinding(name); b != nil {
		return b.Identifier
	}
	return nil
}

// BindingIdentifierEquals is scope.bindingIdentifierEquals(name, node).
func (s *Scope) BindingIdentifierEquals(name string, node *Node) bool {
	return s.GetBindingIdentifier(name) == node
}

// HasOwnBinding is scope.hasOwnBinding(name).
func (s *Scope) HasOwnBinding(name string) bool {
	return s.GetOwnBinding(name) != nil
}

// HasBindingOptions are the options of scope.hasBinding.
type HasBindingOptions struct {
	NoGlobals bool
	NoUids    bool
	// UpToScope stops the search before this scope.
	UpToScope *Scope
}

// scopeGlobals is Scope.globals: the built-in globals of
// @babel/helper-globals (builtin-lower.json and builtin-upper.json).
var scopeGlobals = map[string]bool{}

func init() {
	for _, name := range []string{"decodeURI", "decodeURIComponent", "encodeURI", "encodeURIComponent", "escape", "eval", "globalThis", "isFinite", "isNaN", "parseFloat", "parseInt", "undefined", "unescape",
		"AggregateError", "Array", "ArrayBuffer", "Atomics", "BigInt", "BigInt64Array", "BigUint64Array", "Boolean", "DataView", "Date", "Error", "EvalError", "FinalizationRegistry", "Float16Array", "Float32Array", "Float64Array", "Function", "Infinity", "Int16Array", "Int32Array", "Int8Array", "Intl", "Iterator", "JSON", "Map", "Math", "NaN", "Number", "Object", "Promise", "Proxy", "RangeError", "ReferenceError", "Reflect", "RegExp", "Set", "SharedArrayBuffer", "String", "Symbol", "SyntaxError", "TypeError", "Uint16Array", "Uint32Array", "Uint8Array", "Uint8ClampedArray", "URIError", "WeakMap", "WeakRef", "WeakSet",
		// Scope.contextVariables
		"arguments", "Infinity", "NaN"} {
		scopeGlobals[name] = true
	}
}

// HasBinding is scope.hasBinding(name) without options.
func (s *Scope) HasBinding(name string) bool {
	return s.HasBindingWith(name, HasBindingOptions{})
}

// HasBindingWith is scope.hasBinding(name, opts).
func (s *Scope) HasBindingWith(name string, opts HasBindingOptions) bool {
	if name == "" {
		return false
	}
	for scope := s; scope != nil; scope = scope.Parent() {
		if opts.UpToScope == scope {
			break
		}
		if scope.HasOwnBinding(name) {
			return true
		}
	}
	if !opts.NoUids && s.HasUid(name) {
		return true
	}
	if !opts.NoGlobals && scopeGlobals[name] {
		return true
	}
	return false
}

// ParentHasBinding is scope.parentHasBinding(name).
func (s *Scope) ParentHasBinding(name string) bool {
	p := s.Parent()
	return p != nil && p.HasBinding(name)
}

// RemoveOwnBinding is scope.removeOwnBinding(name).
func (s *Scope) RemoveOwnBinding(name string) {
	s.Bindings.Delete(name)
}

// GetAllBindings is scope.getAllBindings(): the bindings of the scope and
// its parents, the nearest first for each name.
func (s *Scope) GetAllBindings() *Bindings {
	ids := newOrderedNames[*Binding]()
	for scope := s; scope != nil; scope = scope.Parent() {
		for _, key := range scope.Bindings.Keys() {
			if _, ok := ids.Get(key); !ok {
				b, _ := scope.Bindings.Get(key)
				ids.Set(key, b)
			}
		}
	}
	return ids
}

// SetData is scope.setData(key, val).
func (s *Scope) SetData(key string, val any) any {
	s.Data[key] = val
	return val
}

// GetData is scope.getData(key): the value in the scope or its nearest
// parent that has one.
func (s *Scope) GetData(key string) any {
	for scope := s; scope != nil; scope = scope.Parent() {
		if v := scope.Data[key]; v != nil {
			return v
		}
	}
	return nil
}

// Rename is scope.rename(oldName, newName): it renames the binding of
// oldName that the scope sees and its references. An empty newName asks
// for a generated one.
func (s *Scope) Rename(oldName, newName string) {
	binding := s.GetBinding(oldName)
	if binding == nil {
		return
	}
	if newName == "" {
		newName = s.GenerateUid(oldName)
	}
	(&renamer{binding: binding, oldName: oldName, newName: newName}).rename()
}
