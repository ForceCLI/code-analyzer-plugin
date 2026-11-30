package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-meaningless-void-operator", noMeaninglessVoidOperator) }

type noMeaninglessVoidOperatorOptions struct {
	CheckNever bool `json:"checkNever"`
}

// noMeaninglessVoidOperator ports no-meaningless-void-operator.
func noMeaninglessVoidOperator(ctx *linter.RuleContext) linter.Listeners {
	var options noMeaninglessVoidOperatorOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	return linter.Listeners{
		`UnaryExpression[operator="void"]`: func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			fix := func(f *linter.RuleFixer) []linter.Fix {
				tokens := sc.GetTokens(node)
				return linter.Fixes(f.RemoveRange(ast.Range{tokens[0].Range[0], tokens[1].Range[0]}))
			}
			argType := services.GetTypeAtLocation(node.Argument)
			every := func(flags tsapi.TypeFlags) bool {
				for _, part := range tu.UnionConstituents(argType) {
					if !tu.HasTypeFlags(part, flags) {
						return false
					}
				}
				return true
			}
			checker := services.Checker()
			if every(tsapi.TypeFlagsVoid | tsapi.TypeFlagsUndefined) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "meaninglessVoidOperator", Data: map[string]any{"type": checker.TypeToString(argType)}, Fix: fix})
			} else if options.CheckNever && every(tsapi.TypeFlagsVoid|tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNever) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "meaninglessVoidOperator",
					Data:      map[string]any{"type": checker.TypeToString(argType)},
					Suggest:   []linter.SuggestionDescriptor{{MessageID: "removeVoid", Fix: fix}},
				})
			}
		},
	}
}
