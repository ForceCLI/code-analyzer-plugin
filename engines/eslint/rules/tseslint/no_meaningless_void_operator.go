package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-meaningless-void-operator", noMeaninglessVoidOperator) }

type noMeaninglessVoidOperatorOptions struct {
	CheckNever bool `json:"checkNever"`
}

// noMeaninglessVoidOperator ports no-meaningless-void-operator.
func noMeaninglessVoidOperator(ctx *linter.RuleContext) linter.Listeners {
	var options noMeaninglessVoidOperatorOptions
	if err := ctx.DecodeOption(0, &options); err != nil {
		panic(linter.TypeError(err.Error()))
	}
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode
	return linter.Listeners{
		`UnaryExpression[operator="void"]`: func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			fix := func(f *linter.RuleFixer) []linter.Fix {
				tokens := sc.GetTokens(node)
				return linter.Fixes(f.RemoveRange(ast.Range{tokens[0].Range[0], tokens[1].Range[0]}))
			}
			inner := unwrapVoidArgument(node.Argument)
			if _, isCall := inner.(*ast.CallExpression); !isCall {
				// void 0 is a common way to write undefined.
				if literal, ok := inner.(*ast.Literal); ok && literal.Bigint == "" && literal.Value == float64(0) {
					return
				}
				// () => void (x = 1) discards the assignment's value.
				if _, ok := inner.(*ast.AssignmentExpression); ok {
					return
				}
				// void promise is how no-floating-promises lets a promise go.
				if tu.IsThenableType(services.Checker(), services.ESTreeNodeToTSNode(node.Argument), services.GetTypeAtLocation(node.Argument)) {
					return
				}
				d := linter.ReportDescriptor{Node: node, MessageID: "meaninglessVoidOnNonCall"}
				if _, ok := node.GetParent().(*ast.ExpressionStatement); ok {
					d.Fix = fix
				}
				ctx.Report(d)
				return
			}
			argType := services.GetTypeAtLocation(node.Argument)
			every := func(flags tsapi.TypeFlags) bool {
				for _, part := range tu.UnionConstituents(argType) {
					if !tu.HasTypeFlags(part, flags) {
						return false
					}
				}
				return true
			}
			checker := services.Checker()
			if every(tsapi.TypeFlagsVoid | tsapi.TypeFlagsUndefined) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "meaninglessVoidOperator", Data: map[string]any{"type": checker.TypeToString(argType)}, Fix: fix})
			} else if options.CheckNever && every(tsapi.TypeFlagsVoid|tsapi.TypeFlagsUndefined|tsapi.TypeFlagsNever) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "meaninglessVoidOperator",
					Data:      map[string]any{"type": checker.TypeToString(argType)},
					Suggest:   []linter.SuggestionDescriptor{{MessageID: "removeVoid", Fix: fix}},
				})
			}
		},
	}
}

// unwrapVoidArgument is the expression inside the chains, type assertions,
// non-null assertions and sequences (last expression) that wrap an
// argument of void.
func unwrapVoidArgument(node ast.Node) ast.Node {
	for {
		switch n := node.(type) {
		case *ast.ChainExpression:
			node = n.Expression
		case *ast.TSAsExpression:
			node = n.Expression
		case *ast.TSNonNullExpression:
			node = n.Expression
		case *ast.TSSatisfiesExpression:
			node = n.Expression
		case *ast.TSTypeAssertion:
			node = n.Expression
		case *ast.SequenceExpression:
			if len(n.Expressions) == 0 {
				panic(linter.TypeError("Expected SequenceExpression to have at least one expression"))
			}
			node = n.Expressions[len(n.Expressions)-1]
		default:
			return node
		}
	}
}
