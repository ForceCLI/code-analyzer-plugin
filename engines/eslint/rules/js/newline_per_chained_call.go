package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// newlinePerChainedCall ports newline-per-chained-call.
func newlinePerChainedCall(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	ignoreChainWithDepth := 2
	if d, ok := ctx.ObjectOption(0)["ignoreChainWithDepth"].(float64); ok && d != 0 {
		ignoreChainWithDepth = int(d)
	}
	getPrefix := func(node *ast.MemberExpression) string {
		switch {
		case node.Computed && node.Optional:
			return "?.["
		case node.Computed:
			return "["
		case node.Optional:
			return "?."
		}
		return "."
	}
	getPropertyText := func(node *ast.MemberExpression) string {
		lines := astutils.LineBreakPattern.Split(sc.GetText(node.Property), -1)
		suffix := ""
		if node.Computed && len(lines) == 1 {
			suffix = "]"
		}
		return getPrefix(node) + lines[0] + suffix
	}
	return linter.Listeners{
		"CallExpression:exit": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := astutils.SkipChainExpression(node.Callee).(*ast.MemberExpression)
			if !ok {
				return
			}
			parent := astutils.SkipChainExpression(callee.Object)
			depth := 1
			for {
				var parentCallee ast.Node
				switch p := parent.(type) {
				case *ast.CallExpression:
					parentCallee = p.Callee
				case *ast.NewExpression:
					parentCallee = p.Callee
				}
				if parentCallee == nil {
					break
				}
				depth++
				// Upstream reads parent.callee.object, which is undefined, and
				// ends the loop, when the callee is not a member expression.
				member, ok := astutils.SkipChainExpression(parentCallee).(*ast.MemberExpression)
				if !ok {
					break
				}
				parent = astutils.SkipChainExpression(member.Object)
			}
			if depth > ignoreChainWithDepth && astutils.IsTokenOnSameLine(callee.Object, callee.Property) {
				firstTokenAfterObject := sc.GetTokenAfter(callee.Object, linter.Filter(astutils.Not(astutils.IsClosingParenToken)))
				end := callee.Loc.End
				ctx.Report(linter.ReportDescriptor{
					Node:      callee.Property,
					Loc:       &linter.ReportLoc{Start: firstTokenAfterObject.Loc.Start, End: &end},
					MessageID: "expected",
					Data:      map[string]any{"callee": getPropertyText(callee)},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextBefore(firstTokenAfterObject, "\n"))
					},
				})
			}
		},
	}
}
