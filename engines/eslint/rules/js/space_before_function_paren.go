package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// spaceBeforeFunctionParen ports space-before-function-paren.
func spaceBeforeFunctionParen(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	baseConfig := "always"
	if s, ok := ctx.Option(0).(string); ok {
		baseConfig = s
	}
	overrideConfig := ctx.ObjectOption(0)
	configFor := func(key string) string {
		if s, ok := overrideConfig[key].(string); ok && s != "" {
			return s
		}
		return baseConfig
	}

	isNamedFunction := func(node ast.Node) bool {
		if astutils.FunctionID(node) != nil {
			return true
		}
		switch parent := node.GetParent().(type) {
		case *ast.MethodDefinition:
			return true
		case *ast.Property:
			return parent.Kind == "get" || parent.Kind == "set" || parent.Method
		}
		return false
	}
	getConfigForFunction := func(node ast.Node) string {
		if arrow, ok := node.(*ast.ArrowFunctionExpression); ok {
			// Arrow functions that are not async or have no parentheses,
			// such as async foo => bar, are ignored.
			if arrow.Async && astutils.IsOpeningParenToken(sc.GetFirstToken(node, linter.Skip(1))) {
				return configFor("asyncArrow")
			}
		} else if isNamedFunction(node) {
			return configFor("named")
		} else if _, generator := astutils.FunctionFlags(node); !generator {
			// generator-star-spacing checks anonymous generators such as
			// function* () {}.
			return configFor("anonymous")
		}
		return "ignore"
	}
	checkFunction := func(node ast.Node) {
		config := getConfigForFunction(node)
		if config == "ignore" {
			return
		}
		right := sc.GetFirstToken(node, linter.Filter(astutils.IsOpeningParenToken))
		left := sc.GetTokenBefore(right)
		hasSpacing := sc.IsSpaceBetweenTokens(left, right)
		if hasSpacing && config == "never" {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(ast.SourceLocation{Start: left.Loc.End, End: right.Loc.Start}),
				MessageID: "unexpectedSpace",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					comments := sc.GetCommentsBefore(right)
					// A line comment between the tokens cannot be kept on
					// one line, so nothing is fixed.
					var text strings.Builder
					for _, comment := range comments {
						if comment.Type == "Line" {
							return nil
						}
						text.WriteString(sc.GetText(comment))
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{left.Range[1], right.Range[0]}, text.String()))
				},
			})
		} else if !hasSpacing && config == "always" {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(right.Loc),
				MessageID: "missingSpace",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(left, " "))
				},
			})
		}
	}

	return linter.Listeners{
		"ArrowFunctionExpression": checkFunction,
		"FunctionDeclaration":     checkFunction,
		"FunctionExpression":      checkFunction,
	}
}
