package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-explicit-any", noExplicitAny) }

// noExplicitAny ports no-explicit-any.
func noExplicitAny(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	fixToUnknown := truthy(options["fixToUnknown"])
	ignoreRestArgs := truthy(options["ignoreRestArgs"])
	isNodeValidFunction := func(node ast.Node) bool {
		switch node.Type() {
		case "ArrowFunctionExpression", "FunctionDeclaration", "FunctionExpression", "TSCallSignatureDeclaration", "TSConstructorType",
			"TSConstructSignatureDeclaration", "TSDeclareFunction", "TSEmptyBodyFunctionExpression", "TSFunctionType", "TSMethodSignature":
			return true
		}
		return false
	}
	isNodeRestElementInFunction := func(node ast.Node) bool {
		return node.Type() == "RestElement" && node.GetParent() != nil && isNodeValidFunction(node.GetParent())
	}
	isNodeValidTSType := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.TSTypeOperator:
			return n.Operator == "readonly"
		case *ast.TSTypeReference:
			id, ok := n.TypeName.(*ast.Identifier)
			return ok && (id.Name == "Array" || id.Name == "ReadonlyArray")
		}
		return false
	}
	ancestor := func(node ast.Node, levels int) ast.Node {
		for i := 0; i < levels && node != nil; i++ {
			node = node.GetParent()
		}
		return node
	}
	isNodeDescendantOfRestElementInFunction := func(node ast.Node) bool {
		if a := ancestor(node, 3); a != nil && isNodeRestElementInFunction(a) {
			return true
		}
		a := ancestor(node, 4)
		return a != nil && isNodeValidTSType(ancestor(node, 2)) && isNodeRestElementInFunction(a)
	}
	return linter.Listeners{
		"TSAnyKeyword": func(node ast.Node) {
			parent := node.GetParent()
			op, isOperator := parent.(*ast.TSTypeOperator)
			isKeyofAny := isOperator && op.Operator == "keyof"
			if ignoreRestArgs && isNodeDescendantOfRestElementInFunction(node) {
				return
			}
			propertyKeyFix := func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.ReplaceText(parent, "PropertyKey")) }
			// The type of a rest parameter is an array type.
			unknownType := "unknown"
			if _, ok := parent.(*ast.TSTypeAnnotation); ok && isNodeRestElementInFunction(parent.GetParent()) {
				unknownType = "unknown[]"
			}
			unknownFix := func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.ReplaceText(node, unknownType)) }
			d := linter.ReportDescriptor{Node: node, MessageID: "unexpectedAny"}
			if isKeyofAny {
				d.Suggest = []linter.SuggestionDescriptor{{MessageID: "suggestPropertyKey", Fix: propertyKeyFix}}
			} else {
				d.Suggest = []linter.SuggestionDescriptor{
					{MessageID: "suggestUnknown", Fix: unknownFix},
					{MessageID: "suggestNever", Fix: func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.ReplaceText(node, "never")) }},
				}
			}
			if fixToUnknown {
				if isKeyofAny {
					d.Fix = propertyKeyFix
				} else {
					d.Fix = unknownFix
				}
			}
			ctx.Report(d)
		},
	}
}
