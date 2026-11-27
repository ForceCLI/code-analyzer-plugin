package js

import (
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// preferDestructuring ports prefer-destructuring.
func preferDestructuring(ctx *linter.RuleContext) linter.Listeners {
	enforceForRenamedProperties := optionBool(ctx.ObjectOption(1), "enforceForRenamedProperties", false)
	normalized := map[string]any{
		"VariableDeclarator":   map[string]any{"array": true, "object": true},
		"AssignmentExpression": map[string]any{"array": true, "object": true},
	}
	if enabledTypes, ok := ctx.Option(0).(map[string]any); ok {
		_, hasArray := enabledTypes["array"]
		_, hasObject := enabledTypes["object"]
		if hasArray || hasObject {
			normalized = map[string]any{"VariableDeclarator": enabledTypes, "AssignmentExpression": enabledTypes}
		} else {
			normalized = enabledTypes
		}
	}
	shouldCheck := func(nodeType, destructuringType string) bool {
		m, _ := normalized[nodeType].(map[string]any)
		v, _ := m[destructuringType].(bool)
		return v
	}
	sc := ctx.SourceCode
	report := func(node ast.Node, kind string, fix func(*linter.RuleFixer) []linter.Fix) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "preferDestructuring", Data: map[string]any{"type": kind}, Fix: fix})
	}
	shouldFix := func(node ast.Node) bool {
		d, ok := node.(*ast.VariableDeclarator)
		if !ok {
			return false
		}
		id, okID := d.ID.(*ast.Identifier)
		init, okInit := d.Init.(*ast.MemberExpression)
		if !okID || !okInit || init.Computed {
			return false
		}
		prop, okProp := init.Property.(*ast.Identifier)
		return okProp && id.Name == prop.Name
	}
	fixIntoObjectDestructuring := func(f *linter.RuleFixer, node *ast.VariableDeclarator) []linter.Fix {
		right := node.Init.(*ast.MemberExpression)
		if len(sc.GetCommentsInside(node)) > len(sc.GetCommentsInside(right.Object)) {
			return nil
		}
		objectText := sc.GetText(right.Object)
		if astutils.GetPrecedence(right.Object) < astutils.GetPrecedence(&ast.AssignmentExpression{}) {
			objectText = "(" + objectText + ")"
		}
		return linter.Fixes(f.ReplaceText(node, "{"+right.Property.(*ast.Identifier).Name+"} = "+objectText))
	}
	performCheck := func(left, right ast.Node, reportNode ast.Node) {
		member, ok := right.(*ast.MemberExpression)
		if !ok || member.Object.Type() == "Super" || member.Property.Type() == "PrivateIdentifier" {
			return
		}
		if lit, ok := member.Property.(*ast.Literal); ok {
			if v, ok := lit.Value.(float64); ok && v == math.Trunc(v) && !math.IsInf(v, 0) {
				if shouldCheck(reportNode.Type(), "array") {
					report(reportNode, "array", nil)
				}
				return
			}
		}
		var fix func(*linter.RuleFixer) []linter.Fix
		if shouldFix(reportNode) {
			fix = func(f *linter.RuleFixer) []linter.Fix {
				return fixIntoObjectDestructuring(f, reportNode.(*ast.VariableDeclarator))
			}
		}
		if !shouldCheck(reportNode.Type(), "object") {
			return
		}
		if enforceForRenamedProperties {
			report(reportNode, "object", fix)
			return
		}
		leftID, ok := left.(*ast.Identifier)
		if !ok {
			return
		}
		switch p := member.Property.(type) {
		case *ast.Literal:
			if p.Value == any(leftID.Name) {
				report(reportNode, "object", fix)
			}
		case *ast.Identifier:
			if leftID.Name == p.Name && !member.Computed {
				report(reportNode, "object", fix)
			}
		}
	}
	return linter.Listeners{
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if node.Init == nil {
				return
			}
			if kind := node.GetParent().(*ast.VariableDeclaration).Kind; kind == "using" || kind == "await using" {
				return
			}
			if node.Init.Type() != "MemberExpression" {
				return
			}
			performCheck(node.ID, node.Init, node)
		},
		"AssignmentExpression": func(n ast.Node) {
			if node := n.(*ast.AssignmentExpression); node.Operator == "=" {
				performCheck(node.Left, node.Right, node)
			}
		},
	}
}
