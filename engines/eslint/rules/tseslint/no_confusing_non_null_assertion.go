package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-confusing-non-null-assertion", noConfusingNonNullAssertion) }

// noConfusingNonNullAssertion ports no-confusing-non-null-assertion.
func noConfusingNonNullAssertion(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"BinaryExpression, AssignmentExpression": func(node ast.Node) {
			var operator string
			var left ast.Node
			switch n := node.(type) {
			case *ast.BinaryExpression:
				operator, left = n.Operator, n.Left
			case *ast.AssignmentExpression:
				operator, left = n.Operator, n.Left
			}
			var messageID string
			var data map[string]any
			switch operator {
			case "=":
				messageID = "confusingAssign"
			case "==", "===":
				messageID = "confusingEqual"
			case "in", "instanceof":
				messageID, data = "confusingOperator", map[string]any{"operator": operator}
			default:
				return
			}
			last := sc.GetLastToken(left)
			after := sc.GetTokenAfter(left)
			if last == nil || last.Type != "Punctuator" || last.Value != "!" || (after != nil && after.Value == ")") {
				return
			}
			wrapUpLeft := linter.SuggestionDescriptor{
				MessageID: "wrapUpLeft",
				Data:      map[string]any{"operator": operator},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(left, "("), f.InsertTextAfter(left, ")"))
				},
			}
			removeBang := func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.Remove(last)) }
			var suggestions []linter.SuggestionDescriptor
			if left.Type() == "TSNonNullExpression" {
				switch operator {
				case "=":
					suggestions = []linter.SuggestionDescriptor{{MessageID: "notNeedInAssign", Fix: removeBang}}
				case "==", "===":
					suggestions = []linter.SuggestionDescriptor{{MessageID: "notNeedInEqualTest", Fix: removeBang}}
				default:
					suggestions = []linter.SuggestionDescriptor{
						{MessageID: "notNeedInOperator", Data: map[string]any{"operator": operator}, Fix: removeBang},
						wrapUpLeft,
					}
				}
			} else {
				suggestions = []linter.SuggestionDescriptor{wrapUpLeft}
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data, Suggest: suggestions})
		},
	}
}
