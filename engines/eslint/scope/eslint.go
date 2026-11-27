package scope

import (
	"fmt"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file ports the parts of ESLint 9.39.5's SourceCode
// (lib/languages/js/source-code/source-code.js) that change or read the
// scope analysis.

// Global is a configured global variable. Value is "readonly", "writable"
// or "off".
type Global struct {
	Name  string
	Value string
}

// InlineGlobal is a global declared by /* global */ comments, as ESLint's
// applyInlineConfig collects them: Value is the normalized value of the
// last comment that names it ("readonly" or "writable") and Comments are
// all comments that name it.
type InlineGlobal struct {
	Name     string
	Value    string
	Comments []*ast.Comment
}

// NormalizeConfigGlobal normalizes the value of a global in configuration
// or in a /* global */ comment to "readonly", "writable" or "off". value
// is a bool, a string or nil.
func NormalizeConfigGlobal(value any) (string, error) {
	switch v := value.(type) {
	case nil:
		return "readonly", nil
	case bool:
		if v {
			return "writable", nil
		}
		return "readonly", nil
	case string:
		switch v {
		case "off":
			return "off", nil
		case "true", "writeable", "writable":
			return "writable", nil
		case "false", "readable", "readonly":
			return "readonly", nil
		}
	}
	return "", fmt.Errorf("'%v' is not a valid configuration for a global (use 'readonly', 'writable', or 'off')", value)
}

// MergeGlobals merges lists of globals as Object.assign merges objects: a
// name keeps the position of its first occurrence and takes the value of
// its last.
func MergeGlobals(lists ...[]Global) []Global {
	var out []Global
	index := map[string]int{}
	for _, list := range lists {
		for _, g := range list {
			if i, ok := index[g.Name]; ok {
				out[i].Value = g.Value
				continue
			}
			index[g.Name] = len(out)
			out = append(out, g)
		}
	}
	return out
}

// GlobalsForEcmaVersion returns the built-in globals of an ECMAScript
// version from ESLint's conf/globals.js, or nil for a version it does not
// list.
func GlobalsForEcmaVersion(ecmaVersion int) []Global {
	switch {
	case ecmaVersion == 3 || ecmaVersion == 5:
		return eslintGlobalsByVersion[ecmaVersion]
	case ecmaVersion < 2015:
		return eslintGlobalsByVersion[ecmaVersion+2009]
	}
	return eslintGlobalsByVersion[ecmaVersion]
}

// ConfigGlobals returns the globals that ESLint's applyLanguageOptions
// computes: the built-in globals of ecmaVersion, the CommonJS globals for
// sourceType commonjs, then languageOptions.globals.
func ConfigGlobals(ecmaVersion int, sourceType string, languageGlobals []Global) []Global {
	var commonjs []Global
	if sourceType == "commonjs" {
		commonjs = CommonJSGlobals
	}
	return MergeGlobals(GlobalsForEcmaVersion(ecmaVersion), commonjs, languageGlobals)
}

// AddDeclaredGlobals adds the configured globals and the globals of /*
// global */ comments to the global scope, resolves the references through
// the global scope that they declare and removes them from the implicit
// globals (ESLint's addDeclaredGlobals, which SourceCode.finalize calls).
func AddDeclaredGlobals(globalScope *Scope, configGlobals []Global, inlineGlobals []InlineGlobal) {
	configGlobals = MergeGlobals(configGlobals)
	configValues := make(map[string]string, len(configGlobals))
	var ids []string
	seen := make(map[string]bool, len(configGlobals)+len(inlineGlobals))
	for _, g := range configGlobals {
		configValues[g.Name] = g.Value
		if !seen[g.Name] {
			seen[g.Name] = true
			ids = append(ids, g.Name)
		}
	}
	inline := make(map[string]InlineGlobal, len(inlineGlobals))
	for _, g := range inlineGlobals {
		inline[g.Name] = g
		if !seen[g.Name] {
			seen[g.Name] = true
			ids = append(ids, g.Name)
		}
	}
	for _, id := range ids {
		configValue := ""
		if v, ok := configValues[id]; ok {
			configValue, _ = NormalizeConfigGlobal(v)
		}
		value := configValue
		g, hasInline := inline[id]
		if hasInline && g.Value != "" {
			value = g.Value
		}
		if value == "off" {
			continue
		}
		variable := globalScope.Set[id]
		if variable == nil {
			variable = newVariable(id, globalScope)
			globalScope.Variables = append(globalScope.Variables, variable)
			globalScope.Set[id] = variable
		}
		variable.EslintImplicitGlobalSetting = configValue
		variable.EslintExplicitGlobal = hasInline
		if hasInline {
			variable.EslintExplicitGlobalComments = g.Comments
			if variable.EslintExplicitGlobalComments == nil {
				variable.EslintExplicitGlobalComments = []*ast.Comment{}
			}
		} else {
			variable.EslintExplicitGlobalComments = nil
		}
		writeable := value == "writable"
		variable.Writeable = &writeable
	}

	// Resolve the references through the global scope that the added
	// globals declare.
	through := globalScope.Through[:0:0]
	for _, ref := range globalScope.Through {
		if variable := globalScope.Set[ref.Name()]; variable != nil {
			ref.Resolved = variable
			variable.References = append(variable.References, ref)
			continue
		}
		through = append(through, ref)
	}
	globalScope.Through = through

	// Globals that the configuration or comments declare are not implicit.
	if implicit := globalScope.Implicit; implicit != nil {
		variables := implicit.Variables[:0:0]
		for _, variable := range implicit.Variables {
			if _, ok := globalScope.Set[variable.Name]; ok {
				delete(implicit.Set, variable.Name)
				continue
			}
			variables = append(variables, variable)
		}
		implicit.Variables = variables
		// ESLint filters implicit.left; the TypeScript scope manager names
		// the list leftToBeResolved, which ESLint leaves as it is.
		if globalScope.manager != nil && globalScope.manager.ts {
			return
		}
		left := implicit.Left[:0:0]
		for _, ref := range implicit.Left {
			if _, ok := globalScope.Set[ref.Name()]; !ok {
				left = append(left, ref)
			}
		}
		implicit.Left = left
	}
}

// MarkExportedVariables marks the global variables named in /* exported */
// comments as used and exported.
func MarkExportedVariables(globalScope *Scope, names []string) {
	for _, name := range names {
		if variable := globalScope.Set[name]; variable != nil {
			variable.EslintUsed = true
			variable.EslintExported = true
		}
	}
}

// GetScope returns the innermost scope that contains node (ESLint's
// SourceCode#getScope). For the Program it returns the global scope; for a
// named function expression, its function scope.
func (sm *ScopeManager) GetScope(node ast.Node) *Scope {
	if node == nil {
		panic("scope: GetScope: missing node")
	}
	if s, ok := sm.getScopeCache[node]; ok {
		return s
	}
	if sm.getScopeCache == nil {
		sm.getScopeCache = map[ast.Node]*Scope{}
	}
	// For the Program, take the outermost scope, not the Node.js function
	// scope or the module scope.
	inner := node.Type() != "Program"
	for n := node; n != nil; n = n.GetParent() {
		if s := sm.Acquire(n, inner); s != nil {
			if s.Type == TypeFunctionExpressionName {
				s = s.ChildScopes[0]
			}
			sm.getScopeCache[node] = s
			return s
		}
	}
	sm.getScopeCache[node] = sm.Scopes[0]
	return sm.Scopes[0]
}

// IsGlobalReference reports whether node is an Identifier that refers to
// a global variable that the code does not declare (ESLint's
// SourceCode#isGlobalReference).
func (sm *ScopeManager) IsGlobalReference(node ast.Node) bool {
	id, ok := node.(*ast.Identifier)
	if !ok {
		return false
	}
	variable := sm.Scopes[0].Set[id.Name]
	if variable == nil || len(variable.Defs) > 0 {
		return false
	}
	for _, ref := range variable.References {
		if ref.Identifier == node {
			return true
		}
	}
	return false
}

// MarkVariableAsUsed sets EslintUsed on the variable called name that is
// visible from refNode, or from program when refNode is nil, and reports
// whether it found one (ESLint's SourceCode#markVariableAsUsed).
func (sm *ScopeManager) MarkVariableAsUsed(program *ast.Program, name string, refNode ast.Node) bool {
	if refNode == nil {
		refNode = program
	}
	currentScope := sm.GetScope(refNode)
	initialScope := currentScope
	// In an ES module or a CommonJS module, start from the module or
	// function scope of the Program, which holds the top-level
	// declarations.
	if currentScope.Type == TypeGlobal && len(currentScope.ChildScopes) > 0 && currentScope.ChildScopes[0].Block == ast.Node(program) {
		initialScope = currentScope.ChildScopes[0]
	}
	for s := initialScope; s != nil; s = s.Upper {
		for _, variable := range s.Variables {
			if variable.Name == name {
				variable.EslintUsed = true
				return true
			}
		}
	}
	return false
}
