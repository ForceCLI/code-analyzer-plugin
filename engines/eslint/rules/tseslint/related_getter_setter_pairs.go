package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("related-getter-setter-pairs", relatedGetterSetterPairs) }

// accessorPair is a getter and a setter of the same name, the method
// (FunctionExpression or TSMethodSignature) of each.
type accessorPair struct {
	get, set ast.Node
}

// accessorPairs keeps the pairs of a class body, interface body or type
// literal in the order of their first member, as upstream's Map does.
type accessorPairs struct {
	names []string
	pairs map[string]*accessorPair
}

// relatedGetterSetterPairs ports related-getter-setter-pairs.
func relatedGetterSetterPairs(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	var stack []*accessorPairs

	methodOf := func(node ast.Node) ast.Node {
		if m, ok := node.(*ast.MethodDefinition); ok {
			return m.Value
		}
		return node
	}
	add := func(member, inner ast.Node, kind string) {
		pairs := stack[len(stack)-1]
		name, _ := tsutil.GetNameFromMember(member, sc)
		pair, ok := pairs.pairs[name]
		if !ok {
			pair = &accessorPair{}
			pairs.pairs[name] = pair
			pairs.names = append(pairs.names, name)
		}
		if kind == "get" {
			pair.get = inner
		} else {
			pair.set = inner
		}
	}
	return linter.Listeners{
		":matches(ClassBody, TSInterfaceBody, TSTypeLiteral):exit": func(ast.Node) {
			pairs := stack[len(stack)-1]
			checker := services.Checker()
			for _, name := range pairs.names {
				pair := pairs.pairs[name]
				if pair.get == nil || pair.set == nil {
					continue
				}
				getType := services.GetTypeAtLocation(pair.get)
				setType := services.GetTypeAtLocation(signatureParams(pair.set)[0])
				if !checker.IsTypeAssignableTo(getType, setType) {
					ctx.Report(linter.ReportDescriptor{
						Node:      signatureReturnType(pair.get).(*ast.TSTypeAnnotation).TypeAnnotation,
						MessageID: "mismatch",
					})
				}
			}
			stack = stack[:len(stack)-1]
		},
		":matches(MethodDefinition, TSMethodSignature)[kind=get]": func(node ast.Node) {
			getter := methodOf(node)
			if signatureReturnType(getter) != nil {
				add(node, getter, "get")
			}
		},
		":matches(MethodDefinition, TSMethodSignature)[kind=set]": func(node ast.Node) {
			setter := methodOf(node)
			if len(signatureParams(setter)) == 1 {
				add(node, setter, "set")
			}
		},
		"ClassBody, TSInterfaceBody, TSTypeLiteral": func(ast.Node) {
			stack = append(stack, &accessorPairs{pairs: map[string]*accessorPair{}})
		},
	}
}

// signatureParams returns the params of a function or signature node.
func signatureParams(node ast.Node) []ast.Node {
	switch n := node.(type) {
	case *ast.FunctionExpression:
		return n.Params
	case *ast.FunctionDeclaration:
		return n.Params
	case *ast.ArrowFunctionExpression:
		return n.Params
	case *ast.TSEmptyBodyFunctionExpression:
		return n.Params
	case *ast.TSDeclareFunction:
		return n.Params
	case *ast.TSMethodSignature:
		return n.Params
	case *ast.TSCallSignatureDeclaration:
		return n.Params
	case *ast.TSConstructSignatureDeclaration:
		return n.Params
	case *ast.TSFunctionType:
		return n.Params
	case *ast.TSConstructorType:
		return n.Params
	}
	return nil
}

// signatureReturnType returns the returnType of a function or signature
// node, or nil.
func signatureReturnType(node ast.Node) ast.Node {
	switch n := node.(type) {
	case *ast.FunctionExpression:
		return n.ReturnType
	case *ast.FunctionDeclaration:
		return n.ReturnType
	case *ast.ArrowFunctionExpression:
		return n.ReturnType
	case *ast.TSEmptyBodyFunctionExpression:
		return n.ReturnType
	case *ast.TSDeclareFunction:
		return n.ReturnType
	case *ast.TSMethodSignature:
		return n.ReturnType
	}
	return nil
}
