package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	register("use-unknown-in-catch-callback-variable", useUnknownInCatchCallbackVariable)
}

// useUnknownInCatchCallbackVariable ports
// use-unknown-in-catch-callback-variable.
func useUnknownInCatchCallbackVariable(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	sc := ctx.SourceCode

	isFlaggableHandlerType := func(t *tsapi.Type) bool {
		for _, unionPart := range tu.UnionConstituents(t) {
			// Constituents that are not functions are not this rule's
			// concern.
			for _, callSignature := range tu.GetCallSignaturesOfType(checker, unionPart) {
				params := callSignature.Parameters()
				// A callback without a parameter is not reported.
				if len(params) == 0 {
					continue
				}
				firstParam := params[0]
				firstParamType := checker.GetTypeOfSymbol(firstParam)
				if decl := firstParam.ValueDeclaration; decl != nil && tu.IsRestParameterDeclaration(decl) {
					if checker.IsArrayType(firstParamType) || tsapi.IsTupleType(firstParamType) {
						args := checker.GetTypeArguments(firstParamType)
						// An empty tuple (...args: []) has no catch variable;
						// upstream reads the flags of its missing first
						// element and throws.
						if len(args) == 0 {
							continue
						}
						firstParamType = args[0]
					} else {
						// A rest parameter that is not an array or a tuple.
						return true
					}
				}
				if !tu.HasTypeFlags(firstParamType, tsapi.TypeFlagsUnknown) {
					return true
				}
			}
		}
		return false
	}

	var collectFlaggedNodes func(node ast.Node) []ast.Node
	collectFlaggedNodes = func(node ast.Node) []ast.Node {
		switch n := node.(type) {
		case *ast.LogicalExpression:
			return append(collectFlaggedNodes(n.Left), collectFlaggedNodes(n.Right)...)
		case *ast.SequenceExpression:
			return collectFlaggedNodes(n.Expressions[len(n.Expressions)-1])
		case *ast.ConditionalExpression:
			return append(collectFlaggedNodes(n.Consequent), collectFlaggedNodes(n.Alternate)...)
		case *ast.ArrowFunctionExpression, *ast.FunctionExpression:
			if isFlaggableHandlerType(checker.GetTypeAtLocation(services.ESTreeNodeToTSNode(node))) {
				return []ast.Node{node}
			}
		}
		return nil
	}

	// refineReport sets the node, message and suggestion of a report of a
	// flagged callback from the syntax of its first parameter.
	refineReport := func(argument ast.Node, d *linter.ReportDescriptor) {
		var params []ast.Node
		switch f := argument.(type) {
		case *ast.ArrowFunctionExpression:
			params = f.Params
		case *ast.FunctionExpression:
			params = f.Params
		}
		if len(params) == 0 {
			panic(linter.TypeError("There should have been at least one parameter for the rule to have flagged."))
		}
		outer := params[0]
		inner := outer
		if p, ok := outer.(*ast.AssignmentPattern); ok {
			inner = p.Left
		}
		d.Node = outer
		switch v := inner.(type) {
		case *ast.Identifier:
			if v.TypeAnnotation == nil {
				d.Suggest = []linter.SuggestionDescriptor{{
					MessageID: "addUnknownTypeAnnotationSuggestion",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if arrow, ok := argument.(*ast.ArrowFunctionExpression); ok && tsutil.IsParenlessArrowFunction(arrow, sc) {
							return linter.Fixes(f.InsertTextBefore(v, "("), f.InsertTextAfter(v, ": unknown)"))
						}
						return linter.Fixes(f.InsertTextAfter(v, ": unknown"))
					},
				}}
				return
			}
			annotation := v.TypeAnnotation
			d.Suggest = []linter.SuggestionDescriptor{{
				MessageID: "wrongTypeAnnotationSuggestion",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(annotation, ": unknown"))
				},
			}}
		case *ast.ArrayPattern:
			d.MessageID = "useUnknownArrayDestructuringPattern"
		case *ast.ObjectPattern:
			d.MessageID = "useUnknownObjectDestructuringPattern"
		case *ast.RestElement:
			if v.TypeAnnotation == nil {
				d.Suggest = []linter.SuggestionDescriptor{{
					MessageID: "addUnknownRestTypeAnnotationSuggestion",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(v, ": [unknown]"))
					},
				}}
				return
			}
			annotation := v.TypeAnnotation
			d.Suggest = []linter.SuggestionDescriptor{{
				MessageID: "wrongRestTypeAnnotationSuggestion",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(annotation, ": [unknown]"))
				},
			}}
		}
	}

	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			key, ok := tsutil.GetStaticMemberAccessValue(callee, sc)
			if !ok || key == "" {
				return
			}
			var argIndexToCheck int
			var data map[string]any
			switch key {
			case "catch":
				argIndexToCheck, data = 0, map[string]any{"append": "", "method": "catch"}
			case "then":
				argIndexToCheck, data = 1, map[string]any{"append": " rejection", "method": "then"}
			default:
				return
			}
			args := node.Arguments
			if len(args) < argIndexToCheck+1 {
				return
			}
			// The argument and the arguments before it must not be spread.
			for _, arg := range args[:argIndexToCheck+1] {
				if arg.Type() == "SpreadElement" {
					return
				}
			}
			if !tu.IsThenableType(checker, services.ESTreeNodeToTSNode(callee), checker.GetTypeAtLocation(services.ESTreeNodeToTSNode(callee.Object))) {
				return
			}
			for _, flagged := range collectFlaggedNodes(args[argIndexToCheck]) {
				d := linter.ReportDescriptor{Node: flagged, MessageID: "useUnknown", Data: data}
				refineReport(flagged, &d)
				ctx.Report(d)
			}
		},
	}
}
