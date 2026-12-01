package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// spaceInfixOps ports space-infix-ops.
func spaceInfixOps(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	int32Hint := ctx.ObjectOption(0)["int32Hint"] == true

	getFirstNonSpacedToken := func(left, right linter.Ranged, op string) *linter.Token {
		operator := sc.GetFirstTokenBetween(left, right, linter.Filter(func(t *linter.Token) bool { return t.Value == op }))
		prev := sc.GetTokenBefore(operator)
		next := sc.GetTokenAfter(operator)
		if !sc.IsSpaceBetweenTokens(prev, operator) || !sc.IsSpaceBetweenTokens(operator, next) {
			return operator
		}
		return nil
	}
	report := func(node ast.Node, culprit *linter.Token) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			Loc:       linter.LocOf(culprit.Loc),
			MessageID: "missingSpace",
			Data:      map[string]any{"operator": culprit.Value},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				previous := sc.GetTokenBefore(culprit)
				after := sc.GetTokenAfter(culprit)
				fix := ""
				if culprit.Range[0]-previous.Range[1] == 0 {
					fix = " "
				}
				fix += culprit.Value
				if after.Range[0]-culprit.Range[1] == 0 {
					fix += " "
				}
				return linter.Fixes(f.ReplaceText(culprit, fix))
			},
		})
	}
	checkBinary := func(node ast.Node, left, right ast.Node, operator string) {
		if t := getFirstNonSpacedToken(left, right, operator); t != nil {
			if !(int32Hint && strings.HasSuffix(sc.GetText(node), "|0")) {
				report(node, t)
			}
		}
	}

	return linter.Listeners{
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			checkBinary(node, node.Left, node.Right, node.Operator)
		},
		"AssignmentPattern": func(n ast.Node) {
			node := n.(*ast.AssignmentPattern)
			checkBinary(node, node.Left, node.Right, "=")
		},
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			checkBinary(node, node.Left, node.Right, node.Operator)
		},
		"LogicalExpression": func(n ast.Node) {
			node := n.(*ast.LogicalExpression)
			checkBinary(node, node.Left, node.Right, node.Operator)
		},
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			consequent := getFirstNonSpacedToken(node.Test, node.Consequent, "?")
			alternate := getFirstNonSpacedToken(node.Consequent, node.Alternate, ":")
			if consequent != nil {
				report(node, consequent)
			}
			if alternate != nil {
				report(node, alternate)
			}
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if node.Init == nil {
				return
			}
			if t := getFirstNonSpacedToken(node.ID, node.Init, "="); t != nil {
				report(node, t)
			}
		},
		"PropertyDefinition": func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			if node.Value == nil {
				return
			}
			// Computed keys and type annotations can put tokens between
			// the key and "=", so "=" is searched from the value.
			operator := sc.GetTokenBefore(node.Value, linter.Filter(astutils.IsEqToken))
			left := sc.GetTokenBefore(operator)
			right := sc.GetTokenAfter(operator)
			if !sc.IsSpaceBetweenTokens(left, operator) || !sc.IsSpaceBetweenTokens(operator, right) {
				report(node, operator)
			}
		},
	}
}
