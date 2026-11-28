package react

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-arrow-function-lifecycle"] = detect(noArrowFunctionLifecycle)
}

// lifecycleRuleText is getRuleText: the text that replaces the part of a
// property or class field between its key and the arrow function's body.
func lifecycleRuleText(node ast.Node, value *ast.ArrowFunctionExpression) string {
	names := make([]string, len(value.Params))
	for i, p := range value.Params {
		names[i], _ = reactutil.Name(p)
	}
	switch node.Type() {
	case "Property":
		return ": function(" + strings.Join(names, ", ") + ") "
	case "ClassProperty", "PropertyDefinition":
		return "(" + strings.Join(names, ", ") + ") "
	}
	return ""
}

// noArrowFunctionLifecycle ports no-arrow-function-lifecycle: a lifecycle
// method of a component written as an arrow function.
func noArrowFunctionLifecycle(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	sc := ctx.SourceCode
	check := func(node ast.Node) {
		valueNode := reactutil.Child(node, "value")
		if valueNode == nil {
			return
		}
		propertyName := reactutil.GetPropertyName(node)
		methods := reactutil.InstanceLifecycleMethods
		if static, _ := node.Prop("static"); static == true && !reactutil.IsES5Component(ctx, node) {
			methods = reactutil.StaticLifecycleMethods
		}
		value, ok := valueNode.(*ast.ArrowFunctionExpression)
		if !ok || !contains(methods, propertyName) {
			return
		}
		body := value.Body
		isBlockBody := body.Type() == "BlockStatement"
		var previousComments, nextComments []*linter.Token
		var bodyRange ast.Range
		if !isBlockBody {
			previousComments = sc.GetCommentsBefore(body)
			nextComments = sc.GetCommentsAfter(body)
			bodyRange[0] = body.GetRange()[0]
			if len(previousComments) > 0 {
				bodyRange[0] = previousComments[0].Range[0]
			}
			bodyRange[1] = body.GetRange()[1]
			if len(nextComments) > 0 {
				bodyRange[1] = nextComments[len(nextComments)-1].Range[1]
			}
			if body.Type() == "ObjectExpression" {
				// The parenthesis around an object body.
				bodyRange[1]++
			}
		}
		headEnd := body.GetRange()[0]
		if len(previousComments) > 0 {
			headEnd = previousComments[0].Range[0]
		}
		headRange := ast.Range{reactutil.Child(node, "key").GetRange()[1], headEnd}
		hasSemi := value.Expression && sc.Slice(value.GetRange()[1], node.GetRange()[1]) == ";"
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "lifecycle",
			Data:      map[string]any{"propertyName": propertyName},
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				fixes := []linter.Fix{fixer.ReplaceTextRange(headRange, lifecycleRuleText(node, value))}
				if !isBlockBody {
					var b strings.Builder
					b.WriteString("{ return ")
					for _, c := range previousComments {
						b.WriteString(sc.GetText(c))
					}
					b.WriteString(sc.GetText(body))
					for _, c := range nextComments {
						b.WriteString(sc.GetText(c))
					}
					b.WriteString("; }")
					end := bodyRange[1]
					if hasSemi {
						end++
					}
					fixes = append(fixes, fixer.ReplaceTextRange(ast.Range{bodyRange[0], end}, b.String()))
				}
				return fixes
			},
		})
	}
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				for _, property := range reactutil.GetComponentProperties(c.node) {
					if property != nil {
						check(property)
					}
				}
			}
		},
	}
}
