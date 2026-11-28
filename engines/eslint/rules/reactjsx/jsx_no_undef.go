package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-no-undef"] = jsxNoUndef
}

// jsxNoUndef ports jsx-no-undef: component names in JSX that no variable
// declares (up to the module scope, or the global scope with
// allowGlobals or in scripts).
func jsxNoUndef(ctx *linter.RuleContext) linter.Listeners {
	allowGlobals, _ := ctx.ObjectOption(0)["allowGlobals"].(bool)
	check := func(node *ast.JSXIdentifier) {
		if node.Name == "this" {
			return
		}
		s := ctx.SourceCode.GetScope(node)
		upperBound := scope.TypeGlobal
		if !allowGlobals && ctx.SourceCode.AST.SourceType == "module" {
			upperBound = scope.TypeModule
		}
		variables := append([]*scope.Variable{}, s.Variables...)
		for s.Type != upperBound && s.Type != scope.TypeGlobal {
			s = s.Upper
			variables = append(append([]*scope.Variable{}, s.Variables...), variables...)
		}
		if len(s.ChildScopes) > 0 {
			variables = append(append([]*scope.Variable{}, s.ChildScopes[0].Variables...), variables...)
			if len(s.ChildScopes[0].ChildScopes) > 0 {
				variables = append(append([]*scope.Variable{}, s.ChildScopes[0].ChildScopes[0].Variables...), variables...)
			}
		}
		for _, v := range variables {
			if v.Name == node.Name {
				return
			}
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "undefined", Data: map[string]any{"identifier": node.Name}})
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			switch name := node.Name.(type) {
			case *ast.JSXIdentifier:
				if reactutil.IsDOMComponent(node) {
					return
				}
				check(name)
			case *ast.JSXMemberExpression:
				var object ast.Node = name
				for {
					object = reactutil.Child(object, "object")
					if object == nil {
						return
					}
					if id, ok := object.(*ast.JSXIdentifier); ok {
						check(id)
						return
					}
				}
			}
		},
	}
}
