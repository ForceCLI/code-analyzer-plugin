package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/button-has-type"] = buttonHasType
}

// buttonHasType ports button-has-type.
func buttonHasType(ctx *linter.RuleContext) linter.Listeners {
	configuration := map[string]any{"button": true, "submit": true, "reset": true}
	for k, v := range ctx.ObjectOption(0) {
		configuration[k] = v
	}
	reportMissing := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingType"})
	}
	reportComplex := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "complexType"})
	}
	checkValue := func(node ast.Node, value any) {
		key := jsxastutils.ToString(value)
		v, ok := configuration[key]
		if !ok && objectPrototypeKeys[key] {
			// The in operator finds Object.prototype's properties, whose
			// values are truthy.
			v, ok = true, true
		}
		if !ok {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidValue", Data: map[string]any{"value": key}})
		} else if !truthy(v) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "forbiddenValue", Data: map[string]any{"value": key}})
		}
	}
	var checkExpression func(node, expression ast.Node)
	checkExpression = func(node, expression ast.Node) {
		switch e := expression.(type) {
		case *ast.Literal:
			checkValue(node, literalValue(e))
		case *ast.TemplateLiteral:
			if len(e.Expressions) == 0 {
				checkValue(node, e.Quasis[0].(*ast.TemplateElement).Value.Raw)
			} else {
				reportComplex(e)
			}
		case *ast.ConditionalExpression:
			checkExpression(node, e.Consequent)
			checkExpression(node, e.Alternate)
		default:
			reportComplex(expression)
		}
	}
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			opening := n.(*ast.JSXElement).OpeningElement.(*ast.JSXOpeningElement)
			if !reactutil.NameIs(opening.Name, "button") {
				return
			}
			typeProp := jsxastutils.GetProp(opening.Attributes, "type", jsxastutils.DefaultGetPropOptions)
			if typeProp == nil {
				reportMissing(n)
				return
			}
			if c, ok := typeProp.(*ast.JSXAttribute).Value.(*ast.JSXExpressionContainer); ok {
				checkExpression(n, c.Expression)
				return
			}
			checkValue(n, jsxastutils.GetLiteralPropValue(typeProp))
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !reactutil.IsCreateElement(ctx, node) || len(node.Arguments) < 1 {
				return
			}
			if s, ok := stringValue(node.Arguments[0]); !ok || s != "button" {
				return
			}
			if len(node.Arguments) < 2 {
				reportMissing(node)
				return
			}
			obj, ok := node.Arguments[1].(*ast.ObjectExpression)
			if !ok {
				reportMissing(node)
				return
			}
			for _, p := range obj.Properties {
				if prop, ok := p.(*ast.Property); ok && reactutil.NameIs(prop.Key, "type") {
					checkExpression(node, prop.Value)
					return
				}
			}
			reportMissing(node)
		},
	}
}
