// Package scope is a port of eslint-scope, the scope analyzer of ESLint,
// for syntax trees from skyfire's estree package.
//
// Analyze runs one of two analyses:
//
//   - eslint-scope 8.4.0, which ESLint 9.39.5 runs for trees from espree
//     (ESLintOptions);
//   - eslint-scope 5.1.1 with the Referencer subclass of
//     @babel/eslint-parser 7.29.7 (analyze-scope.cjs), which the upstream
//     code analyzer uses for JavaScript files because it parses them with
//     @babel/eslint-parser (BabelOptions).
//
// The types mirror eslint-scope's classes so that rules port line by line:
// ScopeManager, Scope, Variable, Reference and Definition. Every list keeps
// the order of the JavaScript arrays. eslint.go holds the parts of ESLint's
// SourceCode that change or read the analysis: the configured and /* global
// */ globals, markVariableAsUsed, getScope and isGlobalReference.
package scope

import (
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Options configures Analyze. The zero value is eslint-scope's default:
// ecmaVersion 5 and sourceType "script".
type Options struct {
	// Optimistic resolves references in dynamic scopes statically.
	Optimistic bool
	// Directive looks for DirectiveStatement nodes when it finds strict
	// mode (eslint-scope 5.1.1 only).
	Directive bool
	// IgnoreEval ignores direct calls to eval.
	IgnoreEval bool
	// NodejsScope creates a function scope for the Program, as for
	// CommonJS modules.
	NodejsScope bool
	// ImpliedStrict makes the global scope strict (ecmaVersion 5 and
	// later).
	ImpliedStrict bool
	// SourceType is "script" (the default), "module" or "commonjs".
	SourceType string
	// EcmaVersion is the ECMAScript version; 0 means 5.
	EcmaVersion int
	// JSX creates references for JSX identifiers (eslint-scope 8.4.0
	// only; ESLint does not set it).
	JSX bool
	// ChildVisitorKeys lists the child properties to visit for node types
	// that the analysis has no handler for. Nil selects the keys that
	// ESLint (or @babel/eslint-parser when Babel is set) passes.
	ChildVisitorKeys map[string][]string
	// Babel selects the analysis of @babel/eslint-parser: eslint-scope
	// 5.1.1 with Babel's Referencer.
	Babel bool
}

// ESLintOptions returns the options that ESLint 9.39.5 passes to
// eslint-scope for a tree from espree (analyzeScope in
// lib/languages/js/index.js). ecmaVersion is the normalized
// languageOptions.ecmaVersion (2026 for "latest").
func ESLintOptions(ecmaVersion int, sourceType string, globalReturn, impliedStrict bool) Options {
	if sourceType == "" {
		sourceType = "script"
	}
	return Options{
		IgnoreEval:    true,
		NodejsScope:   globalReturn,
		ImpliedStrict: impliedStrict,
		EcmaVersion:   ecmaVersion,
		SourceType:    sourceType,
	}
}

// BabelOptions returns the options that @babel/eslint-parser 7.29.7
// passes to eslint-scope 5.1.1. sourceType is the sourceType of the parsed
// Program ("module" unless parserOptions.sourceType is "script");
// globalReturn is parserOptions.ecmaFeatures.globalReturn.
func BabelOptions(sourceType string, globalReturn bool) Options {
	return Options{
		IgnoreEval:  true,
		NodejsScope: sourceType == "script" && globalReturn,
		SourceType:  sourceType,
		// @babel/eslint-parser passes parserOptions.ecmaVersion, which
		// only matters as far as it is 6 or more.
		EcmaVersion: 2026,
		Babel:       true,
	}
}

// ScopeManager holds the result of the analysis (eslint-scope's
// ScopeManager).
type ScopeManager struct {
	// Scopes holds every scope in the order of creation; Scopes[0] is the
	// global scope.
	Scopes      []*Scope
	GlobalScope *Scope

	nodeToScope       map[ast.Node][]*Scope
	currentScope      *Scope
	options           Options
	declaredVariables map[ast.Node][]*Variable
	getScopeCache     map[ast.Node]*Scope

	// ts is set for the TypeScript scope manager (AnalyzeTS).
	ts        bool
	tsOptions TSOptions
}

func newScopeManager(options Options) *ScopeManager {
	if options.EcmaVersion == 0 {
		options.EcmaVersion = 5
	}
	if options.SourceType == "" {
		options.SourceType = "script"
	}
	if options.ChildVisitorKeys == nil {
		if options.Babel {
			options.ChildVisitorKeys = babelChildVisitorKeys
		} else {
			options.ChildVisitorKeys = espreeChildVisitorKeys
		}
	}
	return &ScopeManager{
		nodeToScope:       map[ast.Node][]*Scope{},
		options:           options,
		declaredVariables: map[ast.Node][]*Variable{},
	}
}

// Analyze analyzes the scopes of program. It returns an error where
// eslint-scope throws one: for an import declaration in a script.
func Analyze(program *ast.Program, options Options) (sm *ScopeManager, err error) {
	sm = newScopeManager(options)
	defer func() {
		if v := recover(); v != nil {
			e, ok := v.(*analysisError)
			if !ok {
				panic(v)
			}
			sm, err = nil, e
		}
	}()
	newReferencer(sm).visit(program)
	if sm.currentScope != nil {
		return nil, &analysisError{"currentScope should be null."}
	}
	return sm, nil
}

// Options returns the options of the analysis.
func (sm *ScopeManager) Options() Options {
	return sm.options
}

// IsGlobalReturn reports whether the Program has a function scope, as for
// CommonJS modules.
func (sm *ScopeManager) IsGlobalReturn() bool {
	if sm.ts {
		return sm.tsOptions.GlobalReturn
	}
	if sm.options.Babel {
		return sm.options.NodejsScope
	}
	return sm.options.NodejsScope || sm.options.SourceType == "commonjs"
}

// IsModule reports whether the source type is module.
func (sm *ScopeManager) IsModule() bool {
	if sm.ts {
		return sm.tsOptions.SourceType == "module"
	}
	return sm.options.SourceType == "module"
}

// IsImpliedStrict reports whether the impliedStrict option is set.
func (sm *ScopeManager) IsImpliedStrict() bool {
	if sm.ts {
		return sm.tsOptions.ImpliedStrict
	}
	return sm.options.ImpliedStrict
}

// IsStrictModeSupported reports whether ecmaVersion is 5 or later. It is
// always true for the TypeScript scope manager.
func (sm *ScopeManager) IsStrictModeSupported() bool {
	return sm.ts || sm.options.EcmaVersion >= 5
}

func (sm *ScopeManager) isES6() bool {
	return sm.ts || sm.options.EcmaVersion >= 6
}

func (sm *ScopeManager) isJSXEnabled() bool {
	return sm.options.JSX && !sm.options.Babel
}

func (sm *ScopeManager) isVariableScopeType(typ string) bool {
	if sm.ts {
		switch typ {
		case TypeClassFieldInitializer, TypeClassStaticBlock, TypeFunction, TypeGlobal, TypeModule, TypeTSModule:
			return true
		}
		return false
	}
	switch typ {
	case TypeGlobal, TypeModule, TypeFunction:
		return true
	case TypeClassFieldInitializer, TypeClassStaticBlock:
		return !sm.options.Babel
	}
	return false
}

// GetDeclaredVariables returns the variables that node declares: a
// VariableDeclaration, VariableDeclarator, function, class, CatchClause,
// import declaration or import specifier.
func (sm *ScopeManager) GetDeclaredVariables(node ast.Node) []*Variable {
	return sm.declaredVariables[node]
}

// Acquire returns the scope that node creates, or nil. When node creates
// several scopes, it returns the outermost one, or the innermost one when
// inner is true, skipping function expression name scopes.
func (sm *ScopeManager) Acquire(node ast.Node, inner bool) *Scope {
	predicate := func(s *Scope) bool {
		return !(s.Type == TypeFunction && s.FunctionExpressionScope)
	}
	scopes := sm.nodeToScope[node]
	if len(scopes) == 0 {
		return nil
	}
	if len(scopes) == 1 {
		return scopes[0]
	}
	if inner {
		for i := len(scopes) - 1; i >= 0; i-- {
			if predicate(scopes[i]) {
				return scopes[i]
			}
		}
	} else {
		for _, s := range scopes {
			if predicate(s) {
				return s
			}
		}
	}
	return nil
}

// AcquireAll returns every scope that node creates, outermost first.
func (sm *ScopeManager) AcquireAll(node ast.Node) []*Scope {
	return sm.nodeToScope[node]
}

// Release returns the scope that encloses the scopes node creates.
func (sm *ScopeManager) Release(node ast.Node, inner bool) *Scope {
	scopes := sm.nodeToScope[node]
	if len(scopes) > 0 {
		s := scopes[0].Upper
		if s == nil {
			return nil
		}
		return sm.Acquire(s.Block, inner)
	}
	return nil
}

func (sm *ScopeManager) registerScope(s *Scope) {
	sm.Scopes = append(sm.Scopes, s)
	sm.nodeToScope[s.Block] = append(sm.nodeToScope[s.Block], s)
}

func (sm *ScopeManager) nestScope(s *Scope) *Scope {
	if s.class == classGlobal {
		if sm.currentScope != nil {
			panic("scope: global scope nested in another scope")
		}
		sm.GlobalScope = s
	}
	sm.currentScope = s
	return s
}

func (sm *ScopeManager) nestGlobalScope(node ast.Node) *Scope {
	s := newScope(sm, TypeGlobal, nil, node, false, classGlobal)
	s.Implicit = &ImplicitGlobals{Set: map[string]*Variable{}}
	return sm.nestScope(s)
}

func (sm *ScopeManager) nestBlockScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeBlock, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestFunctionScope(node ast.Node, isMethodDefinition bool) *Scope {
	s := newScope(sm, TypeFunction, sm.currentScope, node, isMethodDefinition, classFunction)
	// Arrow functions have no arguments object (ECMAScript 9.2.13,
	// FunctionDeclarationInstantiation).
	if node.Type() != "ArrowFunctionExpression" {
		s.defineArguments()
	}
	return sm.nestScope(s)
}

func (sm *ScopeManager) nestForScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeFor, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestCatchScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeCatch, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestWithScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeWith, sm.currentScope, node, false, classWith))
}

func (sm *ScopeManager) nestClassScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeClass, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestSwitchScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeSwitch, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestModuleScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeModule, sm.currentScope, node, false, classBase))
}

func (sm *ScopeManager) nestFunctionExpressionNameScope(node ast.Node) *Scope {
	s := newScope(sm, TypeFunctionExpressionName, sm.currentScope, node, false, classBase)
	id := childNode(node, "id")
	s.define(id, newDefinition(DefFunctionName, id, node, nil, -1, ""))
	s.FunctionExpressionScope = true
	return sm.nestScope(s)
}

func (sm *ScopeManager) nestClassFieldInitializerScope(node ast.Node) *Scope {
	if sm.options.Babel {
		// @babel/eslint-parser creates a base Scope of type "function"
		// because eslint-scope 5.1.1 has no class field initializer scope.
		return sm.nestScope(newScope(sm, TypeFunction, sm.currentScope, node, true, classBase))
	}
	return sm.nestScope(newScope(sm, TypeClassFieldInitializer, sm.currentScope, node, !sm.ts, classBase))
}

func (sm *ScopeManager) nestClassStaticBlockScope(node ast.Node) *Scope {
	return sm.nestScope(newScope(sm, TypeClassStaticBlock, sm.currentScope, node, !sm.ts, classBase))
}

// MergeVisitorKeys returns base with the entries of override over it, as
// esrecurse merges the childVisitorKeys option over estraverse's keys.
func MergeVisitorKeys(base, override map[string][]string) map[string][]string {
	out := make(map[string][]string, len(base)+len(override))
	for k, v := range base {
		out[k] = v
	}
	for k, v := range override {
		out[k] = v
	}
	return out
}
