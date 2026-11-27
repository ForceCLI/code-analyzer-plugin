package js

import (
	"math/big"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isNegativeNumericLiteral(node ast.Node) bool {
	u, ok := node.(*ast.UnaryExpression)
	return ok && u.Operator == "-" && astutils.IsNumericLiteral(u.Argument)
}

func looksLikeLiteral(node ast.Node) bool {
	return isNegativeNumericLiteral(node) || astutils.IsStaticTemplateLiteral(node)
}

// normalizedLiteralValue returns the value of a literal, a negative
// numeric literal or a template literal without expressions.
func normalizedLiteralValue(node ast.Node) (any, bool) {
	switch n := node.(type) {
	case *ast.Literal:
		return n.Value, true
	case *ast.UnaryExpression:
		if isNegativeNumericLiteral(n) {
			switch v := n.Argument.(*ast.Literal).Value.(type) {
			case float64:
				return -v, true
			case *big.Int:
				return new(big.Int).Neg(v), true
			}
			return nil, true
		}
	case *ast.TemplateLiteral:
		if astutils.IsStaticTemplateLiteral(n) {
			if c := n.Quasis[0].(*ast.TemplateElement).Value.Cooked; c != nil {
				return *c, true
			}
			return nil, true
		}
	}
	return nil, false
}

// yoda ports yoda.
func yoda(ctx *linter.RuleContext) linter.Listeners {
	always := ctx.Option(0) == "always"
	options := ctx.ObjectOption(1)
	exceptRange, onlyEquality := optionBool(options, "exceptRange", false), optionBool(options, "onlyEquality", false)
	sc := ctx.SourceCode
	isRangeTestOperator := func(op string) bool { return op == "<" || op == "<=" }
	literalsInOrder := func(a, b ast.Node) bool {
		leftValue, okL := normalizedLiteralValue(a)
		rightValue, okR := normalizedLiteralValue(b)
		if !okL && !okR {
			return false
		}
		if !okL || !okR {
			return true
		}
		return jsvalue.LessOrEqual(leftValue, rightValue)
	}
	isRangeTest := func(node ast.Node) bool {
		logical, ok := node.(*ast.LogicalExpression)
		if !ok {
			return false
		}
		left, okL := logical.Left.(*ast.BinaryExpression)
		right, okR := logical.Right.(*ast.BinaryExpression)
		if !okL || !okR || !isRangeTestOperator(left.Operator) || !isRangeTestOperator(right.Operator) {
			return false
		}
		isBetween := logical.Operator == "&&" && astutils.IsSameReference(left.Right, right.Left, false) && literalsInOrder(left.Left, right.Right)
		isOutside := logical.Operator == "||" && astutils.IsSameReference(left.Left, right.Right, false) && literalsInOrder(left.Right, right.Left)
		return (isBetween || isOutside) && astutils.IsParenthesised(sc, node)
	}
	flip := map[string]string{"===": "===", "!==": "!==", "==": "==", "!=": "!=", "<": ">", ">": "<", "<=": ">=", ">=": "<="}
	getFlippedString := func(node *ast.BinaryExpression) string {
		operatorToken := sc.GetFirstTokenBetween(node.Left, node.Right, linter.Filter(func(t *linter.Token) bool { return t.Value == node.Operator }))
		lastLeftToken := sc.GetTokenBefore(operatorToken)
		firstRightToken := sc.GetTokenAfter(operatorToken)
		r := node.GetRange()
		leftText := sc.Slice(r[0], lastLeftToken.Range[1])
		textBeforeOperator := sc.Slice(lastLeftToken.Range[1], operatorToken.Range[0])
		textAfterOperator := sc.Slice(operatorToken.Range[1], firstRightToken.Range[0])
		rightText := sc.Slice(firstRightToken.Range[0], r[1])
		before, after := sc.GetTokenBefore(node), sc.GetTokenAfter(node)
		prefix, suffix := "", ""
		if before != nil && before.Range[1] == r[0] && !astutils.CanTokensBeAdjacent(astutils.TokenOf(before), astutils.TokenOf(firstRightToken)) {
			prefix = " "
		}
		if after != nil && r[1] == after.Range[0] && !astutils.CanTokensBeAdjacent(astutils.TokenOf(lastLeftToken), astutils.TokenOf(after)) {
			suffix = " "
		}
		return prefix + rightText + textBeforeOperator + flip[operatorToken.Value] + textAfterOperator + leftText + suffix
	}
	isLiteralLike := func(node ast.Node) bool { return node.Type() == "Literal" || looksLikeLiteral(node) }
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			expectedLiteral, expectedNonLiteral := node.Right, node.Left
			if always {
				expectedLiteral, expectedNonLiteral = node.Left, node.Right
			}
			isEquality := node.Operator == "==" || node.Operator == "==="
			if _, isComparison := flip[node.Operator]; !isLiteralLike(expectedNonLiteral) || isLiteralLike(expectedLiteral) ||
				(!isEquality && onlyEquality) || !isComparison || (exceptRange && isRangeTest(node.GetParent())) {
				return
			}
			expectedSide := "right"
			if always {
				expectedSide = "left"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "expected",
				Data:      map[string]any{"operator": node.Operator, "expectedSide": expectedSide},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(node, getFlippedString(node)))
				},
			})
		},
	}
}
