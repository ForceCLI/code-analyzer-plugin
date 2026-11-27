package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var arrayCallbackTargetMethods = regexp.MustCompile(`^(?:every|filter|find(?:Last)?(?:Index)?|flatMap|forEach|map|reduce(?:Right)?|some|sort|toSorted)$`)

func fullArrayMethodName(name string) string {
	switch name {
	case "from", "of", "isArray":
		return "Array." + name
	}
	return "Array.prototype." + name
}

// getArrayMethodName returns the name of the array method that node is a
// callback of, or "".
func getArrayMethodName(node ast.Node) string {
	current := node
	for current != nil {
		parent := current.GetParent()
		switch p := parent.(type) {
		case *ast.LogicalExpression, *ast.ConditionalExpression, *ast.ChainExpression:
			current = parent
		case *ast.ReturnStatement:
			fn := astutils.GetUpperFunction(p)
			if fn == nil || !astutils.IsCallee(fn) {
				return ""
			}
			current = fn.GetParent()
		case *ast.CallExpression:
			if astutils.IsArrayFromMethod(p.Callee) && len(p.Arguments) >= 2 && p.Arguments[1] == current {
				return "from"
			}
			if astutils.IsSpecificMemberAccessMatch(p.Callee, nil, arrayCallbackTargetMethods) && len(p.Arguments) >= 1 && p.Arguments[0] == current {
				name, _ := astutils.GetStaticPropertyName(p.Callee)
				return name
			}
			return ""
		default:
			return ""
		}
	}
	return ""
}

func isVoidExpression(node ast.Node) bool {
	u, ok := node.(*ast.UnaryExpression)
	return ok && u.Operator == "void"
}

func voidPrependFixer(sc *linter.SourceCode, node ast.Node) func(*linter.RuleFixer) []linter.Fix {
	return func(f *linter.RuleFixer) []linter.Fix {
		requiresParens := astutils.GetPrecedence(node) < 16 && !astutils.IsParenthesised(sc, node)
		isReturnOrArrow := func(t *linter.Token) bool { return t.Type == "Keyword" && t.Value == "return" }
		if node.GetParent().Type() == "ArrowFunctionExpression" {
			isReturnOrArrow = astutils.IsArrowToken
		}
		returnOrArrowToken := sc.GetTokenBefore(node, linter.Filter(isReturnOrArrow))
		firstToken := sc.GetTokenAfter(returnOrArrowToken)
		prefix := "void "
		if returnOrArrowToken.Value == "return" && returnOrArrowToken.Range[1] == firstToken.Range[0] {
			prefix = " " + prefix
		}
		suffix := ""
		if requiresParens {
			prefix += "("
			suffix = ")"
		}
		return linter.Fixes(f.InsertTextBefore(firstToken, prefix), f.InsertTextAfter(node, suffix))
	}
}

func curlyWrapFixer(sc *linter.SourceCode, node *ast.ArrowFunctionExpression) func(*linter.RuleFixer) []linter.Fix {
	return func(f *linter.RuleFixer) []linter.Fix {
		arrowToken := sc.GetTokenBefore(node.Body, linter.Filter(astutils.IsArrowToken))
		firstToken := sc.GetTokenAfter(arrowToken)
		lastToken := sc.GetLastToken(node)
		return linter.Fixes(f.InsertTextBefore(firstToken, "{"), f.InsertTextAfter(lastToken, "}"))
	}
}

// arrayCallbackReturn ports array-callback-return.
func arrayCallbackReturn(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowImplicit, _ := options["allowImplicit"].(bool)
	checkForEach, _ := options["checkForEach"].(bool)
	allowVoid, _ := options["allowVoid"].(bool)
	sc := ctx.SourceCode
	type funcInfo struct {
		upper           *funcInfo
		arrayMethodName string
		hasReturn       bool
		shouldCheck     bool
		node            ast.Node
		currentSegments *segmentSet
	}
	info := &funcInfo{currentSegments: &segmentSet{}}
	checkLastSegment := func(node ast.Node) {
		if !info.shouldCheck {
			return
		}
		messageID := ""
		var suggest []linter.SuggestionDescriptor
		if info.arrayMethodName == "forEach" {
			if arrow, ok := node.(*ast.ArrowFunctionExpression); ok && checkForEach && arrow.Expression {
				if allowVoid && isVoidExpression(arrow.Body) {
					return
				}
				messageID = "expectedNoReturnValue"
				suggest = []linter.SuggestionDescriptor{{MessageID: "wrapBraces", Fix: curlyWrapFixer(sc, arrow)}}
				if allowVoid {
					suggest = append(suggest, linter.SuggestionDescriptor{MessageID: "prependVoid", Fix: voidPrependFixer(sc, arrow.Body)})
				}
			}
		} else if astutils.FunctionBody(node).Type() == "BlockStatement" && info.currentSegments.anyReachable() {
			messageID = "expectedInside"
			if info.hasReturn {
				messageID = "expectedAtEnd"
			}
		}
		if messageID != "" {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(astutils.GetFunctionHeadLoc(node, sc)),
				MessageID: messageID,
				Data:      map[string]any{"name": astutils.GetFunctionNameWithKind(node), "arrayMethodName": fullArrayMethodName(info.arrayMethodName)},
				Suggest:   suggest,
			})
		}
	}
	return linter.Listeners{
		"onCodePathStart": func(_ *codepath.CodePath, node ast.Node) {
			methodName := ""
			if node.Type() == "FunctionExpression" || node.Type() == "ArrowFunctionExpression" {
				methodName = getArrayMethodName(node)
			}
			async, generator := astutils.FunctionFlags(node)
			info = &funcInfo{
				upper:           info,
				arrayMethodName: methodName,
				shouldCheck:     methodName != "" && !async && !generator,
				node:            node,
				currentSegments: &segmentSet{},
			}
		},
		"onCodePathEnd":                     func() { info = info.upper },
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) { info.currentSegments.add(s) },
		"onUnreachableCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"onCodePathSegmentStart":            func(s *codepath.CodePathSegment) { info.currentSegments.add(s) },
		"onCodePathSegmentEnd":              func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"ReturnStatement": func(n ast.Node) {
			if !info.shouldCheck {
				return
			}
			node := n.(*ast.ReturnStatement)
			info.hasReturn = true
			messageID := ""
			var suggest []linter.SuggestionDescriptor
			if info.arrayMethodName == "forEach" {
				if checkForEach && node.Argument != nil {
					if allowVoid {
						if isVoidExpression(node.Argument) {
							return
						}
						suggest = []linter.SuggestionDescriptor{{MessageID: "prependVoid", Fix: voidPrependFixer(sc, node.Argument)}}
					}
					messageID = "expectedNoReturnValue"
				}
			} else if !allowImplicit && node.Argument == nil {
				messageID = "expectedReturnValue"
			}
			if messageID != "" {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: messageID,
					Data:      map[string]any{"name": astutils.GetFunctionNameWithKind(info.node), "arrayMethodName": fullArrayMethodName(info.arrayMethodName)},
					Suggest:   suggest,
				})
			}
		},
		"FunctionExpression:exit":      checkLastSegment,
		"ArrowFunctionExpression:exit": checkLastSegment,
	}
}
