package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-assertion", noUnnecessaryAssertion) }

// noUnnecessaryAssertionCanBe reports whether a type, or a member of a
// union type, has one of the flags.
func noUnnecessaryAssertionCanBe(t *tsapi.Type, flags tsapi.TypeFlags) bool {
	if t.Flags()&tsapi.TypeFlagsUnion != 0 {
		for _, part := range t.Types() {
			if part.Flags()&flags != 0 {
				return true
			}
		}
		return false
	}
	return t.Flags()&flags != 0
}

// noUnnecessaryAssertion ports no-unnecessary-assertion, which requires
// type information.
func noUnnecessaryAssertion(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	if !tu.IsStrictCompilerOptionEnabled(services.Program.CompilerOptions(), "strictNullChecks") {
		start := ast.Position{Line: 0, Column: 0}
		ctx.Report(linter.ReportDescriptor{Loc: &linter.ReportLoc{Start: start, End: &start}, MessageID: "noStrictNullCheck"})
	}
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			call := p.parse(n)
			if call == nil || call.kind != "expect" {
				return
			}
			head, ok := call.head.node.GetParent().(*ast.CallExpression)
			if !ok {
				return
			}
			matcherName := getAccessorValue(call.matcher)
			if matcherName != "toBeNull" && matcherName != "toBeDefined" && matcherName != "toBeUndefined" && matcherName != "toBeNaN" {
				return
			}
			for _, modifier := range call.modifiers {
				if getAccessorValue(modifier) != "not" {
					return
				}
			}
			desired := tsapi.TypeFlagsAny | tsapi.TypeFlagsUnknown
			thing := "undefined"
			switch matcherName {
			case "toBeNaN":
				desired |= tsapi.TypeFlagsNumberLike
				thing = "a number"
			case "toBeNull":
				desired |= tsapi.TypeFlagsNull
				thing = "null"
			default:
				desired |= tsapi.TypeFlagsUndefined
			}
			var argument ast.Node
			if len(head.Arguments) > 0 {
				argument = head.Arguments[0]
			}
			if argument == nil {
				// Without an argument upstream gets TypeScript's error
				// type, which has the flag Any.
				return
			}
			if noUnnecessaryAssertionCanBe(services.GetTypeAtLocation(argument), desired) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "unnecessaryAssertion", Data: map[string]any{"thing": thing}})
		},
	}
}
