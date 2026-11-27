package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// maxDepth ports max-depth.
func maxDepth(ctx *linter.RuleContext) linter.Listeners {
	limit := maximumOption(ctx.Option(0), float64(4))
	var functionStack []int
	start := func(ast.Node) { functionStack = append(functionStack, 0) }
	end := func(ast.Node) { functionStack = functionStack[:len(functionStack)-1] }
	push := func(node ast.Node) {
		functionStack[len(functionStack)-1]++
		depth := functionStack[len(functionStack)-1]
		if jsvalue.GreaterThan(float64(depth), limit) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "tooDeeply", Data: map[string]any{"depth": depth, "maxDepth": limit}})
		}
	}
	pop := func(ast.Node) { functionStack[len(functionStack)-1]-- }
	l := linter.Listeners{
		"IfStatement": func(node ast.Node) {
			if node.GetParent().Type() != "IfStatement" {
				push(node)
			}
		},
	}
	for _, t := range []string{"Program", "FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression", "StaticBlock"} {
		l[t] = start
		l[t+":exit"] = end
	}
	for _, t := range []string{"SwitchStatement", "TryStatement", "DoWhileStatement", "WhileStatement", "WithStatement", "ForStatement", "ForInStatement", "ForOfStatement"} {
		l[t] = push
	}
	for _, t := range []string{"IfStatement", "SwitchStatement", "TryStatement", "DoWhileStatement", "WhileStatement", "WithStatement", "ForStatement", "ForInStatement", "ForOfStatement"} {
		l[t+":exit"] = pop
	}
	return l
}
