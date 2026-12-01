package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// objectPropertyNewline ports object-property-newline.
func objectPropertyNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	allowSameLine := optionBool(options, "allowAllPropertiesOnSameLine", false) || optionBool(options, "allowMultiplePropertiesPerLine", false)
	messageID := "propertiesOnNewline"
	if allowSameLine {
		messageID = "propertiesOnNewlineAll"
	}
	return linter.Listeners{
		"ObjectExpression": func(n ast.Node) {
			node := n.(*ast.ObjectExpression)
			props := node.Properties
			if allowSameLine && len(props) > 1 {
				first := sc.GetFirstToken(props[0])
				last := sc.GetLastToken(props[len(props)-1])
				if first.Loc.End.Line == last.Loc.Start.Line {
					return
				}
			}
			for i := 1; i < len(props); i++ {
				lastOfPrevious := sc.GetLastToken(props[i-1])
				firstOfCurrent := sc.GetFirstToken(props[i])
				if lastOfPrevious.Loc.End.Line != firstOfCurrent.Loc.Start.Line {
					continue
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocOf(firstOfCurrent.Loc),
					MessageID: messageID,
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						comma := sc.GetTokenBefore(firstOfCurrent)
						rangeAfterComma := ast.Range{comma.Range[1], firstOfCurrent.Range[0]}
						// No fix when a comment is between the comma and the property.
						if strings.TrimSpace(sc.Slice(rangeAfterComma[0], rangeAfterComma[1])) != "" {
							return nil
						}
						return linter.Fixes(f.ReplaceTextRange(rangeAfterComma, "\n"))
					},
				})
			}
		},
	}
}
