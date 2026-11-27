package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noDebugger ports no-debugger.
func noDebugger(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"DebuggerStatement": func(node ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected"})
		},
	}
}

// noCompareNegZero ports no-compare-neg-zero.
func noCompareNegZero(ctx *linter.RuleContext) linter.Listeners {
	isNegZero := func(node ast.Node) bool {
		u, ok := node.(*ast.UnaryExpression)
		if !ok || u.Operator != "-" {
			return false
		}
		lit, ok := u.Argument.(*ast.Literal)
		if !ok {
			return false
		}
		v, ok := lit.Value.(float64)
		return ok && v == 0
	}
	operators := map[string]bool{">": true, ">=": true, "<": true, "<=": true, "==": true, "===": true, "!=": true, "!==": true}
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if operators[node.Operator] && (isNegZero(node.Left) || isNegZero(node.Right)) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"operator": node.Operator}})
			}
		},
	}
}

// noDupeKeys ports no-dupe-keys.
func noDupeKeys(ctx *linter.RuleContext) linter.Listeners {
	type accessors struct{ get, set bool }
	type objectInfo struct {
		upper      *objectInfo
		node       ast.Node
		properties map[string]*accessors
	}
	propertyInfo := func(info *objectInfo, node *ast.Property) *accessors {
		name, _ := astutils.GetStaticPropertyName(node)
		entry := info.properties[name]
		if entry == nil {
			entry = &accessors{}
			info.properties[name] = entry
		}
		return entry
	}
	isGetKind := func(kind string) bool { return kind == "init" || kind == "get" }
	isSetKind := func(kind string) bool { return kind == "init" || kind == "set" }
	var info *objectInfo
	return linter.Listeners{
		"ObjectExpression": func(node ast.Node) {
			info = &objectInfo{upper: info, node: node, properties: map[string]*accessors{}}
		},
		"ObjectExpression:exit": func(ast.Node) {
			info = info.upper
		},
		"Property": func(n ast.Node) {
			node := n.(*ast.Property)
			name, ok := astutils.GetStaticPropertyName(node)
			if node.GetParent().Type() != "ObjectExpression" || !ok {
				return
			}
			// Duplicate __proto__ setters are a syntax error, which the
			// parser reports.
			if name == "__proto__" && node.Kind == "init" && !node.Computed && !node.Shorthand && !node.Method {
				return
			}
			entry := propertyInfo(info, node)
			if (isGetKind(node.Kind) && entry.get) || (isSetKind(node.Kind) && entry.set) {
				ctx.Report(linter.ReportDescriptor{
					Node:      info.node.(linter.Locatable),
					Loc:       linter.LocOf(node.Key.GetLoc()),
					MessageID: "unexpected",
					Data:      map[string]any{"name": name},
				})
			}
			if isGetKind(node.Kind) {
				entry.get = true
			}
			if isSetKind(node.Kind) {
				entry.set = true
			}
		},
	}
}

// noEmpty ports no-empty.
func noEmpty(ctx *linter.RuleContext) linter.Listeners {
	allowEmptyCatch, _ := ctx.ObjectOption(0)["allowEmptyCatch"].(bool)
	sc := ctx.SourceCode
	return linter.Listeners{
		"BlockStatement": func(n ast.Node) {
			node := n.(*ast.BlockStatement)
			if len(node.Body) != 0 {
				return
			}
			// Functions are reported by no-empty-function.
			if astutils.IsFunction(node.GetParent()) {
				return
			}
			if allowEmptyCatch && node.GetParent().Type() == "CatchClause" {
				return
			}
			if len(sc.GetCommentsInside(node)) > 0 {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpected",
				Data:      map[string]any{"type": "block"},
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestComment",
					Data:      map[string]any{"type": "block"},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						r := node.GetRange()
						return linter.Fixes(f.ReplaceTextRange(ast.Range{r[0] + 1, r[1] - 1}, " /* empty */ "))
					},
				}},
			})
		},
		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			if len(node.Cases) != 0 {
				return
			}
			openingBrace := sc.GetTokenAfter(node.Discriminant, linter.Filter(astutils.IsOpeningBraceToken))
			closingBrace := sc.GetLastToken(node)
			if sc.CommentsExistBetween(openingBrace, closingBrace) {
				return
			}
			end := closingBrace.Loc.End
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       &linter.ReportLoc{Start: openingBrace.Loc.Start, End: &end},
				MessageID: "unexpected",
				Data:      map[string]any{"type": "switch"},
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestComment",
					Data:      map[string]any{"type": "switch"},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceTextRange(ast.Range{openingBrace.Range[1], closingBrace.Range[0]}, " /* empty */ "))
					},
				}},
			})
		},
	}
}
