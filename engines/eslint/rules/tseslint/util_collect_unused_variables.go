package tseslint

import (
	"reflect"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// unusedVariables is the result of collectVariables: the variables of
// the file, except TypeScript lib globals, split into unused and used, in
// the order the scopes and their variables are visited.
type unusedVariables struct {
	unused []*scope.Variable
	used   []*scope.Variable
}

// collectVariables ports collectVariables of
// dist/util/collectUnusedVariables.js: it marks variables that are used
// by their declaration's form (setter parameters, parameters of function
// types, enum members and others) with EslintUsed, then sorts the
// variables into used and unused ones.
func collectVariables(sc *linter.SourceCode) unusedVariables {
	sm := sc.ScopeManager()
	v := &unusedVarsVisitor{sm: sm}
	v.visit(sc.AST)
	var result unusedVariables
	v.collect(v.getScope(sc.AST), &result)
	return result
}

// unusedVarsVisitor ports UnusedVarsVisitor, a scope-manager Visitor with
// visitChildrenEvenIfSelectorExists: every node's children are visited
// after its handler.
type unusedVarsVisitor struct {
	sm *scope.ScopeManager
}

func (v *unusedVarsVisitor) visit(node ast.Node) {
	if node == nil || reflect.ValueOf(node).IsNil() {
		return
	}
	switch n := node.(type) {
	case *ast.ClassDeclaration, *ast.ClassExpression:
		v.visitClass(n)
	case *ast.ForInStatement:
		v.visitForInForOf(n.Left, n.Body)
	case *ast.ForOfStatement:
		v.visitForInForOf(n.Left, n.Body)
	case *ast.FunctionDeclaration, *ast.FunctionExpression:
		v.visitFunction(n)
	case *ast.MethodDefinition:
		if n.Kind == "set" {
			v.visitParams(n.Value)
		}
	case *ast.Property:
		if n.Kind == "set" {
			v.visitParams(n.Value)
		}
	case *ast.TSCallSignatureDeclaration, *ast.TSConstructorType, *ast.TSConstructSignatureDeclaration, *ast.TSDeclareFunction, *ast.TSEmptyBodyFunctionExpression, *ast.TSFunctionType, *ast.TSMethodSignature:
		v.visitParams(n)
	case *ast.Identifier:
		s := v.getScope(n)
		if s.Type == scope.TypeFunction && n.Name == "this" {
			if params, ok := s.Block.Prop("params"); ok {
				for _, p := range params.([]ast.Node) {
					if p == ast.Node(n) {
						v.markIdentifier(n)
						break
					}
				}
			}
		}
	case *ast.TSEnumDeclaration:
		for _, variable := range v.getScope(n).Variables {
			variable.EslintUsed = true
		}
	case *ast.TSMappedType:
		if key, ok := n.Key.(*ast.Identifier); ok {
			v.markIdentifier(key)
		}
	case *ast.TSModuleDeclaration:
		if n.Kind == "global" {
			v.markName("global", n.Parent)
		}
	case *ast.TSParameterProperty:
		switch p := n.Parameter.(type) {
		case *ast.AssignmentPattern:
			if id, ok := p.Left.(*ast.Identifier); ok {
				v.markIdentifier(id)
			}
		case *ast.Identifier:
			v.markIdentifier(p)
		}
	}
	node.EachChild(v.visit)
}

// visitParams marks every identifier in the parameters of a function
// node as used. Upstream's PatternVisitor inherits
// visitChildrenEvenIfSelectorExists here, so it calls back for every
// identifier below a parameter, including those of type annotations,
// default values and decorators.
func (v *unusedVarsVisitor) visitParams(fn ast.Node) {
	if fn == nil {
		return
	}
	params, _ := fn.Prop("params")
	list, _ := params.([]ast.Node)
	for _, param := range list {
		visitPattern(param, true, func(id *ast.Identifier) { v.markIdentifier(id) })
	}
}

func (v *unusedVarsVisitor) visitClass(node ast.Node) {
	s := v.getScope(node)
	blockID, _ := s.Block.Prop("id")
	for _, variable := range s.Variables {
		if len(variable.Identifiers) > 0 && blockID != nil && variable.Identifiers[0] == blockID.(ast.Node) {
			variable.EslintUsed = true
			return
		}
	}
}

func (v *unusedVarsVisitor) visitForInForOf(left, body ast.Node) {
	var variable *scope.Variable
	var id *ast.Identifier
	switch l := left.(type) {
	case *ast.VariableDeclaration:
		declared := v.sm.GetDeclaredVariables(l)
		if len(declared) == 0 {
			return
		}
		variable = declared[0]
	case *ast.Identifier:
		id = l
	default:
		return
	}
	if block, ok := body.(*ast.BlockStatement); ok {
		if len(block.Body) != 1 {
			return
		}
		body = block.Body[0]
	}
	if body.Type() != "ReturnStatement" {
		return
	}
	if variable != nil {
		variable.EslintUsed = true
		return
	}
	v.markIdentifier(id)
}

func (v *unusedVarsVisitor) visitFunction(node ast.Node) {
	s := v.getScope(node)
	if variable := s.Set["arguments"]; variable != nil && len(variable.Defs) == 0 {
		variable.EslintUsed = true
	}
}

// getScope returns the scope of a node: the innermost scope that the node
// or its nearest ancestor creates, or for the Program the outermost one.
func (v *unusedVarsVisitor) getScope(current ast.Node) *scope.Scope {
	inner := current.Type() != "Program"
	for node := current; node != nil; node = node.GetParent() {
		if s := v.sm.Acquire(node, inner); s != nil {
			if s.Type == scope.TypeFunctionExpressionName {
				return s.ChildScopes[0]
			}
			return s
		}
	}
	return v.sm.Scopes[0]
}

func (v *unusedVarsVisitor) markIdentifier(id *ast.Identifier) {
	v.markName(id.Name, id)
}

func (v *unusedVarsVisitor) markName(name string, node ast.Node) {
	for s := v.getScope(node); s != nil; s = s.Upper {
		for _, variable := range s.Variables {
			if variable.Name == name {
				variable.EslintUsed = true
				return
			}
		}
	}
}

func (v *unusedVarsVisitor) collect(s *scope.Scope, result *unusedVariables) {
	if !s.FunctionExpressionScope {
		for _, variable := range s.Variables {
			if isImplicitLibVariable(variable) {
				continue
			}
			if variable.EslintUsed || isExported(variable) || isMergeableExported(variable) || isUsedVariable(variable) {
				result.used = append(result.used, variable)
			} else {
				result.unused = append(result.unused, variable)
			}
		}
	}
	for _, child := range s.ChildScopes {
		v.collect(child, result)
	}
}

// isImplicitLibVariable reports whether a variable is an
// ImplicitLibVariable of the TypeScript scope manager (a global of a
// TypeScript lib): a variable without definitions that is a type or a
// value. The scope manager's other variables have definitions, and the
// globals ESLint adds are neither types nor values.
func isImplicitLibVariable(variable *scope.Variable) bool {
	return len(variable.Defs) == 0 && (variable.IsTypeVariable() || variable.IsValueVariable())
}

func isInside(inner, outer ast.Node) bool {
	i, o := inner.GetRange(), outer.GetRange()
	return i[0] >= o[0] && i[1] <= o[1]
}

func isSelfReference(ref *scope.Reference, nodes map[ast.Node]bool) bool {
	for s := ref.From; s != nil; s = s.Upper {
		if nodes[s.Block] {
			return true
		}
	}
	return false
}

func parentType(node ast.Node) string {
	if node == nil || node.GetParent() == nil {
		return ""
	}
	return node.GetParent().Type()
}

func isMergeableExported(variable *scope.Variable) bool {
	for _, def := range variable.Defs {
		if def.Type == scope.DefParameter {
			continue
		}
		switch def.Node.Type() {
		case "ClassDeclaration", "FunctionDeclaration", "TSInterfaceDeclaration", "TSModuleDeclaration", "TSTypeAliasDeclaration":
			if parentType(def.Node) == "ExportNamedDeclaration" {
				return !isMergedTypeDeclaration(variable, def.Node)
			}
		}
		if parentType(def.Node) == "ExportDefaultDeclaration" {
			return !isMergedTypeDeclaration(variable, def.Node)
		}
	}
	return false
}

func isExported(variable *scope.Variable) bool {
	for _, def := range variable.Defs {
		node := def.Node
		if node.Type() == "VariableDeclarator" {
			node = node.GetParent()
		} else if def.Type == scope.DefParameter {
			continue
		}
		if !isMergedTypeDeclaration(variable, node) && strings.HasPrefix(parentType(node), "Export") {
			return true
		}
	}
	return false
}

// isMergedTypeValueVariable reports whether a variable has both a type
// declaration and a value declaration (type T = ...; const T = ...).
func isMergedTypeValueVariable(variable *scope.Variable) bool {
	return variable.IsTypeVariable() && variable.IsValueVariable()
}

// isMergedTypeDeclaration reports whether an exported type alias or
// interface shares its name with a value, so that exporting the type does
// not export the value.
func isMergedTypeDeclaration(variable *scope.Variable, node ast.Node) bool {
	switch node.Type() {
	case "TSTypeAliasDeclaration", "TSInterfaceDeclaration":
		return isMergedTypeValueVariable(variable)
	}
	return false
}

// isTypeOnlyReference reports whether a reference uses the variable only
// as a type: in a type query or type predicate, or a type reference to a
// variable that also has a value declaration.
func isTypeOnlyReference(variable *scope.Variable, ref *scope.Reference) bool {
	if referenceContainsTypeQuery(ref.Identifier) || referenceContainsTypePredicate(ref.Identifier) {
		return true
	}
	for _, def := range variable.Defs {
		if def.Type == scope.DefVariable {
			return !ref.IsValueReference
		}
	}
	return false
}

// isTypeImport ports isTypeImport: an import binding of `import type` or
// of an `import { type X }` specifier.
func isTypeImport(def *scope.Definition) bool {
	if def == nil || def.Type != scope.DefImportBinding {
		return false
	}
	if def.Parent != nil {
		if kind, _ := def.Parent.Prop("importKind"); kind == "type" {
			return true
		}
	}
	if spec, ok := def.Node.(*ast.ImportSpecifier); ok && spec.ImportKind == "type" {
		return true
	}
	return false
}

// referenceContainsTypeQuery reports whether an identifier is part of a
// `typeof` type query.
func referenceContainsTypeQuery(node ast.Node) bool {
	switch node.Type() {
	case "TSTypeQuery":
		return true
	case "TSQualifiedName", "Identifier":
		return node.GetParent() != nil && referenceContainsTypeQuery(node.GetParent())
	}
	return false
}

// referenceContainsTypePredicate reports whether an identifier is part of
// a type predicate (`arg is string`).
func referenceContainsTypePredicate(node ast.Node) bool {
	switch node.Type() {
	case "TSTypePredicate":
		return true
	case "TSQualifiedName", "Identifier":
		return node.GetParent() != nil && referenceContainsTypePredicate(node.GetParent())
	}
	return false
}

func isUnusedExpression(node ast.Node) bool {
	parent := node.GetParent()
	switch p := parent.(type) {
	case *ast.ExpressionStatement:
		return true
	case *ast.SequenceExpression:
		if p.Expressions[len(p.Expressions)-1] != node {
			return true
		}
		return isUnusedExpression(parent)
	}
	return false
}

func isInLoop(node ast.Node) bool {
	for current := node; current != nil; current = current.GetParent() {
		if tsutil.IsFunction(current) {
			break
		}
		if tsutil.IsLoop(current) {
			return true
		}
	}
	return false
}

func getRhsNode(ref *scope.Reference, prevRhsNode ast.Node) ast.Node {
	id := ref.Identifier
	parent := id.GetParent()
	refScope := ref.From.VariableScope
	varScope := ref.Resolved.Scope.VariableScope
	canBeUsedLater := refScope != varScope || isInLoop(id)
	if prevRhsNode != nil && isInside(id, prevRhsNode) {
		return prevRhsNode
	}
	if a, ok := parent.(*ast.AssignmentExpression); ok && isUnusedExpression(parent) && id == a.Left && !canBeUsedLater {
		return a.Right
	}
	return nil
}

func isStorableFunction(funcNode, rhsNode ast.Node) bool {
	node := funcNode
	parent := funcNode.GetParent()
	for parent != nil && isInside(parent, rhsNode) {
		switch p := parent.(type) {
		case *ast.SequenceExpression:
			if p.Expressions[len(p.Expressions)-1] != node {
				return false
			}
		case *ast.CallExpression:
			return p.Callee != node
		case *ast.NewExpression:
			return p.Callee != node
		case *ast.AssignmentExpression, *ast.TaggedTemplateExpression, *ast.YieldExpression:
			return true
		default:
			t := parent.Type()
			if strings.HasSuffix(t, "Statement") || strings.HasSuffix(t, "Declaration") {
				return true
			}
		}
		node = parent
		parent = parent.GetParent()
	}
	return false
}

func isInsideOfStorableFunction(id, rhsNode ast.Node) bool {
	var funcNode ast.Node
	for current := id; current != nil; current = current.GetParent() {
		if tsutil.IsFunction(current) {
			funcNode = current
			break
		}
	}
	return funcNode != nil && isInside(funcNode, rhsNode) && isStorableFunction(funcNode, rhsNode)
}

func isReadForItself(ref *scope.Reference, rhsNode ast.Node) bool {
	id := ref.Identifier
	parent := id.GetParent()
	if !ref.IsRead() {
		return false
	}
	switch p := parent.(type) {
	case *ast.AssignmentExpression:
		if p.Operator != "??=" && p.Operator != "&&=" && p.Operator != "||=" && isUnusedExpression(parent) && p.Left == id {
			return true
		}
	case *ast.UpdateExpression:
		if isUnusedExpression(parent) {
			return true
		}
	}
	return rhsNode != nil && isInside(id, rhsNode) && !isInsideOfStorableFunction(id, rhsNode)
}

func isUsedVariable(variable *scope.Variable) bool {
	functionNodes := map[ast.Node]bool{}
	typeDeclNodes := []ast.Node{}
	moduleDeclNodes := map[ast.Node]bool{}
	enumDeclNodes := map[ast.Node]bool{}
	for _, def := range variable.Defs {
		if def.Type == scope.DefFunctionName {
			functionNodes[def.Node] = true
		}
		if def.Type == scope.DefVariable {
			if d, ok := def.Node.(*ast.VariableDeclarator); ok && d.Init != nil {
				switch d.Init.Type() {
				case "FunctionExpression", "ArrowFunctionExpression":
					functionNodes[d.Init] = true
				}
			}
		}
		switch def.Node.Type() {
		case "TSInterfaceDeclaration", "TSTypeAliasDeclaration":
			typeDeclNodes = append(typeDeclNodes, def.Node)
		case "TSModuleDeclaration":
			moduleDeclNodes[def.Node] = true
		case "TSEnumDeclaration":
			enumDeclNodes[def.Node] = true
		}
	}
	isImportedAsType := true
	for _, def := range variable.Defs {
		if !isTypeImport(def) {
			isImportedAsType = false
			break
		}
	}
	insideOneOf := func(ref *scope.Reference, nodes []ast.Node) bool {
		for _, node := range nodes {
			if isInside(ref.Identifier, node) {
				return true
			}
		}
		return false
	}
	var rhsNode ast.Node
	for _, ref := range variable.References {
		forItself := isReadForItself(ref, rhsNode)
		rhsNode = getRhsNode(ref, rhsNode)
		if ref.IsRead() &&
			!forItself &&
			!(!isImportedAsType && isTypeOnlyReference(variable, ref)) &&
			!(len(functionNodes) > 0 && isSelfReference(ref, functionNodes)) &&
			!(len(typeDeclNodes) > 0 && insideOneOf(ref, typeDeclNodes)) &&
			!(len(moduleDeclNodes) > 0 && isSelfReference(ref, moduleDeclNodes)) &&
			!(len(enumDeclNodes) > 0 && isSelfReference(ref, enumDeclNodes)) {
			return true
		}
	}
	return false
}

// visitPattern ports the scope manager's PatternVisitor: it calls
// callback for the identifiers that a pattern declares. With all set
// (visitChildrenEvenIfSelectorExists), it visits the children of every
// node after its handler, so it calls back for every identifier below
// the pattern.
func visitPattern(root ast.Node, all bool, callback func(*ast.Identifier)) {
	var visit func(node ast.Node)
	visit = func(node ast.Node) {
		if node == nil || reflect.ValueOf(node).IsNil() {
			return
		}
		handled := true
		switch n := node.(type) {
		case *ast.ArrayExpression:
			for _, e := range n.Elements {
				visit(e)
			}
		case *ast.ArrayPattern:
			for _, e := range n.Elements {
				visit(e)
			}
		case *ast.AssignmentExpression:
			visit(n.Left)
		case *ast.AssignmentPattern:
			visit(n.Left)
		case *ast.CallExpression:
			visit(n.Callee)
		case *ast.Decorator, *ast.MemberExpression, *ast.TSTypeAnnotation:
		case *ast.Identifier:
			callback(n)
		case *ast.Property:
			visit(n.Value)
		case *ast.RestElement:
			visit(n.Argument)
		case *ast.SpreadElement:
			visit(n.Argument)
		default:
			handled = false
		}
		if handled && !all {
			return
		}
		node.EachChild(visit)
	}
	visit(root)
}
