package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("default-param-last", defaultParamLast) }

// defaultParamLast ports default-param-last.
func defaultParamLast(ctx *linter.RuleContext) linter.Listeners {
	isOptionalParam := func(node ast.Node) bool {
		switch node.Type() {
		case "ArrayPattern", "AssignmentPattern", "Identifier", "ObjectPattern", "RestElement":
			v, _ := node.Prop("optional")
			b, _ := v.(bool)
			return b
		}
		return false
	}
	isPlainParam := func(node ast.Node) bool {
		return !(node.Type() == "AssignmentPattern" || node.Type() == "RestElement" || isOptionalParam(node))
	}
	check := func(node ast.Node) {
		params := astutils.FunctionParams(node)
		hasSeenPlainParam := false
		for i := len(params) - 1; i >= 0; i-- {
			current := params[i]
			param := current
			if p, ok := current.(*ast.TSParameterProperty); ok {
				param = p.Parameter
			}
			if isPlainParam(param) {
				hasSeenPlainParam = true
				continue
			}
			if hasSeenPlainParam && (isOptionalParam(param) || param.Type() == "AssignmentPattern") {
				ctx.Report(linter.ReportDescriptor{Node: current, MessageID: "shouldBeLast"})
			}
		}
	}
	return linter.Listeners{
		"ArrowFunctionExpression": check,
		"FunctionDeclaration":     check,
		"FunctionExpression":      check,
	}
}
