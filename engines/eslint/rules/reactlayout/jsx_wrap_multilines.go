package reactlayout

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-wrap-multilines"] = jsxWrapMultilines
}

var wrapMultilinesDefaults = map[string]any{
	"declaration": "parens",
	"assignment":  "parens",
	"return":      "parens",
	"arrow":       "parens",
	"condition":   "ignore",
	"logical":     "ignore",
	"prop":        "ignore",
}

// jsxWrapMultilines ports jsx-wrap-multilines: parentheses around
// multiline JSX in declarations, assignments, returns, arrow function
// bodies, conditions, logical expressions and attribute values.
func jsxWrapMultilines(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	getOption := func(t string) any {
		if v, ok := ctx.ObjectOption(0)[t]; ok {
			return v
		}
		return wrapMultilinesDefaults[t]
	}
	isEnabled := func(t string) bool {
		option := getOption(t)
		return truthy(option) && option != "ignore"
	}
	isParenthesized := func(n ast.Node) bool { return reactutil.IsParenthesized(sc, n) }
	isMultilines := func(n ast.Node) bool { return n.GetLoc().Start.Line != n.GetLoc().End.Line }
	report := func(node ast.Node, messageID string, fix func(*linter.RuleFixer) []linter.Fix) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Fix: fix})
	}
	check := func(node ast.Node, t string) {
		if node == nil || !reactutil.IsJSX(node) {
			return
		}
		option := getOption(t)
		if (option == true || option == "parens") && !isParenthesized(node) && isMultilines(node) {
			report(node, "missingParens", func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(node, "("+sc.GetText(node)+")"))
			})
		}
		if option == "parens-new-line" && isMultilines(node) {
			if !isParenthesized(node) {
				tokenBefore := sc.GetTokenBefore(node, linter.IncludeComments())
				tokenAfter := sc.GetTokenAfter(node, linter.IncludeComments())
				start := node.GetLoc().Start
				if tokenBefore.Loc.End.Line < start.Line {
					report(node, "missingParens", func(f *linter.RuleFixer) []linter.Fix {
						end := node.GetRange()[1]
						if tokenAfter != nil && (tokenAfter.Value == ";" || tokenAfter.Value == "}") {
							end = tokenAfter.Range[0]
						}
						separator := " "
						if tokenBefore.Value == "{" || tokenBefore.Value == "[" {
							separator = ""
						}
						indent, closingIndent := "", ""
						if start.Column > 0 {
							indent = strings.Repeat(" ", start.Column)
							// Upstream repeats a space start.Column - 2 times,
							// which throws for column 1; the port indents the
							// closing parenthesis by no spaces then.
							if start.Column >= 2 {
								closingIndent = strings.Repeat(" ", start.Column-2)
							}
						}
						return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBefore.Range[0], end},
							jsTrim(tokenBefore.Value)+separator+"(\n"+indent+sc.GetText(node)+"\n"+closingIndent+")"))
					})
				} else {
					report(node, "missingParens", func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(node, "(\n"+sc.GetText(node)+"\n)"))
					})
				}
			} else {
				needsOpening := sc.GetTokenBefore(node).Loc.End.Line == node.GetLoc().Start.Line
				needsClosing := node.GetLoc().End.Line == sc.GetTokenAfter(node).Loc.End.Line
				if needsOpening || needsClosing {
					report(node, "parensOnNewLines", func(f *linter.RuleFixer) []linter.Fix {
						fixed := sc.GetText(node)
						if needsOpening {
							fixed = "\n" + fixed
						}
						if needsClosing {
							fixed += "\n"
						}
						return linter.Fixes(f.ReplaceText(node, fixed))
					})
				}
			}
		}
		if option == "never" && isParenthesized(node) {
			tokenBefore := sc.GetTokenBefore(node)
			tokenAfter := sc.GetTokenAfter(node)
			report(node, "extraParens", func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBefore.Range[0], tokenAfter.Range[1]}, sc.GetText(node)))
			})
		}
	}
	return linter.Listeners{
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if !isEnabled("declaration") {
				return
			}
			if c, ok := node.Init.(*ast.ConditionalExpression); ok && !isEnabled("condition") {
				check(c.Consequent, "declaration")
				check(c.Alternate, "declaration")
				return
			}
			check(node.Init, "declaration")
		},
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			if !isEnabled("assignment") {
				return
			}
			if c, ok := node.Right.(*ast.ConditionalExpression); ok && !isEnabled("condition") {
				check(c.Consequent, "assignment")
				check(c.Alternate, "assignment")
				return
			}
			check(node.Right, "assignment")
		},
		"ReturnStatement": func(n ast.Node) {
			if isEnabled("return") {
				check(n.(*ast.ReturnStatement).Argument, "return")
			}
		},
		"ArrowFunctionExpression:exit": func(n ast.Node) {
			body := n.(*ast.ArrowFunctionExpression).Body
			if isEnabled("arrow") && body.Type() != "BlockStatement" {
				check(body, "arrow")
			}
		},
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			if isEnabled("condition") {
				check(node.Consequent, "condition")
				check(node.Alternate, "condition")
			}
		},
		"LogicalExpression": func(n ast.Node) {
			if isEnabled("logical") {
				check(n.(*ast.LogicalExpression).Right, "logical")
			}
		},
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			if !isEnabled("prop") || node.Value == nil {
				return
			}
			if container, ok := node.Value.(*ast.JSXExpressionContainer); ok {
				check(container.Expression, "prop")
			}
		},
	}
}
