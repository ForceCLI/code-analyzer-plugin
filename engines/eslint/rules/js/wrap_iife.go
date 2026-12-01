package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// wrapIIFE ports wrap-iife.
func wrapIIFE(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	style, _ := ctx.Option(0).(string)
	if style == "" {
		style = "outside"
	}
	includeFunctionPrototypeMethods := optionBool(ctx.ObjectOption(1), "functionPrototypeMethods", false)

	isCalleeOfNewExpression := func(node ast.Node) bool {
		maybeCallee := node
		if c, ok := node.GetParent().(*ast.ChainExpression); ok {
			maybeCallee = c
		}
		parent, ok := maybeCallee.GetParent().(*ast.NewExpression)
		return ok && parent.Callee == maybeCallee
	}
	getFunctionNodeFromIIFE := func(node *ast.CallExpression) ast.Node {
		callee := astutils.SkipChainExpression(node.Callee)
		if _, ok := callee.(*ast.FunctionExpression); ok {
			return callee
		}
		if member, ok := callee.(*ast.MemberExpression); ok && includeFunctionPrototypeMethods {
			if _, ok := member.Object.(*ast.FunctionExpression); ok {
				if name, ok := astutils.GetStaticPropertyName(member); ok && (name == "call" || name == "apply") {
					return member.Object
				}
			}
		}
		return nil
	}

	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			innerNode := getFunctionNodeFromIIFE(node)
			if innerNode == nil {
				return
			}
			isCallExpressionWrapped := astutils.IsParenthesised(sc, node)
			isFunctionExpressionWrapped := astutils.IsParenthesised(sc, innerNode)
			switch {
			case !isCallExpressionWrapped && !isFunctionExpressionWrapped:
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "wrapInvocation",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						var nodeToSurround ast.Node = node
						if style == "inside" {
							nodeToSurround = innerNode
						}
						return linter.Fixes(f.ReplaceText(nodeToSurround, "("+sc.GetText(nodeToSurround)+")"))
					},
				})
			case style == "inside" && !isFunctionExpressionWrapped:
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "wrapExpression",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						// Grouping parentheses around the call move to the
						// function: (function(foo) {}(bar)) becomes
						// (function(foo) {})(bar). Parentheses of other syntax
						// (if (...)) and around the callee of new stay, and the
						// function gets its own.
						if astutils.IsParenthesized(1, node, sc) && !isCalleeOfNewExpression(node) {
							parenAfter := sc.GetTokenAfter(node)
							return linter.Fixes(f.ReplaceTextRange(
								ast.Range{innerNode.GetRange()[1], parenAfter.Range[1]},
								")"+sc.Slice(innerNode.GetRange()[1], parenAfter.Range[0]),
							))
						}
						return linter.Fixes(f.ReplaceText(innerNode, "("+sc.GetText(innerNode)+")"))
					},
				})
			case style == "outside" && !isCallExpressionWrapped:
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "moveInvocation",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						// (function(foo) {})(bar) becomes (function(foo) {}(bar)).
						parenAfter := sc.GetTokenAfter(innerNode)
						return linter.Fixes(f.ReplaceTextRange(
							ast.Range{parenAfter.Range[0], node.Range[1]},
							sc.Slice(parenAfter.Range[1], node.Range[1])+")",
						))
					},
				})
			}
		},
	}
}
