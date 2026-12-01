package babel

// This file ports traverse() of @babel/traverse's index.js, traverseNode
// of traverse-node.js and TraversalContext of context.js.

// traversalContext is a TraversalContext.
type traversalContext struct {
	queue         []*NodePath
	priorityQueue []*NodePath
	hasQueue      bool
	parentPath    *NodePath
	scope         *Scope
	state         any
	opts          *explodedVisitor
	cache         *traverseCache
}

// traverse is traverse(parent, opts, scope, state, parentPath) of
// index.js.
func traverse(cache *traverseCache, parent *Node, v *Visitor, scope *Scope, state any, parentPath *NodePath) {
	if parent == nil {
		return
	}
	opts := v.explode()
	if !opts.noScope && scope == nil {
		if parent.Type != "Program" && parent.Type != "File" {
			throwTraverse("You must pass a scope and parentPath unless traversing a Program/File. " +
				"Instead of that you tried to traverse a " + parent.Type + " node without passing scope and parentPath.")
		}
	}
	if !Installed.IsNodeType(parent.Type) {
		return
	}
	traverseNode(cache, parent, opts, scope, state, parentPath, nil)
}

// traverseNode is traverseNode of traverse-node.js without visitSelf.
func traverseNode(cache *traverseCache, node *Node, opts *explodedVisitor, scope *Scope, state any, path *NodePath, skipKeys map[string]bool) bool {
	keys, ok := Installed.visitorKeys[node.Type]
	if !ok {
		return false
	}
	context := &traversalContext{scope: scope, opts: opts, state: state, parentPath: path, cache: cache}
	for _, key := range keys {
		if skipKeys[key] {
			continue
		}
		if context.visit(node, key) {
			return true
		}
	}
	return false
}

// shouldVisit is TraversalContext.shouldVisit.
func (c *traversalContext) shouldVisit(node *Node) bool {
	opts := c.opts
	if opts.enter != nil || opts.exit != nil {
		return true
	}
	if _, ok := opts.types[node.Type]; ok {
		return true
	}
	for _, key := range Installed.visitorKeys[node.Type] {
		if Truthy(prop(node, key)) {
			return true
		}
	}
	return false
}

// create is TraversalContext.create.
func (c *traversalContext) create(node *Node, k pathKey) *NodePath {
	var hub *Hub
	if c.parentPath == nil {
		if node.Type == "Program" || node.Type == "File" {
			hub = &Hub{}
		}
	} else {
		hub = c.parentPath.Hub
	}
	return getPath(c.cache, hub, c.parentPath, node, k)
}

// maybeQueue is TraversalContext.maybeQueue(path) with notPriority unset.
func (c *traversalContext) maybeQueue(path *NodePath) {
	if c.hasQueue {
		c.priorityQueue = append(c.priorityQueue, path)
	}
}

func (c *traversalContext) visitMultiple(container []*Node, parent *Node, listKey string) bool {
	if len(container) == 0 {
		return false
	}
	var queue []*NodePath
	for key, node := range container {
		if node != nil && c.shouldVisit(node) {
			queue = append(queue, c.create(parent, pathKey{listKey: listKey, index: key}))
		}
	}
	return c.visitQueue(queue)
}

func (c *traversalContext) visitSingle(node *Node, key string) bool {
	if c.shouldVisit(node.Child(key)) {
		return c.visitQueue([]*NodePath{c.create(node, pathKey{key: key})})
	}
	return false
}

// visitQueue is TraversalContext.visitQueue.
func (c *traversalContext) visitQueue(queue []*NodePath) bool {
	c.queue = queue
	c.hasQueue = true
	c.priorityQueue = nil
	visited := map[*Node]bool{}
	stop := false
	visitIndex := 0
	for visitIndex < len(queue) {
		path := queue[visitIndex]
		visitIndex++
		path.resync()
		if len(path.contexts) == 0 || path.contexts[len(path.contexts)-1] != c {
			path.pushContext(c)
		}
		if path.keyNull {
			continue
		}
		node := path.Node
		if visited[node] {
			continue
		}
		if node != nil {
			visited[node] = true
		}
		if path.visit() {
			stop = true
			break
		}
		if len(c.priorityQueue) > 0 {
			priority := c.priorityQueue
			stop = c.visitQueue(priority)
			c.priorityQueue = nil
			c.queue = queue
			c.hasQueue = true
			if stop {
				break
			}
		}
	}
	for i := 0; i < visitIndex; i++ {
		queue[i].popContext()
	}
	c.queue = nil
	c.hasQueue = false
	return stop
}

// visit is TraversalContext.visit(node, key).
func (c *traversalContext) visit(node *Node, key string) bool {
	v, _ := node.Get(key)
	switch nodes := v.(type) {
	case []*Node:
		return c.visitMultiple(nodes, node, key)
	case *Node:
		if nodes == nil {
			return false
		}
		return c.visitSingle(node, key)
	}
	return false
}
