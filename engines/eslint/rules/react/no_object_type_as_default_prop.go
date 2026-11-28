package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-object-type-as-default-prop"] = detect(noObjectTypeAsDefaultProp)
}

var forbiddenDefaultTypes = map[string]string{
	"ArrowFunctionExpression": "arrow function",
	"FunctionExpression":      "function expression",
	"ObjectExpression":        "object literal",
	"ArrayExpression":         "array literal",
	"ClassExpression":         "class expression",
	"NewExpression":           "construction expression",
	"JSXElement":              "JSX element",
}

// noObjectTypeAsDefaultProp ports no-object-type-as-default-prop: a
// default value of a destructured prop of a component that creates a new
// object on each render.
func noObjectTypeAsDefaultProp(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				params := reactutil.Children(c.node, "params")
				if len(params) == 0 {
					continue
				}
				pattern, ok := params[0].(*ast.ObjectPattern)
				if !ok {
					continue
				}
				for _, p := range pattern.Properties {
					prop, ok := p.(*ast.Property)
					if !ok {
						continue
					}
					value, ok := prop.Value.(*ast.AssignmentPattern)
					if !ok {
						continue
					}
					var propName any = jsvalue.Undefined
					if name, ok := reactutil.Name(prop.Key); ok {
						propName = name
					}
					forbiddenType := ""
					switch right := value.Right.(type) {
					case *ast.Literal:
						if right.Regex != nil {
							forbiddenType = "regex literal"
						}
					case *ast.CallExpression:
						if right.Callee.Type() == "Identifier" && nameOf(right.Callee) == "Symbol" {
							forbiddenType = "Symbol literal"
						}
					}
					if forbiddenType == "" {
						forbiddenType = forbiddenDefaultTypes[value.Right.Type()]
					}
					if forbiddenType == "" {
						continue
					}
					ctx.Report(linter.ReportDescriptor{Node: value, MessageID: "forbiddenTypeDefaultParam", Data: map[string]any{"propName": propName, "forbiddenType": forbiddenType}})
				}
			}
		},
	}
}
