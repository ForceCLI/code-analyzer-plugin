package react

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/require-render-return"] = detect(requireRenderReturn)
}

var (
	functionTypePattern = regexp.MustCompile(`Function(Expression|Declaration)$`)
	renderOwnerPattern  = regexp.MustCompile(`(MethodDefinition|Property|ClassProperty|PropertyDefinition)$`)
)

// findRenderMethod returns the render method of a component whose value
// is a function or arrow function expression, or nil.
func findRenderMethod(node ast.Node) ast.Node {
	for _, property := range reactutil.GetComponentProperties(node) {
		value := reactutil.Child(property, "value")
		if reactutil.GetPropertyName(property) == "render" && value != nil && reactutil.IsFunctionLikeExpression(value) {
			return property
		}
	}
	return nil
}

// requireRenderReturn ports require-render-return.
func requireRenderReturn(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	return linter.Listeners{
		"ReturnStatement": func(n ast.Node) {
			ancestors := ctx.SourceCode.GetAncestors(n)
			depth := 0
			for i := len(ancestors) - 1; i >= 0; i-- {
				ancestor := ancestors[i]
				if functionTypePattern.MatchString(ancestor.Type()) {
					depth++
				}
				if renderOwnerPattern.MatchString(ancestor.Type()) && reactutil.GetPropertyName(ancestor) == "render" && depth <= 1 {
					setFlag(comps, n, "hasReturnStatement", true)
				}
			}
		},
		"ArrowFunctionExpression": func(n ast.Node) {
			if !n.(*ast.ArrowFunctionExpression).Expression || reactutil.GetPropertyName(n.GetParent()) != "render" {
				return
			}
			setFlag(comps, n, "hasReturnStatement", true)
		},
		"Program:exit": func(ast.Node) {
			for _, comp := range comps.list() {
				method := findRenderMethod(comp.node)
				if method == nil || comp.flag("hasReturnStatement") {
					continue
				}
				if reactutil.IsES5Component(ctx, comp.node) || reactutil.IsES6Component(ctx, comp.node) {
					ctx.Report(linter.ReportDescriptor{Node: method, MessageID: "noRenderReturn"})
				}
			}
		},
	}
}
