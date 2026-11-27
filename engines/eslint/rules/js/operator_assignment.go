package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isCommutativeOperatorWithShorthand(op string) bool {
	return op == "*" || op == "&" || op == "^" || op == "|"
}

func isNonCommutativeOperatorWithShorthand(op string) bool {
	switch op {
	case "+", "-", "/", "%", "<<", ">>", ">>>", "**":
		return true
	}
	return false
}

// operatorAssignmentCanBeFixed reports whether evaluating node twice or
// once gives the same result, so that the fix keeps the behavior.
func operatorAssignmentCanBeFixed(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Identifier:
		return true
	case *ast.MemberExpression:
		t := n.Object.Type()
		return (t == "Identifier" || t == "ThisExpression") && (!n.Computed || n.Property.Type() == "Literal")
	}
	return false
}

// operatorAssignment ports operator-assignment.
func operatorAssignment(ctx *linter.RuleContext) linter.Listeners {
	never := ctx.Option(0) == "never"
	sc := ctx.SourceCode
	operatorToken := func(left, right ast.Node, operator string) *linter.Token {
		return sc.GetFirstTokenBetween(left, right, linter.Filter(func(t *linter.Token) bool { return t.Value == operator }))
	}
	verify := func(n ast.Node) {
		node := n.(*ast.AssignmentExpression)
		expr, ok := node.Right.(*ast.BinaryExpression)
		if node.Operator != "=" || !ok {
			return
		}
		left, operator := node.Left, expr.Operator
		if !isCommutativeOperatorWithShorthand(operator) && !isNonCommutativeOperatorWithShorthand(operator) {
			return
		}
		replacement := operator + "="
		if astutils.IsSameReference(left, expr.Left, true) {
			ctx.Report(linter.ReportDescriptor{
				Node: node, MessageID: "replaced", Data: map[string]any{"operator": replacement},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if !operatorAssignmentCanBeFixed(left) || !operatorAssignmentCanBeFixed(expr.Left) {
						return nil
					}
					equalsToken := operatorToken(node.Left, node.Right, node.Operator)
					opToken := operatorToken(expr.Left, expr.Right, expr.Operator)
					leftText := sc.Slice(node.GetRange()[0], equalsToken.Range[0])
					rightText := sc.Slice(opToken.Range[1], node.Right.GetRange()[1])
					if sc.CommentsExistBetween(equalsToken, opToken) {
						return nil
					}
					return linter.Fixes(f.ReplaceText(node, leftText+replacement+rightText))
				},
			})
		} else if astutils.IsSameReference(left, expr.Right, true) && isCommutativeOperatorWithShorthand(operator) {
			// No fix: the operands of a commutative operator may still
			// have side effects whose order would change.
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "replaced", Data: map[string]any{"operator": replacement}})
		}
	}
	prohibit := func(n ast.Node) {
		node := n.(*ast.AssignmentExpression)
		if node.Operator == "=" || astutils.IsLogicalAssignmentOperator(node.Operator) {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node: node, MessageID: "unexpected", Data: map[string]any{"operator": node.Operator},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if !operatorAssignmentCanBeFixed(node.Left) {
					return nil
				}
				firstToken := sc.GetFirstToken(node)
				opToken := operatorToken(node.Left, node.Right, node.Operator)
				leftText := sc.Slice(node.GetRange()[0], opToken.Range[0])
				newOperator := node.Operator[:len(node.Operator)-1]
				if sc.CommentsExistBetween(firstToken, opToken) {
					return nil
				}
				var rightText string
				if astutils.GetPrecedence(node.Right) <= astutils.GetPrecedence(&ast.BinaryExpression{Operator: newOperator}) && !astutils.IsParenthesised(sc, node.Right) {
					rightText = sc.Slice(opToken.Range[1], node.Right.GetRange()[0]) + "(" + sc.GetText(node.Right) + ")"
				} else {
					tokenAfterOperator := sc.GetTokenAfter(opToken, linter.IncludeComments())
					prefix := ""
					if opToken.Range[1] == tokenAfterOperator.Range[0] && !astutils.CanTokensBeAdjacent(astutils.AdjacentToken{Type: "Punctuator", Value: newOperator}, astutils.TokenOf(tokenAfterOperator)) {
						prefix = " "
					}
					rightText = prefix + sc.Slice(opToken.Range[1], node.GetRange()[1])
				}
				return linter.Fixes(f.ReplaceText(node, leftText+"= "+leftText+newOperator+rightText))
			},
		})
	}
	if never {
		return linter.Listeners{"AssignmentExpression": prohibit}
	}
	return linter.Listeners{"AssignmentExpression": verify}
}
