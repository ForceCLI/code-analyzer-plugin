package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUnneededTernary ports no-unneeded-ternary.
func noUnneededTernary(ctx *linter.RuleContext) linter.Listeners {
	defaultAssignment := optionBool(ctx.ObjectOption(0), "defaultAssignment", true)
	sc := ctx.SourceCode
	booleanOperators := map[string]bool{"==": true, "===": true, "!=": true, "!==": true, ">": true, ">=": true, "<": true, "<=": true, "in": true, "instanceof": true}
	inverses := map[string]string{"==": "!=", "!=": "==", "===": "!==", "!==": "==="}
	orPrecedence := astutils.GetPrecedence(&ast.LogicalExpression{Operator: "||"})
	booleanLiteral := func(node ast.Node) (bool, bool) {
		lit, ok := node.(*ast.Literal)
		if !ok {
			return false, false
		}
		v, ok := lit.Value.(bool)
		return v, ok
	}
	invertExpression := func(node ast.Node) string {
		if b, ok := node.(*ast.BinaryExpression); ok {
			if inverse, ok := inverses[b.Operator]; ok {
				operatorToken := sc.GetFirstTokenBetween(b.Left, b.Right, linter.Filter(func(t *linter.Token) bool { return t.Value == b.Operator }))
				r := b.GetRange()
				return sc.Slice(r[0], operatorToken.Range[0]) + inverse + sc.Slice(operatorToken.Range[1], r[1])
			}
		}
		if astutils.GetPrecedence(node) < astutils.GetPrecedence(&ast.UnaryExpression{}) {
			return "!(" + astutils.GetParenthesisedText(sc, node) + ")"
		}
		return "!" + astutils.GetParenthesisedText(sc, node)
	}
	isBooleanExpression := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.BinaryExpression:
			return booleanOperators[n.Operator]
		case *ast.UnaryExpression:
			return n.Operator == "!"
		}
		return false
	}
	return linter.Listeners{
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			alternate, okA := booleanLiteral(node.Alternate)
			consequent, okC := booleanLiteral(node.Consequent)
			if okA && okC {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "unnecessaryConditionalExpression",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if consequent == alternate {
							// The test can have side effects unless it is an
							// identifier.
							if node.Test.Type() != "Identifier" {
								return nil
							}
							text := "false"
							if consequent {
								text = "true"
							}
							return linter.Fixes(f.ReplaceText(node, text))
						}
						if alternate {
							return linter.Fixes(f.ReplaceText(node, invertExpression(node.Test)))
						}
						text := "!" + invertExpression(node.Test)
						if isBooleanExpression(node.Test) {
							text = astutils.GetParenthesisedText(sc, node.Test)
						}
						return linter.Fixes(f.ReplaceText(node, text))
					},
				})
				return
			}
			test, okT := node.Test.(*ast.Identifier)
			cons, okCons := node.Consequent.(*ast.Identifier)
			if defaultAssignment || !okT || !okCons || test.Name != cons.Name {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unnecessaryConditionalAssignment",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					shouldParenthesize := (astutils.GetPrecedence(node.Alternate) < orPrecedence || astutils.IsCoalesceExpression(node.Alternate)) && !astutils.IsParenthesised(sc, node.Alternate)
					alternateText := astutils.GetParenthesisedText(sc, node.Alternate)
					if shouldParenthesize {
						alternateText = "(" + sc.GetText(node.Alternate) + ")"
					}
					return linter.Fixes(f.ReplaceText(node, astutils.GetParenthesisedText(sc, node.Test)+" || "+alternateText))
				},
			})
		},
	}
}
