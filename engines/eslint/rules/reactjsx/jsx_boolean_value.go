package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-boolean-value"] = jsxBooleanValue
}

// jsxBooleanValue ports jsx-boolean-value: attributes set to {true} where
// the value should be omitted ("never"), attributes without a value where
// it should be set ("always"), and with assumeUndefinedIsFalse attributes
// set to {false}.
func jsxBooleanValue(ctx *linter.RuleContext) linter.Listeners {
	configuration := "never"
	if s, ok := ctx.Option(0).(string); ok && s != "" {
		configuration = s
	}
	configObject := ctx.ObjectOption(1)
	exceptionKey := "always"
	if configuration == "always" {
		exceptionKey = "never"
	}
	exceptions := map[string]bool{}
	if list, ok := configObject[exceptionKey].([]any); ok {
		for _, x := range list {
			if s, ok := x.(string); ok {
				exceptions[s] = true
			}
		}
	}
	assumeUndefinedIsFalse, _ := configObject["assumeUndefinedIsFalse"].(bool)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			// propName is the attribute's name, or for a namespaced name the
			// name's node, which is no exception and shows as
			// [object Object].
			var propName any = node.Name
			isException := false
			if id, ok := node.Name.(*ast.JSXIdentifier); ok {
				propName = id.Name
				isException = exceptions[id.Name]
			}
			isAlways := (configuration == "always") != isException
			isNever := (configuration == "never") != isException
			data := map[string]any{"propName": propName}
			if isAlways && node.Value == nil {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "setBoolean", Data: data, Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.InsertTextAfter(node, "={true}"))
				}})
			}
			container, ok := node.Value.(*ast.JSXExpressionContainer)
			if !ok {
				return
			}
			lit, ok := container.Expression.(*ast.Literal)
			if !ok {
				return
			}
			if isNever && lit.Value == true {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "omitBoolean", Data: data, Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.RemoveRange(ast.Range{node.Name.GetRange()[1], container.Range[1]}))
				}})
			}
			if isNever && assumeUndefinedIsFalse && lit.Value == false {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "omitPropAndBoolean", Data: data, Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.RemoveRange(ast.Range{node.Name.GetRange()[0], container.Range[1]}))
				}})
			}
		},
	}
}
