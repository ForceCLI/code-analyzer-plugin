package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-ending-with-an-expect", preferEndingWithAnExpect) }

func preferEndingWithAnExpectLastStatement(fn ast.Node) ast.Node {
	body := functionBody(fn)
	block, ok := body.(*ast.BlockStatement)
	if !ok {
		return body
	}
	if len(block.Body) == 0 {
		return nil
	}
	last := block.Body[len(block.Body)-1]
	if statement, ok := last.(*ast.ExpressionStatement); ok {
		return statement.Expression
	}
	return last
}

// preferEndingWithAnExpect ports prefer-ending-with-an-expect.
func preferEndingWithAnExpect(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	option := ctx.ObjectOption(0)
	assertFunctionNames := stringsOption(option, "assertFunctionNames", []string{"expect"})
	additionalTestBlockFunctions := stringsOption(option, "additionalTestBlockFunctions", nil)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			name, _ := getNodeName(node.Callee)
			isAdditional := false
			for _, f := range additionalTestBlockFunctions {
				if f == name {
					isAdditional = true
				}
			}
			if !p.isType(node, "test") && !isAdditional {
				return
			}
			if len(node.Arguments) < 2 || !isFunction(node.Arguments[1]) {
				return
			}
			lastStatement := preferEndingWithAnExpectLastStatement(node.Arguments[1])
			if await, ok := lastStatement.(*ast.AwaitExpression); ok {
				lastStatement = await.Argument
			}
			if call, ok := lastStatement.(*ast.CallExpression); ok {
				if p.isType(call, "expect") {
					return
				}
				// Upstream tests the name as a string; a callee without a
				// name gives "null".
				calleeName, ok := getNodeName(call.Callee)
				if !ok {
					calleeName = "null"
				}
				if matchesAssertFunctionName(calleeName, assertFunctionNames) {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{MessageID: "mustEndWithExpect", Node: node.Callee})
		},
	}
}
