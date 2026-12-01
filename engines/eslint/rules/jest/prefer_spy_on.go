package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-spy-on", preferSpyOn) }

// mocksSpyOnJestFnCall ports getJestFnCall of prefer-spy-on: the call of
// jest.fn at the start of a chain of calls and member expressions.
func mocksSpyOnJestFnCall(n ast.Node) *ast.CallExpression {
	var obj ast.Node
	switch node := n.(type) {
	case *ast.MemberExpression:
		obj = node.Object
	case *ast.CallExpression:
		if callee, ok := node.Callee.(*ast.MemberExpression); ok {
			obj = callee.Object
		}
	default:
		return nil
	}
	if obj == nil {
		return nil
	}
	if obj.Type() == "Identifier" {
		if call, ok := n.(*ast.CallExpression); ok {
			if name, ok := getNodeName(call.Callee); ok && name == "jest.fn" {
				return call
			}
		}
		return nil
	}
	return mocksSpyOnJestFnCall(obj)
}

// preferSpyOn ports prefer-spy-on.
func preferSpyOn(ctx *linter.RuleContext) linter.Listeners {
	mockImplementation := func(jestFnCall *ast.CallExpression) string {
		if parent, ok := jestFnCall.GetParent().(*ast.MemberExpression); ok {
			if id, ok := parent.Property.(*ast.Identifier); ok && id.Name == "mockImplementation" {
				return ""
			}
		}
		if len(jestFnCall.Arguments) > 0 {
			if source := ctx.SourceCode.GetText(jestFnCall.Arguments[0]); source != "" {
				return ".mockImplementation(" + source + ")"
			}
		}
		return ".mockImplementation()"
	}
	return linter.Listeners{
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			left, ok := node.Left.(*ast.MemberExpression)
			if !ok {
				return
			}
			jestFnCall := mocksSpyOnJestFnCall(node.Right)
			if jestFnCall == nil {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      n,
				MessageID: "useJestSpyOn",
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					quote := ""
					if left.Property.Type() == "Identifier" && !left.Computed {
						quote = "'"
					}
					return linter.Fixes(
						fixer.InsertTextBefore(left, "jest.spyOn("),
						fixer.ReplaceTextRange(ast.Range{left.Object.GetRange()[1], left.Property.GetRange()[0]}, ", "+quote),
						fixer.ReplaceTextRange(ast.Range{left.Property.GetRange()[1], jestFnCall.GetRange()[1]}, quote+")"+mockImplementation(jestFnCall)),
					)
				},
			})
		},
	}
}
