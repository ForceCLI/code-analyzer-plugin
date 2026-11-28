package tseslint

import (
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-invalid-void-type", noInvalidVoidType) }

// noInvalidVoidType ports no-invalid-void-type.
func noInvalidVoidType(ctx *linter.RuleContext) linter.Listeners {
	option := ctx.ObjectOption(0)
	allowAsThisParameter := optionBool(option, "allowAsThisParameter")
	// allowInGenericTypeArguments is a boolean or a list of type names.
	allowList, isList := option["allowInGenericTypeArguments"].([]any)
	allowGeneric := isList || optionBool(option, "allowInGenericTypeArguments")
	allowGenericTrue := option["allowInGenericTypeArguments"] == true

	validParents := []string{"TSTypeAnnotation"}
	invalidGrandParents := []string{"TSPropertySignature", "CallExpression", "PropertyDefinition", "AccessorProperty", "Identifier"}
	validUnionMembers := []string{"TSVoidKeyword", "TSNeverKeyword"}
	if allowGenericTrue {
		validParents = append(validParents, "TSTypeParameterInstantiation")
	}

	notReturnOrGenericMessageID := func(node ast.Node) string {
		if node.GetParent().Type() == "TSUnionType" {
			return "invalidVoidUnionConstituent"
		}
		return "invalidVoidNotReturnOrGeneric"
	}
	checkGenericTypeArgument := func(node ast.Node) {
		parent := node.GetParent()
		if parent.Type() != "TSTypeParameterInstantiation" || parent.GetParent().Type() != "TSTypeReference" {
			return
		}
		if isList {
			fullyQualifiedName := strings.ReplaceAll(ctx.SourceCode.GetText(parent.GetParent().(*ast.TSTypeReference).TypeName), " ", "")
			allowed := false
			for _, s := range allowList {
				str, _ := s.(string)
				if strings.ReplaceAll(str, " ", "") == fullyQualifiedName {
					allowed = true
				}
			}
			if !allowed {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidVoidForGeneric", Data: map[string]any{"generic": fullyQualifiedName}})
			}
			return
		}
		if !allowGeneric {
			messageID := "invalidVoidNotReturn"
			if allowAsThisParameter {
				messageID = "invalidVoidNotReturnOrThisParam"
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
		}
	}
	isValidUnionType := func(node *ast.TSUnionType) bool {
		for _, member := range node.Types {
			if slices.Contains(validUnionMembers, member.Type()) {
				continue
			}
			ref, ok := member.(*ast.TSTypeReference)
			if !ok {
				return false
			}
			inst, ok := ref.TypeArguments.(*ast.TSTypeParameterInstantiation)
			if !ok {
				return false
			}
			hasVoid := false
			for _, p := range inst.Params {
				if p.Type() == "TSVoidKeyword" {
					hasVoid = true
				}
			}
			if !hasVoid {
				return false
			}
		}
		return true
	}
	return linter.Listeners{
		"TSVoidKeyword": func(node ast.Node) {
			parent := node.GetParent()
			if parent.Type() == "TSTypeParameterInstantiation" && parent.GetParent().Type() == "TSTypeReference" {
				checkGenericTypeArgument(node)
				return
			}
			if allowGeneric {
				if tp, ok := parent.(*ast.TSTypeParameter); ok && tp.Default != nil && tp.Default.Type() == "TSVoidKeyword" {
					if tp.Default != node {
						ctx.Report(linter.ReportDescriptor{Node: node, MessageID: notReturnOrGenericMessageID(node)})
					}
					return
				}
			}
			if u, ok := parent.(*ast.TSUnionType); ok {
				if isValidUnionType(u) {
					return
				}
				if fn := parentFunctionDeclarationNode(parent); fn != nil && tsutil.HasOverloadSignatures(fn, ctx.SourceCode) {
					return
				}
			}
			if allowAsThisParameter && parent.Type() == "TSTypeAnnotation" {
				if id, ok := parent.GetParent().(*ast.Identifier); ok && id.Name == "this" {
					return
				}
			}
			if slices.Contains(validParents, parent.Type()) && !slices.Contains(invalidGrandParents, parent.GetParent().Type()) {
				return
			}
			var messageID string
			switch {
			case allowGeneric && allowAsThisParameter:
				messageID = "invalidVoidNotReturnOrThisParamOrGeneric"
			case allowGeneric:
				messageID = notReturnOrGenericMessageID(node)
			case allowAsThisParameter:
				messageID = "invalidVoidNotReturnOrThisParam"
			default:
				messageID = "invalidVoidNotReturn"
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
		},
	}
}

// parentFunctionDeclarationNode is getParentFunctionDeclarationNode: the
// nearest function declaration or method with a body above node.
func parentFunctionDeclarationNode(node ast.Node) ast.Node {
	for current := node.GetParent(); current != nil; current = current.GetParent() {
		if current.Type() == "FunctionDeclaration" {
			return current
		}
		if m, ok := current.(*ast.MethodDefinition); ok {
			if body, _ := m.Value.Prop("body"); body != nil {
				if b, ok := body.(ast.Node); ok && b != nil {
					return current
				}
			}
		}
	}
	return nil
}
