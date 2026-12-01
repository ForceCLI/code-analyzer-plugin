package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-type-alias", noTypeAlias) }

// noTypeAlias ports the deprecated no-type-alias.
func noTypeAlias(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	option := func(name string) string {
		s, _ := options[name].(string)
		return s
	}
	allowAliases := option("allowAliases")
	allowCallbacks := option("allowCallbacks")
	allowConditionalTypes := option("allowConditionalTypes")
	allowConstructors := option("allowConstructors")
	allowGenerics := option("allowGenerics")
	allowLiterals := option("allowLiterals")
	allowMappedTypes := option("allowMappedTypes")
	allowTupleTypes := option("allowTupleTypes")

	unions := map[string]bool{"always": true, "in-unions": true, "in-unions-and-intersections": true}
	intersections := map[string]bool{"always": true, "in-intersections": true, "in-unions-and-intersections": true}
	compositions := map[string]bool{"in-unions": true, "in-intersections": true, "in-unions-and-intersections": true}
	aliasTypes := map[string]bool{
		"TSArrayType":           true,
		"TSImportType":          true,
		"TSIndexedAccessType":   true,
		"TSLiteralType":         true,
		"TSTemplateLiteralType": true,
		"TSTypeQuery":           true,
		"TSTypeReference":       true,
	}
	// compositionType is "TSUnionType", "TSIntersectionType" or empty for
	// a type that is not part of a composition.
	type typeWithLabel struct {
		node            ast.Node
		compositionType string
	}
	isSupportedComposition := func(isTopLevel bool, compositionType, allowed string) bool {
		return !compositions[allowed] ||
			(!isTopLevel && ((compositionType == "TSUnionType" && unions[allowed]) || (compositionType == "TSIntersectionType" && intersections[allowed])))
	}
	reportError := func(node ast.Node, compositionType string, isRoot bool, label string) {
		if isRoot {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noTypeAlias", Data: map[string]any{"alias": strings.ToLower(label)}})
			return
		}
		kind := "intersection"
		if compositionType == "TSUnionType" {
			kind = "union"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noCompositionAlias", Data: map[string]any{"compositionType": kind, "typeName": label}})
	}
	isValidTupleType := func(t typeWithLabel) bool {
		if t.node.Type() == "TSTupleType" {
			return true
		}
		op, ok := t.node.(*ast.TSTypeOperator)
		return ok && (op.Operator == "keyof" || op.Operator == "readonly") && op.TypeAnnotation != nil && op.TypeAnnotation.Type() == "TSTupleType"
	}
	isValidGeneric := func(t typeWithLabel) bool {
		ref, ok := t.node.(*ast.TSTypeReference)
		return ok && ref.TypeArguments != nil
	}
	checkAndReport := func(optionValue string, isTopLevel bool, t typeWithLabel, label string) {
		if optionValue == "never" || !isSupportedComposition(isTopLevel, t.compositionType, optionValue) {
			reportError(t.node, t.compositionType, isTopLevel, label)
		}
	}
	isAlias := func(node ast.Node) bool {
		if strings.HasSuffix(node.Type(), "Keyword") || aliasTypes[node.Type()] {
			return true
		}
		op, ok := node.(*ast.TSTypeOperator)
		return ok && (op.Operator == "keyof" || (op.Operator == "readonly" && op.TypeAnnotation != nil && aliasTypes[op.TypeAnnotation.Type()]))
	}
	validateTypeAliases := func(t typeWithLabel, isTopLevel bool) {
		switch {
		case t.node.Type() == "TSFunctionType":
			if allowCallbacks == "never" {
				reportError(t.node, t.compositionType, isTopLevel, "Callbacks")
			}
		case t.node.Type() == "TSConditionalType":
			if allowConditionalTypes == "never" {
				reportError(t.node, t.compositionType, isTopLevel, "Conditional types")
			}
		case t.node.Type() == "TSConstructorType":
			if allowConstructors == "never" {
				reportError(t.node, t.compositionType, isTopLevel, "Constructors")
			}
		case t.node.Type() == "TSTypeLiteral":
			checkAndReport(allowLiterals, isTopLevel, t, "Literals")
		case t.node.Type() == "TSMappedType":
			checkAndReport(allowMappedTypes, isTopLevel, t, "Mapped types")
		case isValidTupleType(t):
			checkAndReport(allowTupleTypes, isTopLevel, t, "Tuple Types")
		case isValidGeneric(t):
			if allowGenerics == "never" {
				reportError(t.node, t.compositionType, isTopLevel, "Generics")
			}
		case isAlias(t.node):
			checkAndReport(allowAliases, isTopLevel, t, "Aliases")
		default:
			reportError(t.node, t.compositionType, isTopLevel, "Unhandled")
		}
	}
	var getTypes func(node ast.Node, compositionType string) []typeWithLabel
	getTypes = func(node ast.Node, compositionType string) []typeWithLabel {
		var types []ast.Node
		switch n := node.(type) {
		case *ast.TSUnionType:
			types = n.Types
		case *ast.TSIntersectionType:
			types = n.Types
		default:
			return []typeWithLabel{{node, compositionType}}
		}
		var result []typeWithLabel
		for _, t := range types {
			result = append(result, getTypes(t, node.Type())...)
		}
		return result
	}
	return linter.Listeners{
		"TSTypeAliasDeclaration": func(n ast.Node) {
			types := getTypes(n.(*ast.TSTypeAliasDeclaration).TypeAnnotation, "")
			if len(types) == 1 {
				validateTypeAliases(types[0], true)
				return
			}
			for _, t := range types {
				validateTypeAliases(t, false)
			}
		},
	}
}
