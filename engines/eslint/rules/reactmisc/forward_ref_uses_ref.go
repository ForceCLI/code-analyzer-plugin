package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/forward-ref-uses-ref"] = forwardRefUsesRef
}

func isForwardRefCall(node ast.Node) bool {
	call, ok := node.(*ast.CallExpression)
	if !ok {
		return false
	}
	isForwardRef := func(n ast.Node) bool { return reactutil.Is(n, "Identifier") && reactutil.NameIs(n, "forwardRef") }
	if isForwardRef(call.Callee) {
		return true
	}
	m, ok := call.Callee.(*ast.MemberExpression)
	return ok && isForwardRef(m.Property)
}

// forwardRefUsesRef ports forward-ref-uses-ref.
func forwardRefUsesRef(ctx *linter.RuleContext) linter.Listeners {
	check := func(n ast.Node) {
		parent := n.GetParent()
		if !isForwardRefCall(parent) {
			return
		}
		params := reactutil.Children(n, "params")
		if len(params) != 1 {
			return
		}
		param := params[0]
		ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "missingRefParameter", Suggest: []linter.SuggestionDescriptor{
			{MessageID: "addRefParameter", Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				shouldAddParentheses := n.Type() == "ArrowFunctionExpression" && !reactutil.IsParenthesized(ctx.SourceCode, param)
				var fixes []linter.Fix
				suffix := ""
				if shouldAddParentheses {
					fixes = append(fixes, fixer.InsertTextBefore(param, "("))
					suffix = ")"
				}
				return append(fixes, fixer.InsertTextAfter(param, ", ref"+suffix))
			}},
			{MessageID: "removeForwardRef", Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(fixer.ReplaceText(parent, ctx.SourceCode.GetText(n)))
			}},
		}})
	}
	return linter.Listeners{
		"FunctionExpression":      check,
		"ArrowFunctionExpression": check,
	}
}
