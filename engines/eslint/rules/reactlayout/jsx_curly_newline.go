package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-curly-newline"] = jsxCurlyNewline
}

// jsxCurlyNewline ports jsx-curly-newline: line breaks after { and before
// } of JSX expression containers.
func jsxCurlyNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	multiline, singleline := "consistent", "consistent"
	switch raw := ctx.Option(0).(type) {
	case string:
		if raw == "never" {
			multiline, singleline = "forbid", "forbid"
		}
	case map[string]any:
		if s, ok := raw["multiline"].(string); ok && s != "" {
			multiline = s
		}
		if s, ok := raw["singleline"].(string); ok && s != "" {
			singleline = s
		}
	}
	shouldHaveNewlines := func(expression ast.Node, hasLeftNewline bool) bool {
		option := singleline
		if expression.GetLoc().Start.Line != expression.GetLoc().End.Line {
			option = multiline
		}
		switch option {
		case "forbid":
			return false
		case "require":
			return true
		}
		return hasLeftNewline
	}
	return linter.Listeners{
		"JSXExpressionContainer": func(n ast.Node) {
			node := n.(*ast.JSXExpressionContainer)
			leftCurly := sc.GetFirstToken(node)
			rightCurly := sc.GetLastToken(node)
			afterLeft := sc.GetTokenAfter(leftCurly)
			beforeRight := sc.GetTokenBefore(rightCurly)
			hasLeftNewline := leftCurly.Loc.End.Line != afterLeft.Loc.Start.Line
			hasRightNewline := beforeRight.Loc.End.Line != rightCurly.Loc.Start.Line
			needsNewlines := shouldHaveNewlines(node.Expression, hasLeftNewline)
			if hasLeftNewline && !needsNewlines {
				ctx.Report(linter.ReportDescriptor{Node: leftCurly, MessageID: "unexpectedAfter", Fix: func(f *linter.RuleFixer) []linter.Fix {
					if jsTrim(sc.Slice(leftCurly.Range[1], afterLeft.Range[0])) != "" {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{leftCurly.Range[1], afterLeft.Range[0]}))
				}})
			} else if !hasLeftNewline && needsNewlines {
				ctx.Report(linter.ReportDescriptor{Node: leftCurly, MessageID: "expectedAfter", Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextAfter(leftCurly, "\n"))
				}})
			}
			if hasRightNewline && !needsNewlines {
				ctx.Report(linter.ReportDescriptor{Node: rightCurly, MessageID: "unexpectedBefore", Fix: func(f *linter.RuleFixer) []linter.Fix {
					if jsTrim(sc.Slice(beforeRight.Range[1], rightCurly.Range[0])) != "" {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{beforeRight.Range[1], rightCurly.Range[0]}))
				}})
			} else if !hasRightNewline && needsNewlines {
				ctx.Report(linter.ReportDescriptor{Node: rightCurly, MessageID: "expectedBefore", Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(rightCurly, "\n"))
				}})
			}
		},
	}
}
