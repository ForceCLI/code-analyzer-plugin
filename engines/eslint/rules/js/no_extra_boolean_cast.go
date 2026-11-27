package js

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noExtraBooleanCast ports no-extra-boolean-cast.
func noExtraBooleanCast(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	enforceForLogicalOperands, _ := options["enforceForLogicalOperands"].(bool)
	enforceForInnerExpressions, _ := options["enforceForInnerExpressions"].(bool)

	isBooleanFunctionOrConstructorCall := func(node ast.Node) bool {
		var callee ast.Node
		switch n := node.(type) {
		case *ast.CallExpression:
			callee = n.Callee
		case *ast.NewExpression:
			callee = n.Callee
		default:
			return false
		}
		return astutils.IsSpecificID(callee, "Boolean")
	}
	firstArgument := func(node ast.Node) ast.Node {
		var args []ast.Node
		switch n := node.(type) {
		case *ast.CallExpression:
			args = n.Arguments
		case *ast.NewExpression:
			args = n.Arguments
		}
		if len(args) == 0 {
			return nil
		}
		return args[0]
	}
	isInBooleanContext := func(node ast.Node) bool {
		parent := node.GetParent()
		if isBooleanFunctionOrConstructorCall(parent) && node == firstArgument(parent) {
			return true
		}
		switch p := parent.(type) {
		case *ast.IfStatement:
			return node == p.Test
		case *ast.DoWhileStatement:
			return node == p.Test
		case *ast.WhileStatement:
			return node == p.Test
		case *ast.ConditionalExpression:
			return node == p.Test
		case *ast.ForStatement:
			return p.Test != nil && node == p.Test
		case *ast.UnaryExpression:
			return p.Operator == "!"
		}
		return false
	}
	var isInFlaggedContext func(node ast.Node) bool
	isInFlaggedContext = func(node ast.Node) bool {
		parent := node.GetParent()
		if parent.Type() == "ChainExpression" {
			return isInFlaggedContext(parent)
		}
		if enforceForLogicalOperands || enforceForInnerExpressions {
			if l, ok := parent.(*ast.LogicalExpression); ok {
				if l.Operator == "||" || l.Operator == "&&" {
					return isInFlaggedContext(parent)
				}
				if enforceForInnerExpressions && l.Operator == "??" && l.Right == node {
					return isInFlaggedContext(parent)
				}
			}
		}
		if enforceForInnerExpressions {
			if c, ok := parent.(*ast.ConditionalExpression); ok && (c.Consequent == node || c.Alternate == node) {
				return isInFlaggedContext(parent)
			}
			// Only the last expression of a sequence is its value.
			if s, ok := parent.(*ast.SequenceExpression); ok && s.Expressions[len(s.Expressions)-1] == node {
				return isInFlaggedContext(parent)
			}
		}
		return isInBooleanContext(node)
	}
	hasCommentsInside := func(node ast.Node) bool {
		return len(sc.GetCommentsInside(node)) > 0
	}
	precedence := astutils.GetPrecedence
	assignmentPrecedence := 1
	var needsParens func(previousNode, node ast.Node) bool
	needsParens = func(previousNode, node ast.Node) bool {
		if previousNode.GetParent().Type() == "ChainExpression" {
			return needsParens(previousNode.GetParent(), node)
		}
		if astutils.IsParenthesized(1, previousNode, sc) {
			// The parentheses around the previous node stay.
			return false
		}
		parent := previousNode.GetParent()
		switch p := parent.(type) {
		case *ast.CallExpression, *ast.NewExpression:
			return node.Type() == "SequenceExpression"
		case *ast.IfStatement, *ast.DoWhileStatement, *ast.WhileStatement, *ast.ForStatement, *ast.SequenceExpression:
			return false
		case *ast.ConditionalExpression:
			if previousNode == p.Test {
				return precedence(node) <= precedence(parent)
			}
			if previousNode == p.Consequent || previousNode == p.Alternate {
				return precedence(node) < assignmentPrecedence
			}
			panic(fmt.Errorf("Ternary child must be test, consequent, or alternate."))
		case *ast.UnaryExpression:
			return precedence(node) < precedence(parent)
		case *ast.LogicalExpression:
			if astutils.IsMixedLogicalAndCoalesceExpressions(node, parent) {
				return true
			}
			if previousNode == p.Left {
				return precedence(node) < precedence(parent)
			}
			return precedence(node) <= precedence(parent)
		}
		panic(fmt.Errorf("Unexpected parent type: %s", parent.Type()))
	}
	// needsSpaceBefore reports whether replacing node with text that
	// starts with the token first would merge it with the token before.
	needsSpaceBefore := func(node ast.Node, first astutils.AdjacentToken) bool {
		tokenBefore := sc.GetTokenBefore(node)
		return tokenBefore != nil && tokenBefore.Range[1] == node.GetRange()[0] &&
			!astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBefore), first)
	}
	return linter.Listeners{
		"UnaryExpression": func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			parent, ok := node.GetParent().(*ast.UnaryExpression)
			if node.Operator != "!" || !ok || parent.Operator != "!" {
				return
			}
			if !isInFlaggedContext(parent) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      parent,
				MessageID: "unexpectedNegation",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if hasCommentsInside(parent) {
						return nil
					}
					if needsParens(parent, node.Argument) {
						return linter.Fixes(f.ReplaceText(parent, "("+sc.GetText(node.Argument)+")"))
					}
					prefix := ""
					if needsSpaceBefore(parent, astutils.TokenOf(sc.GetFirstToken(node.Argument))) {
						prefix = " "
					}
					return linter.Fixes(f.ReplaceText(parent, prefix+sc.GetText(node.Argument)))
				},
			})
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !astutils.IsSpecificID(node.Callee, "Boolean") || !isInFlaggedContext(node) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpectedCall",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					parent := node.GetParent()
					switch len(node.Arguments) {
					case 0:
						if u, ok := parent.(*ast.UnaryExpression); ok && u.Operator == "!" {
							// !Boolean() is true.
							if hasCommentsInside(parent) {
								return nil
							}
							prefix := ""
							if first, _ := astutils.FirstTokenOf("true"); needsSpaceBefore(parent, first) {
								prefix = " "
							}
							return linter.Fixes(f.ReplaceText(parent, prefix+"true"))
						}
						// Boolean() is false.
						if hasCommentsInside(node) {
							return nil
						}
						return linter.Fixes(f.ReplaceText(node, "false"))
					case 1:
						argument := node.Arguments[0]
						if argument.Type() == "SpreadElement" || hasCommentsInside(node) {
							return nil
						}
						if needsParens(node, argument) {
							return linter.Fixes(f.ReplaceText(node, "("+sc.GetText(argument)+")"))
						}
						return linter.Fixes(f.ReplaceText(node, sc.GetText(argument)))
					}
					return nil
				},
			})
		},
	}
}
