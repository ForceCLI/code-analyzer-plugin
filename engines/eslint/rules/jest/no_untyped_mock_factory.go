package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-untyped-mock-factory", noUntypedMockFactory) }

// mocksFindModuleName ports findModuleName: a string literal, or nil.
func mocksFindModuleName(n ast.Node) *ast.Literal {
	if lit, ok := n.(*ast.Literal); ok {
		if _, ok := lit.Value.(string); ok {
			return lit
		}
	}
	return nil
}

func mocksFunctionReturnType(n ast.Node) ast.Node {
	switch f := n.(type) {
	case *ast.FunctionExpression:
		return f.ReturnType
	case *ast.ArrowFunctionExpression:
		return f.ReturnType
	}
	return nil
}

// noUntypedMockFactory ports no-untyped-mock-factory.
func noUntypedMockFactory(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			if len(node.Arguments) != 2 || !p.isType(node, "jest") || !isSupportedAccessor(callee.Property, nil) {
				return
			}
			if name := getAccessorValue(callee.Property); name != "mock" && name != "doMock" {
				return
			}
			nameNode, factoryNode := node.Arguments[0], node.Arguments[1]
			if args, ok := node.TypeArguments.(*ast.TSTypeParameterInstantiation); ok && len(args.Params) > 0 {
				return
			}
			if isFunction(factoryNode) && mocksFunctionReturnType(factoryNode) != nil {
				return
			}
			moduleName := mocksFindModuleName(nameNode)
			raw := "./module-name"
			if moduleName != nil {
				raw = moduleName.Raw
			}
			ctx.Report(linter.ReportDescriptor{
				MessageID: "addTypeParameterToModuleMock",
				Data:      map[string]any{"moduleName": raw},
				Node:      n,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					if moduleName == nil {
						return nil
					}
					return linter.Fixes(fixer.InsertTextAfter(callee, "<typeof import("+moduleName.Raw+")>"))
				},
			})
		},
	}
}
