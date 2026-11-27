package scope

import (
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// analysisError is raised (as a panic that Analyze recovers) where
// eslint-scope throws an assertion error.
type analysisError struct {
	msg string
}

func (e *analysisError) Error() string { return e.msg }

// keyVisitor holds the child visitor keys of esrecurse's Visitor.
type keyVisitor struct {
	keys map[string][]string
}

// eachChild calls f for each child node of node, in the order of the
// visitor keys of its type. For types without keys it uses the order of
// skyfire's EachChild, as ESLint's fallback (eslint-visitor-keys getKeys)
// does for the node types it does not know.
func (kv keyVisitor) eachChild(node ast.Node, f func(ast.Node)) {
	keys, ok := kv.keys[node.Type()]
	if !ok {
		node.EachChild(f)
		return
	}
	eachChildOfKeys(node, keys, nil, f)
}

// eachChildOfKeys calls f for each child node in the properties keys of
// node, skipping the properties in exclude.
func eachChildOfKeys(node ast.Node, keys, exclude []string, f func(ast.Node)) {
	for _, key := range keys {
		if excluded(key, exclude) {
			continue
		}
		v, ok := node.Prop(key)
		if !ok || v == nil {
			continue
		}
		switch c := v.(type) {
		case ast.Node:
			if c != nil {
				f(c)
			}
		case []ast.Node:
			for _, e := range c {
				if e != nil {
					f(e)
				}
			}
		}
	}
}

func excluded(key string, exclude []string) bool {
	for _, e := range exclude {
		if key == e {
			return true
		}
	}
	return false
}

// referencer ports eslint-scope's Referencer and, when the Babel option is
// set, the Referencer subclass of @babel/eslint-parser.
type referencer struct {
	keyVisitor
	sm                      *ScopeManager
	babel                   bool
	isInnerMethodDefinition bool
}

func newReferencer(sm *ScopeManager) *referencer {
	return &referencer{
		keyVisitor: keyVisitor{keys: sm.options.ChildVisitorKeys},
		sm:         sm,
		babel:      sm.options.Babel,
	}
}

func (r *referencer) currentScope() *Scope {
	return r.sm.currentScope
}

func (r *referencer) close(node ast.Node) {
	for r.currentScope() != nil && node == r.currentScope().Block {
		r.sm.currentScope = r.currentScope().close()
	}
}

func (r *referencer) pushInnerMethodDefinition(isInnerMethodDefinition bool) bool {
	previous := r.isInnerMethodDefinition
	r.isInnerMethodDefinition = isInnerMethodDefinition
	return previous
}

func (r *referencer) popInnerMethodDefinition(isInnerMethodDefinition bool) {
	r.isInnerMethodDefinition = isInnerMethodDefinition
}

func (r *referencer) referencingDefaultValue(pattern ast.Node, assignments []ast.Node, maybeImplicitGlobal *implicitGlobalInfo, init bool) {
	scope := r.currentScope()
	for _, assignment := range assignments {
		scope.referencing(pattern, Write, childNode(assignment, "right"), maybeImplicitGlobal, pattern != childNode(assignment, "left"), init)
	}
}

// visitPattern calls callback for each identifier that pattern declares
// or assigns, then, when processRightHandNodes is true, visits the
// default values, computed keys and member expression objects of the
// pattern.
func (r *referencer) visitPattern(node ast.Node, processRightHandNodes bool, callback func(ast.Node, patternInfo)) {
	if node == nil {
		return
	}
	visitor := newPatternVisitor(r, node, callback)
	visitor.visit(node)
	if processRightHandNodes {
		for _, n := range visitor.rightHandNodes {
			r.visit(n)
		}
	}
}

func (r *referencer) visitChildren(node ast.Node) {
	if node == nil {
		return
	}
	r.eachChild(node, r.visit)
}

func (r *referencer) visitArray(nodes []ast.Node) {
	for _, n := range nodes {
		r.visit(n)
	}
}

func (r *referencer) visit(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.AssignmentExpression:
		r.assignmentExpression(n)
	case *ast.CatchClause:
		r.catchClause(n)
	case *ast.Program:
		r.program(n)
	case *ast.Identifier:
		r.currentScope().referencing(n, 0, nil, nil, false, false)
	case *ast.PrivateIdentifier:
	case *ast.UpdateExpression:
		if isPattern(n.Argument) {
			r.currentScope().referencing(n.Argument, RW, nil, nil, false, false)
		} else {
			r.visitChildren(n)
		}
	case *ast.MemberExpression:
		r.visit(n.Object)
		if n.Computed {
			r.visit(n.Property)
		}
	case *ast.Property:
		r.visitProperty(n)
	case *ast.PropertyDefinition:
		if r.babel {
			r.visitBabelClassProperty(n)
		} else {
			r.propertyDefinition(n)
		}
	case *ast.AccessorProperty:
		if r.babel {
			r.visitBabelClassProperty(n)
		} else {
			r.visitChildren(n)
		}
	case *ast.StaticBlock:
		if r.babel {
			r.visitChildren(n)
		} else {
			r.sm.nestClassStaticBlockScope(n)
			r.visitChildren(n)
			r.close(n)
		}
	case *ast.MethodDefinition:
		r.visitProperty(n)
	case *ast.BreakStatement, *ast.ContinueStatement:
	case *ast.LabeledStatement:
		r.visit(n.Body)
	case *ast.ForStatement:
		// ECMAScript creates an environment per iteration; a static
		// analysis creates one scope for the loop.
		if d, ok := n.Init.(*ast.VariableDeclaration); ok && d.Kind != "var" {
			r.sm.nestForScope(n)
		}
		r.visitChildren(n)
		r.close(n)
	case *ast.ClassExpression, *ast.ClassDeclaration:
		r.visitClass(n)
	case *ast.CallExpression:
		if !r.sm.options.IgnoreEval {
			if id, ok := n.Callee.(*ast.Identifier); ok && id.Name == "eval" {
				// A direct eval creates its own lexical environment, so only
				// its var declarations reach the caller: mark the variable
				// scope.
				r.currentScope().VariableScope.detectEval()
			}
		}
		r.visitChildren(n)
	case *ast.BlockStatement:
		if r.sm.isES6() {
			r.sm.nestBlockScope(n)
		}
		r.visitChildren(n)
		r.close(n)
	case *ast.ThisExpression:
		r.currentScope().VariableScope.detectThis()
	case *ast.WithStatement:
		r.visit(n.Object)
		r.sm.nestWithScope(n)
		r.visit(n.Body)
		r.close(n)
	case *ast.VariableDeclaration:
		r.variableDeclaration(n)
	case *ast.SwitchStatement:
		r.visit(n.Discriminant)
		if r.sm.isES6() {
			r.sm.nestSwitchScope(n)
		}
		r.visitArray(n.Cases)
		r.close(n)
	case *ast.FunctionDeclaration, *ast.FunctionExpression, *ast.ArrowFunctionExpression:
		r.visitFunction(n)
	case *ast.ForOfStatement:
		r.visitForIn(n, n.Left, n.Right, n.Body)
	case *ast.ForInStatement:
		r.visitForIn(n, n.Left, n.Right, n.Body)
	case *ast.ImportDeclaration:
		if !r.sm.isES6() || !r.sm.IsModule() {
			panic(&analysisError{"ImportDeclaration should appear when the mode is ES6 and in the module context."})
		}
		newImporter(n, r).visit(n)
	case *ast.ExportAllDeclaration:
		r.visitExportDeclaration(n, n.Source, nil)
	case *ast.ExportDefaultDeclaration:
		r.visitExportDeclaration(n, nil, n.Declaration)
	case *ast.ExportNamedDeclaration:
		r.visitExportDeclaration(n, n.Source, n.Declaration)
	case *ast.ExportSpecifier:
		r.visit(n.Local)
	case *ast.MetaProperty:
	case *ast.JSXIdentifier:
		if r.babel {
			r.visitChildren(n)
		} else if r.sm.isJSXEnabled() && n.Name != "this" {
			r.currentScope().referencing(n, 0, nil, nil, false, false)
		}
	case *ast.JSXMemberExpression:
		if r.babel {
			r.visitChildren(n)
		} else {
			r.visit(n.Object)
		}
	case *ast.JSXElement:
		if !r.babel && r.sm.isJSXEnabled() {
			r.visit(n.OpeningElement)
			r.visitArray(n.Children)
		} else {
			r.visitChildren(n)
		}
	case *ast.JSXOpeningElement:
		if r.babel {
			r.visitChildren(n)
			return
		}
		if r.sm.isJSXEnabled() {
			isComponent := false
			switch name := n.Name.(type) {
			case *ast.JSXIdentifier:
				first := firstChar(name.Name)
				isComponent = strings.ToUpper(first) == first
			case *ast.JSXMemberExpression:
				isComponent = true
			}
			if isComponent {
				r.visit(n.Name)
			}
		}
		r.visitArray(n.Attributes)
	case *ast.JSXAttribute:
		if r.babel {
			r.visitChildren(n)
		} else if n.Value != nil {
			r.visit(n.Value)
		}
	case *ast.JSXExpressionContainer:
		if r.babel {
			r.visitChildren(n)
		} else {
			r.visit(n.Expression)
		}
	case *ast.JSXNamespacedName:
		if r.babel {
			r.visitChildren(n)
		} else {
			r.visit(n.Namespace)
			r.visit(n.Name)
		}
	default:
		r.visitChildren(node)
	}
}

// firstChar returns the first UTF-16 code unit of s as a string, as
// name[0] does in JavaScript, for the upper case test of JSX names.
func firstChar(s string) string {
	for _, c := range s {
		return string(c)
	}
	return ""
}

func (r *referencer) visitFunction(node ast.Node) {
	id, params, body := functionParts(node)
	// A FunctionDeclaration's name is defined in the enclosing scope, not
	// in its variable scope: in ES6 function declarations are block
	// scoped.
	if node.Type() == "FunctionDeclaration" {
		r.currentScope().define(id, newDefinition(DefFunctionName, id, node, nil, -1, ""))
	}
	if node.Type() == "FunctionExpression" && id != nil {
		r.sm.nestFunctionExpressionNameScope(node)
	}
	r.sm.nestFunctionScope(node, r.isInnerMethodDefinition)
	for i, param := range params {
		index := i
		r.visitPattern(param, true, func(pattern ast.Node, info patternInfo) {
			r.currentScope().define(pattern, newParameterDefinition(pattern, node, index, info.rest))
			r.referencingDefaultValue(pattern, info.assignments, nil, true)
		})
	}
	// TypeScript has function-like nodes without a body.
	if body != nil {
		// A function body does not create a block scope.
		if body.Type() == "BlockStatement" {
			r.visitChildren(body)
		} else {
			r.visit(body)
		}
	}
	r.close(node)
}

func (r *referencer) visitClass(node ast.Node) {
	id := childNode(node, "id")
	superClass := childNode(node, "superClass")
	if r.babel {
		r.visitArray(childNodes(node, "decorators"))
	}
	if node.Type() == "ClassDeclaration" {
		r.currentScope().define(id, newDefinition(DefClassName, id, node, nil, -1, ""))
	}
	if r.babel {
		// eslint-scope 5.1.1 visits the superclass in the enclosing scope.
		r.visit(superClass)
	}
	r.sm.nestClassScope(node)
	if id != nil {
		r.currentScope().define(id, newDefinition(DefClassName, id, node, nil, -1, ""))
	}
	if !r.babel {
		r.visit(superClass)
	}
	r.visit(childNode(node, "body"))
	r.close(node)
}

func (r *referencer) visitProperty(node ast.Node) {
	if r.babel {
		r.visitArray(childNodes(node, "decorators"))
	}
	var computed bool
	var key, value ast.Node
	switch n := node.(type) {
	case *ast.Property:
		computed, key, value = n.Computed, n.Key, n.Value
	case *ast.MethodDefinition:
		computed, key, value = n.Computed, n.Key, n.Value
	}
	if computed {
		r.visit(key)
	}
	isMethodDefinition := node.Type() == "MethodDefinition"
	var previous bool
	if isMethodDefinition {
		previous = r.pushInnerMethodDefinition(true)
	}
	r.visit(value)
	if isMethodDefinition {
		r.popInnerMethodDefinition(previous)
	}
}

func (r *referencer) propertyDefinition(n *ast.PropertyDefinition) {
	if n.Computed {
		r.visit(n.Key)
	}
	if n.Value != nil {
		r.sm.nestClassFieldInitializerScope(n.Value)
		r.visit(n.Value)
		r.close(n.Value)
	}
}

// visitBabelClassProperty ports _visitClassProperty of
// @babel/eslint-parser.
func (r *referencer) visitBabelClassProperty(node ast.Node) {
	var computed bool
	var key, value ast.Node
	switch n := node.(type) {
	case *ast.PropertyDefinition:
		computed, key, value = n.Computed, n.Key, n.Value
	case *ast.AccessorProperty:
		computed, key, value = n.Computed, n.Key, n.Value
	}
	r.visitArray(childNodes(node, "decorators"))
	if computed {
		r.visit(key)
	}
	if value != nil {
		r.sm.nestClassFieldInitializerScope(value)
		r.visit(value)
		r.close(value)
	}
}

func (r *referencer) visitForIn(node, left, right, body ast.Node) {
	decl, isDecl := left.(*ast.VariableDeclaration)
	if isDecl && decl.Kind != "var" {
		r.sm.nestForScope(node)
	}
	if isDecl {
		r.visit(left)
		var id ast.Node
		if len(decl.Declarations) > 0 {
			id = childNode(decl.Declarations[0], "id")
		}
		r.visitPattern(id, false, func(pattern ast.Node, _ patternInfo) {
			r.currentScope().referencing(pattern, Write, right, nil, true, true)
		})
	} else {
		r.visitPattern(left, true, func(pattern ast.Node, info patternInfo) {
			var maybeImplicitGlobal *implicitGlobalInfo
			if !r.currentScope().IsStrict {
				maybeImplicitGlobal = &implicitGlobalInfo{pattern: pattern, node: node}
			}
			r.referencingDefaultValue(pattern, info.assignments, maybeImplicitGlobal, false)
			r.currentScope().referencing(pattern, Write, right, maybeImplicitGlobal, true, false)
		})
	}
	r.visit(right)
	r.visit(body)
	r.close(node)
}

func (r *referencer) visitVariableDeclaration(variableTargetScope *Scope, typ string, node *ast.VariableDeclaration, index int) {
	decl := node.Declarations[index]
	init := childNode(decl, "init")
	r.visitPattern(childNode(decl, "id"), true, func(pattern ast.Node, info patternInfo) {
		variableTargetScope.define(pattern, newDefinition(typ, pattern, decl, node, index, node.Kind))
		r.referencingDefaultValue(pattern, info.assignments, nil, true)
		if init != nil {
			r.currentScope().referencing(pattern, Write, init, nil, !info.topLevel, true)
		}
	})
}

func (r *referencer) assignmentExpression(node *ast.AssignmentExpression) {
	if isPattern(node.Left) {
		if node.Operator == "=" {
			r.visitPattern(node.Left, true, func(pattern ast.Node, info patternInfo) {
				var maybeImplicitGlobal *implicitGlobalInfo
				if !r.currentScope().IsStrict {
					maybeImplicitGlobal = &implicitGlobalInfo{pattern: pattern, node: node}
				}
				r.referencingDefaultValue(pattern, info.assignments, maybeImplicitGlobal, false)
				r.currentScope().referencing(pattern, Write, node.Right, maybeImplicitGlobal, !info.topLevel, false)
			})
		} else {
			r.currentScope().referencing(node.Left, RW, node.Right, nil, false, false)
		}
	} else {
		r.visit(node.Left)
	}
	r.visit(node.Right)
}

func (r *referencer) catchClause(node *ast.CatchClause) {
	r.sm.nestCatchScope(node)
	r.visitPattern(node.Param, true, func(pattern ast.Node, info patternInfo) {
		name := pattern
		if r.babel {
			// eslint-scope 5.1.1 names the whole parameter pattern.
			name = node.Param
		}
		r.currentScope().define(pattern, newDefinition(DefCatchClause, name, node, nil, -1, ""))
		r.referencingDefaultValue(pattern, info.assignments, nil, true)
	})
	r.visit(node.Body)
	r.close(node)
}

func (r *referencer) program(node *ast.Program) {
	r.sm.nestGlobalScope(node)
	if r.sm.IsGlobalReturn() {
		// The global scope is not strict with a Node.js function scope.
		r.currentScope().IsStrict = false
		r.sm.nestFunctionScope(node, false)
	}
	if r.sm.isES6() && r.sm.IsModule() {
		r.sm.nestModuleScope(node)
	}
	if r.sm.IsStrictModeSupported() && r.sm.IsImpliedStrict() {
		r.currentScope().IsStrict = true
	}
	r.visitChildren(node)
	r.close(node)
}

func (r *referencer) variableDeclaration(node *ast.VariableDeclaration) {
	variableTargetScope := r.currentScope()
	if node.Kind == "var" {
		variableTargetScope = r.currentScope().VariableScope
	}
	for i, decl := range node.Declarations {
		r.visitVariableDeclaration(variableTargetScope, DefVariable, node, i)
		if init := childNode(decl, "init"); init != nil {
			r.visit(init)
		}
	}
}

func (r *referencer) visitExportDeclaration(node, source, declaration ast.Node) {
	if source != nil {
		return
	}
	if declaration != nil {
		r.visit(declaration)
		return
	}
	r.visitChildren(node)
}

// importer ports eslint-scope's Importer, which defines the bindings of an
// ImportDeclaration.
type importer struct {
	keyVisitor
	declaration *ast.ImportDeclaration
	referencer  *referencer
}

func newImporter(declaration *ast.ImportDeclaration, r *referencer) *importer {
	return &importer{keyVisitor: r.keyVisitor, declaration: declaration, referencer: r}
}

func (im *importer) visitImport(id, specifier ast.Node) {
	im.referencer.visitPattern(id, false, func(pattern ast.Node, _ patternInfo) {
		im.referencer.currentScope().define(pattern, newDefinition(DefImportBinding, pattern, specifier, im.declaration, -1, ""))
	})
}

func (im *importer) visit(node ast.Node) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.ImportNamespaceSpecifier:
		if n.Local != nil {
			im.visitImport(n.Local, n)
		}
	case *ast.ImportDefaultSpecifier:
		im.visitImport(n.Local, n)
	case *ast.ImportSpecifier:
		im.visitImport(n.Local, n)
	default:
		im.eachChild(node, im.visit)
	}
}

// functionParts returns the id, parameters and body of a function node.
func functionParts(node ast.Node) (id ast.Node, params []ast.Node, body ast.Node) {
	switch n := node.(type) {
	case *ast.FunctionDeclaration:
		return n.ID, n.Params, n.Body
	case *ast.FunctionExpression:
		return n.ID, n.Params, n.Body
	case *ast.ArrowFunctionExpression:
		return n.ID, n.Params, n.Body
	case *ast.TSDeclareFunction:
		return n.ID, n.Params, n.Body
	case *ast.TSEmptyBodyFunctionExpression:
		return n.ID, n.Params, n.Body
	}
	return childNode(node, "id"), childNodes(node, "params"), childNode(node, "body")
}

// childNode returns the node in property key of node, or nil.
func childNode(node ast.Node, key string) ast.Node {
	if node == nil {
		return nil
	}
	v, ok := node.Prop(key)
	if !ok || v == nil {
		return nil
	}
	n, _ := v.(ast.Node)
	return n
}

// childNodes returns the nodes in the array property key of node.
func childNodes(node ast.Node, key string) []ast.Node {
	if node == nil {
		return nil
	}
	v, ok := node.Prop(key)
	if !ok || v == nil {
		return nil
	}
	ns, _ := v.([]ast.Node)
	return ns
}

func propString(node ast.Node, key string) (string, bool) {
	v, ok := node.Prop(key)
	if !ok {
		return "", false
	}
	s, ok := v.(string)
	return s, ok
}

func declarationKind(node ast.Node) string {
	if d, ok := node.(*ast.VariableDeclaration); ok {
		return d.Kind
	}
	s, _ := propString(node, "kind")
	return s
}

func identifierName(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.Name
	case *ast.JSXIdentifier:
		return n.Name
	}
	s, _ := propString(node, "name")
	return s
}
