package reactmisc

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/forbid-elements"] = forbidElements
}

var (
	componentIdentifierPattern = regexp.MustCompile(`^[A-Z_]`)
	domElementLiteralPattern   = regexp.MustCompile(`^[a-z][^.]*$`)
)

// forbidElements ports forbid-elements.
func forbidElements(ctx *linter.RuleContext) linter.Listeners {
	forbidden := map[string]any{}
	list, _ := ctx.ObjectOption(0)["forbid"].([]any)
	for _, item := range list {
		switch v := item.(type) {
		case string:
			forbidden[v] = nil
		case map[string]any:
			forbidden[jsvalue.ToString(v["element"])] = v["message"]
		}
	}
	reportIfForbidden := func(element string, node ast.Node) {
		message, ok := forbidden[element]
		if !ok {
			return
		}
		if truthy(message) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "forbiddenElement_message", Data: map[string]any{"element": element, "message": message}})
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "forbiddenElement", Data: map[string]any{"element": element}})
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			name := n.(*ast.JSXOpeningElement).Name
			reportIfForbidden(ctx.SourceCode.GetText(name), name)
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !reactutil.IsCreateElement(ctx, node) || len(node.Arguments) == 0 {
				return
			}
			switch argument := node.Arguments[0].(type) {
			case *ast.Identifier:
				if componentIdentifierPattern.MatchString(argument.Name) {
					reportIfForbidden(argument.Name, argument)
				}
			case *ast.Literal:
				value := jsvalue.ToString(literalValue(argument))
				if domElementLiteralPattern.MatchString(value) {
					reportIfForbidden(value, argument)
				}
			case *ast.MemberExpression:
				reportIfForbidden(ctx.SourceCode.GetText(argument), argument)
			}
		},
	}
}
