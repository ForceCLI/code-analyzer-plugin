package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noMultiSpacesCommentValue shortens the value of a comment for a message:
// the first line, cut to 12 characters followed by "..." when the comment
// has more lines or more characters.
func noMultiSpacesCommentValue(token *linter.Token) string {
	valueLines := strings.Split(token.Value, "\n")
	value := valueLines[0]
	if len(valueLines) == 1 && utf16Len(value) <= 12 {
		return value
	}
	return styleUTF16Slice(value, 0, 12) + "..."
}

// noMultiSpaces ports no-multi-spaces.
func noMultiSpaces(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(0)
	ignoreEOLComments := options["ignoreEOLComments"] == true
	exceptions := map[string]any{"Property": true}
	if o, ok := options["exceptions"].(map[string]any); ok {
		for k, v := range o {
			exceptions[k] = v
		}
	}
	hasExceptions := false
	for _, v := range exceptions {
		if v == true {
			hasExceptions = true
		}
	}

	return linter.Listeners{
		"Program": func(ast.Node) {
			tokensAndComments := sc.TokensAndComments
			for leftIndex, leftToken := range tokensAndComments {
				if leftIndex == len(tokensAndComments)-1 {
					break
				}
				rightToken := tokensAndComments[leftIndex+1]
				if !strings.Contains(sc.Slice(leftToken.Range[1], rightToken.Range[0]), "  ") || leftToken.Loc.End.Line < rightToken.Loc.Start.Line {
					continue
				}
				if ignoreEOLComments && astutils.IsCommentToken(rightToken) &&
					(leftIndex == len(tokensAndComments)-2 || rightToken.Loc.End.Line < tokensAndComments[leftIndex+2].Loc.Start.Line) {
					continue
				}
				if hasExceptions {
					if parentNode := sc.GetNodeByRangeIndex(rightToken.Range[0] - 1); parentNode != nil && exceptions[parentNode.Type()] == true {
						continue
					}
				}
				var displayValue string
				switch rightToken.Type {
				case "Block":
					displayValue = "/*" + noMultiSpacesCommentValue(rightToken) + "*/"
				case "Line":
					displayValue = "//" + noMultiSpacesCommentValue(rightToken)
				default:
					displayValue = rightToken.Value
				}
				end := rightToken.Loc.Start
				ctx.Report(linter.ReportDescriptor{
					Node:      rightToken,
					Loc:       &linter.ReportLoc{Start: leftToken.Loc.End, End: &end},
					MessageID: "multipleSpaces",
					Data:      map[string]any{"displayValue": displayValue},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{leftToken.Range[1], rightToken.Range[0]}, " "))
					},
				})
			}
		},
	}
}
