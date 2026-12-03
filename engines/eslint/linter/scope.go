package linter

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// AnalyzeScope runs the scope analysis that the parser of a file's
// language options gives ESLint: @typescript-eslint/scope-manager for
// TypeScript, @babel/eslint-parser's analysis for Babel trees and
// eslint-scope for espree trees.
func AnalyzeScope(program *ast.Program, options *LanguageOptions) (*scope.ScopeManager, error) {
	ecmaFeatures, _ := options.ParserOptions["ecmaFeatures"].(map[string]any)
	globalReturn, _ := ecmaFeatures["globalReturn"].(bool)
	impliedStrict, _ := ecmaFeatures["impliedStrict"].(bool)
	switch {
	case options.Parser.TypeScript:
		tsOptions := scope.TSOptions{GlobalReturn: globalReturn, ImpliedStrict: impliedStrict, SourceType: options.Parser.SourceType}
		if tsOptions.SourceType == "" {
			tsOptions.SourceType = "module"
		}
		if pragma, ok := options.ParserOptions["jsxPragma"]; ok {
			name, _ := pragma.(string)
			tsOptions.JSXPragma = &name
		}
		if fragment, ok := options.ParserOptions["jsxFragmentName"].(string); ok {
			tsOptions.JSXFragmentName = fragment
		}
		if libs, ok := options.ParserOptions["lib"].([]any); ok {
			tsOptions.Lib = []string{}
			for _, l := range libs {
				if s, ok := l.(string); ok {
					tsOptions.Lib = append(tsOptions.Lib, s)
				}
			}
		}
		return scope.AnalyzeTS(program, tsOptions)
	case options.Parser.Flavor == estree.FlavorBabel:
		return scope.Analyze(program, scope.BabelOptions(program.SourceType, globalReturn))
	}
	sourceType := options.SourceType
	if sourceType == "" {
		sourceType = "script"
	}
	return scope.Analyze(program, scope.ESLintOptions(options.EcmaVersion, sourceType, globalReturn, impliedStrict))
}

// scopeLanguageOptions returns the language options the scope analysis of
// a file reads: for a TypeScript file with a program, the parser options
// with lib, jsxPragma and jsxFragmentName taken from the program's compiler
// options where they leave them unset, as parseForESLint of
// @typescript-eslint/parser sets them for its scope analysis only. A null
// lib counts as unset; a null jsxPragma or jsxFragmentName is kept. Without
// jsxFactory, jsx set to react-jsx or react-jsxdev makes jsxPragma null.
func scopeLanguageOptions(options *LanguageOptions, program *ProgramScope) *LanguageOptions {
	if program == nil || !options.Parser.TypeScript {
		return options
	}
	parserOptions := make(map[string]any, len(options.ParserOptions)+3)
	for k, v := range options.ParserOptions {
		parserOptions[k] = v
	}
	if parserOptions["lib"] == nil {
		lib := make([]any, len(program.Lib))
		for i, l := range program.Lib {
			lib[i] = l
		}
		parserOptions["lib"] = lib
	}
	if _, ok := parserOptions["jsxPragma"]; !ok {
		if program.JSXPragma != "" {
			parserOptions["jsxPragma"] = program.JSXPragma
		} else if program.AutomaticJSXRuntime {
			parserOptions["jsxPragma"] = nil
		}
	}
	if _, ok := parserOptions["jsxFragmentName"]; !ok && program.JSXFragmentName != "" {
		parserOptions["jsxFragmentName"] = program.JSXFragmentName
	}
	copied := *options
	copied.ParserOptions = parserOptions
	return &copied
}

// ScopeManager returns the scope analysis of the file, or nil when the
// linter ran without it.
func (sc *SourceCode) ScopeManager() *scope.ScopeManager { return sc.scopeManager }

func (sc *SourceCode) requireScope() *scope.ScopeManager {
	if sc.scopeManager == nil {
		panic(TypeError("Scope analysis is not available for this file."))
	}
	return sc.scopeManager
}

// GetScope returns the innermost scope that contains node.
func (sc *SourceCode) GetScope(node ast.Node) *scope.Scope {
	if node == nil {
		panic(TypeError("Missing required argument: node."))
	}
	return sc.requireScope().GetScope(node)
}

// GetDeclaredVariables returns the variables node declares.
func (sc *SourceCode) GetDeclaredVariables(node ast.Node) []*scope.Variable {
	return sc.requireScope().GetDeclaredVariables(node)
}

// IsGlobalReference reports whether node is an identifier that refers to a
// global variable that the code does not declare.
func (sc *SourceCode) IsGlobalReference(node ast.Node) bool {
	if node == nil {
		panic(TypeError("Missing required argument: node."))
	}
	return sc.requireScope().IsGlobalReference(node)
}

// MarkVariableAsUsed marks the variable name in the scope of refNode (the
// Program when nil) or an enclosing scope as used, and reports whether it
// found one.
func (sc *SourceCode) MarkVariableAsUsed(name string, refNode ast.Node) bool {
	return sc.requireScope().MarkVariableAsUsed(sc.AST, name, refNode)
}

// normalizeConfigGlobal normalizes the value of a configured global or of
// a /* global */ comment.
func normalizeConfigGlobal(value any) (string, error) {
	v, err := scope.NormalizeConfigGlobal(value)
	if err != nil {
		return "", TypeError(err.Error())
	}
	return v, nil
}

// ApplyLanguageOptions records the globals of the configuration: those of
// the ECMAScript version, of CommonJS for "commonjs" files and the
// configured ones. Finalize adds them to the global scope.
func (sc *SourceCode) ApplyLanguageOptions(options *LanguageOptions) {
	sc.configGlobals = scope.ConfigGlobals(options.EcmaVersion, options.SourceType, options.Globals)
}

// Finalize adds the configured and inline globals to the global scope and
// marks the /* exported */ variables, when there is a scope analysis.
func (sc *SourceCode) Finalize() error {
	if sc.scopeManager == nil {
		return nil
	}
	var inline []scope.InlineGlobal
	for _, id := range sc.inlineGlobalIDs {
		g := sc.inlineGlobals[id]
		var comments []*ast.Comment
		for _, c := range g.comments {
			comments = append(comments, sc.astComment(c))
		}
		inline = append(inline, scope.InlineGlobal{Name: id, Value: g.value, Comments: comments})
	}
	scope.AddDeclaredGlobals(sc.scopeManager.GlobalScope, sc.configGlobals, inline)
	scope.MarkExportedVariables(sc.scopeManager.GlobalScope, sc.exported)
	return nil
}

// astComment returns the comment of the syntax tree that a comment token
// was made from.
func (sc *SourceCode) astComment(t *Token) *ast.Comment {
	for i, c := range sc.comments {
		if c == t {
			return &sc.AST.Comments[i]
		}
	}
	return nil
}
