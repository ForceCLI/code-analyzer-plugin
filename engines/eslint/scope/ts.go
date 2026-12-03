package scope

import (
	"fmt"
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file and ts_referencer.go port @typescript-eslint/scope-manager
// 8.74.0, the scope analysis of @typescript-eslint/parser, which ESLint
// uses for TypeScript files. It shares the Scope, Variable, Reference and
// Definition types with the eslint-scope port; the differences are:
//
//   - variables and references are types, values or both
//     (Variable.IsTypeVariable, Reference.IsTypeReference), and a
//     reference resolves only to a variable of a matching kind;
//   - there are scopes for types (conditionalType, functionType,
//     mappedType, type), enums (tsEnum) and namespaces (tsModule);
//   - the global scope holds the globals of the TypeScript libs;
//   - eval and this are not tracked, nothing is tainted, the global scope
//     resolves references statically, and definitions have no index or
//     kind.

// TSOptions configures AnalyzeTS (the options of
// @typescript-eslint/scope-manager's analyze).
type TSOptions struct {
	// GlobalReturn creates a function scope for the Program.
	GlobalReturn bool
	// ImpliedStrict makes the global scope strict.
	ImpliedStrict bool
	// JSXPragma is the name that JSX elements reference, such as "React".
	// Nil selects "React"; a pointer to "" disables the reference (null
	// in the JavaScript options).
	JSXPragma *string
	// JSXFragmentName is the name that JSX fragments reference; "" means
	// none.
	JSXFragmentName string
	// Lib lists the TypeScript libs whose globals the global scope holds,
	// such as "es2018" or "dom"; nil selects "esnext".
	Lib []string
	// SourceType is "script" (the default) or "module".
	SourceType string
	// ChildVisitorKeys lists the child properties to visit for node types
	// without a handler; nil selects @typescript-eslint/visitor-keys.
	ChildVisitorKeys map[string][]string
}

type tsLibKind int

const (
	tsType tsLibKind = iota
	tsValue
	tsTypeValue
)

type tsLibVariable struct {
	name string
	kind tsLibKind
}

type tsLibDefinition struct {
	libs      []string
	variables []tsLibVariable
}

// AnalyzeTS analyzes the scopes of a TypeScript program as
// @typescript-eslint/scope-manager does.
func AnalyzeTS(program *ast.Program, options TSOptions) (sm *ScopeManager, err error) {
	if options.SourceType == "" {
		options.SourceType = "script"
	}
	if options.Lib == nil {
		options.Lib = []string{"esnext"}
	}
	lib := make([]string, len(options.Lib))
	for i, l := range options.Lib {
		lib[i] = strings.ToLower(l)
	}
	options.Lib = lib
	if options.ChildVisitorKeys == nil {
		options.ChildVisitorKeys = tsChildVisitorKeys
	}
	if options.JSXPragma == nil {
		react := "React"
		options.JSXPragma = &react
	}
	sm = newScopeManager(Options{SourceType: options.SourceType, EcmaVersion: 2026, ChildVisitorKeys: options.ChildVisitorKeys})
	sm.ts = true
	sm.tsOptions = options
	defer func() {
		if v := recover(); v != nil {
			e, ok := v.(*analysisError)
			if !ok {
				panic(v)
			}
			sm, err = nil, e
		}
	}()
	newTSReferencer(sm).visit(program)
	return sm, nil
}

func tsIsStrictScope(s *Scope, block ast.Node, isMethodDefinition bool) bool {
	if s.Upper != nil && s.Upper.IsStrict {
		return true
	}
	if isMethodDefinition {
		return true
	}
	switch s.Type {
	case TypeClass, TypeConditionalType, TypeFunctionType, TypeMappedType, TypeModule, TypeTSEnum, TypeTSModule, TypeType:
		return true
	case TypeBlock, TypeSwitch:
		return false
	}
	var body []ast.Node
	switch s.Type {
	case TypeFunction:
		switch b := block.(type) {
		case *ast.ArrowFunctionExpression:
			if b.Body == nil || b.Body.Type() != "BlockStatement" {
				return false
			}
			body = childNodes(b.Body, "body")
		case *ast.Program:
			body = b.Body
		default:
			bb := childNode(block, "body")
			if bb == nil {
				return false
			}
			body = childNodes(bb, "body")
		}
	case TypeGlobal:
		body = block.(*ast.Program).Body
	default:
		return false
	}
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

func (s *Scope) tsShouldStaticallyClose() bool {
	return !s.Dynamic || s.Type == TypeGlobal
}

func (s *Scope) tsClose() *Scope {
	switch s.class {
	case classGlobal:
		for _, ref := range s.left {
			if ref.maybeImplicitGlobal != nil {
				if _, ok := s.Set[ref.Name()]; !ok {
					info := ref.maybeImplicitGlobal
					if id, ok := info.pattern.(*ast.Identifier); ok {
						s.defineGeneric(id.Name, s.Implicit.Set, &s.Implicit.Variables, id, newDefinition(DefImplicitGlobalVariable, info.pattern, info.node, nil, -1, ""))
					}
				}
			}
		}
		s.Implicit.Left = s.left
		s.tsCloseRefs()
		s.Implicit.Left = append([]*Reference{}, s.Through...)
		return nil
	case classWith:
		if !s.tsShouldStaticallyClose() {
			for _, ref := range s.left {
				s.delegateToUpperScope(ref)
			}
			s.left = nil
			s.closed = true
			return s.Upper
		}
	}
	s.tsCloseRefs()
	return s.Upper
}

func (s *Scope) tsCloseRefs() {
	static := s.tsShouldStaticallyClose()
	for _, ref := range s.left {
		if static {
			s.staticCloseRef(ref)
		} else {
			s.dynamicCloseRef(ref)
		}
	}
	s.left = nil
	s.closed = true
}

func (s *Scope) addTSReference(node ast.Node, flag int, writeExpr ast.Node, maybeImplicitGlobal *implicitGlobalInfo, init, isType, isValue bool) {
	ref := &Reference{
		Identifier:          node,
		From:                s,
		Flag:                flag,
		IsTypeReference:     isType,
		IsValueReference:    isValue,
		maybeImplicitGlobal: maybeImplicitGlobal,
	}
	if ref.IsWrite() {
		ref.WriteExpr = writeExpr
		ref.Init = init
	}
	s.References = append(s.References, ref)
	if !s.closed {
		s.left = append(s.left, ref)
	}
}

// referenceValue, referenceType and referenceDualValueType port the
// methods of the same names of typescript-eslint's ScopeBase.
func (s *Scope) referenceValue(node ast.Node, flag int, writeExpr ast.Node, maybeImplicitGlobal *implicitGlobalInfo, init bool) {
	if flag == 0 {
		flag = Read
	}
	s.addTSReference(node, flag, writeExpr, maybeImplicitGlobal, init, false, true)
}

func (s *Scope) referenceType(node ast.Node) {
	s.addTSReference(node, Read, nil, nil, false, true, false)
}

func (s *Scope) referenceDualValueType(node ast.Node) {
	s.addTSReference(node, Read, nil, nil, false, true, true)
}

func (s *Scope) defineIdentifier(node ast.Node, def *Definition) {
	s.defineGeneric(identifierName(node), s.Set, &s.Variables, node, def)
}

// defineLiteralIdentifier defines the enum member named by a string
// literal; the literal is not an identifier of the variable.
func (s *Scope) defineLiteralIdentifier(node *ast.Literal, def *Definition) {
	name, _ := node.Value.(string)
	s.defineGeneric(name, s.Set, &s.Variables, nil, def)
}

func (s *Scope) defineImplicitLibVariable(name string, isType, isValue bool) {
	if _, ok := s.Set[name]; ok {
		return
	}
	writeable := false
	v := &Variable{
		Name:                        name,
		Scope:                       s,
		kind:                        tsImplicitLibVariable,
		libType:                     isType,
		libValue:                    isValue,
		Writeable:                   &writeable,
		EslintImplicitGlobalSetting: "readonly",
	}
	s.Set[name] = v
	s.Variables = append(s.Variables, v)
}

// AddGlobals adds variables for names to the global scope of a TypeScript
// analysis and resolves the references through the global scope to them
// (ScopeManager#addGlobals of typescript-eslint).
func (sm *ScopeManager) AddGlobals(names []string) {
	g := sm.GlobalScope
	if g == nil {
		return
	}
	nameSet := map[string]bool{}
	for _, name := range names {
		g.defineGeneric(name, g.Set, &g.Variables, nil, nil)
		delete(g.Implicit.Set, name)
		nameSet[name] = true
	}
	through := g.Through[:0:0]
	for _, ref := range g.Through {
		if nameSet[ref.Name()] {
			variable := g.Set[ref.Name()]
			ref.Resolved = variable
			variable.References = append(variable.References, ref)
			continue
		}
		through = append(through, ref)
	}
	g.Through = through
	variables := g.Implicit.Variables[:0:0]
	for _, v := range g.Implicit.Variables {
		if !nameSet[v.Name] {
			variables = append(variables, v)
		}
	}
	g.Implicit.Variables = variables
	left := g.Implicit.Left[:0:0]
	for _, ref := range g.Implicit.Left {
		if !nameSet[ref.Name()] {
			left = append(left, ref)
		}
	}
	g.Implicit.Left = left
}

// resolveTSLibs returns the libs that libs name and the libs they include,
// in the order typescript-eslint's resolveLibDefinitions visits them.
func resolveTSLibs(libs []string) ([]tsLibDefinition, error) {
	var order []string
	seen := map[string]bool{}
	for _, name := range libs {
		if _, ok := tsLibs[name]; !ok {
			return nil, fmt.Errorf("Invalid value for lib provided: %s", name)
		}
		if !seen[name] {
			seen[name] = true
			order = append(order, name)
		}
	}
	for i := 0; i < len(order); i++ {
		for _, dep := range tsLibs[order[i]].libs {
			if !seen[dep] {
				seen[dep] = true
				order = append(order, dep)
			}
		}
	}
	out := make([]tsLibDefinition, len(order))
	for i, name := range order {
		out[i] = tsLibs[name]
	}
	return out, nil
}

func (sm *ScopeManager) nestConditionalTypeScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeConditionalType, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestFunctionTypeScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeFunctionType, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestMappedTypeScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeMappedType, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestTSEnumScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeTSEnum, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestTSModuleScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeTSModule, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestTypeScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeType, sm.currentScope, node, false, classBase))
}
