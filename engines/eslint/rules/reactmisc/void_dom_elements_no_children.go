package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/void-dom-elements-no-children"] = voidDOMElementsNoChildren
}

var voidDOMElements = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true, "hr": true, "img": true, "input": true,
	"keygen": true, "link": true, "menuitem": true, "meta": true, "param": true, "source": true, "track": true, "wbr": true,
}

// voidDOMElementsNoChildren ports void-dom-elements-no-children.
func voidDOMElementsNoChildren(ctx *linter.RuleContext) linter.Listeners {
	report := func(n ast.Node, element string) {
		ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "noChildrenInVoidEl", Data: map[string]any{"element": element}})
	}
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			el := n.(*ast.JSXElement)
			opening := el.OpeningElement.(*ast.JSXOpeningElement)
			id, ok := opening.Name.(*ast.JSXIdentifier)
			if !ok || !voidDOMElements[id.Name] {
				return
			}
			if len(el.Children) > 0 {
				report(n, id.Name)
			}
			for _, a := range opening.Attributes {
				attr, ok := a.(*ast.JSXAttribute)
				if !ok {
					continue
				}
				if reactutil.NameIs(attr.Name, "children") || reactutil.NameIs(attr.Name, "dangerouslySetInnerHTML") {
					report(n, id.Name)
					break
				}
			}
		},
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if !reactutil.Is(call.Callee, "MemberExpression") && !reactutil.Is(call.Callee, "Identifier") {
				return
			}
			if !reactutil.IsCreateElement(ctx, n) || len(call.Arguments) < 1 {
				return
			}
			lit, ok := call.Arguments[0].(*ast.Literal)
			if !ok {
				return
			}
			elementName, ok := stringValue(lit)
			if !ok || !voidDOMElements[elementName] {
				return
			}
			if len(call.Arguments) < 2 || call.Arguments[1].Type() != "ObjectExpression" {
				return
			}
			if len(call.Arguments) > 2 {
				report(n, elementName)
			}
			for _, p := range call.Arguments[1].(*ast.ObjectExpression).Properties {
				key := reactutil.Child(p, "key")
				if key == nil {
					continue
				}
				if reactutil.NameIs(key, "children") || reactutil.NameIs(key, "dangerouslySetInnerHTML") {
					report(n, elementName)
					break
				}
			}
		},
	}
}
