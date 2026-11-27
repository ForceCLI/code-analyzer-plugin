package js

import (
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// funcNames ports func-names.
func funcNames(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	defaultConfig, _ := ctx.Option(0).(string)
	generatorsConfig, _ := ctx.ObjectOption(1)["generators"].(string)
	configFor := func(node ast.Node) string {
		if _, generator := astutils.FunctionFlags(node); generator && generatorsConfig != "" {
			return generatorsConfig
		}
		return defaultConfig
	}
	isObjectOrClassMethod := func(node ast.Node) bool {
		switch p := node.GetParent().(type) {
		case *ast.MethodDefinition:
			return true
		case *ast.Property:
			return p.Method || p.Kind == "get" || p.Kind == "set"
		}
		return false
	}
	hasInferredName := func(node ast.Node) bool {
		if isObjectOrClassMethod(node) {
			return true
		}
		switch p := node.GetParent().(type) {
		case *ast.VariableDeclarator:
			return p.ID.Type() == "Identifier" && p.Init == node
		case *ast.Property:
			return p.Value == node
		case *ast.PropertyDefinition:
			return p.Value == node
		case *ast.AssignmentExpression:
			return p.Left.Type() == "Identifier" && p.Right == node
		case *ast.AssignmentPattern:
			return p.Left.Type() == "Identifier" && p.Right == node
		}
		return false
	}
	report := func(node ast.Node, messageID string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Loc: linter.LocOf(astutils.GetFunctionHeadLoc(node, sc)), Data: map[string]any{"name": astutils.GetFunctionNameWithKind(node)}})
	}
	handle := func(node ast.Node) {
		// A function that refers to itself by its name needs it.
		if vars := sc.GetDeclaredVariables(node); len(vars) > 0 && vars[0].Defs[0].Type == scope.DefFunctionName && len(vars[0].References) > 0 {
			return
		}
		id, _ := astutils.FunctionID(node).(*ast.Identifier)
		hasName := id != nil && id.Name != ""
		switch configFor(node) {
		case "never":
			if hasName && node.Type() != "FunctionDeclaration" {
				report(node, "named")
			}
		case "as-needed":
			if !hasName && !hasInferredName(node) {
				report(node, "unnamed")
			}
		default:
			if !hasName && !isObjectOrClassMethod(node) {
				report(node, "unnamed")
			}
		}
	}
	return linter.Listeners{
		"FunctionExpression:exit":                        handle,
		"ExportDefaultDeclaration > FunctionDeclaration": handle,
	}
}

// objectPrototypeNames are the properties of Object.prototype, which an
// object used as a map in JavaScript has.
var objectPrototypeNames = map[string]bool{"constructor": true, "hasOwnProperty": true, "isPrototypeOf": true, "propertyIsEnumerable": true, "toLocaleString": true, "toString": true, "valueOf": true, "__proto__": true, "__defineGetter__": true, "__defineSetter__": true, "__lookupGetter__": true, "__lookupSetter__": true}

// newCap ports new-cap.
func newCap(ctx *linter.RuleContext) linter.Listeners {
	config := ctx.ObjectOption(0)
	skipProperties := !optionBool(config, "properties", true)
	toSet := func(v any) map[string]bool {
		m := map[string]bool{}
		if list, ok := v.([]any); ok {
			for _, x := range list {
				if s, ok := x.(string); ok {
					m[s] = true
				}
			}
		}
		return m
	}
	newIsCapExceptions := toSet(config["newIsCapExceptions"])
	capIsNewExceptions := toSet(config["capIsNewExceptions"])
	for _, name := range []string{"Array", "Boolean", "Date", "Error", "Function", "Number", "Object", "RegExp", "String", "Symbol", "BigInt"} {
		capIsNewExceptions[name] = true
	}
	pattern := func(key string) *jsregex.RegExp {
		if p, _ := config[key].(string); p != "" {
			return optionRegExp(p, "u")
		}
		return nil
	}
	newIsCapExceptionPattern := pattern("newIsCapExceptionPattern")
	capIsNewExceptionPattern := pattern("capIsNewExceptionPattern")
	sc := ctx.SourceCode
	calleeOf := func(node ast.Node) ast.Node { return propNodeOf(node, "callee") }
	extractName := func(node ast.Node) string {
		callee := calleeOf(node)
		if id, ok := callee.(*ast.Identifier); ok {
			return id.Name
		}
		name, _ := astutils.GetStaticPropertyName(callee)
		return name
	}
	getCap := func(s string) string {
		r, _ := utf8.DecodeRuneInString(s)
		if r >= 0x10000 {
			return "non-alpha"
		}
		first := string(r)
		lower, upper := strings.ToLower(first), strings.ToUpper(first)
		switch {
		case lower == upper:
			return "non-alpha"
		case first == lower:
			return "lower"
		}
		return "upper"
	}
	isCapAllowed := func(allowed map[string]bool, node ast.Node, name string, re *jsregex.RegExp) bool {
		sourceText := sc.GetText(calleeOf(node))
		if allowed[name] || allowed[sourceText] || objectPrototypeNames[name] || objectPrototypeNames[sourceText] {
			return true
		}
		if re != nil && jsTest(re, sourceText) {
			return true
		}
		callee := astutils.SkipChainExpression(calleeOf(node))
		if m, ok := callee.(*ast.MemberExpression); ok && name == "UTC" {
			return astutils.IsSpecificID(m.Object, "Date")
		}
		return skipProperties && callee.Type() == "MemberExpression"
	}
	report := func(node ast.Node, messageID string) {
		callee := astutils.SkipChainExpression(calleeOf(node))
		if m, ok := callee.(*ast.MemberExpression); ok {
			callee = m.Property
		}
		ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(callee.GetLoc()), MessageID: messageID})
	}
	listeners := linter.Listeners{}
	if optionBool(config, "newIsCap", true) {
		listeners["NewExpression"] = func(node ast.Node) {
			name := extractName(node)
			if name != "" && getCap(name) == "lower" && !isCapAllowed(newIsCapExceptions, node, name, newIsCapExceptionPattern) {
				report(node, "lower")
			}
		}
	}
	if optionBool(config, "capIsNew", true) {
		listeners["CallExpression"] = func(node ast.Node) {
			name := extractName(node)
			if name != "" && getCap(name) == "upper" && !isCapAllowed(capIsNewExceptions, node, name, capIsNewExceptionPattern) {
				report(node, "upper")
			}
		}
	}
	return listeners
}
