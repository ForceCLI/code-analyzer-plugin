package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-confusing-void-expression", noConfusingVoidExpression) }

type noConfusingVoidExpressionOptions struct {
	IgnoreArrowShorthand         bool `json:"ignoreArrowShorthand"`
	IgnoreVoidOperator           bool `json:"ignoreVoidOperator"`
	IgnoreVoidReturningFunctions bool `json:"ignoreVoidReturningFunctions"`
}

// noConfusingVoidExpression ports no-confusing-void-expression.
func noConfusingVoidExpression(ctx *linter.RuleContext) linter.Listeners {
	var options noConfusingVoidExpressionOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	// findInvalidAncestor returns the nearest ancestor of a void
	// expression that makes its position invalid, or nil. Any parent other
	// than an expression statement is invalid; the logical and conditional
	// expressions whose short-circuiting the expression may be used for
	// are passed over.
	var findInvalidAncestor func(node ast.Node) ast.Node
	findInvalidAncestor = func(node ast.Node) ast.Node {
		parent := node.GetParent()
		switch p := parent.(type) {
		case *ast.SequenceExpression:
			if node != p.Expressions[len(p.Expressions)-1] {
				return nil
			}
		case *ast.ExpressionStatement:
			return nil
		case *ast.LogicalExpression:
			if p.Right == node {
				return findInvalidAncestor(p)
			}
		case *ast.ConditionalExpression:
			if p.Consequent == node || p.Alternate == node {
				return findInvalidAncestor(p)
			}
		case *ast.ArrowFunctionExpression:
			if options.IgnoreArrowShorthand {
				return nil
			}
		case *ast.UnaryExpression:
			if p.Operator == "void" && options.IgnoreVoidOperator {
				return nil
			}
		case *ast.ChainExpression:
			return findInvalidAncestor(p)
		}
		return parent
	}
	// isFinalReturn reports whether a return statement is the last
	// statement of a function body.
	isFinalReturn := func(node *ast.ReturnStatement) bool {
		block, ok := node.Parent.(*ast.BlockStatement)
		if !ok {
			return false
		}
		switch block.Parent.(type) {
		case *ast.ArrowFunctionExpression, *ast.FunctionDeclaration, *ast.FunctionExpression:
		default:
			return false
		}
		return slices.Index(block.Body, ast.Node(node)) >= len(block.Body)-1
	}
	// isPreventingASI reports whether a node on its own line would
	// prevent automatic semicolon insertion on the line before.
	isPreventingASI := func(node ast.Node) bool {
		switch sc.GetFirstToken(node).Value {
		case "(", "[", "`":
			return true
		}
		return false
	}
	// functionDeclarationAllowsEmptyReturn reports whether a function
	// without a return type, or whose declared return type (awaited for an
	// async function) includes any or void, may return nothing, so that the
	// fix can drop the returned value.
	functionDeclarationAllowsEmptyReturn := func(functionNode ast.Node) bool {
		returnType := nodeProp(functionNode, "returnType")
		if returnType == nil {
			return true
		}
		declaredReturnType := services.GetTypeFromTypeNode(returnType.(*ast.TSTypeAnnotation).TypeAnnotation)
		resolvedReturnType := declaredReturnType
		if async, _ := boolPropOK(functionNode, "async"); async {
			if awaited := services.Checker().GetAwaitedType(declaredReturnType); awaited != nil {
				resolvedReturnType = awaited
			}
		}
		return slices.ContainsFunc(tu.UnionConstituents(resolvedReturnType), func(part *tsapi.Type) bool {
			return tu.IsTypeFlagSet(part, tsapi.TypeFlagsAny) || tu.IsTypeFlagSet(part, tsapi.TypeFlagsVoidLike)
		})
	}
	canFix := func(node ast.Node) bool {
		var target ast.Node
		if r, ok := node.(*ast.ReturnStatement); ok {
			target = r.Argument
		} else {
			target = node.(*ast.ArrowFunctionExpression).Body
		}
		if !tu.HasTypeFlags(tu.GetConstrainedTypeAtLocation(services, target), tsapi.TypeFlagsVoidLike) {
			return false
		}
		functionNode := node
		if _, ok := node.(*ast.ArrowFunctionExpression); !ok {
			functionNode = tsutil.GetParentFunctionNode(node)
		}
		if functionNode == nil {
			panic(linter.TypeError("Expected a return statement to be inside a function."))
		}
		return functionDeclarationAllowsEmptyReturn(functionNode)
	}
	includesVoid := func(t *tsapi.Type) bool {
		return slices.ContainsFunc(tu.UnionConstituents(t), func(part *tsapi.Type) bool { return tu.HasTypeFlags(part, tsapi.TypeFlagsVoid) })
	}
	isFunctionReturnTypeIncludesVoid := func(functionType *tsapi.Type) bool {
		checker := services.Checker()
		return slices.ContainsFunc(tu.GetCallSignaturesOfType(checker, functionType), func(signature *tsapi.Signature) bool {
			return includesVoid(checker.GetReturnTypeOfSignature(signature))
		})
	}
	isVoidReturningFunctionNode := func(functionNode ast.Node) bool {
		if returnType := returnTypeOf(functionNode); returnType != nil {
			return includesVoid(services.GetTypeFromTypeNode(returnType.(*ast.TSTypeAnnotation).TypeAnnotation))
		}
		if _, ok := functionNode.(*ast.FunctionDeclaration); !ok {
			if functionType := services.GetContextualType(functionNode); functionType != nil {
				return slices.ContainsFunc(tu.UnionConstituents(functionType), isFunctionReturnTypeIncludesVoid)
			}
		}
		return false
	}

	return linter.Listeners{
		"AwaitExpression, CallExpression, TaggedTemplateExpression": func(node ast.Node) {
			invalidAncestor := findInvalidAncestor(node)
			if invalidAncestor == nil {
				return
			}
			if !tu.HasTypeFlags(tu.GetConstrainedTypeAtLocation(services, node), tsapi.TypeFlagsVoidLike) {
				return
			}
			wrapVoidFix := func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceText(node, "void "+sc.GetText(node)))
			}
			switch ancestor := invalidAncestor.(type) {
			case *ast.ArrowFunctionExpression:
				if options.IgnoreVoidReturningFunctions && isVoidReturningFunctionNode(ancestor) {
					return
				}
				if options.IgnoreVoidOperator {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidVoidExprArrowWrapVoid", Fix: wrapVoidFix})
					return
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "invalidVoidExprArrow",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if !canFix(ancestor) {
							return nil
						}
						arrowToken := sc.GetTokenBefore(ancestor.Body, linter.Filter(func(t *linter.Token) bool { return t.Value == "=>" }))
						body := ancestor.Body.GetRange()
						return linter.Fixes(
							f.ReplaceTextRange(ast.Range{arrowToken.Range[1], body[0]}, " { "),
							f.ReplaceTextRange(ast.Range{body[1], ancestor.Range[1]}, "; }"),
						)
					},
				})
				return
			case *ast.ReturnStatement:
				if options.IgnoreVoidReturningFunctions {
					if functionNode := tsutil.GetParentFunctionNode(ancestor); functionNode != nil && isVoidReturningFunctionNode(functionNode) {
						return
					}
				}
				if options.IgnoreVoidOperator {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidVoidExprReturnWrapVoid", Fix: wrapVoidFix})
					return
				}
				if isFinalReturn(ancestor) {
					ctx.Report(linter.ReportDescriptor{
						Node:      node,
						MessageID: "invalidVoidExprReturnLast",
						Fix: func(f *linter.RuleFixer) []linter.Fix {
							if !canFix(ancestor) {
								return nil
							}
							text := sc.GetText(ancestor.Argument) + ";"
							if isPreventingASI(ancestor.Argument) {
								text = ";" + text
							}
							return linter.Fixes(f.ReplaceText(ancestor, text))
						},
					})
					return
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "invalidVoidExprReturn",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						text := sc.GetText(ancestor.Argument) + "; return;"
						if isPreventingASI(ancestor.Argument) {
							text = ";" + text
						}
						if _, ok := ancestor.Parent.(*ast.BlockStatement); !ok {
							text = "{ " + text + " }"
						}
						return linter.Fixes(f.ReplaceText(ancestor, text))
					},
				})
				return
			}
			if options.IgnoreVoidOperator {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "invalidVoidExprWrapVoid",
					Suggest:   []linter.SuggestionDescriptor{{MessageID: "voidExprWrapVoid", Fix: wrapVoidFix}},
				})
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidVoidExpr"})
		},
	}
}
