package jest

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-expect-assertions", preferExpectAssertions) }

// preferExpectAssertionsIsFirstStatement ports isFirstStatement. Upstream
// throws "Could not find BlockStatement" when no ancestor of the call is
// a block or an arrow function, which happens when the rule's count of
// functions is left above zero by a test nested in another test; the
// port answers that the call is not a first statement.
func preferExpectAssertionsIsFirstStatement(node ast.Node) bool {
	for current := node; current != nil; current = current.GetParent() {
		switch parent := current.GetParent().(type) {
		case *ast.BlockStatement:
			return len(parent.Body) > 0 && parent.Body[0] == current
		case *ast.ArrowFunctionExpression:
			return true
		}
	}
	return false
}

func preferExpectAssertionsRemoveExtraArguments(ctx *linter.RuleContext, call *ast.CallExpression, from int) linter.SuggestionDescriptor {
	return linter.SuggestionDescriptor{
		MessageID: "suggestRemovingExtraArguments",
		Fix: func(fixer *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(removeExtraArgumentsFixer(fixer, ctx, call, from))
		},
	}
}

func preferExpectAssertionsFirstMember(call *jestFnCall) string {
	if len(call.members) == 0 {
		return ""
	}
	return getAccessorValue(call.members[0])
}

// preferExpectAssertions ports prefer-expect-assertions.
func preferExpectAssertions(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	option := ctx.ObjectOption(0)
	onlyAsync, _ := option["onlyFunctionsWithAsyncKeyword"].(bool)
	onlyInLoop, _ := option["onlyFunctionsWithExpectInLoop"].(bool)
	onlyInCallback, _ := option["onlyFunctionsWithExpectInCallback"].(bool)
	expressionDepth := 0
	describeDepth := 0
	hasExpectInCallback := false
	hasExpectInLoop := false
	hasExpectAssertionsAsFirstStatement := false
	inTestCaseCall := false
	inForLoop := false
	inEachHook := false
	// When it is not negative, the expect calls of describe blocks at
	// this depth or deeper are covered by an expect.hasAssertions call
	// of a beforeEach or afterEach hook.
	coveredByHookAtDepth := -1

	shouldCheckFunction := func(testFunction ast.Node) bool {
		if !onlyAsync && !onlyInLoop && !onlyInCallback {
			return true
		}
		return onlyAsync && functionAsync(testFunction) || onlyInLoop && hasExpectInLoop || onlyInCallback && hasExpectInCallback
	}
	checkExpectHasAssertions := func(call *jestFnCall, fn *ast.CallExpression) {
		if preferExpectAssertionsFirstMember(call) == "hasAssertions" {
			if len(call.args) > 0 {
				ctx.Report(linter.ReportDescriptor{
					MessageID: "hasAssertionsTakesNoArguments",
					Node:      call.matcher,
					Suggest:   []linter.SuggestionDescriptor{preferExpectAssertionsRemoveExtraArguments(ctx, fn, 0)},
				})
			}
			return
		}
		if len(call.args) != 1 {
			loc := call.matcher.GetLoc()
			suggest := []linter.SuggestionDescriptor{}
			if len(call.args) > 0 {
				loc = call.args[1].GetLoc()
				suggest = append(suggest, preferExpectAssertionsRemoveExtraArguments(ctx, fn, 1))
			}
			ctx.Report(linter.ReportDescriptor{MessageID: "assertionsRequiresOneArgument", Suggest: suggest, Loc: linter.LocOf(loc)})
			return
		}
		arg := call.args[0]
		if lit, ok := arg.(*ast.Literal); ok {
			if v, ok := lit.Value.(float64); ok && !math.IsInf(v, 0) && v == math.Trunc(v) {
				return
			}
		}
		ctx.Report(linter.ReportDescriptor{MessageID: "assertionsRequiresNumberArgument", Node: arg})
	}
	enterExpression := func(ast.Node) {
		if inTestCaseCall {
			expressionDepth++
		}
	}
	exitExpression := func(ast.Node) {
		if inTestCaseCall {
			expressionDepth--
		}
	}
	enterForLoop := func(ast.Node) { inForLoop = true }
	exitForLoop := func(ast.Node) { inForLoop = false }

	return linter.Listeners{
		"FunctionExpression":           enterExpression,
		"FunctionExpression:exit":      exitExpression,
		"ArrowFunctionExpression":      enterExpression,
		"ArrowFunctionExpression:exit": exitExpression,
		"ForStatement":                 enterForLoop,
		"ForStatement:exit":            exitForLoop,
		"ForInStatement":               enterForLoop,
		"ForInStatement:exit":          exitForLoop,
		"ForOfStatement":               enterForLoop,
		"ForOfStatement:exit":          exitForLoop,
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call == nil {
				return
			}
			if call.kind == "describe" {
				describeDepth++
			}
			if call.kind == "hook" && strings.HasSuffix(call.name, "Each") {
				inEachHook = true
			}
			if call.kind == "test" {
				inTestCaseCall = true
				return
			}
			if call.kind != "expect" {
				return
			}
			if inEachHook && preferExpectAssertionsFirstMember(call) == "hasAssertions" {
				checkExpectHasAssertions(call, node)
				if coveredByHookAtDepth < 0 {
					coveredByHookAtDepth = describeDepth
				}
			}
			if inTestCaseCall {
				if member := preferExpectAssertionsFirstMember(call); expressionDepth == 1 && preferExpectAssertionsIsFirstStatement(node) && (member == "assertions" || member == "hasAssertions") {
					checkExpectHasAssertions(call, node)
					hasExpectAssertionsAsFirstStatement = true
				}
				if inForLoop {
					hasExpectInLoop = true
				}
				if expressionDepth > 1 {
					hasExpectInCallback = true
				}
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			call := p.parse(node)
			if call != nil && call.kind == "describe" {
				describeDepth--
				// The hook's coverage ends with the describe block of its
				// depth.
				if coveredByHookAtDepth > describeDepth {
					coveredByHookAtDepth = -1
				}
			}
			if call != nil && call.kind == "hook" && strings.HasSuffix(call.name, "Each") {
				inEachHook = false
			}
			if call == nil || call.kind != "test" {
				return
			}
			inTestCaseCall = false
			if len(node.Arguments) < 2 {
				return
			}
			testFn := node.Arguments[1]
			if !isFunction(testFn) || !shouldCheckFunction(testFn) {
				return
			}
			hasExpectInLoop = false
			hasExpectInCallback = false
			if hasExpectAssertionsAsFirstStatement {
				hasExpectAssertionsAsFirstStatement = false
				return
			}
			if coveredByHookAtDepth >= 0 && coveredByHookAtDepth <= describeDepth {
				return
			}
			body := functionBody(testFn)
			suggest := []linter.SuggestionDescriptor{}
			if body.Type() == "BlockStatement" {
				for _, s := range []struct{ messageID, text string }{
					{"suggestAddingHasAssertions", "expect.hasAssertions();"},
					{"suggestAddingAssertions", "expect.assertions();"},
				} {
					text := s.text
					suggest = append(suggest, linter.SuggestionDescriptor{
						MessageID: s.messageID,
						Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							r := body.GetRange()
							return linter.Fixes(fixer.InsertTextBeforeRange(ast.Range{r[0] + 1, r[1]}, text))
						},
					})
				}
			}
			ctx.Report(linter.ReportDescriptor{MessageID: "haveExpectAssertions", Node: n, Suggest: suggest})
		},
	}
}
