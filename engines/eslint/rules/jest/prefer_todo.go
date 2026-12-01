package jest

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-todo", preferTodo) }

func preferTodoIsEmptyFunction(n ast.Node) bool {
	if !isFunction(n) {
		return false
	}
	block, ok := functionBody(n).(*ast.BlockStatement)
	return ok && len(block.Body) == 0
}

func preferTodoFixer(call *jestFnCall, fixer *linter.RuleFixer) linter.Fix {
	if len(call.members) > 0 {
		return replaceAccessorFixer(fixer, call.members[0], "todo")
	}
	return fixer.ReplaceText(call.head.node, call.head.local+".todo")
}

func preferTodoIsTargetedTestCase(call *jestFnCall) bool {
	for _, member := range call.members {
		if getAccessorValue(member) != "skip" {
			return false
		}
	}
	return !strings.HasPrefix(call.name, "x") && !strings.HasPrefix(call.name, "f")
}

// preferTodo ports prefer-todo.
func preferTodo(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if len(node.Arguments) == 0 {
				return
			}
			title := node.Arguments[0]
			call := p.parse(node)
			if call == nil || call.kind != "test" || !preferTodoIsTargetedTestCase(call) || !isStringNode(title, nil) {
				return
			}
			if len(node.Arguments) > 1 && preferTodoIsEmptyFunction(node.Arguments[1]) {
				callback := node.Arguments[1]
				ctx.Report(linter.ReportDescriptor{
					MessageID: "emptyTest",
					Node:      n,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(
							fixer.RemoveRange(ast.Range{title.GetRange()[1], callback.GetRange()[1]}),
							preferTodoFixer(call, fixer),
						)
					},
				})
			}
			if len(node.Arguments) == 1 {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "unimplementedTest",
					Node:      n,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(preferTodoFixer(call, fixer))
					},
				})
			}
		},
	}
}
