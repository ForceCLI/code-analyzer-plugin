package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-generated-empty-object-type", noGeneratedEmptyObjectType) }

// noGeneratedEmptyObjectType ports no-generated-empty-object-type
// (typescript-eslint 8.74.0): an intersection, or a type reference with type
// arguments outside an intersection, whose type is `{}` or a union with `{}`.
func noGeneratedEmptyObjectType(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()

	isEmptyObjectType := func(t *tsapi.Type) bool {
		// A type still awaiting type arguments (Record<T, unknown> in a
		// generic declaration) has no members either; every primitive is
		// assignable to `{}`, and such a type accepts number but not string.
		return tu.IsObjectType(t) &&
			!tu.IsObjectFlagSet(t, tsapi.ObjectFlagsClass|tsapi.ObjectFlagsInterface) &&
			len(checker.GetPropertiesOfType(t)) == 0 &&
			len(checker.GetIndexInfosOfType(t)) == 0 &&
			len(checker.GetSignaturesOfType(t, tsapi.SignatureKindCall)) == 0 &&
			len(checker.GetSignaturesOfType(t, tsapi.SignatureKindConstruct)) == 0 &&
			checker.IsTypeAssignableTo(checker.GetNumberType(), t) &&
			checker.IsTypeAssignableTo(checker.GetStringType(), t)
	}
	containsEmptyObjectType := func(t *tsapi.Type) bool {
		return isEmptyObjectType(t) || t.IsUnion() && slices.ContainsFunc(t.Types(), isEmptyObjectType)
	}
	checkNode := func(node ast.Node) {
		if containsEmptyObjectType(services.GetTypeAtLocation(node)) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noGeneratedEmptyObjectType"})
		}
	}
	return linter.Listeners{
		"TSIntersectionType": checkNode,
		"TSTypeReference": func(n ast.Node) {
			node := n.(*ast.TSTypeReference)
			if node.TypeArguments == nil {
				return
			}
			if _, ok := node.Parent.(*ast.TSIntersectionType); ok {
				return
			}
			checkNode(node)
		},
	}
}
