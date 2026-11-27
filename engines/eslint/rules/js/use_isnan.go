package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isNaNIdentifier reports whether node is NaN or Number.NaN, or a sequence
// expression that ends with one.
func isNaNIdentifier(node ast.Node) bool {
	if node == nil {
		return false
	}
	nodeToCheck := node
	if seq, ok := node.(*ast.SequenceExpression); ok {
		nodeToCheck = seq.Expressions[len(seq.Expressions)-1]
	}
	return astutils.IsSpecificID(nodeToCheck, "NaN") || astutils.IsSpecificMemberAccess(nodeToCheck, "Number", "NaN")
}

var comparisonOperator = regexp.MustCompile(`^(?:[<>]|[!=]=)=?$`)

// useIsNaN ports use-isnan.
func useIsNaN(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	enforceForIndexOf, _ := options["enforceForIndexOf"].(bool)
	enforceForSwitchCase, _ := options["enforceForSwitchCase"].(bool)
	sc := ctx.SourceCode
	fixableOperators := map[string]bool{"==": true, "===": true, "!=": true, "!==": true}
	castableOperators := map[string]bool{"==": true, "!=": true}

	binaryExpressionFixer := func(node *ast.BinaryExpression, wrapValue func(string) string) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			compared := node.Left
			if isNaNIdentifier(node.Left) {
				compared = node.Right
			}
			_, shouldWrap := compared.(*ast.SequenceExpression)
			negation := ""
			if node.Operator[0] == '!' {
				negation = "!"
			}
			text := sc.GetText(compared)
			if shouldWrap {
				text = "(" + text + ")"
			}
			return linter.Fixes(f.ReplaceText(node, negation+wrapValue(text)))
		}
	}

	listeners := linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if !comparisonOperator.MatchString(node.Operator) || !(isNaNIdentifier(node.Left) || isNaNIdentifier(node.Right)) {
				return
			}
			var suggestions []linter.SuggestionDescriptor
			nanNode := node.Right
			if isNaNIdentifier(node.Left) {
				nanNode = node.Left
			}
			_, isSequence := nanNode.(*ast.SequenceExpression)
			if fixableOperators[node.Operator] && !isSequence {
				suggestions = append(suggestions, linter.SuggestionDescriptor{
					MessageID: "replaceWithIsNaN",
					Fix:       binaryExpressionFixer(node, func(v string) string { return "Number.isNaN(" + v + ")" }),
				})
				if castableOperators[node.Operator] {
					suggestions = append(suggestions, linter.SuggestionDescriptor{
						MessageID: "replaceWithCastingAndIsNaN",
						Fix:       binaryExpressionFixer(node, func(v string) string { return "Number.isNaN(Number(" + v + "))" }),
					})
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "comparisonWithNaN", Suggest: suggestions})
		},
	}
	if enforceForSwitchCase {
		listeners["SwitchStatement"] = func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			if isNaNIdentifier(node.Discriminant) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "switchNaN"})
			}
			for _, c := range node.Cases {
				if isNaNIdentifier(c.(*ast.SwitchCase).Test) {
					ctx.Report(linter.ReportDescriptor{Node: c, MessageID: "caseNaN"})
				}
			}
		}
	}
	if enforceForIndexOf {
		listeners["CallExpression"] = func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := astutils.SkipChainExpression(node.Callee).(*ast.MemberExpression)
			if !ok {
				return
			}
			methodName, ok := astutils.GetStaticPropertyName(callee)
			if !ok || (methodName != "indexOf" && methodName != "lastIndexOf") || len(node.Arguments) > 2 ||
				len(node.Arguments) == 0 || !isNaNIdentifier(node.Arguments[0]) {
				return
			}
			// An index argument would change the meaning of findIndex.
			_, isSequence := node.Arguments[0].(*ast.SequenceExpression)
			var suggestions []linter.SuggestionDescriptor
			if !isSequence && len(node.Arguments) < 2 {
				findIndexMethod := "findLastIndex"
				if methodName == "indexOf" {
					findIndexMethod = "findIndex"
				}
				propertyName := findIndexMethod
				if callee.Computed {
					propertyName = `"` + findIndexMethod + `"`
				}
				suggestions = append(suggestions, linter.SuggestionDescriptor{
					MessageID: "replaceWithFindIndex",
					Data:      map[string]any{"methodName": findIndexMethod},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(callee.Property, propertyName), f.ReplaceText(node.Arguments[0], "Number.isNaN"))
					},
				})
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "indexOfNaN", Data: map[string]any{"methodName": methodName}, Suggest: suggestions})
		}
	}
	return listeners
}
