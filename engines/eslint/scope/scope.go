package scope

import (
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Scope types.
const (
	TypeGlobal                 = "global"
	TypeModule                 = "module"
	TypeFunction               = "function"
	TypeFunctionExpressionName = "function-expression-name"
	TypeBlock                  = "block"
	TypeSwitch                 = "switch"
	TypeCatch                  = "catch"
	TypeWith                   = "with"
	TypeFor                    = "for"
	TypeClass                  = "class"
	TypeClassFieldInitializer  = "class-field-initializer"
	TypeClassStaticBlock       = "class-static-block"
	// Scope types of the TypeScript scope manager.
	TypeConditionalType = "conditionalType"
	TypeFunctionType    = "functionType"
	TypeMappedType      = "mappedType"
	TypeTSEnum          = "tsEnum"
	TypeTSModule        = "tsModule"
	TypeType            = "type"
)

// scopeClass is the eslint-scope class that created a scope. It selects
// the methods that the subclasses override: GlobalScope, FunctionScope and
// WithScope. @babel/eslint-parser creates the scope of a class field
// initializer with the base class and the type "function", so the type
// alone does not select the methods.
type scopeClass int

const (
	classBase scopeClass = iota
	classGlobal
	classFunction
	classWith
)

// ImplicitGlobals holds the variables that assignments to undeclared names
// create in non-strict code (the implicit property of eslint-scope's
// GlobalScope).
type ImplicitGlobals struct {
	Set       map[string]*Variable
	Variables []*Variable
	// Left holds the references that the global scope did not resolve.
	Left []*Reference
}

// Scope is a scope (eslint-scope's Scope and its subclasses).
type Scope struct {
	// Type is one of the Type* constants.
	Type string
	// Set maps names to the variables of Variables.
	Set map[string]*Variable
	// Taints holds the names of tainted variables.
	Taints map[string]bool
	// Dynamic is true for the global scope, with scopes and scopes that
	// contain a direct call to eval.
	Dynamic bool
	// Block is the node that creates the scope.
	Block ast.Node
	// Through holds the references that this scope did not resolve.
	Through []*Reference
	// Variables holds the variables declared in the scope, in order of
	// declaration.
	Variables []*Variable
	// References holds the references that occur directly in the scope.
	References []*Reference
	// VariableScope is the nearest function, global, module, class field
	// initializer or class static block scope; var declarations go there.
	VariableScope *Scope
	// FunctionExpressionScope is true for the scope that holds the name of
	// a named function expression.
	FunctionExpressionScope bool
	// DirectCallToEvalScope is true when the scope contains a direct call
	// to eval.
	DirectCallToEvalScope bool
	// ThisFound is true when this occurs in the scope.
	ThisFound bool
	Upper     *Scope
	IsStrict  bool
	// ChildScopes holds the scopes nested directly in this one.
	ChildScopes []*Scope
	// Implicit is set on the global scope.
	Implicit *ImplicitGlobals

	class   scopeClass
	left    []*Reference
	closed  bool
	manager *ScopeManager
}

func newScope(sm *ScopeManager, typ string, upper *Scope, block ast.Node, isMethodDefinition bool, class scopeClass) *Scope {
	s := &Scope{
		Type:    typ,
		Set:     map[string]*Variable{},
		Taints:  map[string]bool{},
		Dynamic: typ == TypeGlobal || typ == TypeWith,
		Block:   block,
		Upper:   upper,
		class:   class,
		manager: sm,
	}
	if sm.isVariableScopeType(typ) {
		s.VariableScope = s
	} else {
		s.VariableScope = upper.VariableScope
	}
	if sm.ts {
		s.IsStrict = tsIsStrictScope(s, block, isMethodDefinition)
	} else if sm.options.Babel {
		s.IsStrict = isStrictScope(s, block, isMethodDefinition, sm.options.Directive, true)
	} else if sm.IsStrictModeSupported() {
		s.IsStrict = isStrictScope(s, block, isMethodDefinition, false, false)
	}
	if upper != nil {
		upper.ChildScopes = append(upper.ChildScopes, s)
	}
	sm.registerScope(s)
	return s
}

// isStrictScope ports isStrictScope of eslint-scope 8.4.0 and, when
// legacy is true, of eslint-scope 5.1.1, which looks for leading string
// literal statements instead of the directive property.
func isStrictScope(s *Scope, block ast.Node, isMethodDefinition, useDirective, legacy bool) bool {
	if s.Upper != nil && s.Upper.IsStrict {
		return true
	}
	if isMethodDefinition {
		return true
	}
	if s.Type == TypeClass || s.Type == TypeModule {
		return true
	}
	if s.Type == TypeBlock || s.Type == TypeSwitch {
		return false
	}
	var body []ast.Node
	switch s.Type {
	case TypeFunction:
		if a, ok := block.(*ast.ArrowFunctionExpression); ok && (a.Body == nil || a.Body.Type() != "BlockStatement") {
			return false
		}
		if p, ok := block.(*ast.Program); ok {
			body = p.Body
		} else {
			b := childNode(block, "body")
			if b == nil {
				return false
			}
			body = childNodes(b, "body")
		}
	case TypeGlobal:
		body = block.(*ast.Program).Body
	default:
		return false
	}
	if !legacy {
		for _, stmt := range body {
			es, ok := stmt.(*ast.ExpressionStatement)
			if !ok || es.Directive == nil {
				break
			}
			if *es.Directive == "use strict" {
				return true
			}
		}
		return false
	}
	if useDirective {
		for _, stmt := range body {
			if stmt.Type() != "DirectiveStatement" {
				break
			}
			if raw, _ := propString(stmt, "raw"); raw == `"use strict"` || raw == `'use strict'` {
				return true
			}
		}
		return false
	}
	for _, stmt := range body {
		es, ok := stmt.(*ast.ExpressionStatement)
		if !ok {
			break
		}
		lit, ok := es.Expression.(*ast.Literal)
		if !ok {
			break
		}
		value, ok := lit.Value.(string)
		if !ok {
			break
		}
		if lit.Raw != "" {
			if lit.Raw == `"use strict"` || lit.Raw == `'use strict'` {
				return true
			}
		} else if value == "use strict" {
			return true
		}
	}
	return false
}

func shouldBeStatically(def *Definition) bool {
	return def.Type == DefClassName || (def.Type == DefVariable && def.Parent != nil && declarationKind(def.Parent) != "var")
}

func (s *Scope) shouldStaticallyClose() bool {
	return !s.Dynamic || s.manager.options.Optimistic
}

func (s *Scope) shouldStaticallyCloseForGlobal(ref *Reference) bool {
	name := ref.Name()
	variable, ok := s.Set[name]
	if !ok {
		return false
	}
	defs := variable.Defs
	if len(defs) == 0 {
		return false
	}
	for _, d := range defs {
		if !shouldBeStatically(d) {
			return false
		}
	}
	return true
}

func (s *Scope) staticCloseRef(ref *Reference) {
	if !s.resolve(ref) {
		s.delegateToUpperScope(ref)
	}
}

func (s *Scope) dynamicCloseRef(ref *Reference) {
	for current := s; current != nil; current = current.Upper {
		current.Through = append(current.Through, ref)
	}
}

func (s *Scope) globalCloseRef(ref *Reference) {
	if s.shouldStaticallyCloseForGlobal(ref) {
		s.staticCloseRef(ref)
	} else {
		s.dynamicCloseRef(ref)
	}
}

func (s *Scope) close() *Scope {
	if s.manager.ts {
		return s.tsClose()
	}
	switch s.class {
	case classGlobal:
		var implicit []*implicitGlobalInfo
		for _, ref := range s.left {
			if ref.maybeImplicitGlobal != nil {
				if _, ok := s.Set[ref.Name()]; !ok {
					implicit = append(implicit, ref.maybeImplicitGlobal)
				}
			}
		}
		for _, info := range implicit {
			s.defineImplicit(info.pattern, newDefinition(DefImplicitGlobalVariable, info.pattern, info.node, nil, -1, ""))
		}
		s.Implicit.Left = s.left
	case classWith:
		if !s.shouldStaticallyClose() {
			for _, ref := range s.left {
				ref.Tainted = true
				s.delegateToUpperScope(ref)
			}
			s.left = nil
			s.closed = true
			return s.Upper
		}
	}
	var closeRef func(*Reference)
	if s.shouldStaticallyClose() {
		closeRef = s.staticCloseRef
	} else if s.Type != TypeGlobal {
		closeRef = s.dynamicCloseRef
	} else {
		closeRef = s.globalCloseRef
	}
	// Resolving a reference never adds to s.left, so the slice is stable.
	for _, ref := range s.left {
		closeRef(ref)
	}
	s.left = nil
	s.closed = true
	return s.Upper
}

func (s *Scope) isValidResolution(ref *Reference, variable *Variable) bool {
	if s.class != classFunction {
		return true
	}
	// With nodejsScope the block of the function scope is the Program.
	if s.Block.Type() == "Program" {
		return true
	}
	body := childNode(s.Block, "body")
	if body == nil {
		return true
	}
	bodyStart := body.GetRange()[0]
	if variable.Scope != s || ref.Identifier.GetRange()[0] >= bodyStart {
		return true
	}
	for _, d := range variable.Defs {
		if d.Name.GetRange()[0] < bodyStart {
			return true
		}
	}
	return false
}

func (s *Scope) resolve(ref *Reference) bool {
	name := ref.Name()
	variable, ok := s.Set[name]
	if !ok {
		return false
	}
	if !s.isValidResolution(ref, variable) {
		return false
	}
	if s.manager.ts {
		isValidTypeReference := ref.IsTypeReference && variable.IsTypeVariable()
		isValidValueReference := ref.IsValueReference && variable.IsValueVariable()
		if !isValidTypeReference && !isValidValueReference {
			return false
		}
		variable.References = append(variable.References, ref)
		ref.Resolved = variable
		return true
	}
	variable.References = append(variable.References, ref)
	variable.Stack = variable.Stack && ref.From.VariableScope == s.VariableScope
	if ref.Tainted {
		variable.Tainted = true
		s.Taints[variable.Name] = true
	}
	ref.Resolved = variable
	return true
}

func (s *Scope) delegateToUpperScope(ref *Reference) {
	if s.Upper != nil {
		s.Upper.left = append(s.Upper.left, ref)
	}
	s.Through = append(s.Through, ref)
}

func (s *Scope) addDeclaredVariablesOfNode(variable *Variable, node ast.Node) {
	if node == nil {
		return
	}
	dv := s.manager.declaredVariables
	for _, v := range dv[node] {
		if v == variable {
			return
		}
	}
	dv[node] = append(dv[node], variable)
}

func (s *Scope) defineGeneric(name string, set map[string]*Variable, variables *[]*Variable, node ast.Node, def *Definition) {
	variable := set[name]
	if variable == nil {
		variable = newVariable(name, s)
		if s.manager.ts {
			// typescript-eslint's variables have no stack property.
			variable.kind = tsVariable
			variable.Stack = false
		}
		set[name] = variable
		*variables = append(*variables, variable)
	}
	if def != nil {
		variable.Defs = append(variable.Defs, def)
		s.addDeclaredVariablesOfNode(variable, def.Node)
		s.addDeclaredVariablesOfNode(variable, def.Parent)
	}
	if node != nil {
		variable.Identifiers = append(variable.Identifiers, node)
	}
}

func (s *Scope) define(node ast.Node, def *Definition) {
	if id, ok := node.(*ast.Identifier); ok {
		s.defineGeneric(id.Name, s.Set, &s.Variables, node, def)
	}
}

func (s *Scope) defineImplicit(node ast.Node, def *Definition) {
	if id, ok := node.(*ast.Identifier); ok {
		s.defineGeneric(id.Name, s.Implicit.Set, &s.Implicit.Variables, node, def)
	}
}

func (s *Scope) referencing(node ast.Node, assign int, writeExpr ast.Node, maybeImplicitGlobal *implicitGlobalInfo, partial, init bool) {
	if node == nil {
		return
	}
	switch n := node.(type) {
	case *ast.Identifier:
		if n.Name == "super" {
			return
		}
	case *ast.JSXIdentifier:
		if s.manager.options.Babel {
			return
		}
	default:
		return
	}
	if assign == 0 {
		assign = Read
	}
	ref := newReference(node, s, assign, writeExpr, maybeImplicitGlobal, partial, init)
	s.References = append(s.References, ref)
	s.left = append(s.left, ref)
}

func (s *Scope) detectEval() {
	s.DirectCallToEvalScope = true
	for current := s; current != nil; current = current.Upper {
		current.Dynamic = true
	}
}

func (s *Scope) detectThis() {
	s.ThisFound = true
}

// IsClosed reports whether the analysis of the scope is finished.
func (s *Scope) IsClosed() bool {
	return s.closed
}

// Resolve returns the reference of the scope whose identifier is ident,
// or nil.
func (s *Scope) Resolve(ident ast.Node) *Reference {
	for _, ref := range s.References {
		if ref.Identifier == ident {
			return ref
		}
	}
	return nil
}

// IsStatic reports whether the scope is not dynamic.
func (s *Scope) IsStatic() bool {
	return !s.Dynamic
}

// IsArgumentsMaterialized reports whether the arguments object of a
// function scope may be used.
func (s *Scope) IsArgumentsMaterialized() bool {
	if s.class != classFunction {
		return true
	}
	if s.Block.Type() == "ArrowFunctionExpression" {
		return false
	}
	if !s.IsStatic() {
		return true
	}
	variable := s.Set["arguments"]
	return variable.Tainted || len(variable.References) != 0
}

// IsThisMaterialized reports whether this may be used in a function
// scope.
func (s *Scope) IsThisMaterialized() bool {
	if s.class != classFunction {
		return true
	}
	if !s.IsStatic() {
		return true
	}
	return s.ThisFound
}

// IsUsedName reports whether the scope declares name or a reference
// through the scope uses it.
func (s *Scope) IsUsedName(name string) bool {
	if _, ok := s.Set[name]; ok {
		return true
	}
	for _, ref := range s.Through {
		if ref.Name() == name {
			return true
		}
	}
	return false
}

func (s *Scope) defineArguments() {
	s.defineGeneric("arguments", s.Set, &s.Variables, nil, nil)
	if !s.manager.ts {
		s.Taints["arguments"] = true
	}
}
