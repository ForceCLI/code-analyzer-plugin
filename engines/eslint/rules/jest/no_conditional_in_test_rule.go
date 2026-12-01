package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-conditional-in-test", noConditionalInTest) }

// noConditionalInTest ports no-conditional-in-test. Its file is named
// no_conditional_in_test_rule.go because Go compiles a file whose name
// ends in _test.go only into the package's tests.
func noConditionalInTest(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	allowOptionalChaining, _ := ctx.ObjectOption(0)["allowOptionalChaining"].(bool)
	inTestCase := false
	maybeReportConditional := func(n ast.Node) {
		if inTestCase {
			ctx.Report(linter.ReportDescriptor{MessageID: "conditionalInTest", Node: n})
		}
	}
	listeners := linter.Listeners{
		"CallExpression": func(n ast.Node) {
			if p.isType(n, "test") {
				inTestCase = true
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "test") {
				inTestCase = false
			}
		},
		"IfStatement":           maybeReportConditional,
		"SwitchStatement":       maybeReportConditional,
		"ConditionalExpression": maybeReportConditional,
		"LogicalExpression":     maybeReportConditional,
	}
	if !allowOptionalChaining {
		listeners["ChainExpression"] = maybeReportConditional
	}
	return listeners
}
