package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-danger"] = noDanger
}

// noDanger ports no-danger: the dangerouslySetInnerHTML attribute of DOM
// elements and of the components that customComponentNames matches.
// Names are matched with minimatch 9's semantics; eslint-plugin-react
// uses minimatch 3.1.5.
func noDanger(ctx *linter.RuleContext) linter.Listeners {
	customComponentNames := stringList(ctx.ObjectOption(0)["customComponentNames"])
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			attr := n.(*ast.JSXAttribute)
			opening := n.GetParent().(*ast.JSXOpeningElement)
			var functionName string
			switch name := opening.Name.(type) {
			case *ast.JSXIdentifier:
				functionName = name.Name
			case *ast.JSXMemberExpression:
				object, _ := reactutil.Name(name.Object)
				if _, ok := name.Object.(*ast.JSXMemberExpression); ok {
					object = "undefined"
				}
				property, _ := reactutil.Name(name.Property)
				functionName = object + "." + property
			case *ast.JSXNamespacedName:
				// The name property is a node; minimatch reads it as
				// "[object Object]".
				functionName = "[object Object]"
			}
			enabled := false
			for _, pattern := range customComponentNames {
				if minimatch.Match(functionName, pattern, minimatch.Options{}) {
					enabled = true
					break
				}
			}
			name, ok := attr.Name.(*ast.JSXIdentifier)
			if !ok || name.Name != "dangerouslySetInnerHTML" {
				return
			}
			if enabled || reactutil.IsDOMComponent(opening) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "dangerousProp", Data: map[string]any{"name": name.Name}})
			}
		},
	}
}
