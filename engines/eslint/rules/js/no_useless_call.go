package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUselessCall ports no-useless-call.
func noUselessCall(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	isCallOrNonVariadicApply := func(node *ast.CallExpression) (string, bool) {
		callee, ok := astutils.SkipChainExpression(node.Callee).(*ast.MemberExpression)
		if !ok || callee.Computed {
			return "", false
		}
		property, ok := callee.Property.(*ast.Identifier)
		if !ok {
			return "", false
		}
		if property.Name == "call" && len(node.Arguments) >= 1 {
			return property.Name, true
		}
		if property.Name == "apply" && len(node.Arguments) == 2 && node.Arguments[1].Type() == "ArrayExpression" {
			return property.Name, true
		}
		return "", false
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			name, ok := isCallOrNonVariadicApply(node)
			if !ok {
				return
			}
			callee := astutils.SkipChainExpression(node.Callee).(*ast.MemberExpression)
			applied := astutils.SkipChainExpression(callee.Object)
			thisArg := node.Arguments[0]
			valid := false
			if member, ok := applied.(*ast.MemberExpression); ok {
				valid = astutils.EqualTokens(member.Object, thisArg, sc)
			} else {
				valid = astutils.IsNullOrUndefined(thisArg)
			}
			if valid {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unnecessaryCall", Data: map[string]any{"name": name}})
			}
		},
	}
}
