package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// maxParams ports max-params.
func maxParams(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option := ctx.Option(0)
	numParams := maximumOption(option, float64(3))
	countVoidThis := false
	if m, ok := option.(map[string]any); ok {
		countVoidThis = jsTruthy(optionProperty(m, "countVoidThis"))
	}
	check := func(node ast.Node) {
		var params []ast.Node
		if v, ok := node.Prop("params"); ok {
			params, _ = v.([]ast.Node)
		}
		hasVoidThisParam := false
		if len(params) > 0 {
			if id, ok := params[0].(*ast.Identifier); ok && id.Name == "this" {
				if ta, ok := id.TypeAnnotation.(*ast.TSTypeAnnotation); ok && ta.TypeAnnotation != nil && ta.TypeAnnotation.Type() == "TSVoidKeyword" {
					hasVoidThisParam = true
				}
			}
		}
		count := len(params)
		if hasVoidThisParam && !countVoidThis {
			count--
		}
		if jsvalue.GreaterThan(float64(count), numParams) {
			ctx.Report(linter.ReportDescriptor{
				Loc:       linter.LocOf(astutils.GetFunctionHeadLoc(node, sc)),
				Node:      node,
				MessageID: "exceed",
				Data:      map[string]any{"name": upperCaseFirst(astutils.GetFunctionNameWithKind(node)), "count": count, "max": numParams},
			})
		}
	}
	return linter.Listeners{
		"FunctionDeclaration":     check,
		"ArrowFunctionExpression": check,
		"FunctionExpression":      check,
		"TSDeclareFunction":       check,
		"TSFunctionType":          check,
	}
}
