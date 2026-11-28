package reactlayout

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-first-prop-new-line"] = jsxFirstPropNewLine
}

// jsxFirstPropNewLine ports jsx-first-prop-new-line: whether the first
// attribute of an element is on the line of its name.
func jsxFirstPropNewLine(ctx *linter.RuleContext) linter.Listeners {
	configuration, _ := ctx.Option(0).(string)
	if configuration == "" {
		configuration = "multiline-multiprop"
	}
	isMultiline := func(n ast.Node) bool {
		return n.GetLoc().Start.Line < n.GetLoc().End.Line
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			count := len(node.Attributes)
			switch {
			case (configuration == "multiline" && isMultiline(node)) ||
				(configuration == "multiline-multiprop" && isMultiline(node) && count > 1) ||
				(configuration == "multiprop" && count > 1) ||
				configuration == "always":
				if count == 0 {
					return
				}
				decl := node.Attributes[0]
				if decl.GetLoc().Start.Line == node.Loc.Start.Line {
					ctx.Report(linter.ReportDescriptor{Node: decl, MessageID: "propOnNewLine", Fix: func(f *linter.RuleFixer) []linter.Fix {
						start := node.Name
						if typeArguments := reactutil.GetTypeArguments(node); typeArguments != nil {
							start = typeArguments
						}
						return linter.Fixes(f.ReplaceTextRange(ast.Range{start.GetRange()[1], decl.GetRange()[0]}, "\n"))
					}})
				}
			case (configuration == "never" && count > 0) ||
				(configuration == "multiprop" && isMultiline(node) && count <= 1):
				if count == 0 {
					// Upstream reads the location of the missing first
					// attribute; see the documented difference.
					return
				}
				first := node.Attributes[0]
				if node.Loc.Start.Line < first.GetLoc().Start.Line {
					ctx.Report(linter.ReportDescriptor{Node: first, MessageID: "propOnSameLine", Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{node.Name.GetRange()[1], first.GetRange()[0]}, " "))
					}})
				}
			}
		},
	}
}
