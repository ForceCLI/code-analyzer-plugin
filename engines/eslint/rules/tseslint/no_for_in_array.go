package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-for-in-array", noForInArray) }

// noForInArray ports no-for-in-array.
func noForInArray(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"ForInStatement": func(n ast.Node) {
			node := n.(*ast.ForInStatement)
			services := tu.GetParserServices(ctx)
			checker := services.Checker()
			t := tu.GetConstrainedTypeAtLocation(services, node.Right)
			if isTypeRecurser(t, func(t *tsapi.Type) bool {
				return checker.GetNumberIndexType(t) != nil && hasArrayishLength(checker, t)
			}) {
				ctx.Report(linter.ReportDescriptor{Loc: getForStatementHeadLoc(sc, node, node.Body), MessageID: "forInViolation"})
			}
		},
	}
}

func hasArrayishLength(checker *tsapi.Checker, t *tsapi.Type) bool {
	length := checker.GetPropertyOfType(t, "length")
	return length != nil && tu.HasTypeFlags(checker.GetTypeOfSymbol(length), tsapi.TypeFlagsNumberLike)
}

// isTypeRecurser is the isTypeRecurser of no-for-in-array and
// no-misused-spread: whether the predicate holds for the type or, for a
// union or intersection, for one of its constituents.
func isTypeRecurser(t *tsapi.Type, predicate func(*tsapi.Type) bool) bool {
	if t.Flags()&(tsapi.TypeFlagsUnion|tsapi.TypeFlagsIntersection) != 0 {
		for _, part := range t.Types() {
			if isTypeRecurser(part, predicate) {
				return true
			}
		}
		return false
	}
	return predicate(t)
}
