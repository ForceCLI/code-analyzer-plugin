package babel

import (
	"strconv"
	"strings"
)

// This file ports NodePath of @babel/traverse 7.29.7 (path/index.js,
// path/context.js, path/family.js, path/ancestry.js and
// path/lib/virtual-types-validator.js) as far as the React Compiler and
// @babel/core use it before the compiler runs. The methods that change the
// tree (replaceWith, insertBefore, remove and others) are not ported: the
// compiler calls them only to insert compiled code, which lint mode never
// does.

const (
	pathRemoved    = 1 << 0
	pathShouldStop = 1 << 1
	pathShouldSkip = 1 << 2
)

// TraverseError is an error that @babel/traverse throws, such as the
// "Duplicate declaration" error of a scope crawl. The functions of this
// package that run a traversal panic with a *TraverseError, as Babel
// throws; NewFile and CatchTraverseError turn the panic into an error.
type TraverseError struct {
	Message string
}

func (e *TraverseError) Error() string { return e.Message }

func throwTraverse(message string) {
	panic(&TraverseError{Message: message})
}

// CatchTraverseError calls f and returns the *TraverseError it panics with,
// or nil. Other panics are not recovered.
func CatchTraverseError(f func()) (err error) {
	defer func() {
		if r := recover(); r != nil {
			if te, ok := r.(*TraverseError); ok {
				err = te
				return
			}
			panic(r)
		}
	}()
	f()
	return nil
}

// Hub is the hub of a path: the File for the paths that @babel/core
// creates, or a default hub that has no file.
type Hub struct {
	File *File
}

// buildError is hub.buildError. @babel/core's File adds a code frame to the
// message and @babel/core puts the filename in front; the compiler ignores
// the message, so only Babel's own message is kept.
func (h *Hub) buildError(msg string) *TraverseError {
	return &TraverseError{Message: msg}
}

// NodePath is a NodePath of @babel/traverse.
type NodePath struct {
	// Node is the node at the path, or nil.
	Node *Node
	// Parent is the node that holds Node.
	Parent     *Node
	ParentPath *NodePath
	// ListKey is the property of Parent that holds the list that contains
	// Node, or "" when Node is not in a list. Then Key is the property
	// name; in a list, Index is the position.
	ListKey string
	Key     string
	Index   int
	// keyNull is set when Babel's key is null: the node is no longer in its
	// container.
	keyNull bool
	// container is the list that holds Node, when ListKey is set.
	container []*Node
	// Type is the type of Node.
	Type  string
	Scope *Scope
	Hub   *Hub

	contexts []*traversalContext
	context  *traversalContext
	state    any
	opts     *explodedVisitor
	flags    int
	skipKeys map[string]bool
	data     map[string]any
	cache    *traverseCache
}

// traverseCache holds what Babel keeps in the WeakMaps of cache.js: the
// paths of each parent node by child node, and the scope of each node.
type traverseCache struct {
	paths     map[*Node]map[*Node]*NodePath
	scopes    map[*Node]*Scope
	nextScope int
}

func newTraverseCache() *traverseCache {
	return &traverseCache{paths: map[*Node]map[*Node]*NodePath{}, scopes: map[*Node]*Scope{}}
}

// pathKey identifies the container and key of a path: a property of parent
// (listKey empty) or an element of the list in property listKey.
type pathKey struct {
	listKey string
	key     string
	index   int
}

// getPath is NodePath.get({hub, parentPath, parent, container, listKey,
// key}).
func getPath(cache *traverseCache, hub *Hub, parentPath *NodePath, parent *Node, k pathKey) *NodePath {
	if hub == nil && parentPath != nil {
		hub = parentPath.Hub
	}
	if parent == nil {
		panic("To get a node path the parent needs to exist")
	}
	var container []*Node
	var target *Node
	if k.listKey != "" {
		container = parent.Children(k.listKey)
		if k.index >= 0 && k.index < len(container) {
			target = container[k.index]
		}
	} else {
		target = parent.Child(k.key)
	}
	paths := cache.paths[parent]
	if paths == nil {
		paths = map[*Node]*NodePath{}
		cache.paths[parent] = paths
	}
	path := paths[target]
	if path == nil || target == nil {
		path = &NodePath{Hub: hub, Parent: parent, cache: cache}
		if target != nil {
			paths[target] = path
		}
	}
	path.setup(parentPath, container, k)
	return path
}

func (p *NodePath) setup(parentPath *NodePath, container []*Node, k pathKey) {
	p.ListKey = k.listKey
	p.container = container
	if parentPath != nil {
		p.ParentPath = parentPath
	}
	p.setKey(k)
}

func (p *NodePath) setKey(k pathKey) {
	p.keyNull = false
	if p.ListKey != "" {
		p.Index = k.index
		p.Key = ""
		p.Node = nil
		if k.index >= 0 && k.index < len(p.container) {
			p.Node = p.container[k.index]
		}
	} else {
		p.Key = k.key
		p.Index = -1
		p.Node = p.Parent.Child(k.key)
	}
	p.Type = ""
	if p.Node != nil {
		p.Type = p.Node.Type
	}
}

// KeyValue returns Babel's path.key: the property name, the index (an
// int) in a list, or nil.
func (p *NodePath) KeyValue() any {
	if p.keyNull {
		return nil
	}
	if p.ListKey != "" {
		return p.Index
	}
	return p.Key
}

// InList reports whether the node is an element of a list.
func (p *NodePath) InList() bool {
	return p.ListKey != ""
}

// ParentKey is path.parentKey: the list key or the key.
func (p *NodePath) ParentKey() string {
	if p.ListKey != "" {
		return p.ListKey
	}
	return p.Key
}

// Container returns the list that holds the node, or nil when the node is
// a property of Parent (Babel's container is then Parent).
func (p *NodePath) Container() []*Node {
	return p.container
}

// State returns the state of the traversal that is visiting the path.
func (p *NodePath) State() any {
	return p.state
}

func (p *NodePath) removed() bool    { return p.flags&pathRemoved != 0 }
func (p *NodePath) shouldStop() bool { return p.flags&pathShouldStop != 0 }
func (p *NodePath) shouldSkip() bool { return p.flags&pathShouldSkip != 0 }

func (p *NodePath) setShouldStop(v bool) {
	if v {
		p.flags |= pathShouldStop
	} else {
		p.flags &^= pathShouldStop
	}
}

// Skip is path.skip(): the traversal does not visit the children of the
// node.
func (p *NodePath) Skip() {
	p.flags |= pathShouldSkip
}

// SkipKey is path.skipKey(key).
func (p *NodePath) SkipKey(key string) {
	if p.skipKeys == nil {
		p.skipKeys = map[string]bool{}
	}
	p.skipKeys[key] = true
}

// Stop is path.stop(): the traversal ends.
func (p *NodePath) Stop() {
	p.flags |= pathShouldSkip | pathShouldStop
}

// SetData is path.setData.
func (p *NodePath) SetData(key string, val any) any {
	if p.data == nil {
		p.data = map[string]any{}
	}
	p.data[key] = val
	return val
}

// GetData is path.getData.
func (p *NodePath) GetData(key string, def any) any {
	if p.data == nil {
		p.data = map[string]any{}
	}
	val, ok := p.data[key]
	if (!ok || val == nil) && def != nil {
		p.data[key] = def
		val = def
	}
	return val
}

// HasNode is path.hasNode().
func (p *NodePath) HasNode() bool {
	return p.Node != nil
}

// Traverse is path.traverse(visitor, state): it visits the descendants of
// the node (not the node itself).
func (p *NodePath) Traverse(v *Visitor, state any) {
	traverse(p.cache, p.Node, v, p.Scope, state, p)
}

func (p *NodePath) getScope(scope *Scope) *Scope {
	if p.IsScope() {
		return newScope(p)
	}
	return scope
}

// call is path.call(key) of path/context.js.
func (p *NodePath) call(key string) bool {
	opts := p.opts
	if p.Node != nil {
		var fns []VisitFunc
		if key == "enter" {
			fns = opts.enter
		} else {
			fns = opts.exit
		}
		if p.callFns(fns) {
			return true
		}
	}
	if p.Node != nil {
		if e := opts.types[p.Node.Type]; e != nil {
			if key == "enter" {
				return p.callFns(e.enter)
			}
			return p.callFns(e.exit)
		}
	}
	return false
}

// callFns is _call of path/context.js.
func (p *NodePath) callFns(fns []VisitFunc) bool {
	for _, fn := range fns {
		if fn == nil {
			continue
		}
		node := p.Node
		if node == nil {
			return true
		}
		fn(p, p.state)
		if p.Node != node {
			return true
		}
		if p.flags > 0 {
			return true
		}
	}
	return false
}

func (p *NodePath) isDenylisted() bool {
	for _, t := range p.opts.denylist {
		if t == p.Node.Type {
			return true
		}
	}
	return false
}

func (p *NodePath) restoreContext(context *traversalContext) {
	if p.context != context {
		p.context = context
		p.state = context.state
		p.opts = context.opts
	}
}

// visit is path.visit() of path/context.js.
func (p *NodePath) visit() bool {
	if p.Node == nil {
		return false
	}
	if p.isDenylisted() {
		return false
	}
	if p.opts.shouldSkip != nil && p.opts.shouldSkip(p) {
		return false
	}
	currentContext := p.context
	if p.shouldSkip() || p.call("enter") {
		return p.shouldStop()
	}
	p.restoreContext(currentContext)
	p.setShouldStop(traverseNode(p.cache, p.Node, p.opts, p.Scope, p.state, p, p.skipKeys))
	p.restoreContext(currentContext)
	p.call("exit")
	return p.shouldStop()
}

// setScope is path.setScope() of path/context.js.
func (p *NodePath) setScope() {
	if p.opts != nil && p.opts.noScope {
		return
	}
	path := p.ParentPath
	if path != nil && ((p.ListKey == "" && p.Key == "key" || p.ListKey == "decorators") && path.Is("Method") || p.ListKey == "" && p.Key == "discriminant" && path.Is("SwitchStatement")) {
		path = path.ParentPath
	}
	var target *Scope
	for path != nil && target == nil {
		if path.opts != nil && path.opts.noScope {
			return
		}
		target = path.Scope
		path = path.ParentPath
	}
	p.Scope = p.getScope(target)
	if p.Scope != nil {
		p.Scope.init()
	}
}

// setContext is path.setContext(context) of path/context.js.
func (p *NodePath) setContext(context *traversalContext) *NodePath {
	if p.skipKeys != nil {
		p.skipKeys = map[string]bool{}
	}
	p.flags = 0
	if context != nil {
		p.context = context
		p.state = context.state
		p.opts = context.opts
	}
	p.setScope()
	return p
}

// resync is path.resync() of path/context.js.
func (p *NodePath) resync() {
	if p.removed() {
		return
	}
	if p.ParentPath != nil {
		p.Parent = p.ParentPath.Node
	}
	p.resyncList()
	p.resyncKey()
}

func (p *NodePath) resyncList() {
	if p.Parent == nil || p.ListKey == "" {
		return
	}
	list := p.Parent.Children(p.ListKey)
	if sameList(list, p.container) {
		return
	}
	p.container = list
}

func sameList(a, b []*Node) bool {
	if len(a) != len(b) {
		return false
	}
	return len(a) == 0 || &a[0] == &b[0]
}

func (p *NodePath) resyncKey() {
	if p.ListKey != "" {
		if p.container == nil {
			return
		}
		if !p.keyNull && p.Index >= 0 && p.Index < len(p.container) && p.container[p.Index] == p.Node {
			return
		}
		for i, n := range p.container {
			if n == p.Node {
				p.setKey(pathKey{listKey: p.ListKey, index: i})
				return
			}
		}
		p.keyNull = true
		return
	}
	if p.Parent == nil {
		return
	}
	if !p.keyNull && p.Parent.Child(p.Key) == p.Node {
		return
	}
	for _, prop := range p.Parent.Props {
		if n, ok := prop.Value.(*Node); ok && n == p.Node {
			p.setKey(pathKey{key: prop.Key})
			return
		}
	}
	p.keyNull = true
}

func (p *NodePath) pushContext(context *traversalContext) {
	p.contexts = append(p.contexts, context)
	p.setContext(context)
}

func (p *NodePath) popContext() {
	p.contexts = p.contexts[:len(p.contexts)-1]
	if len(p.contexts) > 0 {
		p.setContext(p.contexts[len(p.contexts)-1])
	} else {
		p.setContext(nil)
	}
}

// requeueComputedKeyAndDecorators is the function of path/context.js.
func (p *NodePath) requeueComputedKeyAndDecorators() {
	context, node := p.context, p.Node
	if !Installed.Is("Private", node) && Truthy(prop(node, "computed")) {
		context.maybeQueue(p.Get("key"))
	}
	if Truthy(prop(node, "decorators")) {
		for _, decorator := range p.GetList("decorators") {
			context.maybeQueue(decorator)
		}
	}
}

// Get is path.get(key) for a key that names a node: a property, or a
// dotted path such as "body.0.expression", where a number indexes a list
// and ".." is not supported. For a property that holds a list, use GetList.
// It returns nil when a step names a list without an index.
func (p *NodePath) Get(key string) *NodePath {
	path := p
	parts := strings.Split(key, ".")
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		if path.Node != nil {
			if isNodeList(path.Node, part) {
				if i+1 >= len(parts) {
					return nil
				}
				index, err := strconv.Atoi(parts[i+1])
				if err != nil {
					return nil
				}
				list := path.GetList(part)
				if index < 0 || index >= len(list) {
					return getPath(p.cache, nil, path, path.Node, pathKey{listKey: part, index: index}).setContext(path.context)
				}
				path = list[index]
				i++
				continue
			}
		}
		path = path.getKey(part)
	}
	return path
}

func isNodeList(n *Node, key string) bool {
	v, _ := n.Get(key)
	_, ok := v.([]*Node)
	return ok
}

func (p *NodePath) getKey(key string) *NodePath {
	return getPath(p.cache, nil, p, p.Node, pathKey{key: key}).setContext(p.context)
}

// GetList is path.get(key) for a property that holds a list of nodes: the
// path of every element. It returns nil when the property is not a list.
func (p *NodePath) GetList(key string) []*NodePath {
	list := p.Node.Children(key)
	if list == nil {
		return nil
	}
	paths := make([]*NodePath, len(list))
	for i := range list {
		paths[i] = getPath(p.cache, nil, p, p.Node, pathKey{listKey: key, index: i}).setContext(p.context)
	}
	return paths
}

// GetSibling is path.getSibling(index) for a path in a list.
func (p *NodePath) GetSibling(index int) *NodePath {
	return getPath(p.cache, nil, p.ParentPath, p.Parent, pathKey{listKey: p.ListKey, index: index}).setContext(p.context)
}

// FindParent is path.findParent(callback).
func (p *NodePath) FindParent(callback func(*NodePath) bool) *NodePath {
	for path := p.ParentPath; path != nil; path = path.ParentPath {
		if callback(path) {
			return path
		}
	}
	return nil
}

// Find is path.find(callback).
func (p *NodePath) Find(callback func(*NodePath) bool) *NodePath {
	for path := p; path != nil; path = path.ParentPath {
		if callback(path) {
			return path
		}
	}
	return nil
}

// GetFunctionParent is path.getFunctionParent().
func (p *NodePath) GetFunctionParent() *NodePath {
	return p.FindParent(func(p *NodePath) bool { return p.Is("Function") })
}

// GetStatementParent is path.getStatementParent(). It panics with Babel's
// error when the path is the Program or the File.
func (p *NodePath) GetStatementParent() *NodePath {
	path := p
	for path != nil {
		if path.ParentPath == nil || path.ListKey != "" && path.IsStatement() {
			break
		}
		path = path.ParentPath
	}
	if path != nil && (path.Is("Program") || path.Is("File")) {
		throwTraverse("File/Program node, we can't possibly find a statement parent to this")
	}
	return path
}

// GetAncestry is path.getAncestry().
func (p *NodePath) GetAncestry() []*NodePath {
	var paths []*NodePath
	for path := p; path != nil; path = path.ParentPath {
		paths = append(paths, path)
	}
	return paths
}

// IsAncestor is path.isAncestor(maybeDescendant).
func (p *NodePath) IsAncestor(maybeDescendant *NodePath) bool {
	return maybeDescendant.IsDescendant(p)
}

// IsDescendant is path.isDescendant(maybeAncestor).
func (p *NodePath) IsDescendant(maybeAncestor *NodePath) bool {
	return p.FindParent(func(parent *NodePath) bool { return parent == maybeAncestor }) != nil
}

// GetBindingIdentifiers is path.getBindingIdentifiers(true).
func (p *NodePath) GetBindingIdentifiers() *BindingIdentifiers {
	return Installed.GetBindingIdentifiers(p.Node, false, false)
}

// GetOuterBindingIdentifiers is path.getOuterBindingIdentifiers(true).
func (p *NodePath) GetOuterBindingIdentifiers() *BindingIdentifiers {
	return Installed.GetBindingIdentifiers(p.Node, true, false)
}

// GetAssignmentIdentifiers is path.getAssignmentIdentifiers().
func (p *NodePath) GetAssignmentIdentifiers() *AssignmentIdentifiers {
	return GetAssignmentIdentifiers(p.Node)
}

// AssignmentIdentifiers is the result of getAssignmentIdentifiers of
// @babel/types: the names in the order of the object's keys and, for each,
// the identifier that the object holds (the last one found).
type AssignmentIdentifiers struct {
	Names []string
	Ids   map[string]*Node
}

// GetAssignmentIdentifiers is getAssignmentIdentifiers of @babel/types
// 7.29.7.
func GetAssignmentIdentifiers(node *Node) *AssignmentIdentifiers {
	ids := &AssignmentIdentifiers{Ids: map[string]*Node{}}
	search := []*Node{node}
	for len(search) > 0 {
		id := search[len(search)-1]
		search = search[:len(search)-1]
		if id == nil {
			continue
		}
		switch id.Type {
		case "ArrayPattern":
			search = append(search, id.Children("elements")...)
		case "AssignmentExpression", "AssignmentPattern", "ForInStatement", "ForOfStatement":
			search = append(search, id.Child("left"))
		case "ObjectPattern":
			search = append(search, id.Children("properties")...)
		case "ObjectProperty":
			search = append(search, id.Child("value"))
		case "RestElement", "UpdateExpression":
			search = append(search, id.Child("argument"))
		case "UnaryExpression":
			if id.Str("operator") == "delete" {
				search = append(search, id.Child("argument"))
			}
		case "Identifier":
			name := id.Name()
			if _, ok := ids.Ids[name]; !ok {
				ids.Names = append(ids.Names, name)
			}
			ids.Ids[name] = id
		}
	}
	return ids
}

// Is is path.is<type>() for a node type, an alias of code analyzer's
// @babel/types or a virtual type of @babel/traverse (ReferencedIdentifier,
// BindingIdentifier, Expression, Statement, Scope, Referenced,
// BlockScoped, Var, User, Generated, Flow, RestProperty, SpreadProperty,
// ForAwaitStatement, ReferencedMemberExpression). As in Babel, the virtual
// types Expression, Statement, Scope, Referenced, BlockScoped and Var
// replace the predicates of @babel/types with the same name.
func (p *NodePath) Is(typ string) bool {
	switch typ {
	case "ReferencedIdentifier":
		return p.IsReferencedIdentifier()
	case "ReferencedMemberExpression":
		return Installed.Is("MemberExpression", p.Node) && IsReferenced(p.Node, p.Parent, nil)
	case "BindingIdentifier":
		return p.IsBindingIdentifier()
	case "Statement":
		return p.IsStatement()
	case "Expression":
		return p.IsExpression()
	case "Scope":
		return p.IsScope()
	case "Referenced":
		return IsReferenced(p.Node, p.Parent, nil)
	case "BlockScoped":
		return Installed.IsBlockScoped(p.Node)
	case "Var":
		return Installed.IsVar(p.Node)
	case "User":
		return p.Node != nil && p.Node.Loc != nil
	case "Generated":
		return p.Node == nil || p.Node.Loc == nil
	case "Flow":
		node := p.Node
		switch {
		case Installed.Is("Flow", node):
			return true
		case Installed.Is("ImportDeclaration", node):
			k := node.Str("importKind")
			return k == "type" || k == "typeof"
		case Installed.Is("ExportDeclaration", node):
			return node.Str("exportKind") == "type"
		case Installed.Is("ImportSpecifier", node):
			k := node.Str("importKind")
			return k == "type" || k == "typeof"
		}
		return false
	case "RestProperty":
		return Installed.Is("RestElement", p.Node) && p.ParentPath != nil && p.ParentPath.Is("ObjectPattern")
	case "SpreadProperty":
		return Installed.Is("RestElement", p.Node) && p.ParentPath != nil && p.ParentPath.Is("ObjectExpression")
	case "ForAwaitStatement":
		return Installed.Is("ForOfStatement", p.Node) && p.Node.Bool("await")
	}
	return Installed.Is(typ, p.Node)
}

// IsReferencedIdentifier is path.isReferencedIdentifier().
func (p *NodePath) IsReferencedIdentifier() bool {
	node, parent := p.Node, p.Parent
	if Installed.Is("Identifier", node) {
		return IsReferenced(node, parent, p.ParentPath.Parent)
	}
	if Installed.Is("JSXIdentifier", node) {
		if !Installed.Is("JSXMemberExpression", parent) && isCompatTag(node.Name()) {
			return false
		}
		return IsReferenced(node, parent, p.ParentPath.Parent)
	}
	return false
}

// isCompatTag is react.isCompatTag of @babel/types.
func isCompatTag(name string) bool {
	return name != "" && name[0] >= 'a' && name[0] <= 'z'
}

// IsBindingIdentifier is path.isBindingIdentifier().
func (p *NodePath) IsBindingIdentifier() bool {
	return Installed.Is("Identifier", p.Node) && Installed.IsBinding(p.Node, p.Parent, p.ParentPath.Parent)
}

// IsStatement is path.isStatement(): a statement, except a variable
// declaration in the head of a for statement.
func (p *NodePath) IsStatement() bool {
	node, parent := p.Node, p.Parent
	if !Installed.Is("Statement", node) {
		return false
	}
	if Installed.Is("VariableDeclaration", node) {
		if Installed.Is("ForXStatement", parent) && parent.Child("left") == node {
			return false
		}
		if Installed.Is("ForStatement", parent) && parent.Child("init") == node {
			return false
		}
	}
	return true
}

// IsExpression is path.isExpression(): an identifier only when it is
// referenced.
func (p *NodePath) IsExpression() bool {
	if Installed.Is("Identifier", p.Node) {
		return p.IsReferencedIdentifier()
	}
	return Installed.Is("Expression", p.Node)
}

// IsScope is path.isScope().
func (p *NodePath) IsScope() bool {
	return p.Node != nil && Installed.IsScope(p.Node, p.Parent)
}

// IsReferenced is path.isReferenced().
func (p *NodePath) IsReferenced() bool {
	return IsReferenced(p.Node, p.Parent, nil)
}

// PathLocation is path.getPathLocation().
func (p *NodePath) PathLocation() string {
	var parts []string
	for path := p; path != nil; path = path.ParentPath {
		key := path.Key
		if path.ListKey != "" {
			key = path.ListKey + "[" + strconv.Itoa(path.Index) + "]"
		}
		parts = append([]string{key}, parts...)
	}
	return strings.Join(parts, ".")
}
