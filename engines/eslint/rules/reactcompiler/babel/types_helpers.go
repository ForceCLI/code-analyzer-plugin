package babel

// IsReferenced is isReferenced of @babel/types: whether node, a child of
// parent, is read as a value rather than declared or used as a name.
// grandparent may be nil. The function is the same in both copies of
// @babel/types.
func IsReferenced(node, parent, grandparent *Node) bool {
	switch parent.Type {
	case "MemberExpression", "OptionalMemberExpression":
		if parent.Child("property") == node {
			return Truthy(prop(parent, "computed"))
		}
		return parent.Child("object") == node
	case "JSXMemberExpression":
		return parent.Child("object") == node
	case "VariableDeclarator":
		return parent.Child("init") == node
	case "ArrowFunctionExpression":
		return parent.Child("body") == node
	case "PrivateName":
		return false
	case "ClassMethod", "ClassPrivateMethod", "ObjectMethod":
		if parent.Child("key") == node {
			return Truthy(prop(parent, "computed"))
		}
		return false
	case "ObjectProperty":
		if parent.Child("key") == node {
			return Truthy(prop(parent, "computed"))
		}
		return grandparent == nil || grandparent.Type != "ObjectPattern"
	case "ClassProperty", "ClassAccessorProperty":
		if parent.Child("key") == node {
			return Truthy(prop(parent, "computed"))
		}
		return true
	case "ClassPrivateProperty":
		return parent.Child("key") != node
	case "ClassDeclaration", "ClassExpression":
		return parent.Child("superClass") == node
	case "AssignmentExpression", "AssignmentPattern":
		return parent.Child("right") == node
	case "LabeledStatement", "CatchClause", "RestElement", "BreakStatement", "ContinueStatement",
		"FunctionDeclaration", "FunctionExpression", "ExportNamespaceSpecifier", "ExportDefaultSpecifier":
		return false
	case "ExportSpecifier":
		if grandparent != nil && Truthy(prop(grandparent, "source")) {
			return false
		}
		return parent.Child("local") == node
	case "ImportDefaultSpecifier", "ImportNamespaceSpecifier", "ImportSpecifier", "ImportAttribute",
		"JSXAttribute", "ObjectPattern", "ArrayPattern", "MetaProperty":
		return false
	case "ObjectTypeProperty":
		return parent.Child("key") != node
	case "TSEnumMember":
		return parent.Child("id") != node
	case "TSPropertySignature":
		if parent.Child("key") == node {
			return Truthy(prop(parent, "computed"))
		}
		return true
	}
	return true
}

func prop(n *Node, key string) any {
	v, _ := n.Get(key)
	return v
}

// IsBinding is isBinding of @babel/types: whether node, a child of parent,
// is a binding identifier of parent. grandparent may be nil.
func (t *Types) IsBinding(node, parent, grandparent *Node) bool {
	if grandparent != nil && node.Type == "Identifier" && parent.Type == "ObjectProperty" && grandparent.Type == "ObjectExpression" {
		return false
	}
	for _, key := range t.bindingIdentifierKeys[parent.Type] {
		switch v := prop(parent, key).(type) {
		case []*Node:
			for _, c := range v {
				if c == node {
					return true
				}
			}
		case *Node:
			if v == node {
				return true
			}
		}
	}
	return false
}

// IsScope is isScope of @babel/types: whether node, a child of parent,
// makes a scope.
func (t *Types) IsScope(node, parent *Node) bool {
	if t.Is("BlockStatement", node) && (t.Is("Function", parent) || t.Is("CatchClause", parent)) {
		return false
	}
	if t.Is("Pattern", node) && (t.Is("Function", parent) || t.Is("CatchClause", parent)) {
		return true
	}
	return t.Is("Scopable", node)
}

// IsBlockScoped is isBlockScoped of @babel/types.
func (t *Types) IsBlockScoped(node *Node) bool {
	return t.Is("FunctionDeclaration", node) || t.Is("ClassDeclaration", node) || t.IsLet(node)
}

// IsLet is isLet of @babel/types. The symbol that marks a var declaration
// as formerly block scoped is set only by Babel's block-scoping transform,
// which does not run here.
func (t *Types) IsLet(node *Node) bool {
	return t.Is("VariableDeclaration", node) && node.Str("kind") != "var"
}

// IsVar is isVar of @babel/types.
func (t *Types) IsVar(node *Node) bool {
	return t.Is("VariableDeclaration", node) && node.Str("kind") == "var"
}

// BindingIdentifiers is the result of getBindingIdentifiers: the names in
// the order in which they were first found, and the identifiers of each
// name.
type BindingIdentifiers struct {
	Names []string
	Ids   map[string][]*Node
}

// First returns the identifier that getBindingIdentifiers without
// duplicates gives for name: the last one found.
func (b *BindingIdentifiers) First(name string) *Node {
	ids := b.Ids[name]
	if len(ids) == 0 {
		return nil
	}
	return ids[len(ids)-1]
}

// GetBindingIdentifiers is getBindingIdentifiers of @babel/types with
// duplicates: every identifier is kept. Without duplicates, Babel keeps the
// last identifier of each name; First returns it.
func (t *Types) GetBindingIdentifiers(node any, outerOnly, newBindingsOnly bool) *BindingIdentifiers {
	var search []*Node
	switch v := node.(type) {
	case *Node:
		search = append(search, v)
	case []*Node:
		search = append(search, v...)
	}
	ids := &BindingIdentifiers{Ids: map[string][]*Node{}}
	for len(search) > 0 {
		id := search[0]
		search = search[1:]
		if id == nil {
			continue
		}
		if newBindingsOnly && (t.Is("AssignmentExpression", id) || t.Is("UnaryExpression", id) || t.Is("UpdateExpression", id)) {
			continue
		}
		if t.Is("Identifier", id) {
			name := id.Name()
			if _, ok := ids.Ids[name]; !ok {
				ids.Names = append(ids.Names, name)
			}
			ids.Ids[name] = append(ids.Ids[name], id)
			continue
		}
		if t.Is("ExportDeclaration", id) && !t.Is("ExportAllDeclaration", id) {
			if decl := id.Child("declaration"); t.Is("Declaration", decl) {
				search = append(search, decl)
			}
			continue
		}
		if outerOnly {
			if t.Is("FunctionDeclaration", id) {
				search = append(search, id.Child("id"))
				continue
			}
			if t.Is("FunctionExpression", id) {
				continue
			}
		}
		for _, key := range t.bindingIdentifierKeys[id.Type] {
			switch v := prop(id, key).(type) {
			case []*Node:
				search = append(search, v...)
			case *Node:
				if v != nil {
					search = append(search, v)
				}
			}
		}
	}
	return ids
}
