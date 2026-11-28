package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-dynamic-delete", noDynamicDelete) }

// noDynamicDelete ports no-dynamic-delete.
func noDynamicDelete(ctx *linter.RuleContext) linter.Listeners {
	isAcceptableIndexExpression := func(property ast.Node) bool {
		if lit, ok := property.(*ast.Literal); ok {
			t := jsvalue.TypeOf(lit.Value)
			return t == "number" || t == "string"
		}
		if u, ok := property.(*ast.UnaryExpression); ok && u.Operator == "-" {
			if lit, ok := u.Argument.(*ast.Literal); ok {
				return jsvalue.TypeOf(lit.Value) == "number"
			}
		}
		return false
	}
	return linter.Listeners{
		"UnaryExpression[operator=delete]": func(n ast.Node) {
			member, ok := n.(*ast.UnaryExpression).Argument.(*ast.MemberExpression)
			if !ok || !member.Computed || isAcceptableIndexExpression(member.Property) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: member.Property, MessageID: "dynamicDelete"})
		},
	}
}
