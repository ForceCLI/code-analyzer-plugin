package tseslint

import (
	"math"
	"math/big"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-find", preferFind) }

type filterExpression struct {
	filterNode               ast.Node
	isBracketSyntaxForFilter bool
}

// preferFind ports prefer-find.
func preferFind(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	globalScope := sc.GetScope(sc.AST)
	services := tu.GetParserServices(ctx)

	isArrayish := func(t *tsapi.Type) bool {
		checker := services.Checker()
		atLeastOne := false
		for _, unionPart := range tu.UnionConstituents(t) {
			if unionPart.Flags()&(tsapi.TypeFlagsNull|tsapi.TypeFlagsUndefined) != 0 && unionPart.Flags()&tsapi.TypeFlagsIntrinsic != 0 {
				continue
			}
			for _, part := range tu.IntersectionConstituents(unionPart) {
				if !checker.IsArrayType(part) && !tsapi.IsTupleType(part) {
					return false
				}
			}
			atLeastOne = true
		}
		return atLeastOne
	}

	var parseArrayFilterExpressions func(expression ast.Node) []filterExpression
	parseArrayFilterExpressions = func(expression ast.Node) []filterExpression {
		node := astutils.SkipChainExpression(expression)
		switch n := node.(type) {
		case *ast.SequenceExpression:
			return parseArrayFilterExpressions(n.Expressions[len(n.Expressions)-1])
		case *ast.ConditionalExpression:
			consequent := parseArrayFilterExpressions(n.Consequent)
			if len(consequent) == 0 {
				return nil
			}
			alternate := parseArrayFilterExpressions(n.Alternate)
			if len(alternate) == 0 {
				return nil
			}
			return append(consequent, alternate...)
		case *ast.CallExpression:
			if n.Optional {
				return nil
			}
			callee, ok := n.Callee.(*ast.MemberExpression)
			if !ok || !tsutil.IsStaticMemberAccessOfValue(callee, sc, "filter") {
				return nil
			}
			if isArrayish(tu.GetConstrainedTypeAtLocation(services, callee.Object)) {
				return []filterExpression{{filterNode: callee.Property, isBracketSyntaxForFilter: callee.Computed}}
			}
		}
		return nil
	}

	getObjectIfArrayAtZeroExpression := func(node *ast.CallExpression) ast.Node {
		if len(node.Arguments) != 1 {
			return nil
		}
		callee, ok := node.Callee.(*ast.MemberExpression)
		if !ok || callee.Optional || !tsutil.IsStaticMemberAccessOfValue(callee, sc, "at") {
			return nil
		}
		if arg := astutils.GetStaticValue(node.Arguments[0], globalScope); arg != nil && isTreatedAsZeroByArrayAt(arg.Value) {
			return callee.Object
		}
		return nil
	}

	report := func(node ast.Node, object ast.Node, filterExpressions []filterExpression) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "preferFind",
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "preferFindSuggestion",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					var fixes []linter.Fix
					for _, e := range filterExpressions {
						text := "find"
						if e.isBracketSyntaxForFilter {
							text = `"find"`
						}
						fixes = append(fixes, f.ReplaceText(e.filterNode, text))
					}
					start := sc.GetTokenAfter(object, linter.Filter(func(t *linter.Token) bool { return t.Value == "." || t.Value == "[" }))
					return append(fixes, f.RemoveRange(ast.Range{start.Range[0], node.GetRange()[1]}))
				},
			}},
		})
	}

	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if object := getObjectIfArrayAtZeroExpression(node); object != nil {
				if filterExpressions := parseArrayFilterExpressions(object); len(filterExpressions) != 0 {
					report(node, object, filterExpressions)
				}
			}
		},
		"MemberExpression[computed=true]": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			property := astutils.GetStaticValue(node.Property, globalScope)
			if node.Optional || property == nil || astutils.ToJSString(property.Value) != "0" {
				return
			}
			if filterExpressions := parseArrayFilterExpressions(node.Object); len(filterExpressions) != 0 {
				report(node, node.Object, filterExpressions)
			}
		},
	}
}

// isTreatedAsZeroByArrayAt is whether Array.prototype.at reads the first
// element for the argument: Number(value) is NaN or truncates to 0.
func isTreatedAsZeroByArrayAt(value any) bool {
	var number float64
	if b, ok := value.(*big.Int); ok {
		number, _ = new(big.Float).SetInt(b).Float64()
	} else {
		number = astutils.ToJSNumber(value)
	}
	return math.IsNaN(number) || math.Trunc(number) == 0
}
