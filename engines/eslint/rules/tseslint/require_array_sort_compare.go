package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("require-array-sort-compare", requireArraySortCompare) }

type requireArraySortCompareOptions struct {
	IgnoreStringArrays bool `json:"ignoreStringArrays"`
}

// requireArraySortCompare ports require-array-sort-compare.
func requireArraySortCompare(ctx *linter.RuleContext) linter.Listeners {
	var options requireArraySortCompareOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	isStringArrayNode := func(node ast.Node) bool {
		checker := services.Checker()
		t := tu.GetConstrainedTypeAtLocation(services, node)
		if !checker.IsArrayType(t) && !tsapi.IsTupleType(t) {
			return false
		}
		// An array of a type parameter constrained to string is a string
		// array too.
		args := checker.GetTypeArguments(t)
		if n := len(t.Target().AsInterfaceType().TypeParameters()); len(args) > n {
			args = args[:n]
		}
		for _, arg := range args {
			if constraint := checker.GetBaseConstraintOfType(arg); constraint != nil {
				arg = constraint
			}
			if tu.GetTypeName(checker, arg) != "string" {
				return false
			}
		}
		return true
	}
	// isAlwaysArray reports whether every constituent of a union is an
	// array or tuple type.
	isAlwaysArray := func(t *tsapi.Type) bool {
		checker := services.Checker()
		for _, part := range tu.UnionConstituents(t) {
			if !checker.IsArrayType(part) && !tsapi.IsTupleType(part) {
				return false
			}
		}
		return true
	}
	return linter.Listeners{
		"CallExpression[arguments.length=0] > MemberExpression": func(n ast.Node) {
			callee := n.(*ast.MemberExpression)
			if !tsutil.IsStaticMemberAccessOfValue(callee, sc, "sort", "toSorted") {
				return
			}
			calleeObjType := tu.GetConstrainedTypeAtLocation(services, callee.Object)
			if options.IgnoreStringArrays && isStringArrayNode(callee.Object) {
				return
			}
			if isAlwaysArray(calleeObjType) {
				ctx.Report(linter.ReportDescriptor{Node: callee.GetParent(), MessageID: "requireCompare"})
			}
		},
	}
}
