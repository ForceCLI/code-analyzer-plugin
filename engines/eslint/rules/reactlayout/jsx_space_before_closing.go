package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-space-before-closing"] = jsxSpaceBeforeClosing
}

// jsxSpaceBeforeClosing ports the deprecated jsx-space-before-closing: the
// beforeSelfClosing check of jsx-tag-spacing with the options "always" and
// "never". Upstream also logs a deprecation notice once per process, which
// is not part of the rule's results.
func jsxSpaceBeforeClosing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	configuration := "always"
	if s, ok := ctx.Option(0).(string); ok && s != "" {
		configuration = s
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if !node.SelfClosing {
				return
			}
			leftToken := reactutil.GetTokenBeforeClosingBracket(node)
			closingSlash := sc.GetTokenAfter(leftToken)
			if leftToken.GetLoc().End.Line != closingSlash.Loc.Start.Line {
				return
			}
			if configuration == "always" && !sc.IsSpaceBetweenTokens(leftToken, closingSlash) {
				ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocAt(closingSlash.Loc.Start), MessageID: "needSpaceBeforeClose", Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(closingSlash, " "))
				}})
			} else if configuration == "never" && sc.IsSpaceBetweenTokens(leftToken, closingSlash) {
				ctx.Report(linter.ReportDescriptor{Node: node, Loc: linter.LocAt(closingSlash.Loc.Start), MessageID: "noSpaceBeforeClose", Fix: func(f *linter.RuleFixer) []linter.Fix {
					previous := sc.GetTokenBefore(closingSlash)
					return linter.Fixes(f.RemoveRange(ast.Range{previous.Range[1], closingSlash.Range[0]}))
				}})
			}
		},
	}
}
