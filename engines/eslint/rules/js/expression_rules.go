package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUselessConcat ports no-useless-concat.
func noUselessConcat(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if node.Operator != "+" {
				return
			}
			left := node.Left
			for isConcatenation(left) {
				left = left.(*ast.BinaryExpression).Right
			}
			right := node.Right
			for isConcatenation(right) {
				right = right.(*ast.BinaryExpression).Left
			}
			if !astutils.IsStringLiteral(left) || !astutils.IsStringLiteral(right) || !astutils.IsTokenOnSameLine(left, right) {
				return
			}
			operatorToken := sc.GetFirstTokenBetween(left, right, linter.Filter(func(t *linter.Token) bool { return t.Value == "+" && t.Type == "Punctuator" }))
			ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(operatorToken.Loc), MessageID: "unexpectedConcat"})
		},
	}
}

// noSelfCompare ports no-self-compare.
func noSelfCompare(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	operators := map[string]bool{"===": true, "==": true, "!==": true, "!=": true, ">": true, "<": true, ">=": true, "<=": true}
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if operators[node.Operator] && astutils.EqualTokens(node.Left, node.Right, sc) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "comparingToSelf"})
			}
		},
	}
}

// noSequences ports no-sequences.
func noSequences(ctx *linter.RuleContext) linter.Listeners {
	allowInParentheses := optionBool(ctx.ObjectOption(0), "allowInParentheses", true)
	sc := ctx.SourceCode
	parenthesized := map[string]string{"DoWhileStatement": "test", "IfStatement": "test", "SwitchStatement": "discriminant", "WhileStatement": "test", "WithStatement": "object", "ArrowFunctionExpression": "body"}
	requiresExtraParens := func(node ast.Node) bool {
		parent := node.GetParent()
		if parent == nil {
			return false
		}
		key, ok := parenthesized[parent.Type()]
		return ok && propNodeOf(parent, key) == node
	}
	isParenthesisedTwice := func(node ast.Node) bool {
		previous := sc.GetTokenBefore(node, linter.Skip(1))
		next := sc.GetTokenAfter(node, linter.Skip(1))
		return astutils.IsParenthesised(sc, node) && previous != nil && next != nil &&
			astutils.IsOpeningParenToken(previous) && previous.Range[1] <= node.GetRange()[0] &&
			astutils.IsClosingParenToken(next) && next.Range[0] >= node.GetRange()[1]
	}
	return linter.Listeners{
		"SequenceExpression": func(n ast.Node) {
			node := n.(*ast.SequenceExpression)
			if f, ok := node.GetParent().(*ast.ForStatement); ok && (f.Init == ast.Node(node) || f.Update == ast.Node(node)) {
				return
			}
			if allowInParentheses {
				if requiresExtraParens(node) {
					if isParenthesisedTwice(node) {
						return
					}
				} else if astutils.IsParenthesised(sc, node) {
					return
				}
			}
			firstComma := sc.GetTokenAfter(node.Expressions[0], linter.Filter(astutils.IsCommaToken))
			ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocOf(firstComma.Loc), MessageID: "unexpectedCommaExpression"})
		},
	}
}

var returnAssignSentinel = regexp.MustCompile(`^(?:[a-zA-Z]+?Statement|ArrowFunctionExpression|FunctionExpression|ClassExpression)$`)

// noReturnAssign ports no-return-assign.
func noReturnAssign(ctx *linter.RuleContext) linter.Listeners {
	always := ctx.Option(0) != "except-parens"
	sc := ctx.SourceCode
	return linter.Listeners{
		"AssignmentExpression": func(node ast.Node) {
			if !always && astutils.IsParenthesised(sc, node) {
				return
			}
			current, parent := node, node.GetParent()
			for parent != nil && !returnAssignSentinel.MatchString(parent.Type()) {
				current, parent = parent, parent.GetParent()
			}
			if parent == nil {
				return
			}
			if parent.Type() == "ReturnStatement" {
				ctx.Report(linter.ReportDescriptor{Node: parent, MessageID: "returnAssignment"})
			} else if arrow, ok := parent.(*ast.ArrowFunctionExpression); ok && arrow.Body == current {
				ctx.Report(linter.ReportDescriptor{Node: parent, MessageID: "arrowAssignment"})
			}
		},
	}
}
