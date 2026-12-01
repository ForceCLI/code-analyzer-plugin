package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-snapshot-hint", preferSnapshotHint) }

// preferSnapshotHintIsMissingHint ports isSnapshotMatcherWithoutHint.
func preferSnapshotHintIsMissingHint(call *jestFnCall) bool {
	if len(call.args) == 0 {
		return true
	}
	// toThrowErrorMatchingSnapshot takes one argument, the hint.
	if !is(call.matcher, "toMatchSnapshot") {
		return len(call.args) != 1
	}
	if len(call.args) == 2 {
		return false
	}
	// The single argument of toMatchSnapshot is either a hint or an
	// object of asymmetric matchers.
	return !isStringNode(call.args[0], nil)
}

// preferSnapshotHint ports prefer-snapshot-hint.
func preferSnapshotHint(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	mode := "multi"
	if s, ok := ctx.Option(0).(string); ok {
		mode = s
	}
	var snapshotMatchers []*jestFnCall
	var depths []int
	expressionDepth := 0

	reportWithoutHints := func() {
		for _, m := range snapshotMatchers {
			if preferSnapshotHintIsMissingHint(m) {
				ctx.Report(linter.ReportDescriptor{MessageID: "missingHint", Node: m.matcher})
			}
		}
	}
	enterExpression := func(ast.Node) { expressionDepth++ }
	exitExpression := func(ast.Node) {
		expressionDepth--
		if mode == "always" {
			reportWithoutHints()
			snapshotMatchers = snapshotMatchers[:0]
		}
		if mode == "multi" && expressionDepth == 0 {
			if len(snapshotMatchers) > 1 {
				reportWithoutHints()
			}
			snapshotMatchers = snapshotMatchers[:0]
		}
	}
	return linter.Listeners{
		"Program:exit": func(n ast.Node) {
			enterExpression(n)
			exitExpression(n)
		},
		"FunctionExpression":           enterExpression,
		"FunctionExpression:exit":      exitExpression,
		"ArrowFunctionExpression":      enterExpression,
		"ArrowFunctionExpression:exit": exitExpression,
		"CallExpression:exit": func(n ast.Node) {
			if p.isType(n, "describe", "test") {
				expressionDepth = 0
				if len(depths) > 0 {
					expressionDepth = depths[len(depths)-1]
					depths = depths[:len(depths)-1]
				}
			}
		},
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil {
				return
			}
			if call.kind != "expect" {
				if call.kind == "describe" || call.kind == "test" {
					depths = append(depths, expressionDepth)
					expressionDepth = 0
				}
				return
			}
			if name := getAccessorValue(call.matcher); name != "toMatchSnapshot" && name != "toThrowErrorMatchingSnapshot" {
				return
			}
			snapshotMatchers = append(snapshotMatchers, call)
		},
	}
}
