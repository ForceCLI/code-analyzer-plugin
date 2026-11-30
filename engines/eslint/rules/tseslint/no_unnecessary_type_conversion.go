package tseslint

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-type-conversion", noUnnecessaryTypeConversion) }

var builtInConversionTypeFlags = map[string]tsapi.TypeFlags{
	"BigInt":  tsapi.TypeFlagsBigIntLike,
	"Boolean": tsapi.TypeFlagsBooleanLike,
	"Number":  tsapi.TypeFlagsNumberLike,
	"String":  tsapi.TypeFlagsStringLike,
}

// noUnnecessaryTypeConversion ports no-unnecessary-type-conversion.
func noUnnecessaryTypeConversion(ctx *linter.RuleContext) linter.Listeners {
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	doesUnderlyingTypeMatchFlag := func(t *tsapi.Type, flag tsapi.TypeFlags) bool {
		for _, part := range tu.UnionConstituents(t) {
			if !tu.IsTypeFlagSet(part, flag) {
				return false
			}
		}
		return true
	}
	isEmptyString := func(n ast.Node) bool {
		lit, ok := n.(*ast.Literal)
		if !ok {
			return false
		}
		s, ok := lit.Value.(string)
		return ok && s == ""
	}
	suggestions := func(params tsutil.WrappingFixer, typeString string, remove func(*linter.RuleFixer) []linter.Fix) []linter.SuggestionDescriptor {
		if remove == nil {
			remove = tsutil.GetWrappingFixer(sc, params)
		}
		satisfies := params
		satisfies.Wrap = func(codes ...string) string { return codes[0] + " satisfies " + typeString }
		return []linter.SuggestionDescriptor{
			{MessageID: "suggestRemove", Fix: remove},
			{MessageID: "suggestSatisfies", Data: map[string]any{"type": typeString}, Fix: tsutil.GetWrappingFixer(sc, satisfies)},
		}
	}
	// unaryLoc is the location from the start of outer to the end of the
	// first character of node, the inner operator.
	unaryLoc := func(outer, node ast.Node) *linter.ReportLoc {
		start := node.GetLoc().Start
		return &linter.ReportLoc{Start: outer.GetLoc().Start, End: &ast.Position{Line: start.Line, Column: start.Column + 1}}
	}
	handleUnaryOperator := func(node *ast.UnaryExpression, typeFlag tsapi.TypeFlags, typeString, violation string, isDoubleOperator bool) {
		var outerNode ast.Node = node
		if isDoubleOperator {
			outerNode = node.GetParent()
		}
		t := services.GetTypeAtLocation(node.Argument)
		if !doesUnderlyingTypeMatchFlag(t, typeFlag) {
			return
		}
		params := tsutil.WrappingFixer{Node: outerNode, InnerNodes: []ast.Node{node.Argument}}
		ctx.Report(linter.ReportDescriptor{
			Loc:       unaryLoc(outerNode, node),
			MessageID: "unnecessaryTypeConversion",
			Data:      map[string]any{"type": typeString, "violation": violation},
			Suggest:   suggestions(params, typeString, nil),
		})
	}
	return linter.Listeners{
		`AssignmentExpression[operator = "+="]`: func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			if !isEmptyString(node.Right) || !doesUnderlyingTypeMatchFlag(services.GetTypeAtLocation(node.Left), tsapi.TypeFlagsStringLike) {
				return
			}
			params := tsutil.WrappingFixer{Node: node, InnerNodes: []ast.Node{node.Left}}
			var remove func(*linter.RuleFixer) []linter.Fix
			if parent, ok := node.GetParent().(*ast.ExpressionStatement); ok {
				remove = func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(parent.GetRange()))
				}
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unnecessaryTypeConversion",
				Data:      map[string]any{"type": "string", "violation": "Concatenating a string with ''"},
				Suggest:   suggestions(params, "string", remove),
			})
		},
		`BinaryExpression[operator = "+"]`: func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if isEmptyString(node.Right) && doesUnderlyingTypeMatchFlag(services.GetTypeAtLocation(node.Left), tsapi.TypeFlagsStringLike) {
				end := node.GetLoc().End
				ctx.Report(linter.ReportDescriptor{
					Loc:       &linter.ReportLoc{Start: node.Left.GetLoc().End, End: &end},
					MessageID: "unnecessaryTypeConversion",
					Data:      map[string]any{"type": "string", "violation": "Concatenating a string with ''"},
					Suggest:   suggestions(tsutil.WrappingFixer{Node: node, InnerNodes: []ast.Node{node.Left}}, "string", nil),
				})
			} else if isEmptyString(node.Left) && doesUnderlyingTypeMatchFlag(services.GetTypeAtLocation(node.Right), tsapi.TypeFlagsStringLike) {
				end := node.Right.GetLoc().Start
				ctx.Report(linter.ReportDescriptor{
					Loc:       &linter.ReportLoc{Start: node.GetLoc().Start, End: &end},
					MessageID: "unnecessaryTypeConversion",
					Data:      map[string]any{"type": "string", "violation": "Concatenating '' with a string"},
					Suggest:   suggestions(tsutil.WrappingFixer{Node: node, InnerNodes: []ast.Node{node.Right}}, "string", nil),
				})
			}
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.Identifier)
			if !ok {
				return
			}
			typeFlag, ok := builtInConversionTypeFlags[callee.Name]
			if !ok {
				return
			}
			if v := astutils.FindVariable(sc.GetScope(node), callee.Name); v != nil && len(v.Defs) > 0 {
				return
			}
			// The type of a missing argument is the error type, which
			// matches no flag.
			if len(node.Arguments) == 0 || !doesUnderlyingTypeMatchFlag(tu.GetConstrainedTypeAtLocation(services, node.Arguments[0]), typeFlag) {
				return
			}
			typeString := strings.ToLower(callee.Name)
			ctx.Report(linter.ReportDescriptor{
				Node:      callee,
				MessageID: "unnecessaryTypeConversion",
				Data:      map[string]any{"type": typeString, "violation": "Passing a " + typeString + " to " + callee.Name + "()"},
				Suggest:   suggestions(tsutil.WrappingFixer{Node: node, InnerNodes: []ast.Node{node.Arguments[0]}}, typeString, nil),
			})
		},
		`CallExpression > MemberExpression.callee > Identifier[name = "toString"].property`: func(n ast.Node) {
			memberExpr := n.GetParent().(*ast.MemberExpression)
			t := tu.GetConstrainedTypeAtLocation(services, memberExpr.Object)
			if t.Flags()&tsapi.TypeFlagsEnumLike != 0 {
				return
			}
			if symbol := t.Symbol(); symbol != nil && symbol.Flags&tsapi.SymbolFlagsEnumMember != 0 {
				return
			}
			if !doesUnderlyingTypeMatchFlag(t, tsapi.TypeFlagsStringLike) {
				return
			}
			call := memberExpr.GetParent()
			end := call.GetLoc().End
			ctx.Report(linter.ReportDescriptor{
				Loc:       &linter.ReportLoc{Start: memberExpr.Property.GetLoc().Start, End: &end},
				MessageID: "unnecessaryTypeConversion",
				Data:      map[string]any{"type": "string", "violation": "Calling a string's .toString() method"},
				Suggest:   suggestions(tsutil.WrappingFixer{Node: call, InnerNodes: []ast.Node{memberExpr.Object}}, "string", nil),
			})
		},
		`UnaryExpression[operator = "!"] > UnaryExpression[operator = "!"]`: func(n ast.Node) {
			handleUnaryOperator(n.(*ast.UnaryExpression), tsapi.TypeFlagsBooleanLike, "boolean", "Using !! on a boolean", true)
		},
		`UnaryExpression[operator = "+"]`: func(n ast.Node) {
			handleUnaryOperator(n.(*ast.UnaryExpression), tsapi.TypeFlagsNumberLike, "number", "Using the unary + operator on a number", false)
		},
		`UnaryExpression[operator = "~"] > UnaryExpression[operator = "~"]`: func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			outerNode := node.GetParent()
			t := services.GetTypeAtLocation(node.Argument)
			for _, part := range tu.UnionConstituents(t) {
				if !tu.IsTypeFlagSet(part, tsapi.TypeFlagsNumberLiteral) {
					return
				}
				v, ok := tu.LiteralValue(part).(float64)
				if !ok || math.IsInf(v, 0) || v != math.Trunc(v) {
					return
				}
			}
			ctx.Report(linter.ReportDescriptor{
				Loc:       unaryLoc(outerNode, node),
				MessageID: "unnecessaryTypeConversion",
				Data:      map[string]any{"type": "number", "violation": "Using ~~ on an integer"},
				Suggest:   suggestions(tsutil.WrappingFixer{Node: outerNode, InnerNodes: []ast.Node{node.Argument}}, "number", nil),
			})
		},
	}
}
