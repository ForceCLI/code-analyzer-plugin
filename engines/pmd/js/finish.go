package js

// finish computes what Rhino computes from the finished tree: the
// coordinates of each node, AstNode.hasSideEffects and Name.isLocalName.
func finish(root *Node, b *builder) {
	resolveScopes(root, b.quirks, b.module)
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			walk(c)
		}
		n.sideEffects = sideEffects(n)
		b.doc.locate(n)
	}
	walk(root)
}

// sideEffects is AstNode.hasSideEffects and its overrides, by node type.
func sideEffects(n *Node) bool {
	switch n.Kind {
	case "Block", "BreakStatement", "CatchClause", "ContinueStatement", "DoLoop", "ForInLoop", "ForLoop",
		"FunctionCall", "FunctionNode", "IfStatement", "LabeledStatement", "Label", "NewExpression", "ReturnStatement",
		"Scope", "SwitchStatement", "ThrowStatement", "TryStatement", "UpdateExpression", "VariableDeclaration",
		"VariableInitializer", "WhileLoop", "WithStatement", "Yield", "LetNode", "ErrorNode":
		return true
	case "UnaryExpression":
		return n.Operator == "delete"
	case "Assignment":
		// Token.ASSIGN_EXP is missing from AstNode.hasSideEffects.
		return n.Operator != "**="
	case "ExpressionStatement":
		return n.has(flagResult) || (len(n.Children) > 0 && n.Children[0].sideEffects)
	case "InfixExpression":
		switch n.Operator {
		case ",":
			return len(n.Children) > 1 && n.Children[1].sideEffects
		case "&&", "||", "??":
			return len(n.Children) > 1 && (n.Children[0].sideEffects || n.Children[1].sideEffects)
		}
	case "ConditionalExpression":
		return len(n.Children) > 2 && n.Children[1].sideEffects && n.Children[2].sideEffects
	}
	return false
}

// scope is a Rhino Scope: a node with a symbol table and the scope it was
// pushed in.
type scope struct {
	node    *Node
	parent  *scope
	symbols map[string]bool
}

func isScopeKind(n *Node) bool {
	switch n.Kind {
	case "AstRoot", "FunctionNode", "Scope", "ForLoop", "ForInLoop", "WhileLoop", "DoLoop", "LetNode":
		return true
	}
	return false
}

// resolveScopes sets Node.local for each Name, as Name.isLocalName
// computes it: the name is defined in a scope that has a parent scope.
//
// Rhino's parser defines var, const, function and parameter names in the
// enclosing function or script (Parser.defineSymbol), let names in the
// current block or loop, and the names of destructured parameters. In a
// module the names defined at the top level are local too.
func resolveScopes(root *Node, quirks, module bool) {
	scopes := map[*Node]*scope{}
	var build func(n *Node, parent *scope)
	build = func(n *Node, parent *scope) {
		if isScopeKind(n) {
			s := &scope{node: n, parent: parent, symbols: map[string]bool{}}
			if quirks && n.has(flagArrow) {
				// Parser.arrowFunction does not set the parent scope
				// that function() sets in IDE mode.
				s.parent = nil
			}
			scopes[n] = s
			parent = s
		}
		for _, c := range n.Children {
			build(c, parent)
		}
	}
	build(root, nil)

	nearest := func(n *Node, functionOnly bool) *scope {
		for p := n.Parent; p != nil; p = p.Parent {
			if functionOnly {
				if p.Kind == "FunctionNode" || p.Kind == "AstRoot" {
					return scopes[p]
				}
				continue
			}
			if isScopeKind(p) {
				return scopes[p]
			}
		}
		return nil
	}
	defineNames := func(s *scope, target *Node, all bool) {
		if s == nil || target == nil {
			return
		}
		if target.Kind == "Name" {
			s.symbols[target.Identifier] = true
			return
		}
		if !all {
			return
		}
		for _, name := range bindingNames(target) {
			s.symbols[name.Identifier] = true
		}
	}

	var define func(n *Node)
	define = func(n *Node) {
		switch n.Kind {
		case "VariableDeclaration":
			var s *scope
			if n.has(flagLet) {
				s = nearest(n, false)
			} else {
				s = nearest(n, true)
			}
			for _, vi := range n.Children {
				if vi.Kind == "VariableInitializer" && len(vi.Children) > 0 {
					// Rhino defines the names of a destructuring
					// declaration only when it generates code.
					defineNames(s, vi.Children[0], !quirks)
				}
			}
		case "FunctionNode":
			own := scopes[n]
			if n.has(flagNamed) && n.has(flagDeclaration) {
				if n.has(flagClass) {
					defineNames(nearest(n, false), n.Children[0], false)
				} else {
					defineNames(nearest(n, true), n.Children[0], false)
				}
			}
			first := 0
			if n.has(flagNamed) {
				first = 1
			}
			for i := 0; i < n.Count && first+i < len(n.Children); i++ {
				p := n.Children[first+i]
				if p.Kind == "Assignment" && len(p.Children) > 0 {
					p = p.Children[0]
				}
				defineNames(own, p, true)
			}
		case "CatchClause":
			if !quirks && len(n.Children) > 1 {
				// Rhino's tryStatement does not define the catch
				// parameter.
				defineNames(scopes[n.Children[len(n.Children)-1]], n.Children[0], true)
			}
		}
		for _, c := range n.Children {
			define(c)
		}
	}
	define(root)

	rootScope := scopes[root]
	var resolve func(n *Node)
	resolve = func(n *Node) {
		if n.Kind == "Name" {
			s := nearest(n, false)
			if !quirks && n.Parent != nil && n.Parent.Kind == "CatchClause" && len(n.Parent.Children) > 1 && n.Parent.Children[0] == n {
				s = scopes[n.Parent.Children[len(n.Parent.Children)-1]]
			}
			for ; s != nil; s = s.parent {
				if s.symbols[n.Identifier] {
					n.local = s.parent != nil || (module && !quirks && s == rootScope)
					break
				}
			}
		}
		for _, c := range n.Children {
			resolve(c)
		}
	}
	resolve(root)
}

// bindingNames returns the names a destructuring pattern binds: the
// values of its properties and its elements, and the left side of a
// default value.
func bindingNames(p *Node) []*Node {
	var out []*Node
	var walk func(n *Node)
	walk = func(n *Node) {
		switch n.Kind {
		case "Name":
			out = append(out, n)
		case "ArrayLiteral":
			for _, c := range n.Children {
				walk(c)
			}
		case "ObjectLiteral":
			for _, c := range n.Children {
				if c.Kind == "ObjectProperty" && len(c.Children) > 0 {
					walk(c.Children[len(c.Children)-1])
				}
			}
		case "Assignment":
			if len(n.Children) > 0 {
				walk(n.Children[0])
			}
		case "UnaryExpression", "ParenthesizedExpression":
			if len(n.Children) > 0 {
				walk(n.Children[0])
			}
		}
	}
	walk(p)
	return out
}
