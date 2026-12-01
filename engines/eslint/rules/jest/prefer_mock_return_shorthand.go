package jest

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-mock-return-shorthand", preferMockReturnShorthand) }

// preferMockReturnShorthand ports prefer-mock-return-shorthand.
func preferMockReturnShorthand(ctx *linter.RuleContext) linter.Listeners {
	// isMutable is upstream's isMutable, which checks every reference
	// that the identifier's scope does not resolve, not only the
	// identifier's own.
	isMutable := func(identifier ast.Node) bool {
		for _, ref := range ctx.SourceCode.GetScope(identifier).Through {
			if ref.Resolved == nil {
				continue
			}
			for _, def := range ref.Resolved.Defs {
				if def.Type != scope.DefVariable {
					continue
				}
				if decl, ok := def.Parent.(*ast.VariableDeclaration); ok && decl.Kind != "const" {
					return true
				}
			}
		}
		return false
	}
	var usesMutableIdentifier func(n ast.Node) bool
	usesMutableIdentifier = func(n ast.Node) bool {
		switch node := n.(type) {
		case *ast.Identifier:
			return isMutable(node)
		case *ast.ObjectExpression:
			for _, prop := range node.Properties {
				if usesMutableIdentifier(prop) {
					return true
				}
			}
		case *ast.Property:
			if node.Computed && usesMutableIdentifier(node.Key) {
				return true
			}
			return usesMutableIdentifier(node.Value)
		case *ast.ArrayExpression:
			for _, el := range node.Elements {
				if el != nil && usesMutableIdentifier(el) {
					return true
				}
			}
		case *ast.ChainExpression:
			return usesMutableIdentifier(node.Expression)
		case *ast.SpreadElement:
			return usesMutableIdentifier(node.Argument)
		case *ast.UnaryExpression:
			return usesMutableIdentifier(node.Argument)
		case *ast.LogicalExpression:
			return usesMutableIdentifier(node.Left) || usesMutableIdentifier(node.Right)
		case *ast.BinaryExpression:
			return usesMutableIdentifier(node.Left) || usesMutableIdentifier(node.Right)
		case *ast.MemberExpression:
			if node.Computed && usesMutableIdentifier(node.Property) {
				return true
			}
			return typeOf(node.Object) == "CallExpression" && usesMutableIdentifier(node.Object)
		case *ast.ConditionalExpression:
			return usesMutableIdentifier(node.Test) || usesMutableIdentifier(node.Alternate) || usesMutableIdentifier(node.Consequent)
		case *ast.NewExpression:
			return mocksUsesMutableInCall(node.Callee, node.Arguments, usesMutableIdentifier)
		case *ast.CallExpression:
			return mocksUsesMutableInCall(node.Callee, node.Arguments, usesMutableIdentifier)
		}
		// Upstream assumes that other expressions use no mutable
		// identifier.
		return false
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok || !isSupportedAccessor(callee.Property, nil) || len(node.Arguments) == 0 {
				return
			}
			property := callee.Property
			mockFnName := getAccessorValue(property)
			isOnce := strings.HasSuffix(mockFnName, "Once")
			if mockFnName != mocksWithOnce("mockImplementation", isOnce) {
				return
			}
			arg := node.Arguments[0]
			if !isFunction(arg) || len(functionParams(arg)) != 0 || functionAsync(arg) {
				return
			}
			replacement := mocksWithOnce("mockReturnValue", isOnce)
			returnNode := mocksFindSingleReturnArgumentNode(arg)
			if returnNode == nil || returnNode.Type() == "UpdateExpression" {
				return
			}
			if usesMutableIdentifier(returnNode) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      property,
				MessageID: "useMockShorthand",
				Data:      map[string]any{"replacement": replacement},
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceText(property, replacement), fixer.ReplaceText(arg, ctx.SourceCode.GetText(returnNode)))
				},
			})
		},
	}
}

func mocksUsesMutableInCall(callee ast.Node, args []ast.Node, uses func(ast.Node) bool) bool {
	if uses(callee) {
		return true
	}
	for _, arg := range args {
		if uses(arg) {
			return true
		}
	}
	return false
}
