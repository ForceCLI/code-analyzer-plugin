package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-array-constructor", noArrayConstructor) }

// noArrayConstructor ports no-array-constructor.
func noArrayConstructor(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	argumentsText := func(node, callee ast.Node) string {
		last := sc.GetLastToken(node)
		if last == nil || !astutils.IsClosingParenToken(last) {
			return ""
		}
		var first linter.Ranged = callee
		for {
			token := sc.GetTokenAfter(first)
			if token == nil || token == last {
				return ""
			}
			first = token
			if astutils.IsOpeningParenToken(token) {
				return sc.Slice(token.Range[1], last.Range[0])
			}
		}
	}
	check := func(node ast.Node, arguments []ast.Node, callee, typeArguments ast.Node) {
		id, ok := callee.(*ast.Identifier)
		if len(arguments) == 1 || !ok || id.Name != "Array" || typeArguments != nil {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "useLiteral",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(node, "["+argumentsText(node, callee)+"]"))
			},
		})
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			check(node, node.Arguments, node.Callee, node.TypeArguments)
		},
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			check(node, node.Arguments, node.Callee, node.TypeArguments)
		},
	}
}
