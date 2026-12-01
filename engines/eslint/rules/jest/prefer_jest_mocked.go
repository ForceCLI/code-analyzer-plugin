package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-jest-mocked", preferJestMocked) }

var preferJestMockedTypes = map[string]bool{"Mock": true, "MockedFunction": true, "MockedClass": true, "MockedObject": true}

// preferJestMocked ports prefer-jest-mocked.
func preferJestMocked(ctx *linter.RuleContext) linter.Listeners {
	check := func(n ast.Node, typeAnnotation, expression ast.Node) {
		reference, ok := typeAnnotation.(*ast.TSTypeReference)
		if !ok {
			return
		}
		name, ok := reference.TypeName.(*ast.TSQualifiedName)
		if !ok {
			return
		}
		left, ok1 := name.Left.(*ast.Identifier)
		right, ok2 := name.Right.(*ast.Identifier)
		if !ok1 || !ok2 || left.Name != "jest" || !preferJestMockedTypes[right.Name] {
			return
		}
		r := followTypeAssertionChain(expression).GetRange()
		fnName := ctx.SourceCode.Slice(r[0], r[1])
		ctx.Report(linter.ReportDescriptor{
			Node:      n,
			MessageID: "useJestMocked",
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(fixer.ReplaceText(n, "jest.mocked("+fnName+")"))
			},
		})
	}
	return linter.Listeners{
		"TSAsExpression": func(n ast.Node) {
			if typeOf(n.GetParent()) == "TSAsExpression" {
				return
			}
			node := n.(*ast.TSAsExpression)
			check(n, node.TypeAnnotation, node.Expression)
		},
		"TSTypeAssertion": func(n ast.Node) {
			node := n.(*ast.TSTypeAssertion)
			check(n, node.TypeAnnotation, node.Expression)
		},
	}
}
