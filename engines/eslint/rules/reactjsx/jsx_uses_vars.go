package reactjsx

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-uses-vars"] = jsxUsesVars
}

var tagNamePattern = regexp.MustCompile(`^[a-z]`)

// jsxUsesVars ports jsx-uses-vars: it marks the variables that JSX
// element names use as used, for no-unused-vars.
func jsxUsesVars(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			var name string
			switch x := node.Name.(type) {
			case *ast.JSXNamespacedName:
				return
			case *ast.JSXIdentifier:
				name = x.Name
				if name == "" || tagNamePattern.MatchString(name) {
					return
				}
			case *ast.JSXMemberExpression:
				parent := x.Object
				for reactutil.Child(parent, "object") != nil {
					parent = reactutil.Child(parent, "object")
				}
				name, _ = reactutil.Name(parent)
			default:
				return
			}
			ctx.SourceCode.MarkVariableAsUsed(name, node)
		},
	}
}
