package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-unary-minus", noUnsafeUnaryMinus) }

// noUnsafeUnaryMinus ports no-unsafe-unary-minus.
func noUnsafeUnaryMinus(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"UnaryExpression": func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			if node.Operator != "-" {
				return
			}
			services := tu.GetParserServices(ctx)
			argType := tu.GetConstrainedTypeAtLocation(services, node.Argument)
			checker := services.Checker()
			for _, t := range tu.UnionConstituents(argType) {
				if !tu.HasTypeFlags(t, tsapi.TypeFlagsAny|tsapi.TypeFlagsNever|tsapi.TypeFlagsBigIntLike|tsapi.TypeFlagsNumberLike) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unaryMinus", Data: map[string]any{"type": checker.TypeToString(argType)}})
					return
				}
			}
		},
	}
}
