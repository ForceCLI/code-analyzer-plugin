package js

import (
	"fmt"
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
	"github.com/rivo/uniseg"
)

// idLength ports id-length.
func idLength(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	maxLength := math.Inf(1)
	if v, ok := options["max"].(float64); ok {
		maxLength = v
	}
	minLength, _ := options["min"].(float64)
	properties := options["properties"] != "never"
	exceptions := map[string]bool{}
	if list, ok := options["exceptions"].([]any); ok {
		for _, e := range list {
			if s, ok := e.(string); ok {
				exceptions[s] = true
			}
		}
	}
	var exceptionPatterns []*jsPattern
	if list, ok := options["exceptionPatterns"].([]any); ok {
		for _, e := range list {
			if s, ok := e.(string); ok {
				exceptionPatterns = append(exceptionPatterns, newJSPattern(s))
			}
		}
	}
	reported := map[string]bool{}
	// isValid reports whether the identifier node in parent is checked.
	isValid := func(parent, node ast.Node) bool {
		switch p := parent.(type) {
		case *ast.MemberExpression:
			if !properties || p.Computed {
				return false
			}
			if a, ok := p.GetParent().(*ast.AssignmentExpression); ok && a.Left == ast.Node(p) {
				return true
			}
			prop, ok := p.GetParent().(*ast.Property)
			if !ok || prop.Value != ast.Node(p) || prop.GetParent().Type() != "ObjectPattern" {
				return false
			}
			pattern := prop.GetParent()
			return nodeProp(pattern.GetParent(), "left") == pattern
		case *ast.AssignmentPattern:
			return p.Left == node
		case *ast.VariableDeclarator:
			return p.ID == node
		case *ast.Property:
			if p.GetParent().Type() == "ObjectPattern" {
				isKeyAndValueSame := nameOf(p.Value) == nameOf(p.Key)
				return (!isKeyAndValueSame && p.Value == node) || (isKeyAndValueSame && p.Key == node && properties)
			}
			return properties && !astutils.IsImportAttributeKey(node) && !p.Computed && nameOf(p.Key) == nameOf(node)
		case *ast.ImportSpecifier:
			return p.Local == node && astutils.GetModuleExportName(p.Imported) != astutils.GetModuleExportName(p.Local)
		}
		switch parent.Type() {
		case "ImportDefaultSpecifier", "ImportNamespaceSpecifier", "RestElement", "FunctionExpression", "ArrowFunctionExpression",
			"ClassDeclaration", "FunctionDeclaration", "MethodDefinition", "PropertyDefinition", "CatchClause", "ArrayPattern":
			return true
		}
		return false
	}
	check := func(node ast.Node) {
		name := nameOf(node).name
		nameLength := float64(uniseg.GraphemeClusterCount(name))
		isShort := nameLength < minLength
		isLong := nameLength > maxLength
		if !(isShort || isLong) || exceptions[name] {
			return
		}
		for _, p := range exceptionPatterns {
			if p.test(name) {
				return
			}
		}
		key := fmt.Sprint(node.GetRange())
		if reported[key] || !isValid(node.GetParent(), node) {
			return
		}
		reported[key] = true
		messageID := "tooLong"
		if isShort {
			messageID = "tooShort"
		}
		if node.Type() == "PrivateIdentifier" {
			messageID += "Private"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"name": name, "min": minLength, "max": maxLength}})
	}
	return linter.Listeners{
		"Identifier":        check,
		"PrivateIdentifier": check,
	}
}
