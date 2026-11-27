package astutils

// This file ports the scope, token and reference helpers of
// @eslint-community/eslint-utils 4.10.1 (MIT License, Copyright (c) 2018
// Toru Nagashima). getStaticValue is in eslint_utils_static.go.

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// GetInnermostScope returns the innermost scope under initialScope whose
// block contains the start of node.
func GetInnermostScope(initialScope *scope.Scope, node ast.Node) *scope.Scope {
	location := node.GetRange()[0]
	s := initialScope
	for {
		found := false
		for _, child := range s.ChildScopes {
			r := child.Block.GetRange()
			if r[0] <= location && location < r[1] {
				s = child
				found = true
				break
			}
		}
		if !found {
			return s
		}
	}
}

// FindVariable finds the variable of a name, starting at initialScope and
// going up.
func FindVariable(initialScope *scope.Scope, name string) *scope.Variable {
	for s := initialScope; s != nil; s = s.Upper {
		if v := s.Set[name]; v != nil {
			return v
		}
	}
	return nil
}

// FindVariableOfNode finds the variable of an Identifier, starting at the
// innermost scope under initialScope that contains the identifier.
func FindVariableOfNode(initialScope *scope.Scope, node ast.Node) *scope.Variable {
	id, ok := node.(*ast.Identifier)
	if !ok || initialScope == nil {
		return nil
	}
	return FindVariable(GetInnermostScope(initialScope, node), id.Name)
}

// GetPropertyName returns the property name of a MemberExpression,
// Property, MethodDefinition or PropertyDefinition, evaluating a computed
// key with GetStringIfConstant. ok is false when the name is unknown.
func GetPropertyName(node ast.Node, initialScope *scope.Scope) (string, bool) {
	var key ast.Node
	computed := false
	switch n := node.(type) {
	case *ast.MemberExpression:
		if n.Computed {
			return GetStringIfConstant(n.Property, initialScope)
		}
		if id, ok := n.Property.(*ast.Identifier); ok {
			return id.Name, true
		}
		return "", false
	case *ast.Property:
		key, computed = n.Key, n.Computed
	case *ast.MethodDefinition:
		key, computed = n.Key, n.Computed
	case *ast.PropertyDefinition:
		key, computed = n.Key, n.Computed
	default:
		return "", false
	}
	if computed {
		return GetStringIfConstant(key, initialScope)
	}
	switch k := key.(type) {
	case *ast.Literal:
		return literalKeyString(k), true
	case *ast.Identifier:
		return k.Name, true
	}
	return "", false
}

// literalKeyString is String(literal.value) for a property key.
func literalKeyString(lit *ast.Literal) string {
	if lit.Regex != nil {
		return "/" + lit.Regex.Pattern + "/" + lit.Regex.Flags
	}
	if lit.Bigint != "" {
		return lit.Bigint
	}
	return ToJSString(lit.Value)
}

// SideEffectOptions are the options of HasSideEffect.
type SideEffectOptions struct {
	ConsiderGetters                bool
	ConsiderImplicitTypeConversion bool
}

var (
	typeConversionBinaryOps = map[string]bool{"==": true, "!=": true, "<": true, "<=": true, ">": true, ">=": true, "<<": true, ">>": true, ">>>": true, "+": true, "-": true, "*": true, "/": true, "%": true, "|": true, "^": true, "&": true, "in": true}
	typeConversionUnaryOps  = map[string]bool{"-": true, "+": true, "!": true, "~": true}
)

// HasSideEffect reports whether evaluating node may have a side effect.
func HasSideEffect(node ast.Node, sc *linter.SourceCode, options SideEffectOptions) bool {
	var keys map[string][]string
	if sc != nil {
		keys = sc.VisitorKeys
	}
	return sideEffectVisit(node, options, keys)
}

func sideEffectVisitChildren(node ast.Node, options SideEffectOptions, keys map[string][]string) bool {
	found := false
	eachChildByKeys(node, keys, func(child ast.Node) bool {
		if sideEffectVisit(child, options, keys) {
			found = true
			return false
		}
		return true
	})
	return found
}

// eachChildByKeys calls f for the children of node under the visitor keys
// of its type, or under the node's own child order when keys has no entry
// for the type, until f returns false.
func eachChildByKeys(node ast.Node, keys map[string][]string, f func(ast.Node) bool) {
	names, ok := keys[node.Type()]
	if !ok {
		stop := false
		node.EachChild(func(c ast.Node) {
			if !stop && !f(c) {
				stop = true
			}
		})
		return
	}
	for _, key := range names {
		v, _ := node.Prop(key)
		switch x := v.(type) {
		case ast.Node:
			if x != nil && !f(x) {
				return
			}
		case []ast.Node:
			for _, c := range x {
				if c != nil && !f(c) {
					return
				}
			}
		}
	}
}

func isNonLiteral(n ast.Node) bool {
	return n == nil || n.Type() != "Literal"
}

func sideEffectVisit(node ast.Node, options SideEffectOptions, keys map[string][]string) bool {
	switch n := node.(type) {
	case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
		return false
	case *ast.AssignmentExpression, *ast.AwaitExpression, *ast.CallExpression, *ast.ImportExpression,
		*ast.NewExpression, *ast.UpdateExpression, *ast.YieldExpression:
		return true
	case *ast.BinaryExpression:
		if options.ConsiderImplicitTypeConversion && typeConversionBinaryOps[n.Operator] &&
			(isNonLiteral(n.Left) || isNonLiteral(n.Right)) {
			return true
		}
	case *ast.MemberExpression:
		if options.ConsiderGetters {
			return true
		}
		if options.ConsiderImplicitTypeConversion && n.Computed && isNonLiteral(n.Property) {
			return true
		}
	case *ast.MethodDefinition:
		if options.ConsiderImplicitTypeConversion && n.Computed && isNonLiteral(n.Key) {
			return true
		}
	case *ast.Property:
		if options.ConsiderImplicitTypeConversion && n.Computed && isNonLiteral(n.Key) {
			return true
		}
	case *ast.PropertyDefinition:
		if options.ConsiderImplicitTypeConversion && n.Computed && isNonLiteral(n.Key) {
			return true
		}
	case *ast.UnaryExpression:
		if n.Operator == "delete" {
			return true
		}
		if options.ConsiderImplicitTypeConversion && typeConversionUnaryOps[n.Operator] && isNonLiteral(n.Argument) {
			return true
		}
	}
	return sideEffectVisitChildren(node, options, keys)
}

// getParentSyntaxParen returns the "(" of the parent syntax around node,
// such as the one of if (a), or nil.
func getParentSyntaxParen(node ast.Node, sc *linter.SourceCode) *linter.Token {
	parent := node.GetParent()
	if parent == nil {
		return nil
	}
	firstParen := func() *linter.Token { return sc.GetFirstToken(parent, linter.Skip(1)) }
	switch p := parent.(type) {
	case *ast.CallExpression:
		if len(p.Arguments) == 1 && p.Arguments[0] == node {
			var after ast.Node = p.Callee
			if p.TypeArguments != nil {
				after = p.TypeArguments
			}
			return sc.GetTokenAfter(after, linter.Filter(IsOpeningParenToken))
		}
	case *ast.NewExpression:
		if len(p.Arguments) == 1 && p.Arguments[0] == node {
			var after ast.Node = p.Callee
			if p.TypeArguments != nil {
				after = p.TypeArguments
			}
			return sc.GetTokenAfter(after, linter.Filter(IsOpeningParenToken))
		}
	case *ast.DoWhileStatement:
		if p.Test == node {
			return sc.GetTokenAfter(p.Body, linter.Filter(IsOpeningParenToken))
		}
	case *ast.IfStatement:
		if p.Test == node {
			return firstParen()
		}
	case *ast.WhileStatement:
		if p.Test == node {
			return firstParen()
		}
	case *ast.ImportExpression:
		if p.Source == node {
			return firstParen()
		}
	case *ast.SwitchStatement:
		if p.Discriminant == node {
			return firstParen()
		}
	case *ast.WithStatement:
		if p.Object == node {
			return firstParen()
		}
	}
	return nil
}

// IsParenthesized reports whether node is enclosed in at least times pairs
// of parentheses that are not the parentheses of its parent's syntax (as
// in if (a)). times must be at least 1.
func IsParenthesized(times int, node ast.Node, sc *linter.SourceCode) bool {
	if node == nil || node.GetParent() == nil {
		return false
	}
	if c, ok := node.GetParent().(*ast.CatchClause); ok && c.Param == node {
		return false
	}
	var left, right linter.Ranged = node, node
	syntaxParen := getParentSyntaxParen(node, sc)
	for {
		l, r := sc.GetTokenBefore(left), sc.GetTokenAfter(right)
		left, right = l, r
		if l == nil || r == nil || !IsOpeningParenToken(l) || !IsClosingParenToken(r) || l == syntaxParen {
			break
		}
		times--
		if times <= 0 {
			break
		}
	}
	return times == 0
}

// ReferenceType is the kind of a tracked reference.
type ReferenceType int

// The kinds of tracked references.
const (
	Read ReferenceType = iota + 1
	Call
	Construct
)

// TraceMap is a trace map of ReferenceTracker: the information to report
// when the traced value is read, called or constructed (nil to not report
// it), whether a module is an ES module (ReferenceTracker.ESM), and the
// trace maps of its properties in the order of Keys.
type TraceMap struct {
	Read, Call, Construct any
	ESM                   bool
	Keys                  []string
	Props                 map[string]*TraceMap
}

// Prop returns the trace map of a property, creating it.
func (m *TraceMap) Prop(key string) *TraceMap {
	if m.Props == nil {
		m.Props = map[string]*TraceMap{}
	}
	if p, ok := m.Props[key]; ok {
		return p
	}
	p := &TraceMap{}
	m.Props[key] = p
	m.Keys = append(m.Keys, key)
	return p
}

func (m *TraceMap) has(key string) bool {
	_, ok := m.Props[key]
	return ok
}

// TrackedReference is a reference that ReferenceTracker found.
type TrackedReference struct {
	Node ast.Node
	Path []string
	Type ReferenceType
	Info any
}

// ReferenceTracker finds the references of global variables, CommonJS
// modules and ES modules and their properties.
type ReferenceTracker struct {
	globalScope       *scope.Scope
	legacy            bool
	globalObjectNames []string
	variableStack     []*scope.Variable
}

// NewReferenceTracker returns a tracker in "strict" mode with the global
// object names global, globalThis, self and window.
func NewReferenceTracker(globalScope *scope.Scope) *ReferenceTracker {
	return &ReferenceTracker{globalScope: globalScope, globalObjectNames: []string{"global", "globalThis", "self", "window"}}
}

// SetLegacyMode sets the "legacy" mode, in which a named import of a
// CommonJS module is traced as a property of the module.
func (t *ReferenceTracker) SetLegacyMode(legacy bool) *ReferenceTracker {
	t.legacy = legacy
	return t
}

// SetGlobalObjectNames sets the names of the global object.
func (t *ReferenceTracker) SetGlobalObjectNames(names []string) *ReferenceTracker {
	t.globalObjectNames = append([]string(nil), names...)
	return t
}

func isModifiedGlobal(v *scope.Variable) bool {
	if v == nil || len(v.Defs) != 0 {
		return true
	}
	for _, r := range v.References {
		if r.IsWrite() {
			return true
		}
	}
	return false
}

func isPassThrough(node ast.Node) bool {
	parent := node.GetParent()
	switch p := parent.(type) {
	case nil:
		return false
	case *ast.ConditionalExpression:
		return p.Consequent == node || p.Alternate == node
	case *ast.LogicalExpression, *ast.ChainExpression:
		return true
	case *ast.SequenceExpression:
		return p.Expressions[len(p.Expressions)-1] == node
	}
	switch parent.Type() {
	case "TSAsExpression", "TSSatisfiesExpression", "TSTypeAssertion", "TSNonNullExpression", "TSInstantiationExpression":
		return true
	}
	return false
}

func appendPath(path []string, key string) []string {
	return append(append([]string(nil), path...), key)
}

// IterateGlobalReferences returns the references of the global variables
// in traceMap and of their properties.
func (t *ReferenceTracker) IterateGlobalReferences(traceMap *TraceMap) []TrackedReference {
	var out []TrackedReference
	for _, key := range traceMap.Keys {
		variable := t.globalScope.Set[key]
		if isModifiedGlobal(variable) {
			continue
		}
		out = append(out, t.iterateVariableReferences(variable, []string{key}, traceMap.Props[key], true)...)
	}
	for _, key := range t.globalObjectNames {
		variable := t.globalScope.Set[key]
		if isModifiedGlobal(variable) {
			continue
		}
		out = append(out, t.iterateVariableReferences(variable, []string{}, traceMap, false)...)
	}
	return out
}

// IterateCjsReferences returns the references of the CommonJS modules in
// traceMap (require calls) and of their properties.
func (t *ReferenceTracker) IterateCjsReferences(traceMap *TraceMap) []TrackedReference {
	requireCall := &TraceMap{}
	requireCall.Prop("require").Call = true
	var out []TrackedReference
	for _, ref := range t.IterateGlobalReferences(requireCall) {
		call := ref.Node.(*ast.CallExpression)
		if len(call.Arguments) == 0 {
			continue
		}
		key, ok := GetStringIfConstant(call.Arguments[0], nil)
		if !ok || !traceMap.has(key) {
			continue
		}
		next := traceMap.Props[key]
		path := []string{key}
		if next.Read != nil {
			out = append(out, TrackedReference{Node: call, Path: path, Type: Read, Info: next.Read})
		}
		out = append(out, t.iteratePropertyReferences(call, path, next)...)
	}
	return out
}

var importTypePattern = regexp.MustCompile(`^(?:Import|Export(?:All|Default|Named))Declaration$`)

func moduleSource(node ast.Node) (string, bool) {
	if !importTypePattern.MatchString(node.Type()) {
		return "", false
	}
	v, _ := node.Prop("source")
	lit, ok := v.(*ast.Literal)
	if !ok || lit == nil {
		return "", false
	}
	return ToJSString(lit.Value), true
}

// IterateEsmReferences returns the references of the ES modules in
// traceMap (import and export declarations) and of their exports.
func (t *ReferenceTracker) IterateEsmReferences(traceMap *TraceMap) []TrackedReference {
	var out []TrackedReference
	program, ok := t.globalScope.Block.(*ast.Program)
	if !ok {
		return nil
	}
	for _, node := range program.Body {
		moduleID, ok := moduleSource(node)
		if !ok || !traceMap.has(moduleID) {
			continue
		}
		next := traceMap.Props[moduleID]
		path := []string{moduleID}
		if next.Read != nil {
			out = append(out, TrackedReference{Node: node, Path: path, Type: Read, Info: next.Read})
		}
		if node.Type() == "ExportAllDeclaration" {
			for _, key := range next.Keys {
				if exportMap := next.Props[key]; exportMap.Read != nil {
					out = append(out, TrackedReference{Node: node, Path: appendPath(path, key), Type: Read, Info: exportMap.Read})
				}
			}
			continue
		}
		v, _ := node.Prop("specifiers")
		specifiers, _ := v.([]ast.Node)
		for _, specifier := range specifiers {
			if next.ESM {
				out = append(out, t.iterateImportReferences(specifier, path, next)...)
				continue
			}
			wrapped := &TraceMap{Keys: []string{"default"}, Props: map[string]*TraceMap{"default": next}}
			if t.legacy {
				for _, k := range next.Keys {
					if k != "default" {
						wrapped.Keys = append(wrapped.Keys, k)
					}
					wrapped.Props[k] = next.Props[k]
				}
				wrapped.Read, wrapped.Call, wrapped.Construct = next.Read, next.Call, next.Construct
			}
			for _, report := range t.iterateImportReferences(specifier, path, wrapped) {
				var filtered []string
				for i, name := range report.Path {
					if !(i == 1 && name == "default") {
						filtered = append(filtered, name)
					}
				}
				report.Path = filtered
				if len(report.Path) >= 2 || report.Type != Read {
					out = append(out, report)
				}
			}
		}
	}
	return out
}

// IteratePropertyReferences returns the references of the properties of
// the value of node in traceMap.
func (t *ReferenceTracker) IteratePropertyReferences(node ast.Node, traceMap *TraceMap) []TrackedReference {
	return t.iteratePropertyReferences(node, []string{}, traceMap)
}

func (t *ReferenceTracker) iterateVariableReferences(variable *scope.Variable, path []string, traceMap *TraceMap, shouldReport bool) []TrackedReference {
	if variable == nil {
		return nil
	}
	for _, v := range t.variableStack {
		if v == variable {
			return nil
		}
	}
	t.variableStack = append(t.variableStack, variable)
	defer func() { t.variableStack = t.variableStack[:len(t.variableStack)-1] }()
	var out []TrackedReference
	for _, ref := range variable.References {
		if !ref.IsRead() {
			continue
		}
		node := ref.Identifier
		if shouldReport && traceMap.Read != nil {
			out = append(out, TrackedReference{Node: node, Path: path, Type: Read, Info: traceMap.Read})
		}
		out = append(out, t.iteratePropertyReferences(node, path, traceMap)...)
	}
	return out
}

func (t *ReferenceTracker) iteratePropertyReferences(rootNode ast.Node, path []string, traceMap *TraceMap) []TrackedReference {
	node := rootNode
	for isPassThrough(node) {
		node = node.GetParent()
	}
	parent := node.GetParent()
	if parent == nil {
		return nil
	}
	var out []TrackedReference
	switch p := parent.(type) {
	case *ast.MemberExpression:
		if p.Object != node {
			return nil
		}
		key, ok := GetPropertyName(p, nil)
		if !ok || !traceMap.has(key) {
			return nil
		}
		path = appendPath(path, key)
		next := traceMap.Props[key]
		if next.Read != nil {
			out = append(out, TrackedReference{Node: p, Path: path, Type: Read, Info: next.Read})
		}
		out = append(out, t.iteratePropertyReferences(p, path, next)...)
	case *ast.CallExpression:
		if p.Callee == node && traceMap.Call != nil {
			out = append(out, TrackedReference{Node: p, Path: path, Type: Call, Info: traceMap.Call})
		}
	case *ast.NewExpression:
		if p.Callee == node && traceMap.Construct != nil {
			out = append(out, TrackedReference{Node: p, Path: path, Type: Construct, Info: traceMap.Construct})
		}
	case *ast.AssignmentExpression:
		if p.Right == node {
			out = append(out, t.iterateLhsReferences(p.Left, path, traceMap)...)
			out = append(out, t.iteratePropertyReferences(p, path, traceMap)...)
		}
	case *ast.AssignmentPattern:
		if p.Right == node {
			out = append(out, t.iterateLhsReferences(p.Left, path, traceMap)...)
		}
	case *ast.VariableDeclarator:
		if p.Init == node {
			out = append(out, t.iterateLhsReferences(p.ID, path, traceMap)...)
		}
	}
	return out
}

func (t *ReferenceTracker) iterateLhsReferences(pattern ast.Node, path []string, traceMap *TraceMap) []TrackedReference {
	switch p := pattern.(type) {
	case *ast.Identifier:
		if v := FindVariableOfNode(t.globalScope, p); v != nil {
			return t.iterateVariableReferences(v, path, traceMap, false)
		}
	case *ast.ObjectPattern:
		var out []TrackedReference
		for _, property := range p.Properties {
			key, ok := GetPropertyName(property, nil)
			if !ok || !traceMap.has(key) {
				continue
			}
			nextPath := appendPath(path, key)
			next := traceMap.Props[key]
			if next.Read != nil {
				out = append(out, TrackedReference{Node: property, Path: nextPath, Type: Read, Info: next.Read})
			}
			if prop, ok := property.(*ast.Property); ok {
				out = append(out, t.iterateLhsReferences(prop.Value, nextPath, next)...)
			}
		}
		return out
	case *ast.AssignmentPattern:
		return t.iterateLhsReferences(p.Left, path, traceMap)
	}
	return nil
}

func (t *ReferenceTracker) iterateImportReferences(specifier ast.Node, path []string, traceMap *TraceMap) []TrackedReference {
	var out []TrackedReference
	switch s := specifier.(type) {
	case *ast.ImportSpecifier, *ast.ImportDefaultSpecifier:
		key := "default"
		var local ast.Node
		if is, ok := s.(*ast.ImportSpecifier); ok {
			key = GetModuleExportName(is.Imported)
			local = is.Local
		} else {
			local = s.(*ast.ImportDefaultSpecifier).Local
		}
		if !traceMap.has(key) {
			return nil
		}
		path = appendPath(path, key)
		next := traceMap.Props[key]
		if next.Read != nil {
			out = append(out, TrackedReference{Node: specifier, Path: path, Type: Read, Info: next.Read})
		}
		out = append(out, t.iterateVariableReferences(FindVariableOfNode(t.globalScope, local), path, next, false)...)
	case *ast.ImportNamespaceSpecifier:
		out = append(out, t.iterateVariableReferences(FindVariableOfNode(t.globalScope, s.Local), path, traceMap, false)...)
	case *ast.ExportSpecifier:
		key := GetModuleExportName(s.Local)
		if !traceMap.has(key) {
			return nil
		}
		path = appendPath(path, key)
		if next := traceMap.Props[key]; next.Read != nil {
			out = append(out, TrackedReference{Node: specifier, Path: path, Type: Read, Info: next.Read})
		}
	}
	return out
}
