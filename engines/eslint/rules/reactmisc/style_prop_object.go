package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/style-prop-object"] = stylePropObject
}

// isNonNullaryLiteral reports whether node is a Literal whose value is not
// null (a regular expression's and a BigInt's values are objects).
func isNonNullaryLiteral(node ast.Node) bool {
	lit, ok := node.(*ast.Literal)
	return ok && (lit.Value != nil || lit.Regex != nil || lit.Bigint != "")
}

// stylePropObject ports style-prop-object.
func stylePropObject(ctx *linter.RuleContext) linter.Listeners {
	allowed := map[string]bool{}
	for _, s := range stringList(ctx.ObjectOption(0)["allow"]) {
		allowed[s] = true
	}
	checkIdentifiers := func(node *ast.Identifier) {
		variable := reactutil.GetVariableFromContext(ctx, node, node.Name)
		if variable == nil || len(variable.Defs) == 0 || variable.Defs[0].Node == nil {
			return
		}
		init := reactutil.Child(variable.Defs[0].Node, "init")
		if init != nil && isNonNullaryLiteral(init) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "stylePropNotObject"})
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if !reactutil.IsCreateElement(ctx, n) || len(call.Arguments) <= 1 {
				return
			}
			if name, ok := reactutil.Name(call.Arguments[0]); ok && name != "" && allowed[name] {
				return
			}
			obj, ok := call.Arguments[1].(*ast.ObjectExpression)
			if !ok {
				return
			}
			for _, p := range obj.Properties {
				property, ok := p.(*ast.Property)
				if !ok || property.Key == nil || property.Computed || !reactutil.NameIs(property.Key, "style") {
					continue
				}
				if id, ok := property.Value.(*ast.Identifier); ok {
					checkIdentifiers(id)
				} else if isNonNullaryLiteral(property.Value) {
					ctx.Report(linter.ReportDescriptor{Node: property.Value, MessageID: "stylePropNotObject"})
				}
				return
			}
		},
		"JSXAttribute": func(n ast.Node) {
			attr := n.(*ast.JSXAttribute)
			if attr.Value == nil || !reactutil.NameIs(attr.Name, "style") || !reactutil.Is(attr.Name, "JSXIdentifier") {
				return
			}
			if opening, ok := n.GetParent().(*ast.JSXOpeningElement); ok {
				if name, ok := opening.Name.(*ast.JSXIdentifier); ok && allowed[name.Name] {
					return
				}
			}
			container, ok := attr.Value.(*ast.JSXExpressionContainer)
			if !ok || isNonNullaryLiteral(container.Expression) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "stylePropNotObject"})
			} else if id, ok := container.Expression.(*ast.Identifier); ok {
				checkIdentifiers(id)
			}
		},
	}
}
