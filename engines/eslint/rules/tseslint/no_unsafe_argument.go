package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-argument", noUnsafeArgument) }

// noUnsafeArgument ports no-unsafe-argument.
func noUnsafeArgument(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	describeType := func(t *tsapi.Type) string {
		if tu.IsIntrinsicErrorType(t) {
			return "error typed"
		}
		return "`" + checker.TypeToString(t) + "`"
	}
	describeTypeForSpread := func(t *tsapi.Type) string {
		if checker.IsArrayType(t) {
			if args := checker.GetTypeArguments(t); len(args) > 0 && tu.IsIntrinsicErrorType(args[0]) {
				return "error"
			}
		}
		return describeType(t)
	}
	describeTypeForTuple := func(t *tsapi.Type) string {
		if tu.IsIntrinsicErrorType(t) {
			return "error typed"
		}
		return "of type `" + checker.TypeToString(t) + "`"
	}
	checkUnsafeArguments := func(args []ast.Node, callee ast.Node, node ast.Node) {
		if len(args) == 0 {
			return
		}
		// Calls of any are no-unsafe-call's.
		if tu.IsTypeAnyType(services.GetTypeAtLocation(callee)) {
			return
		}
		signature := tu.NewFunctionSignature(checker, services.ESTreeNodeToTSNode(node))
		if node.Type() == "TaggedTemplateExpression" {
			// The first parameter takes the TemplateStringsArray.
			signature.GetNextParameterType()
		}
		for _, argument := range args {
			spread, ok := argument.(*ast.SpreadElement)
			if !ok {
				parameterType := signature.GetNextParameterType()
				if parameterType == nil {
					continue
				}
				argumentType := services.GetTypeAtLocation(argument)
				if tu.IsUnsafeAssignment(argumentType, parameterType, checker, argument) != nil {
					ctx.Report(linter.ReportDescriptor{
						Node:      argument,
						MessageID: "unsafeArgument",
						Data:      map[string]any{"receiver": describeType(parameterType), "sender": describeType(argumentType)},
					})
				}
				continue
			}
			spreadArgType := services.GetTypeAtLocation(spread.Argument)
			switch {
			case tu.IsTypeAnyType(spreadArgType):
				ctx.Report(linter.ReportDescriptor{
					Node:      argument,
					MessageID: "unsafeSpread",
					Data:      map[string]any{"sender": describeType(spreadArgType)},
				})
			case tu.IsTypeAnyArrayType(spreadArgType, checker):
				ctx.Report(linter.ReportDescriptor{
					Node:      argument,
					MessageID: "unsafeArraySpread",
					Data:      map[string]any{"sender": describeTypeForSpread(spreadArgType)},
				})
			case tsapi.IsTupleType(spreadArgType):
				for _, tupleType := range checker.GetTypeArguments(spreadArgType) {
					parameterType := signature.GetNextParameterType()
					if parameterType == nil {
						continue
					}
					// The tuple's elements are not nodes of the call (the
					// spread is mostly of a variable), so no sender node.
					if tu.IsUnsafeAssignment(tupleType, parameterType, checker, nil) != nil {
						ctx.Report(linter.ReportDescriptor{
							Node:      argument,
							MessageID: "unsafeTupleSpread",
							Data:      map[string]any{"receiver": describeType(parameterType), "sender": describeTypeForTuple(tupleType)},
						})
					}
				}
				if tupleCombinedFlags(spreadArgType)&tsapi.ElementFlagsVariable != 0 {
					// After a rest element every remaining argument is
					// compared with the rest parameter's type.
					signature.ConsumeRemainingArguments()
				}
			}
			// Other iterables are not checked, as upstream.
		}
	}
	return linter.Listeners{
		"CallExpression, NewExpression": func(n ast.Node) {
			switch node := n.(type) {
			case *ast.CallExpression:
				checkUnsafeArguments(node.Arguments, node.Callee, node)
			case *ast.NewExpression:
				checkUnsafeArguments(node.Arguments, node.Callee, node)
			}
		},
		"TaggedTemplateExpression": func(n ast.Node) {
			node := n.(*ast.TaggedTemplateExpression)
			checkUnsafeArguments(node.Quasi.(*ast.TemplateLiteral).Expressions, node.Tag, node)
		},
	}
}

// tupleCombinedFlags is the combinedFlags of a tuple type's target: the
// flags of all its elements.
func tupleCombinedFlags(t *tsapi.Type) tsapi.ElementFlags {
	var flags tsapi.ElementFlags
	for _, f := range t.Target().AsTupleType().ElementFlags() {
		flags |= f
	}
	return flags
}
