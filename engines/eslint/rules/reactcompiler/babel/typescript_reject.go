package babel

import (
	"strings"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// reject returns the message of the error that @babel/parser gives for a
// file that skyfire accepts, or "".
//
// @babel/parser in unambiguous mode parses the file as a module and, when
// that fails, as a script. The check runs as a module first; a file
// without module syntax that fails only as a module is checked again as a
// script, and when that passes the file is a script (scriptFallback).
func (c *tsConverter) reject() string {
	if msg := c.rejectDecorators(); msg != "" {
		return msg
	}
	module := &tsChecker{c: c, module: true}
	msg := module.run()
	if msg == "" {
		return ""
	}
	if module.sawESM {
		return msg
	}
	script := &tsChecker{c: c, module: false}
	if script.run() == "" {
		c.scriptFallback = true
		return ""
	}
	return msg
}

// rejectDecorators rejects decorators, which need a Babel plugin that the
// rules do not enable.
func (c *tsConverter) rejectDecorators() string {
	msg := ""
	ast.Walk(c.program, func(n ast.Node) bool {
		if _, ok := n.(*ast.Decorator); ok {
			msg = `This experimental syntax requires enabling one of the following parser plugin(s): "decorators", "decorators-legacy".`
		}
		return msg == ""
	}, nil)
	return msg
}

// Scope flags of @babel/parser (ScopeFlag).
const (
	tsSfProgram      = 1
	tsSfFunctionBase = 2
	tsSfArrow        = 4
	tsSfSimpleCatch  = 8
	tsSfSuper        = 16
	tsSfDirectSuper  = 32
	tsSfClassBase    = 64
	tsSfStaticBlock  = 128
	tsSfSwitch       = 256
	tsSfNewTarget    = 512
	tsSfTSModule     = 1024
	tsSfFunction     = tsSfFunctionBase | tsSfNewTarget
	tsSfClass        = tsSfClassBase | tsSfNewTarget
	tsSfVar          = tsSfProgram | tsSfFunctionBase | tsSfStaticBlock | tsSfTSModule | tsSfNewTarget
)

// Binding flags of @babel/parser (BindingFlag) and the name types of its
// scopes.
const (
	tsBfKindValue        = 1
	tsBfKindType         = 2
	tsBfScopeVar         = 4
	tsBfScopeLexical     = 8
	tsBfScopeFunction    = 16
	tsBfNone             = 64
	tsBfClass            = 128
	tsBfTSEnum           = 256
	tsBfTSConstEnum      = 512
	tsBfTSExportOnly     = 1024
	tsBfTSImport         = 4096
	tsBfNoLetInLexical   = 8192
	tsBtClass            = tsBfKindValue | tsBfKindType | tsBfScopeLexical | tsBfClass
	tsBtLexical          = tsBfKindValue | tsBfScopeLexical | tsBfNoLetInLexical
	tsBtCatchParam       = tsBfKindValue | tsBfScopeLexical
	tsBtVar              = tsBfKindValue | tsBfScopeVar
	tsBtFunction         = tsBfKindValue | tsBfScopeFunction
	tsBtTSInterface      = tsBfKindType | tsBfClass
	tsBtTSType           = tsBfKindType
	tsBtTSEnum           = tsBfKindValue | tsBfKindType | tsBfScopeLexical | tsBfTSEnum | tsBfNoLetInLexical
	tsBtTSConstEnum      = tsBtTSEnum | tsBfTSConstEnum
	tsBtTSAmbient        = tsBfKindType | tsBfTSExportOnly
	tsBtTSNamespace      = tsBfKindType | tsBfTSExportOnly
	tsBtTSTypeImport     = tsBfKindType | tsBfTSImport
	tsBtTSValueImport    = tsBfTSImport
	tsBtNone             = tsBfNone
	tsNameVar            = 1
	tsNameLexical        = 2
	tsNameFunction       = 4
	tsTypeNameType       = 1
	tsTypeNameEnum       = 2
	tsTypeNameConstEnum  = 4
	tsTypeNameClass      = 8
	tsTypeNameExportOnly = 16
	tsLabelLoop          = "loop"
	tsLabelSwitch        = "switch"
	tsLabelOther         = ""
)

const tsStrictReservedSet = " implements interface let package private protected public static yield "

type tsScope struct {
	flags            int
	names            map[string]int
	tsNames          map[string]int
	firstLexicalName string
}

type tsLabel struct {
	name string
	kind string
}

// tsFunction is the context of a function, an arrow function, a class
// field initializer, a static block or the program.
type tsFunction struct {
	strict      bool
	async       bool
	generator   bool
	arrow       bool
	hasReturn   bool
	inParams    bool
	isTopLevel  bool
	staticBlock bool
	// thisFlags is the scope flags of the closest function that is not an
	// arrow function (currentThisScopeFlags).
	thisFlags int
	labels    []tsLabel
	loops     int
	switches  int
}

type tsClass struct {
	privateNames map[string]bool
}

// tsChecker walks a typescript-estree tree as @babel/parser would parse
// the source, and records the first error that Babel reports and skyfire
// does not.
type tsChecker struct {
	c        *tsConverter
	module   bool
	err      string
	sawESM   bool
	scopes   []*tsScope
	imports  []map[string]bool
	fns      []*tsFunction
	classes  []*tsClass
	ambient  int
	undefExp map[string]bool
}

func (k *tsChecker) fail(msg string) {
	if k.err == "" {
		k.err = msg
	}
}

func (k *tsChecker) fn() *tsFunction { return k.fns[len(k.fns)-1] }

func (k *tsChecker) strict() bool { return k.fn().strict }

func (k *tsChecker) run() string {
	k.undefExp = map[string]bool{}
	k.enter(tsSfProgram)
	k.fns = []*tsFunction{{strict: k.module || k.hasUseStrict(k.c.program.Body), isTopLevel: true}}
	k.statements(k.c.program.Body)
	if k.module && k.err == "" {
		for name := range k.undefExp {
			k.fail("Export '" + name + "' is not defined.")
			break
		}
	}
	return k.err
}

// enter is ScopeHandler.enter of the TypeScript plugin, with its
// importsStack, which every created scope pushes to and only a TS module
// scope pops from.
func (k *tsChecker) enter(flags int) {
	if flags == tsSfTSModule {
		k.imports = append(k.imports, map[string]bool{})
	}
	k.imports = append(k.imports, map[string]bool{})
	k.scopes = append(k.scopes, &tsScope{flags: flags, names: map[string]int{}, tsNames: map[string]int{}})
}

func (k *tsChecker) exit() {
	s := k.scopes[len(k.scopes)-1]
	k.scopes = k.scopes[:len(k.scopes)-1]
	if s.flags == tsSfTSModule {
		k.imports = k.imports[:len(k.imports)-1]
	}
}

func (k *tsChecker) current() *tsScope { return k.scopes[len(k.scopes)-1] }

func (k *tsChecker) treatFunctionsAsVar(s *tsScope) bool {
	return s.flags&(tsSfFunctionBase|tsSfStaticBlock) != 0 || !k.module && s.flags&tsSfProgram != 0
}

func (k *tsChecker) hasImport(name string, allowShadow bool) bool {
	n := len(k.imports)
	if k.imports[n-1][name] {
		return true
	}
	if !allowShadow && n > 1 {
		for i := 0; i < n-1; i++ {
			if k.imports[i][name] {
				return true
			}
		}
	}
	return false
}

func (k *tsChecker) maybeExportDefined(s *tsScope, name string) {
	if k.module && s.flags&tsSfProgram != 0 {
		delete(k.undefExp, name)
	}
}

// declareName is declareName of the TypeScript plugin's scope handler.
func (k *tsChecker) declareName(name string, binding int) {
	if binding&tsBfTSImport != 0 {
		if k.hasImport(name, true) {
			k.redeclared(name)
		}
		k.imports[len(k.imports)-1][name] = true
		return
	}
	s := k.current()
	typ := s.tsNames[name]
	if binding&tsBfTSExportOnly != 0 {
		k.maybeExportDefined(s, name)
		s.tsNames[name] = typ | tsTypeNameExportOnly
		return
	}
	k.baseDeclareName(name, binding)
	if binding&tsBfKindType != 0 {
		if binding&tsBfKindValue == 0 {
			k.checkRedeclarationInScope(s, name, binding)
			k.maybeExportDefined(s, name)
		}
		typ |= tsTypeNameType
	}
	if binding&tsBfTSEnum != 0 {
		typ |= tsTypeNameEnum
	}
	if binding&tsBfTSConstEnum != 0 {
		typ |= tsTypeNameConstEnum
	}
	if binding&tsBfClass != 0 {
		typ |= tsTypeNameClass
	}
	if typ != 0 {
		s.tsNames[name] = typ
	}
}

func (k *tsChecker) baseDeclareName(name string, binding int) {
	s := k.current()
	if binding&tsBfScopeLexical != 0 || binding&tsBfScopeFunction != 0 {
		k.checkRedeclarationInScope(s, name, binding)
		typ := s.names[name]
		if binding&tsBfScopeFunction != 0 {
			typ |= tsNameFunction
		} else {
			if s.firstLexicalName == "" {
				s.firstLexicalName = name
			}
			typ |= tsNameLexical
		}
		s.names[name] = typ
		if binding&tsBfScopeLexical != 0 {
			k.maybeExportDefined(s, name)
		}
	} else if binding&tsBfScopeVar != 0 {
		for i := len(k.scopes) - 1; i >= 0; i-- {
			s = k.scopes[i]
			k.checkRedeclarationInScope(s, name, binding)
			s.names[name] |= tsNameVar
			k.maybeExportDefined(s, name)
			if s.flags&tsSfVar != 0 {
				break
			}
		}
	}
	k.maybeExportDefined(s, name)
}

func (k *tsChecker) checkRedeclarationInScope(s *tsScope, name string, binding int) {
	if k.isRedeclaredInScope(s, name, binding) {
		k.redeclared(name)
	}
}

func (k *tsChecker) redeclared(name string) {
	k.fail("Identifier '" + name + "' has already been declared.")
}

// isRedeclaredInScope is isRedeclaredInScope of the TypeScript plugin's
// scope handler, followed by the base handler's.
func (k *tsChecker) isRedeclaredInScope(s *tsScope, name string, binding int) bool {
	typ := s.tsNames[name]
	if typ&tsTypeNameEnum != 0 {
		if binding&tsBfTSEnum != 0 {
			isConst := binding&tsBfTSConstEnum != 0
			wasConst := typ&tsTypeNameConstEnum != 0
			return isConst != wasConst
		}
		return true
	}
	if binding&tsBfClass != 0 && typ&tsTypeNameClass != 0 {
		if s.names[name]&tsNameLexical != 0 {
			return binding&tsBfKindValue != 0
		}
		return false
	}
	if binding&tsBfKindType != 0 && typ&tsTypeNameType != 0 {
		return true
	}
	if binding&tsBfKindValue == 0 {
		return false
	}
	if binding&tsBfScopeLexical != 0 {
		_, ok := s.names[name]
		return ok
	}
	ntype := s.names[name]
	if binding&tsBfScopeFunction != 0 {
		return ntype&tsNameLexical != 0 || !k.treatFunctionsAsVar(s) && ntype&tsNameVar != 0
	}
	return ntype&tsNameLexical != 0 && !(s.flags&tsSfSimpleCatch != 0 && s.firstLexicalName == name) ||
		!k.treatFunctionsAsVar(s) && ntype&tsNameFunction != 0
}

// checkLocalExport is checkLocalExport of the TypeScript plugin.
func (k *tsChecker) checkLocalExport(name string) {
	if k.hasImport(name, false) {
		return
	}
	for i := len(k.scopes) - 1; i >= 0; i-- {
		typ := k.scopes[i].tsNames[name]
		if typ&tsTypeNameType != 0 || typ&tsTypeNameExportOnly != 0 {
			return
		}
	}
	if _, ok := k.scopes[0].names[name]; !ok {
		k.undefExp[name] = true
	}
}

func (k *tsChecker) hasUseStrict(stmts []ast.Node) bool {
	for _, s := range stmts {
		es, ok := s.(*ast.ExpressionStatement)
		if !ok || es.Directive == nil {
			return false
		}
		start, end := tsRange(es.Expression)
		if raw := k.c.text(start, end); raw == `"use strict"` || raw == `'use strict'` {
			return true
		}
	}
	return false
}

func (k *tsChecker) thisFlags() int { return k.fn().thisFlags }

func tsIsStrictReserved(name string) bool {
	return strings.Contains(tsStrictReservedSet, " "+name+" ")
}

// checkReservedWord is checkReservedWord of @babel/parser for an
// identifier that skyfire accepts.
func (k *tsChecker) checkReservedWord(name string, isBinding bool) {
	reserved := name == "enum" || k.module && name == "await"
	if k.strict() {
		reserved = reserved || tsIsStrictReserved(name)
		if isBinding {
			reserved = reserved || name == "eval" || name == "arguments"
		}
	}
	if reserved {
		k.fail("Unexpected reserved word '" + name + "'.")
		return
	}
	f := k.fn()
	switch name {
	case "yield":
		if f.generator && !f.arrow {
			k.fail("Can not use 'yield' as identifier inside a generator.")
		}
	case "await":
		if k.inAsync() {
			k.fail("Can not use 'await' as identifier inside an async function.")
		} else if k.inStaticBlock() {
			k.fail("Can not use 'await' as identifier inside a static block.")
		}
	case "arguments":
		if f.thisFlags&tsSfClassBase != 0 && f.thisFlags&tsSfFunctionBase == 0 {
			k.fail("'arguments' is only allowed in functions and class methods.")
		}
	}
}

func (k *tsChecker) inAsync() bool {
	for i := len(k.fns) - 1; i >= 0; i-- {
		f := k.fns[i]
		if f.async {
			return true
		}
		if !f.arrow {
			return false
		}
	}
	return false
}

func (k *tsChecker) inStaticBlock() bool {
	for i := len(k.fns) - 1; i >= 0; i-- {
		f := k.fns[i]
		if f.staticBlock {
			return true
		}
		if !f.arrow {
			return false
		}
	}
	return false
}

// checkIdentifier is checkIdentifier of @babel/parser.
func (k *tsChecker) checkIdentifier(name string, binding int, strictModeChanged bool) {
	if k.strict() {
		bad := name == "eval" || name == "arguments"
		if strictModeChanged {
			bad = bad || tsIsStrictReserved(name) || name == "enum" || k.module && name == "await"
		}
		if bad {
			if binding == tsBtNone {
				k.fail("Assigning to '" + name + "' in strict mode.")
			} else {
				k.fail("Binding '" + name + "' in strict mode.")
			}
		}
	}
	if binding&tsBfNoLetInLexical != 0 && name == "let" {
		k.fail("'let' is disallowed as a lexically bound name.")
	}
	if binding&tsBfNone == 0 {
		k.declareName(name, binding)
	}
}

// bindingIdentifier checks the identifier of a declaration and declares
// it.
func (k *tsChecker) bindingIdentifier(n ast.Node, binding int) {
	id, ok := n.(*ast.Identifier)
	if !ok {
		return
	}
	k.checkReservedWord(id.Name, true)
	k.checkIdentifier(id.Name, binding, false)
}

// bindingPattern declares the names of a binding pattern (checkLVal), with
// clashes collecting parameter names when duplicates are not allowed.
func (k *tsChecker) bindingPattern(n ast.Node, binding int, clashes map[string]bool, strictModeChanged bool) {
	switch p := n.(type) {
	case *ast.Identifier:
		if clashes != nil {
			if clashes[p.Name] {
				k.fail("Argument name clash.")
			}
			clashes[p.Name] = true
		}
		k.checkIdentifier(p.Name, binding, strictModeChanged)
	case *ast.ArrayPattern:
		for _, e := range p.Elements {
			if e != nil {
				k.bindingPattern(e, binding, clashes, strictModeChanged)
			}
		}
	case *ast.ObjectPattern:
		for _, prop := range p.Properties {
			switch q := prop.(type) {
			case *ast.Property:
				k.bindingPattern(q.Value, binding, clashes, strictModeChanged)
			case *ast.RestElement:
				k.bindingPattern(q.Argument, binding, clashes, strictModeChanged)
			}
		}
	case *ast.AssignmentPattern:
		k.bindingPattern(p.Left, binding, clashes, strictModeChanged)
	case *ast.RestElement:
		k.bindingPattern(p.Argument, binding, clashes, strictModeChanged)
	case *ast.TSParameterProperty:
		k.bindingPattern(p.Parameter, binding, clashes, strictModeChanged)
	}
}

// patternExpressions checks the identifiers of a binding pattern as
// bindings and walks its computed keys and default values.
func (k *tsChecker) patternExpressions(n ast.Node) {
	switch p := n.(type) {
	case *ast.Identifier:
		k.checkReservedWord(p.Name, true)
	case *ast.ArrayPattern:
		k.restElements(p.Elements, "Rest element must be last element.")
		for _, e := range p.Elements {
			if e != nil {
				k.patternExpressions(e)
			}
		}
	case *ast.ObjectPattern:
		k.restElements(p.Properties, "Rest element must be last element.")
		for _, prop := range p.Properties {
			switch q := prop.(type) {
			case *ast.Property:
				if q.Computed {
					k.expr(q.Key)
				}
				k.privateKey(q.Key)
				k.patternExpressions(q.Value)
			case *ast.RestElement:
				k.patternExpressions(q.Argument)
			}
		}
	case *ast.AssignmentPattern:
		k.patternExpressions(p.Left)
		k.expr(p.Right)
	case *ast.RestElement:
		// skyfire accepts a rest parameter with a default value and leaves
		// the default out of the tree; the rest element's range still
		// covers it.
		_, restEnd := tsRange(p)
		_, argEnd := tsRange(p.Argument)
		if p.TypeAnnotation == nil && argEnd != restEnd {
			k.fail(`Unexpected token, expected ")"`)
		}
		k.patternExpressions(p.Argument)
	case *ast.TSParameterProperty:
		k.patternExpressions(p.Parameter)
	}
}

// restElements checks the rest elements of a pattern that skyfire accepts,
// as TypeScript's parser does, and @babel/parser rejects: a rest element
// that is not last (notLast is Babel's message), a rest element with an
// initializer (an AssignmentPattern that starts at "..." in an array
// pattern, a RestElement with a value in an object pattern) and "...a: b"
// in an object pattern, whose RestElement extends past its argument.
func (k *tsChecker) restElements(elements []ast.Node, notLast string) {
	for i, e := range elements {
		switch r := e.(type) {
		case *ast.RestElement:
			if i != len(elements)-1 {
				k.fail(notLast)
			}
			_, restEnd := tsRange(r)
			_, argEnd := tsRange(r.Argument)
			if r.Value != nil || r.TypeAnnotation == nil && argEnd != restEnd {
				k.fail(`Unexpected token, expected ","`)
			}
		case *ast.AssignmentPattern:
			if start, _ := tsRange(r); k.c.text(start, start+3) == "..." {
				k.fail(`Unexpected token, expected "]"`)
			}
		}
	}
}

// privateKey rejects a private name as the key of an object literal or
// object pattern property, which TypeScript parses and @babel/parser
// rejects.
func (k *tsChecker) privateKey(key ast.Node) {
	if _, ok := key.(*ast.PrivateIdentifier); ok {
		k.fail("Unexpected private name.")
	}
}

func (k *tsChecker) statements(list []ast.Node) {
	for _, s := range list {
		if k.err != "" {
			return
		}
		k.statement(s)
	}
}

func (k *tsChecker) statement(n ast.Node) {
	if k.err != "" || n == nil {
		return
	}
	f := k.fn()
	switch s := n.(type) {
	case *ast.ExpressionStatement:
		k.expr(s.Expression)
	case *ast.BlockStatement:
		k.block(s)
	case *ast.VariableDeclaration:
		k.variableDeclaration(s, false)
	case *ast.FunctionDeclaration:
		k.typeParameters(s.TypeParameters, false, true)
		k.function(s.ID, s.Params, s.Body, s.Async, s.Generator, false, false, 0, true)
	case *ast.TSDeclareFunction:
		k.typeParameters(s.TypeParameters, false, true)
		if id, ok := s.ID.(*ast.Identifier); ok {
			k.checkReservedWord(id.Name, true)
			k.declareName(id.Name, tsBtTSAmbient)
		}
	case *ast.ClassDeclaration:
		if s.ID != nil {
			bt := tsBtClass
			if s.Declare {
				bt = tsBtTSAmbient
			}
			k.bindingIdentifier(s.ID, bt)
		}
		k.class(s.SuperClass, s.TypeParameters, s.Body, s.Abstract)
	case *ast.IfStatement:
		k.expr(s.Test)
		k.subStatement(s.Consequent, false)
		if s.Alternate != nil {
			k.subStatement(s.Alternate, false)
		}
	case *ast.LabeledStatement:
		name := s.Label.(*ast.Identifier).Name
		k.checkReservedWord(name, false)
		for _, l := range f.labels {
			if l.name == name {
				k.fail("Label '" + name + "' is already declared.")
			}
		}
		kind := tsLabelOther
		switch s.Body.(type) {
		case *ast.ForStatement, *ast.ForInStatement, *ast.ForOfStatement, *ast.WhileStatement, *ast.DoWhileStatement:
			kind = tsLabelLoop
		case *ast.SwitchStatement:
			kind = tsLabelSwitch
		}
		f.labels = append(f.labels, tsLabel{name, kind})
		k.subStatement(s.Body, true)
		f.labels = f.labels[:len(f.labels)-1]
	case *ast.BreakStatement:
		if s.Label != nil {
			if !k.hasLabel(s.Label.(*ast.Identifier).Name, false) {
				k.fail("Unsyntactic break.")
			}
		} else if f.loops == 0 && f.switches == 0 {
			k.fail("Unsyntactic break.")
		}
	case *ast.ContinueStatement:
		if s.Label != nil {
			if !k.hasLabel(s.Label.(*ast.Identifier).Name, true) {
				k.fail("Unsyntactic continue.")
			}
		} else if f.loops == 0 {
			k.fail("Unsyntactic continue.")
		}
	case *ast.ReturnStatement:
		if !f.hasReturn {
			k.fail("'return' outside of function.")
		}
		k.expr(s.Argument)
	case *ast.ThrowStatement:
		k.expr(s.Argument)
	case *ast.WithStatement:
		if k.strict() {
			k.fail("'with' in strict mode.")
		}
		k.expr(s.Object)
		k.subStatement(s.Body, false)
	case *ast.WhileStatement:
		k.expr(s.Test)
		k.loopBody(s.Body)
	case *ast.DoWhileStatement:
		k.loopBody(s.Body)
		k.expr(s.Test)
	case *ast.ForStatement:
		k.enter(0)
		switch init := s.Init.(type) {
		case nil:
		case *ast.VariableDeclaration:
			k.variableDeclaration(init, false)
		default:
			k.expr(init)
		}
		k.expr(s.Test)
		k.expr(s.Update)
		k.loopBody(s.Body)
		k.exit()
	case *ast.ForInStatement:
		k.enter(0)
		k.forLeft(s.Left)
		k.expr(s.Right)
		k.loopBody(s.Body)
		k.exit()
	case *ast.ForOfStatement:
		k.enter(0)
		if id, ok := s.Left.(*ast.Identifier); ok && id.Name == "async" && !s.Await {
			start, _ := tsRange(id)
			if k.c.unit(start) == 'a' {
				k.fail("The left-hand side of a for-of loop may not be 'async'.")
			}
		}
		if s.Await && !k.inAsync() && !(k.module && k.atTopLevel()) {
			k.fail("Unexpected token")
		}
		k.forLeft(s.Left)
		k.expr(s.Right)
		k.loopBody(s.Body)
		k.exit()
	case *ast.SwitchStatement:
		k.expr(s.Discriminant)
		k.enter(tsSfSwitch)
		f.switches++
		for _, cs := range s.Cases {
			cs := cs.(*ast.SwitchCase)
			k.expr(cs.Test)
			k.statements(cs.Consequent)
		}
		f.switches--
		k.exit()
	case *ast.TryStatement:
		k.block(s.Block)
		if s.Handler != nil {
			h := s.Handler.(*ast.CatchClause)
			flags := 0
			if _, ok := h.Param.(*ast.Identifier); ok {
				flags = tsSfSimpleCatch
			}
			k.enter(flags)
			if h.Param != nil {
				k.patternExpressions(h.Param)
				k.bindingPattern(h.Param, tsBtCatchParam, nil, false)
			}
			k.statements(h.Body.(*ast.BlockStatement).Body)
			k.exit()
		}
		if s.Finalizer != nil {
			k.block(s.Finalizer)
		}
	case *ast.ImportDeclaration:
		k.sawESM = true
		if s.ImportKind == "type" && len(s.Specifiers) > 1 {
			if _, ok := s.Specifiers[0].(*ast.ImportDefaultSpecifier); ok {
				k.fail("A type-only import can specify a default import or named bindings, but not both.")
			}
		}
		for _, sp := range s.Specifiers {
			switch sp := sp.(type) {
			case *ast.ImportDefaultSpecifier:
				k.bindingIdentifier(sp.Local, tsBtLexical)
			case *ast.ImportNamespaceSpecifier:
				k.bindingIdentifier(sp.Local, tsBtLexical)
			case *ast.ImportSpecifier:
				bt := tsBtTSValueImport
				if s.ImportKind == "type" || sp.ImportKind == "type" {
					bt = tsBtTSTypeImport
				}
				k.bindingIdentifier(sp.Local, bt)
			}
		}
	case *ast.ExportNamedDeclaration:
		if ie, ok := s.Declaration.(*ast.TSImportEqualsDeclaration); ok {
			k.importEquals(ie)
			return
		}
		k.sawESM = true
		if s.Declaration != nil {
			k.ambientStatement(s.Declaration)
		}
		if s.Source == nil && s.ExportKind != "type" {
			for _, sp := range s.Specifiers {
				sp := sp.(*ast.ExportSpecifier)
				if sp.ExportKind == "type" {
					continue
				}
				if id, ok := sp.Local.(*ast.Identifier); ok {
					k.checkLocalExport(id.Name)
				}
			}
		}
	case *ast.ExportDefaultDeclaration:
		k.sawESM = true
		switch d := s.Declaration.(type) {
		case *ast.FunctionDeclaration, *ast.ClassDeclaration, *ast.TSDeclareFunction, *ast.TSInterfaceDeclaration, *ast.TSEnumDeclaration, *ast.TSModuleDeclaration, *ast.TSTypeAliasDeclaration:
			k.statement(d)
		default:
			k.expr(d)
		}
	case *ast.ExportAllDeclaration:
		k.sawESM = true
	case *ast.TSImportEqualsDeclaration:
		k.importEquals(s)
	case *ast.TSExportAssignment:
		k.sawESM = true
		k.expr(s.Expression)
	case *ast.TSTypeAliasDeclaration:
		k.bindingIdentifier(s.ID, tsBtTSType)
		k.typeParameters(s.TypeParameters, true, false)
	case *ast.TSInterfaceDeclaration:
		k.bindingIdentifier(s.ID, tsBtTSInterface)
		k.typeParameters(s.TypeParameters, true, false)
	case *ast.TSEnumDeclaration:
		bt := tsBtTSEnum
		if s.Const {
			bt = tsBtTSConstEnum
		}
		k.bindingIdentifier(s.ID, bt)
		k.enter(0)
		for _, m := range s.Body.(*ast.TSEnumBody).Members {
			m := m.(*ast.TSEnumMember)
			if m.Computed {
				k.fail("Unexpected token")
			}
			k.expr(m.Initializer)
		}
		k.exit()
	case *ast.TSModuleDeclaration:
		k.moduleDeclaration(s)
	}
}

func (k *tsChecker) atTopLevel() bool {
	for i := len(k.fns) - 1; i >= 0; i-- {
		if !k.fns[i].arrow {
			return k.fns[i].isTopLevel
		}
	}
	return false
}

// ambientStatement walks a declaration, in an ambient context when it is
// declared with declare.
func (k *tsChecker) ambientStatement(n ast.Node) {
	declare := false
	switch d := n.(type) {
	case *ast.VariableDeclaration:
		declare = d.Declare
	case *ast.ClassDeclaration:
		declare = d.Declare
	case *ast.TSDeclareFunction:
		declare = d.Declare
	case *ast.TSEnumDeclaration:
		declare = d.Declare
	case *ast.TSModuleDeclaration:
		declare = d.Declare
	}
	if declare {
		k.ambient++
	}
	k.statement(n)
	if declare {
		k.ambient--
	}
}

func (k *tsChecker) moduleDeclaration(s *ast.TSModuleDeclaration) {
	if s.Declare {
		k.ambient++
		defer func() { k.ambient-- }()
	}
	id := s.ID
	for {
		q, ok := id.(*ast.TSQualifiedName)
		if !ok {
			break
		}
		id = q.Left
	}
	if ident, ok := id.(*ast.Identifier); ok && s.Kind != "global" {
		k.bindingIdentifier(ident, tsBtTSNamespace)
	}
	if s.Body == nil {
		return
	}
	k.enter(tsSfTSModule)
	k.statements(s.Body.(*ast.TSModuleBlock).Body)
	k.exit()
}

func (k *tsChecker) importEquals(s *ast.TSImportEqualsDeclaration) {
	k.bindingIdentifier(s.ID, tsBtTSValueImport)
	if _, ok := s.ModuleReference.(*ast.TSExternalModuleReference); ok {
		k.sawESM = true
	}
}

func (k *tsChecker) block(n ast.Node) {
	k.enter(0)
	k.statements(n.(*ast.BlockStatement).Body)
	k.exit()
}

// subStatement walks the body of an if, with, label or loop, where a
// function declaration is allowed only in sloppy mode (Annex B).
func (k *tsChecker) subStatement(n ast.Node, labeled bool) {
	if fd, ok := n.(*ast.FunctionDeclaration); ok {
		if k.strict() {
			k.fail("In strict mode code, functions can only be declared at top level or inside a block.")
			return
		}
		if fd.Async || fd.Generator {
			k.fail("Unexpected token")
			return
		}
	}
	k.statement(n)
}

func (k *tsChecker) loopBody(n ast.Node) {
	f := k.fn()
	f.loops++
	k.subStatement(n, false)
	f.loops--
}

func (k *tsChecker) hasLabel(name string, loop bool) bool {
	for _, l := range k.fn().labels {
		if l.name == name {
			return !loop || l.kind == tsLabelLoop
		}
	}
	return false
}

func (k *tsChecker) forLeft(n ast.Node) {
	if d, ok := n.(*ast.VariableDeclaration); ok {
		k.variableDeclaration(d, true)
		return
	}
	k.assignTarget(n)
}

func (k *tsChecker) variableDeclaration(d *ast.VariableDeclaration, forHead bool) {
	bt := tsBtLexical
	if d.Kind == "var" {
		bt = tsBtVar
	}
	for _, decl := range d.Declarations {
		decl := decl.(*ast.VariableDeclarator)
		k.patternExpressions(decl.ID)
		k.bindingPattern(decl.ID, bt, nil, false)
		if decl.Init != nil {
			k.expr(decl.Init)
		} else if !forHead && !d.Declare && k.ambient == 0 && d.Kind == "const" {
			k.fail("Missing initializer in const declaration.")
		}
	}
}

// typeParameters checks the modifiers that Babel allows on the type
// parameters of a declaration: in and out on classes, interfaces and type
// aliases, const on classes and functions.
func (k *tsChecker) typeParameters(n ast.Node, inOut, constOK bool) {
	td, ok := n.(*ast.TSTypeParameterDeclaration)
	if !ok {
		return
	}
	for _, p := range td.Params {
		p := p.(*ast.TSTypeParameter)
		if (p.In || p.Out) && !inOut {
			k.fail("'in' modifier can only appear on a type parameter of a class, interface or type alias.")
		}
		if p.Const && !constOK {
			k.fail("'const' modifier can only appear on a type parameter of a function, method or class.")
		}
	}
}

// assignTarget checks the target of an assignment (checkLVal with
// TYPE_NONE) and walks the expressions in it.
func (k *tsChecker) assignTarget(n ast.Node) {
	switch p := n.(type) {
	case *ast.Identifier:
		k.checkReservedWord(p.Name, false)
		k.checkIdentifier(p.Name, tsBtNone, false)
	case *ast.ArrayPattern:
		k.restElements(p.Elements, "Unexpected trailing comma after rest element.")
		for i, e := range p.Elements {
			if e == nil {
				continue
			}
			if _, ok := e.(*ast.RestElement); ok && i == len(p.Elements)-1 && p.TypeAnnotation == nil {
				_, end := tsRange(p)
				if k.c.trailingComma(end) >= 0 {
					k.fail("Unexpected trailing comma after rest element.")
				}
			}
			k.assignTarget(e)
		}
	case *ast.ObjectPattern:
		k.restElements(p.Properties, "Unexpected trailing comma after rest element.")
		for i, prop := range p.Properties {
			switch q := prop.(type) {
			case *ast.Property:
				if q.Computed {
					k.expr(q.Key)
				}
				k.privateKey(q.Key)
				k.assignTarget(q.Value)
			case *ast.RestElement:
				if i == len(p.Properties)-1 && p.TypeAnnotation == nil {
					_, end := tsRange(p)
					if k.c.trailingComma(end) >= 0 {
						k.fail("Unexpected trailing comma after rest element.")
					}
				}
				k.assignTarget(q.Argument)
			}
		}
	case *ast.AssignmentPattern:
		k.assignTarget(p.Left)
		k.expr(p.Right)
	case *ast.RestElement:
		k.assignTarget(p.Argument)
	case *ast.AssignmentExpression:
		// A parenthesized assignment in a pattern, as in "[(a = 1)] = b",
		// which typescript-estree keeps as an expression
		k.fail("Invalid parenthesized assignment pattern.")
	default:
		k.expr(n)
	}
}

func tsIsSimpleParam(p ast.Node) bool {
	switch p := p.(type) {
	case *ast.Identifier:
		return true
	case *ast.TSParameterProperty:
		_, ok := p.Parameter.(*ast.Identifier)
		return ok
	}
	return false
}

// function checks a function, method or arrow function, as
// parseFunctionBody does. thisFlags is the scope flags of a function that
// is not an arrow function; isDeclaration registers the name in the outer
// scope (registerFunctionStatementId).
func (k *tsChecker) function(id ast.Node, params []ast.Node, body ast.Node, async, generator, arrow, isMethod bool, thisFlags int, isDeclaration bool) {
	outer := k.fn()
	block, hasBlock := body.(*ast.BlockStatement)
	ownStrict := hasBlock && k.hasUseStrict(block.Body)
	strict := outer.strict || ownStrict
	if id != nil {
		k.checkReservedWord(id.(*ast.Identifier).Name, true)
	}
	f := &tsFunction{strict: strict, async: async, generator: generator, arrow: arrow, hasReturn: true}
	if arrow {
		f.thisFlags = outer.thisFlags
	} else {
		f.thisFlags = thisFlags
		if f.thisFlags == 0 {
			f.thisFlags = tsSfFunction
		}
	}
	simple := true
	for _, p := range params {
		if !tsIsSimpleParam(p) {
			simple = false
		}
	}
	if ownStrict && !simple {
		k.fail("Illegal 'use strict' directive in function with non-simple parameter list.")
	}
	k.fns = append(k.fns, f)
	flags := tsSfFunction
	if arrow {
		flags |= tsSfArrow
	}
	k.enter(flags)
	f.inParams = true
	for i, p := range params {
		if _, ok := p.(*ast.RestElement); ok && i != len(params)-1 {
			k.fail("Rest element must be last element.")
		}
		if id, ok := p.(*ast.Identifier); ok && arrow && id.Name == "this" {
			k.fail("Binding invalid left-hand side in function parameter list.")
		}
		if body != nil {
			switch q := p.(type) {
			case *ast.ArrayPattern:
				if q.Optional {
					k.fail("A binding pattern parameter cannot be optional in an implementation signature.")
				}
			case *ast.ObjectPattern:
				if q.Optional {
					k.fail("A binding pattern parameter cannot be optional in an implementation signature.")
				}
			}
		}
		k.patternExpressions(p)
	}
	f.inParams = false
	if hasBlock {
		k.statements(block.Body)
	} else {
		k.expr(body)
	}
	// Babel declares the parameters after the body (checkParams in
	// parseFunctionBody).
	if body != nil {
		var clashes map[string]bool
		if strict || arrow || isMethod || !simple {
			clashes = map[string]bool{}
		}
		strictModeChanged := hasBlock && !outer.strict && strict
		for _, p := range params {
			k.bindingPattern(p, tsBtVar, clashes, strictModeChanged)
		}
		if strict && id != nil {
			name := id.(*ast.Identifier).Name
			if name == "eval" || name == "arguments" || strictModeChanged && tsIsStrictReserved(name) {
				k.fail("Binding '" + name + "' in strict mode.")
			}
		}
	}
	k.exit()
	k.fns = k.fns[:len(k.fns)-1]
	if isDeclaration && id != nil && body != nil {
		bt := tsBtFunction
		if outer.strict || generator || async {
			if k.treatFunctionsAsVar(k.current()) {
				bt = tsBtVar
			} else {
				bt = tsBtLexical
			}
		}
		k.declareName(id.(*ast.Identifier).Name, bt)
	}
}

// class checks a class. Class code is strict.
func (k *tsChecker) class(superClass, typeParams, body ast.Node, abstract bool) {
	outer := k.fn()
	saved := outer.strict
	outer.strict = true
	defer func() { outer.strict = saved }()
	k.typeParameters(typeParams, true, true)
	k.expr(superClass)
	derived := superClass != nil
	cls := &tsClass{privateNames: map[string]bool{}}
	members := body.(*ast.ClassBody).Body
	// The whole class body declares its private names, whatever the order
	// of the members.
	seen := map[string]string{}
	for _, m := range members {
		key, kind, static := tsClassMemberKey(m)
		p, ok := key.(*ast.PrivateIdentifier)
		if !ok {
			continue
		}
		if p.Name == "constructor" {
			k.fail("Classes may not have a private field named '#constructor'.")
		}
		tag := kind
		if static {
			tag = "static " + kind
		}
		if prev, dup := seen[p.Name]; dup {
			pair := prev == "get" && tag == "set" || prev == "set" && tag == "get" ||
				prev == "static get" && tag == "static set" || prev == "static set" && tag == "static get"
			if !pair {
				k.fail("Duplicate private name #" + p.Name + ".")
			}
		}
		seen[p.Name] = tag
		cls.privateNames[p.Name] = true
	}
	k.classes = append(k.classes, cls)
	k.enter(tsSfClass | tsSfSuper)
	for _, m := range members {
		if k.err != "" {
			break
		}
		k.classMember(m, derived, abstract)
	}
	k.exit()
	k.classes = k.classes[:len(k.classes)-1]
}

func tsClassMemberKey(m ast.Node) (ast.Node, string, bool) {
	switch m := m.(type) {
	case *ast.MethodDefinition:
		return m.Key, m.Kind, m.Static
	case *ast.TSAbstractMethodDefinition:
		return m.Key, m.Kind, m.Static
	case *ast.PropertyDefinition:
		return m.Key, "field", m.Static
	case *ast.TSAbstractPropertyDefinition:
		return m.Key, "field", m.Static
	case *ast.AccessorProperty:
		return m.Key, "field", m.Static
	}
	return nil, "", false
}

func (k *tsChecker) keyName(key ast.Node, computed bool) string {
	if computed {
		return ""
	}
	switch kk := key.(type) {
	case *ast.Identifier:
		return kk.Name
	case *ast.Literal:
		if s, ok := kk.Value.(string); ok {
			return s
		}
	}
	return ""
}

func (k *tsChecker) classMember(m ast.Node, derived, abstractClass bool) {
	switch m := m.(type) {
	case *ast.AccessorProperty, *ast.TSAbstractAccessorProperty:
		k.fail(`This experimental syntax requires enabling the parser plugin: "decoratorAutoAccessors".`)
	case *ast.MethodDefinition:
		k.method(m.Key, m.Value, m.Kind, m.Computed, m.Static, m.Override, m.Optional, derived)
	case *ast.TSAbstractMethodDefinition:
		if !abstractClass {
			k.fail("Abstract methods can only appear within an abstract class.")
		}
		if _, ok := m.Value.(*ast.FunctionExpression); ok {
			k.fail("Method '" + k.keyName(m.Key, m.Computed) + "' cannot have an implementation because it is marked abstract.")
		}
		k.method(m.Key, m.Value, m.Kind, m.Computed, m.Static, m.Override, m.Optional, derived)
	case *ast.PropertyDefinition:
		k.property(m.Key, m.Value, m.Computed, m.Static, m.Declare, m.Override, false, derived)
	case *ast.TSAbstractPropertyDefinition:
		k.property(m.Key, m.Value, m.Computed, m.Static, m.Declare, m.Override, true, derived)
	case *ast.StaticBlock:
		f := &tsFunction{strict: true, thisFlags: tsSfClass | tsSfStaticBlock | tsSfSuper, staticBlock: true}
		k.fns = append(k.fns, f)
		k.enter(tsSfClass | tsSfStaticBlock | tsSfSuper)
		k.statements(m.Body)
		k.exit()
		k.fns = k.fns[:len(k.fns)-1]
	}
}

func (k *tsChecker) method(key, value ast.Node, kind string, computed, static, override, optional, derived bool) {
	if computed {
		k.expr(key)
	}
	if override && !derived {
		k.fail("This member cannot have an 'override' modifier because its containing class does not extend another class.")
	}
	name := k.keyName(key, computed)
	if !static && name == "constructor" && (kind == "get" || kind == "set") {
		k.fail("Class constructor may not be an accessor.")
	}
	var params []ast.Node
	var body, typeParams ast.Node
	var async, generator bool
	switch f := value.(type) {
	case *ast.FunctionExpression:
		params, body, typeParams, async, generator = f.Params, f.Body, f.TypeParameters, f.Async, f.Generator
	case *ast.TSEmptyBodyFunctionExpression:
		params, typeParams, async, generator = f.Params, f.TypeParameters, f.Async, f.Generator
	}
	if optional && typeParams != nil {
		k.fail("Unexpected token")
	}
	isCtor := kind == "constructor"
	if isCtor {
		if async {
			k.fail("Constructor can't be an async function.")
		}
		if generator {
			k.fail("Constructor can't be a generator.")
		}
		if typeParams != nil {
			k.fail("Type parameters cannot appear on a constructor declaration.")
		}
	} else {
		k.typeParameters(typeParams, false, true)
	}
	k.accessorArity(kind, params)
	if body == nil {
		return
	}
	flags := tsSfFunction | tsSfSuper | tsSfClass
	if isCtor && derived {
		flags |= tsSfDirectSuper
	}
	k.function(nil, params, body, async, generator, false, true, flags, false)
}

func (k *tsChecker) accessorArity(kind string, params []ast.Node) {
	n := 0
	for _, p := range params {
		if id, ok := p.(*ast.Identifier); ok && id.Name == "this" {
			continue
		}
		n++
	}
	switch kind {
	case "get":
		if n != 0 {
			k.fail("A 'get' accessor must not have any formal parameters.")
		}
	case "set":
		if n != 1 {
			k.fail("A 'set' accessor must have exactly one formal parameter.")
		} else if _, ok := params[len(params)-1].(*ast.RestElement); ok {
			k.fail("A 'set' accessor function argument must not be a rest parameter.")
		}
	}
}

func (k *tsChecker) property(key, value ast.Node, computed, static, declare, override, abstract, derived bool) {
	if computed {
		k.expr(key)
	}
	if override && !derived {
		k.fail("This member cannot have an 'override' modifier because its containing class does not extend another class.")
	}
	name := k.keyName(key, computed)
	if _, private := key.(*ast.PrivateIdentifier); !private && !static && name == "constructor" {
		k.fail("Classes may not have a field named 'constructor'.")
	}
	if value == nil {
		return
	}
	if declare || k.ambient > 0 {
		k.fail("Initializers are not allowed in ambient contexts.")
	}
	if abstract {
		k.fail("Property '" + name + "' cannot have an initializer because it is marked abstract.")
	}
	f := &tsFunction{strict: true, thisFlags: tsSfClass | tsSfSuper}
	k.fns = append(k.fns, f)
	k.enter(tsSfClass | tsSfSuper)
	k.expr(value)
	k.exit()
	k.fns = k.fns[:len(k.fns)-1]
}

func (k *tsChecker) privateReference(name string) {
	for i := len(k.classes) - 1; i >= 0; i-- {
		if k.classes[i].privateNames[name] {
			return
		}
	}
	k.fail("Private name #" + name + " is not defined.")
}

func (k *tsChecker) exprs(list []ast.Node) {
	for _, e := range list {
		k.expr(e)
	}
}

func (k *tsChecker) expr(n ast.Node) {
	if k.err != "" || n == nil {
		return
	}
	f := k.fn()
	switch e := n.(type) {
	case *ast.Identifier:
		k.checkReservedWord(e.Name, false)
	case *ast.Literal:
		k.literal(e)
	case *ast.Super:
		if k.thisFlags()&tsSfSuper == 0 {
			k.fail("'super' is only allowed in object methods and classes.")
		}
	case *ast.TemplateLiteral:
		k.exprs(e.Expressions)
	case *ast.TaggedTemplateExpression:
		k.expr(e.Tag)
		k.expr(e.Quasi)
	case *ast.ArrayExpression:
		k.exprs(e.Elements)
	case *ast.ObjectExpression:
		protos := 0
		for _, p := range e.Properties {
			switch p := p.(type) {
			case *ast.SpreadElement:
				k.expr(p.Argument)
			case *ast.Property:
				if p.Computed {
					k.expr(p.Key)
				}
				k.privateKey(p.Key)
				if p.Method || p.Kind == "get" || p.Kind == "set" {
					fn := p.Value.(*ast.FunctionExpression)
					valueStart, _ := tsRange(fn)
					if p.Optional || k.c.unit(k.c.prevToken(valueStart)) == '!' {
						// "{ m?() {} }" and "{ m!() {} }", which TypeScript
						// parses; typescript-estree leaves out the "!"
						k.fail(`Unexpected token, expected ","`)
					}
					k.typeParameters(fn.TypeParameters, false, true)
					k.accessorArity(p.Kind, fn.Params)
					k.function(nil, fn.Params, fn.Body, fn.Async, fn.Generator, false, true, tsSfFunction|tsSfSuper, false)
					continue
				}
				if _, ok := p.Value.(*ast.AssignmentPattern); ok {
					k.fail("Invalid shorthand property initializer.")
				}
				if !p.Shorthand && k.keyName(p.Key, p.Computed) == "__proto__" {
					protos++
					if protos > 1 {
						k.fail("Redefinition of __proto__ property.")
					}
				}
				k.expr(p.Value)
			}
		}
	case *ast.FunctionExpression:
		k.typeParameters(e.TypeParameters, false, true)
		k.function(e.ID, e.Params, e.Body, e.Async, e.Generator, false, false, tsSfFunction, false)
	case *ast.ArrowFunctionExpression:
		k.typeParameters(e.TypeParameters, false, true)
		k.function(nil, e.Params, e.Body, e.Async, false, true, false, 0, false)
	case *ast.ClassExpression:
		if e.ID != nil {
			k.checkReservedWord(e.ID.(*ast.Identifier).Name, true)
		}
		k.class(e.SuperClass, e.TypeParameters, e.Body, e.Abstract)
	case *ast.MemberExpression:
		k.expr(e.Object)
		if p, ok := e.Property.(*ast.PrivateIdentifier); ok {
			k.privateReference(p.Name)
		} else if e.Computed {
			k.expr(e.Property)
		}
	case *ast.CallExpression:
		if _, ok := e.Callee.(*ast.Super); ok {
			if k.thisFlags()&tsSfDirectSuper == 0 {
				k.fail("`super()` is only valid inside a class constructor of a subclass. Maybe a typo in the method name ('constructor') or not extending another class?")
			}
		} else {
			k.expr(e.Callee)
		}
		k.exprs(e.Arguments)
	case *ast.NewExpression:
		k.expr(e.Callee)
		k.exprs(e.Arguments)
	case *ast.ImportExpression:
		k.expr(e.Source)
		k.expr(e.Options)
	case *ast.ChainExpression:
		k.expr(e.Expression)
	case *ast.MetaProperty:
		switch e.Meta.(*ast.Identifier).Name {
		case "new":
			if k.thisFlags()&tsSfNewTarget == 0 {
				k.fail("`new.target` can only be used in functions or class properties.")
			}
		case "import":
			k.sawESM = true
		}
	case *ast.SequenceExpression:
		k.exprs(e.Expressions)
	case *ast.UnaryExpression:
		if e.Operator == "delete" && k.strict() {
			if _, ok := e.Argument.(*ast.Identifier); ok {
				k.fail("Deleting local variable in strict mode.")
			}
		}
		k.expr(e.Argument)
	case *ast.UpdateExpression:
		k.assignTarget(e.Argument)
	case *ast.BinaryExpression:
		if p, ok := e.Left.(*ast.PrivateIdentifier); ok {
			k.privateReference(p.Name)
		} else {
			k.expr(e.Left)
		}
		k.expr(e.Right)
	case *ast.LogicalExpression:
		k.expr(e.Left)
		k.expr(e.Right)
	case *ast.AssignmentExpression:
		k.assignTarget(e.Left)
		k.expr(e.Right)
	case *ast.ConditionalExpression:
		k.expr(e.Test)
		k.expr(e.Consequent)
		k.expr(e.Alternate)
	case *ast.YieldExpression:
		if f.inParams {
			k.fail("Yield expression is not allowed in formal parameters.")
		}
		k.expr(e.Argument)
	case *ast.AwaitExpression:
		switch {
		case f.inParams && f.async:
			k.fail("'await' is not allowed in async function parameters.")
		case k.inAsync():
		case k.atTopLevel() && k.module:
			if !k.c.ambiguousAfterAwait(e) {
				k.sawESM = true
			}
		default:
			k.fail("'await' is only allowed within async functions.")
		}
		k.expr(e.Argument)
	case *ast.SpreadElement:
		k.expr(e.Argument)
	case *ast.JSXElement:
		o := e.OpeningElement.(*ast.JSXOpeningElement)
		for _, a := range o.Attributes {
			switch a := a.(type) {
			case *ast.JSXAttribute:
				k.jsxChild(a.Value)
			case *ast.JSXSpreadAttribute:
				k.expr(a.Argument)
			}
		}
		for _, ch := range e.Children {
			k.jsxChild(ch)
		}
	case *ast.JSXFragment:
		for _, ch := range e.Children {
			k.jsxChild(ch)
		}
	case *ast.TSAsExpression:
		k.expr(e.Expression)
	case *ast.TSSatisfiesExpression:
		k.expr(e.Expression)
	case *ast.TSNonNullExpression:
		k.expr(e.Expression)
	case *ast.TSInstantiationExpression:
		k.expr(e.Expression)
	case *ast.TSTypeAssertion:
		// With the jsx plugin, Babel reads <T> at the start of an expression
		// as JSX or as the type parameters of an arrow function.
		k.fail("Unexpected token")
	case *ast.ArrayPattern, *ast.ObjectPattern, *ast.AssignmentPattern, *ast.RestElement:
		k.assignTarget(e)
	}
}

func (k *tsChecker) jsxChild(n ast.Node) {
	switch e := n.(type) {
	case *ast.JSXExpressionContainer:
		if _, empty := e.Expression.(*ast.JSXEmptyExpression); !empty {
			k.expr(e.Expression)
		}
	case *ast.JSXSpreadChild:
		k.expr(e.Expression)
	case *ast.JSXElement, *ast.JSXFragment:
		k.expr(e)
	}
}

// literal checks a literal: the flags of a regular expression, and the
// legacy octal forms that strict code does not allow.
func (k *tsChecker) literal(l *ast.Literal) {
	start, end := tsRange(l)
	raw := k.c.text(start, end)
	if l.Regex != nil {
		seen := map[rune]bool{}
		for _, f := range l.Regex.Flags {
			if !strings.ContainsRune("dgimsuyv", f) {
				k.fail("Invalid regular expression flag.")
			} else if seen[f] {
				k.fail("Duplicate regular expression flag.")
			}
			seen[f] = true
		}
		if seen['u'] && seen['v'] {
			k.fail("The 'u' and 'v' regular expression flags cannot be enabled at the same time.")
		}
		return
	}
	if !k.strict() {
		return
	}
	if _, ok := l.Value.(float64); ok && l.Bigint == "" && len(raw) > 1 && raw[0] == '0' && raw[1] >= '0' && raw[1] <= '9' {
		k.fail("Legacy octal literals are not allowed in strict mode.")
	}
	if _, ok := l.Value.(string); ok && strings.Contains(raw, `\`) {
		for i := 0; i+1 < len(raw); i++ {
			if raw[i] != '\\' {
				continue
			}
			d := raw[i+1]
			if d >= '1' && d <= '9' || d == '0' && i+2 < len(raw) && raw[i+2] >= '0' && raw[i+2] <= '9' {
				k.fail("Octal escape sequences are not allowed in strict mode.")
			}
			i++
		}
	}
}
