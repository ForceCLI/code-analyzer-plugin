package js

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noMixedOperatorsDefaultGroups are the operator groups of no-mixed-operators
// when the groups option is missing or empty.
var noMixedOperatorsDefaultGroups = [][]string{
	{"+", "-", "*", "/", "%", "**"},
	{"&", "|", "^", "~", "<<", ">>", ">>>"},
	{"==", "!=", "===", "!==", ">", ">=", "<", "<="},
	{"&&", "||"},
	{"in", "instanceof"},
}

// noMixedOperators ports no-mixed-operators.
func noMixedOperators(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var options struct {
		Groups              [][]string `json:"groups"`
		AllowSamePrecedence *bool      `json:"allowSamePrecedence"`
	}
	_ = ctx.DecodeOption(0, &options)
	groups := options.Groups
	if len(groups) == 0 {
		groups = noMixedOperatorsDefaultGroups
	}
	allowSamePrecedence := options.AllowSamePrecedence == nil || *options.AllowSamePrecedence

	// operator is the operator of a binary, logical or conditional
	// expression, "?:" for a conditional one.
	operator := func(node ast.Node) string {
		switch n := node.(type) {
		case *ast.BinaryExpression:
			return n.Operator
		case *ast.LogicalExpression:
			return n.Operator
		case *ast.ConditionalExpression:
			return "?:"
		}
		return ""
	}
	// childNode is the test of a conditional expression and the left
	// operand of another expression.
	childNode := func(node ast.Node) ast.Node {
		switch n := node.(type) {
		case *ast.ConditionalExpression:
			return n.Test
		case *ast.BinaryExpression:
			return n.Left
		case *ast.LogicalExpression:
			return n.Left
		}
		return nil
	}
	includesBothInAGroup := func(left, right string) bool {
		for _, group := range groups {
			if slices.Contains(group, left) && slices.Contains(group, right) {
				return true
			}
		}
		return false
	}
	shouldIgnore := func(node ast.Node) bool {
		parent := node.GetParent()
		return !includesBothInAGroup(operator(node), operator(parent)) ||
			(allowSamePrecedence && astutils.GetPrecedence(node) == astutils.GetPrecedence(parent))
	}
	isMixedWithParent := func(node ast.Node) bool {
		// Upstream compares node.operator with node.parent.operator, which
		// is undefined for a conditional expression.
		parentOperator := ""
		if _, ok := node.GetParent().(*ast.ConditionalExpression); !ok {
			parentOperator = operator(node.GetParent())
		}
		return operator(node) != parentOperator && !astutils.IsParenthesised(sc, node)
	}
	operatorToken := func(node ast.Node) *linter.Token {
		return sc.GetTokenAfter(childNode(node), linter.Filter(astutils.Not(astutils.IsClosingParenToken)))
	}
	reportBothOperators := func(node ast.Node) {
		parent := node.GetParent()
		left, right := parent, node
		if childNode(parent) == node {
			left, right = node, parent
		}
		data := map[string]any{"leftOperator": operator(left), "rightOperator": operator(right)}
		ctx.Report(linter.ReportDescriptor{Node: left, Loc: linter.LocOf(operatorToken(left).Loc), MessageID: "unexpectedMixedOperator", Data: data})
		ctx.Report(linter.ReportDescriptor{Node: right, Loc: linter.LocOf(operatorToken(right).Loc), MessageID: "unexpectedMixedOperator", Data: data})
	}
	check := func(node ast.Node) {
		switch node.GetParent().(type) {
		case *ast.BinaryExpression, *ast.LogicalExpression, *ast.ConditionalExpression:
		default:
			return
		}
		if isMixedWithParent(node) && !shouldIgnore(node) {
			reportBothOperators(node)
		}
	}
	return linter.Listeners{
		"BinaryExpression":  check,
		"LogicalExpression": check,
	}
}
