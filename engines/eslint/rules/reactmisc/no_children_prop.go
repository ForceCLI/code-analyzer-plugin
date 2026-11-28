package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-children-prop"] = noChildrenProp
}

// noChildrenProp ports no-children-prop.
func noChildrenProp(ctx *linter.RuleContext) linter.Listeners {
	allowFunctions := truthy(ctx.ObjectOption(0)["allowFunctions"])
	isFunction := func(n ast.Node) bool {
		return allowFunctions && (reactutil.Is(n, "ArrowFunctionExpression") || reactutil.Is(n, "FunctionExpression"))
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			if !reactutil.NameIs(node.Name, "children") {
				return
			}
			if c, ok := node.Value.(*ast.JSXExpressionContainer); ok && isFunction(c.Expression) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "nestChildren"})
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !reactutil.IsCreateElement(ctx, node) || len(node.Arguments) < 2 {
				return
			}
			obj, ok := node.Arguments[1].(*ast.ObjectExpression)
			if !ok {
				return
			}
			var childrenProp *ast.Property
			for _, p := range obj.Properties {
				if prop, ok := p.(*ast.Property); ok && reactutil.NameIs(prop.Key, "children") {
					childrenProp = prop
					break
				}
			}
			if childrenProp != nil {
				if childrenProp.Value != nil && !isFunction(childrenProp.Value) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "passChildrenAsArgs"})
				}
			} else if len(node.Arguments) == 3 && isFunction(node.Arguments[2]) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "passFunctionAsArgs"})
			}
		},
		"JSXElement": func(n ast.Node) {
			children := n.(*ast.JSXElement).Children
			if len(children) == 1 {
				if c, ok := children[0].(*ast.JSXExpressionContainer); ok && isFunction(c.Expression) {
					ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "nestFunction"})
				}
			}
		},
	}
}
