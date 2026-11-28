package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-misused-new", noMisusedNew) }

// noMisusedNew ports no-misused-new.
func noMisusedNew(ctx *linter.RuleContext) linter.Listeners {
	var typeReferenceName func(node ast.Node) (string, bool)
	typeReferenceName = func(node ast.Node) (string, bool) {
		switch n := node.(type) {
		case *ast.TSTypeAnnotation:
			return typeReferenceName(n.TypeAnnotation)
		case *ast.TSTypeReference:
			return typeReferenceName(n.TypeName)
		case *ast.Identifier:
			return n.Name, true
		}
		return "", false
	}
	isMatchingParentType := func(parent, returnType ast.Node) bool {
		if parent == nil {
			return false
		}
		switch parent.Type() {
		case "ClassDeclaration", "ClassExpression", "TSInterfaceDeclaration":
		default:
			return false
		}
		v, _ := parent.Prop("id")
		id, ok := v.(*ast.Identifier)
		if !ok {
			return false
		}
		name, ok := typeReferenceName(returnType)
		return ok && name == id.Name
	}
	return linter.Listeners{
		"ClassBody > MethodDefinition[key.name='new']": func(n ast.Node) {
			node := n.(*ast.MethodDefinition)
			if fn, ok := node.Value.(*ast.TSEmptyBodyFunctionExpression); ok && isMatchingParentType(node.GetParent().GetParent(), fn.ReturnType) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "errorMessageClass"})
			}
		},
		"TSInterfaceBody > TSConstructSignatureDeclaration": func(n ast.Node) {
			node := n.(*ast.TSConstructSignatureDeclaration)
			if isMatchingParentType(node.GetParent().GetParent(), node.ReturnType) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "errorMessageInterface"})
			}
		},
		"TSMethodSignature[key.name='constructor']": func(node ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "errorMessageInterface"})
		},
	}
}
