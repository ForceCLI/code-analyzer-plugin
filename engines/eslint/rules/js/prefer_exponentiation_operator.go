package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// precedenceOfExponentiation is the precedence of a ** expression.
const precedenceOfExponentiation = 15

func doesBaseNeedParens(base ast.Node) bool {
	return astutils.GetPrecedence(base) <= precedenceOfExponentiation || base.Type() == "AwaitExpression" || base.Type() == "UnaryExpression"
}

func doesExponentNeedParens(exponent ast.Node) bool {
	return astutils.GetPrecedence(exponent) < precedenceOfExponentiation
}

func doesExponentiationExpressionNeedParens(node ast.Node, sc *linter.SourceCode) bool {
	parent := node.GetParent()
	if parent.Type() == "ChainExpression" {
		parent = parent.GetParent()
	}
	parentPrecedence := astutils.GetPrecedence(parent)
	needsParens := parent.Type() == "ClassDeclaration"
	if !needsParens && strings.HasSuffix(parent.Type(), "Expression") &&
		(parentPrecedence == -1 || parentPrecedence >= precedenceOfExponentiation) {
		needsParens = true
		switch p := parent.(type) {
		case *ast.BinaryExpression:
			if p.Operator == "**" && p.Right == node {
				needsParens = false
			}
		case *ast.CallExpression:
			for _, a := range p.Arguments {
				if a == node {
					needsParens = false
				}
			}
		case *ast.NewExpression:
			for _, a := range p.Arguments {
				if a == node {
					needsParens = false
				}
			}
		case *ast.MemberExpression:
			if p.Computed && p.Property == node {
				needsParens = false
			}
		case *ast.ArrayExpression:
			needsParens = false
		}
	}
	return needsParens && !astutils.IsParenthesised(sc, node)
}

func parenthesizeIfShould(text string, should bool) string {
	if should {
		return "(" + text + ")"
	}
	return text
}

// preferExponentiationOperator ports prefer-exponentiation-operator.
func preferExponentiationOperator(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	report := func(node *ast.CallExpression) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "useExponentiation",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if len(node.Arguments) != 2 || len(sc.GetCommentsInside(node)) > 0 {
					return nil
				}
				for _, a := range node.Arguments {
					if a.Type() == "SpreadElement" {
						return nil
					}
				}
				base, exponent := node.Arguments[0], node.Arguments[1]
				shouldParenthesizeBase := doesBaseNeedParens(base)
				shouldParenthesizeExponent := doesExponentNeedParens(exponent)
				shouldParenthesizeAll := doesExponentiationExpressionNeedParens(node, sc)
				prefix, suffix := "", ""
				if !shouldParenthesizeAll {
					if !shouldParenthesizeBase {
						tokenBefore := sc.GetTokenBefore(node)
						if tokenBefore != nil && tokenBefore.Range[1] == node.GetRange()[0] &&
							!astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBefore), astutils.TokenOf(sc.GetFirstToken(base))) {
							prefix = " "
						}
					}
					if !shouldParenthesizeExponent {
						tokenAfter := sc.GetTokenAfter(node)
						if tokenAfter != nil && node.GetRange()[1] == tokenAfter.Range[0] &&
							!astutils.CanTokensBeAdjacent(astutils.TokenOf(sc.GetLastToken(exponent)), astutils.TokenOf(tokenAfter)) {
							suffix = " "
						}
					}
				}
				replacement := parenthesizeIfShould(
					parenthesizeIfShould(sc.GetText(base), shouldParenthesizeBase)+"**"+parenthesizeIfShould(sc.GetText(exponent), shouldParenthesizeExponent),
					shouldParenthesizeAll)
				return linter.Fixes(f.ReplaceText(node, prefix+replacement+suffix))
			},
		})
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			tracker := astutils.NewReferenceTracker(sc.GetScope(node))
			traceMap := &astutils.TraceMap{}
			traceMap.Prop("Math").Prop("pow").Call = true
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				report(ref.Node.(*ast.CallExpression))
			}
		},
	}
}
