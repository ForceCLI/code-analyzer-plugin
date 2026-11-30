package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-type-arguments", noUnnecessaryTypeArguments) }

// noUnnecessaryTypeArguments ports no-unnecessary-type-arguments.
func noUnnecessaryTypeArguments(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)

	typeForComparison := func(t *tsapi.Type) (*tsapi.Type, []*tsapi.Type) {
		if tu.IsTypeReference(t) {
			return t.Target(), services.Checker().GetTypeArguments(t)
		}
		return t, nil
	}
	checkTSArgsAndParameters := func(esParameters *ast.TSTypeParameterInstantiation, typeParameters []*tsapi.Node) {
		i := len(esParameters.Params) - 1
		if i < 0 {
			return
		}
		arg := esParameters.Params[i]
		if i >= len(typeParameters) {
			return
		}
		param := typeParameters[i].AsTypeParameterDeclaration()
		if param.DefaultType == nil {
			return
		}
		checker := services.Checker()
		defaultType := checker.GetTypeAtLocation(param.DefaultType)
		argType := services.GetTypeAtLocation(arg)
		if defaultType != argType {
			defaultTarget, defaultArguments := typeForComparison(defaultType)
			argTarget, argArguments := typeForComparison(argType)
			if defaultTarget != argTarget || !slices.Equal(defaultArguments, argArguments) {
				return
			}
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      arg,
			MessageID: "unnecessaryTypeParameter",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if i == 0 {
					return linter.Fixes(f.RemoveRange(esParameters.Range))
				}
				return linter.Fixes(f.RemoveRange(ast.Range{esParameters.Params[i-1].GetRange()[1], arg.GetRange()[1]}))
			},
		})
	}
	return linter.Listeners{
		"TSTypeParameterInstantiation": func(n ast.Node) {
			node := n.(*ast.TSTypeParameterInstantiation)
			// TypeScript does not apply default type parameters in
			// instantiation expressions.
			if node.Parent.Type() == "TSInstantiationExpression" {
				return
			}
			expression := services.ESTreeNodeToTSNode(node)
			if expression == nil {
				return
			}
			if typeParameters, ok := typeParametersFromNode(node, expression, services.Checker()); ok {
				checkTSArgsAndParameters(node, typeParameters)
			}
		},
	}
}

// typeParameterListOf returns the type parameters of a declaration and
// whether it has a list of them (TypeScript's `typeParameters`, which is
// undefined without one).
func typeParameterListOf(decl *tsapi.Node) ([]*tsapi.Node, bool) {
	switch decl.Kind {
	case tsapi.KindClassDeclaration, tsapi.KindClassExpression, tsapi.KindInterfaceDeclaration, tsapi.KindTypeAliasDeclaration, tsapi.KindJSTypeAliasDeclaration, tsapi.KindJSDocTemplateTag:
	default:
		if decl.FunctionLikeData() == nil {
			return nil, false
		}
	}
	list := decl.TypeParameterList()
	if list == nil {
		return nil, false
	}
	return list.Nodes, true
}

func typeParametersFromNode(node ast.Node, tsNode *tsapi.Node, checker *tsapi.Checker) ([]*tsapi.Node, bool) {
	switch tsNode.Kind {
	case tsapi.KindExpressionWithTypeArguments:
		return typeParametersFromType(node, tsNode.Expression(), checker)
	case tsapi.KindTypeReference:
		return typeParametersFromType(node, tsNode.AsTypeReferenceNode().TypeName, checker)
	case tsapi.KindCallExpression, tsapi.KindNewExpression, tsapi.KindTaggedTemplateExpression, tsapi.KindJsxOpeningElement, tsapi.KindJsxSelfClosingElement:
		return typeParametersFromCall(node, tsNode, checker)
	}
	return nil, false
}

func typeParametersFromType(node ast.Node, typeNode *tsapi.Node, checker *tsapi.Checker) ([]*tsapi.Node, bool) {
	symAtLocation := checker.GetSymbolAtLocation(typeNode)
	if symAtLocation == nil {
		return nil, false
	}
	sym := symAtLocation
	if sym.Flags&tsapi.SymbolFlagsAlias != 0 {
		sym = checker.GetAliasedSymbol(sym)
	}
	declarations := sym.Declarations
	if declarations == nil {
		return nil, false
	}
	for _, decl := range sortDeclarationsByTypeValueContext(node, declarations) {
		switch decl.Kind {
		case tsapi.KindTypeAliasDeclaration, tsapi.KindInterfaceDeclaration, tsapi.KindClassDeclaration, tsapi.KindClassExpression:
			if list, ok := typeParameterListOf(decl); ok {
				return list, true
			}
		case tsapi.KindVariableDeclaration:
			if sigDecl := constructSignatureDeclaration(symAtLocation, checker); sigDecl != nil {
				if list, ok := typeParameterListOf(sigDecl); ok {
					return list, true
				}
			}
		}
	}
	return nil, false
}

func typeParametersFromCall(node ast.Node, tsNode *tsapi.Node, checker *tsapi.Checker) ([]*tsapi.Node, bool) {
	var sigDecl *tsapi.Node
	if sig := checker.GetResolvedSignature(tsNode); sig != nil {
		sigDecl = sig.Declaration()
	}
	if sigDecl == nil {
		if tsNode.Kind == tsapi.KindNewExpression {
			return typeParametersFromType(node, tsNode.Expression(), checker)
		}
		return nil, false
	}
	return typeParameterListOf(sigDecl)
}

func isInTypeContext(node ast.Node) bool {
	switch node.GetParent().Type() {
	case "TSInterfaceHeritage", "TSTypeReference", "TSClassImplements":
		return true
	}
	return false
}

func isTypeContextDeclaration(decl *tsapi.Node) bool {
	return decl.Kind == tsapi.KindTypeAliasDeclaration || decl.Kind == tsapi.KindInterfaceDeclaration
}

// sortDeclarationsByTypeValueContext puts type alias and interface
// declarations first in a type context and last otherwise, as the rule's
// stable sort and reverse do.
func sortDeclarationsByTypeValueContext(node ast.Node, declarations []*tsapi.Node) []*tsapi.Node {
	sorted := slices.Clone(declarations)
	slices.SortStableFunc(sorted, func(a, b *tsapi.Node) int {
		aIsType, bIsType := 0, 0
		if isTypeContextDeclaration(a) {
			aIsType = 1
		}
		if isTypeContextDeclaration(b) {
			bIsType = 1
		}
		return bIsType - aIsType
	})
	if isInTypeContext(node) {
		return sorted
	}
	slices.Reverse(sorted)
	return sorted
}

func constructSignatureDeclaration(symbol *tsapi.Symbol, checker *tsapi.Checker) *tsapi.Node {
	t := checker.GetTypeOfSymbol(symbol)
	signatures := checker.GetSignaturesOfType(t, tsapi.SignatureKindConstruct)
	if len(signatures) == 0 {
		return nil
	}
	return signatures[0].Declaration()
}
