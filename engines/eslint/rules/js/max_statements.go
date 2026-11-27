package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// maxStatements ports max-statements.
func maxStatements(ctx *linter.RuleContext) linter.Listeners {
	limit := maximumOption(ctx.Option(0), float64(10))
	ignoreTopLevelFunctions := jsTruthy(optionProperty(ctx.ObjectOption(1), "ignoreTopLevelFunctions"))
	type counted struct {
		node  ast.Node
		count int
	}
	var functionStack []int
	var topLevelFunctions []counted
	report := func(node ast.Node, count int) {
		if jsvalue.GreaterThan(float64(count), limit) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "exceed", Data: map[string]any{
				"name": upperCaseFirst(astutils.GetFunctionNameWithKind(node)), "count": count, "max": limit,
			}})
		}
	}
	start := func(ast.Node) { functionStack = append(functionStack, 0) }
	end := func(node ast.Node) {
		count := functionStack[len(functionStack)-1]
		functionStack = functionStack[:len(functionStack)-1]
		// The statements of a static block count toward no function.
		if node.Type() == "StaticBlock" {
			return
		}
		if ignoreTopLevelFunctions && len(functionStack) == 0 {
			topLevelFunctions = append(topLevelFunctions, counted{node, count})
		} else {
			report(node, count)
		}
	}
	l := linter.Listeners{
		"BlockStatement": func(n ast.Node) {
			if len(functionStack) > 0 {
				functionStack[len(functionStack)-1] += len(n.(*ast.BlockStatement).Body)
			}
		},
		"Program:exit": func(ast.Node) {
			if len(topLevelFunctions) == 1 {
				return
			}
			for _, f := range topLevelFunctions {
				report(f.node, f.count)
			}
		},
	}
	for _, t := range []string{"FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression", "StaticBlock"} {
		l[t] = start
		l[t+":exit"] = end
	}
	return l
}
