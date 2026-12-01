package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-to-be", preferToBe) }

func preferToBeIsNullLiteral(n ast.Node) bool {
	lit, ok := n.(*ast.Literal)
	return ok && lit.Value == nil && lit.Regex == nil && lit.Bigint == ""
}

// preferToBeShouldUseToBe ports shouldUseToBe: the first matcher argument,
// negated or not, is a literal other than a regular expression, or a
// template literal.
func preferToBeShouldUseToBe(call *jestFnCall) bool {
	firstArg := getFirstMatcherArg(call)
	if u, ok := firstArg.(*ast.UnaryExpression); ok && u.Operator == "-" {
		firstArg = u.Argument
	}
	if lit, ok := firstArg.(*ast.Literal); ok {
		return lit.Regex == nil
	}
	return firstArg.Type() == "TemplateLiteral"
}

// preferToBe ports prefer-to-be.
func preferToBe(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	report := func(whatToBe string, call *jestFnCall, node *ast.CallExpression, modifier ast.Node) {
		ctx.Report(linter.ReportDescriptor{
			MessageID: "useToBe" + whatToBe,
			Node:      call.matcher,
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				fixes := []linter.Fix{replaceAccessorFixer(fixer, call.matcher, "toBe"+whatToBe)}
				if len(call.args) > 0 && whatToBe != "" {
					fixes = append(fixes, removeExtraArgumentsFixer(fixer, ctx, node, 0))
				}
				if modifier != nil {
					member := modifier.GetParent().(*ast.MemberExpression)
					fixes = append(fixes, fixer.RemoveRange(ast.Range{matchers1AccessStart(ctx.SourceCode, member), member.GetRange()[1]}))
				}
				return fixes
			},
		})
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			matcherName := getAccessorValue(call.matcher)
			notModifier := matchers1NotModifier(call)
			if notModifier != nil && (matcherName == "toBeUndefined" || matcherName == "toBeDefined") {
				what := "Defined"
				if matcherName == "toBeDefined" {
					what = "Undefined"
				}
				report(what, call, node, notModifier)
				return
			}
			if !matchers1IsEqualityMatcher(matcherName) || len(call.args) == 0 {
				return
			}
			first := getFirstMatcherArg(call)
			undefinedName, nanName := "undefined", "NaN"
			switch {
			case preferToBeIsNullLiteral(first):
				report("Null", call, node, nil)
			case isIdentifier(first, &undefinedName):
				what := "Undefined"
				if notModifier != nil {
					what = "Defined"
				}
				report(what, call, node, notModifier)
			case isIdentifier(first, &nanName):
				report("NaN", call, node, nil)
			case preferToBeShouldUseToBe(call) && matcherName != "toBe":
				report("", call, node, nil)
			}
		},
	}
}
