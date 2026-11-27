package js

import (
	"sort"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func objectAssignNeedsParens(node ast.Node, sc *linter.SourceCode) bool {
	switch p := node.GetParent().(type) {
	case *ast.VariableDeclarator, *ast.ArrayExpression, *ast.ReturnStatement, *ast.CallExpression, *ast.Property:
		return false
	case *ast.AssignmentExpression:
		return p.Left == node && !astutils.IsParenthesised(sc, node)
	}
	return !astutils.IsParenthesised(sc, node)
}

func objectAssignArgNeedsParens(node ast.Node, sc *linter.SourceCode) bool {
	switch node.Type() {
	case "AssignmentExpression", "ArrowFunctionExpression", "ConditionalExpression":
		return !astutils.IsParenthesised(sc, node)
	}
	return false
}

// getParenTokens returns the first and last tokens of node and the
// parentheses around it inside the argument list, in source order.
func getParenTokens(node ast.Node, leftArgumentListParen *linter.Token, sc *linter.SourceCode) []*linter.Token {
	parens := []*linter.Token{sc.GetFirstToken(node), sc.GetLastToken(node)}
	leftNext, rightNext := sc.GetTokenBefore(node), sc.GetTokenAfter(node)
	for leftNext != nil && rightNext != nil && leftNext.Range[0] > leftArgumentListParen.Range[0] &&
		astutils.IsOpeningParenToken(leftNext) && astutils.IsClosingParenToken(rightNext) {
		parens = append(parens, leftNext, rightNext)
		leftNext, rightNext = sc.GetTokenBefore(leftNext), sc.GetTokenAfter(rightNext)
	}
	sort.SliceStable(parens, func(i, j int) bool { return parens[i].Range[0] < parens[j].Range[0] })
	return parens
}

func isSpaceAt(sc *linter.SourceCode, index int) bool {
	if index < 0 || index >= sc.Length() {
		return false
	}
	for _, r := range sc.Slice(index, index+1) {
		return jsvalue.IsWhiteSpaceOrLineTerminator(r)
	}
	return false
}

func getStartWithSpaces(token *linter.Token, sc *linter.SourceCode) int {
	start := token.Range[0]
	// The line break that ends a line comment stays.
	if prev := sc.GetTokenBefore(token, linter.IncludeComments()); prev != nil && prev.Type == "Line" {
		return start
	}
	for isSpaceAt(sc, start-1) {
		start--
	}
	return start
}

func getEndWithSpaces(token *linter.Token, sc *linter.SourceCode) int {
	end := token.Range[1]
	for isSpaceAt(sc, end) {
		end++
	}
	return end
}

// preferObjectSpread ports prefer-object-spread.
func preferObjectSpread(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	defineFixer := func(node *ast.CallExpression) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			var fixes []linter.Fix
			leftParen := sc.GetTokenAfter(node.Callee, linter.Filter(astutils.IsOpeningParenToken))
			rightParen := sc.GetLastToken(node)
			fixes = append(fixes, f.RemoveRange(ast.Range{node.GetRange()[0], leftParen.Range[0]}))
			if objectAssignNeedsParens(node, sc) {
				fixes = append(fixes, f.ReplaceText(leftParen, "({"), f.ReplaceText(rightParen, "})"))
			} else {
				fixes = append(fixes, f.ReplaceText(leftParen, "{"), f.ReplaceText(rightParen, "}"))
			}
			for _, argNode := range node.Arguments {
				innerParens := getParenTokens(argNode, leftParen, sc)
				left, right := innerParens[0], innerParens[len(innerParens)-1]
				innerParens = innerParens[1 : len(innerParens)-1]
				if object, ok := argNode.(*ast.ObjectExpression); ok {
					maybeTrailingComma := sc.GetLastToken(argNode, linter.Skip(1))
					maybeArgumentComma := sc.GetTokenAfter(right)
					// Remove the braces and parentheses of the object.
					for _, innerParen := range innerParens {
						fixes = append(fixes, f.Remove(innerParen))
					}
					leftRange := ast.Range{left.Range[0], getEndWithSpaces(left, sc)}
					rightStart := getStartWithSpaces(right, sc)
					if rightStart < leftRange[1] {
						rightStart = leftRange[1]
					}
					fixes = append(fixes, f.RemoveRange(leftRange), f.RemoveRange(ast.Range{rightStart, right.Range[1]}))
					if (len(object.Properties) == 0 || astutils.IsCommaToken(maybeTrailingComma)) &&
						maybeArgumentComma != nil && astutils.IsCommaToken(maybeArgumentComma) {
						fixes = append(fixes, f.Remove(maybeArgumentComma))
					}
				} else if objectAssignArgNeedsParens(argNode, sc) {
					fixes = append(fixes, f.InsertTextBefore(left, "...("), f.InsertTextAfter(right, ")"))
				} else {
					fixes = append(fixes, f.InsertTextBefore(left, "..."))
				}
			}
			return fixes
		}
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			tracker := astutils.NewReferenceTracker(sc.GetScope(node))
			traceMap := &astutils.TraceMap{}
			traceMap.Prop("Object").Prop("assign").Call = true
			for _, ref := range tracker.IterateGlobalReferences(traceMap) {
				call := ref.Node.(*ast.CallExpression)
				if len(call.Arguments) == 0 || call.Arguments[0].Type() != "ObjectExpression" {
					continue
				}
				hasArraySpread, hasAccessors := false, false
				for _, a := range call.Arguments {
					if a.Type() == "SpreadElement" {
						hasArraySpread = true
					}
					if o, ok := a.(*ast.ObjectExpression); ok {
						for _, p := range o.Properties {
							if prop, ok := p.(*ast.Property); ok && (prop.Kind == "get" || prop.Kind == "set") {
								hasAccessors = true
							}
						}
					}
				}
				if hasArraySpread || (len(call.Arguments) > 1 && hasAccessors) {
					continue
				}
				messageID := "useSpreadMessage"
				if len(call.Arguments) == 1 {
					messageID = "useLiteralMessage"
				}
				ctx.Report(linter.ReportDescriptor{Node: call, MessageID: messageID, Fix: defineFixer(call)})
			}
		},
	}
}
