package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var asiProblemPattern = regexp.MustCompile("^[(\\[/`+-]")

// arrowBodyStyle ports arrow-body-style.
func arrowBodyStyle(ctx *linter.RuleContext) linter.Listeners {
	mode, _ := ctx.Option(0).(string)
	always, asNeeded, never := mode == "always", mode == "as-needed", mode == "never"
	requireReturnForObjectLiteral, _ := ctx.ObjectOption(1)["requireReturnForObjectLiteral"].(bool)
	sc := ctx.SourceCode
	type funcInfo struct {
		upper         *funcInfo
		hasInOperator bool
	}
	var info *funcInfo

	hasASIProblem := func(token *linter.Token) bool {
		return token != nil && token.Type == "Punctuator" && asiProblemPattern.MatchString(token.Value)
	}
	findClosingParen := func(node ast.Node) *linter.Token {
		nodeToCheck := node
		for !astutils.IsParenthesised(sc, nodeToCheck) {
			nodeToCheck = nodeToCheck.GetParent()
		}
		return sc.GetTokenAfter(nodeToCheck)
	}
	var isInsideForLoopInitializer func(node ast.Node) bool
	isInsideForLoopInitializer = func(node ast.Node) bool {
		if node == nil || node.GetParent() == nil {
			return false
		}
		if f, ok := node.GetParent().(*ast.ForStatement); ok && f.Init == node {
			return true
		}
		return isInsideForLoopInitializer(node.GetParent())
	}

	validate := func(node *ast.ArrowFunctionExpression) {
		arrowBody := node.Body
		if block, ok := arrowBody.(*ast.BlockStatement); ok {
			blockBody := block.Body
			if len(blockBody) != 1 && !never {
				return
			}
			var ret *ast.ReturnStatement
			if len(blockBody) > 0 {
				ret, _ = blockBody[0].(*ast.ReturnStatement)
			}
			if asNeeded && requireReturnForObjectLiteral && ret != nil && ret.Argument != nil && ret.Argument.Type() == "ObjectExpression" {
				return
			}
			if !(never || (asNeeded && ret != nil)) {
				return
			}
			var messageID string
			switch {
			case len(blockBody) == 0:
				messageID = "unexpectedEmptyBlock"
			case len(blockBody) > 1 || ret == nil:
				messageID = "unexpectedOtherBlock"
			case ret.Argument == nil:
				messageID = "unexpectedSingleBlock"
			case astutils.IsOpeningBraceToken(sc.GetFirstToken(ret, linter.Skip(1))):
				messageID = "unexpectedObjectBlock"
			default:
				messageID = "unexpectedSingleBlock"
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(arrowBody.GetLoc()),
				MessageID: messageID,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if len(blockBody) != 1 || ret == nil || ret.Argument == nil || hasASIProblem(sc.GetTokenAfter(arrowBody)) {
						return nil
					}
					openingBrace := sc.GetFirstToken(arrowBody)
					closingBrace := sc.GetLastToken(arrowBody)
					firstValueToken := sc.GetFirstToken(ret, linter.Skip(1))
					lastValueToken := sc.GetLastToken(ret)
					commentsExist := sc.CommentsExistBetween(openingBrace, firstValueToken) || sc.CommentsExistBetween(lastValueToken, closingBrace)
					var fixes []linter.Fix
					// Removing only the braces and the return keyword keeps
					// the comments.
					if commentsExist {
						fixes = append(fixes, f.Remove(openingBrace), f.Remove(closingBrace), f.Remove(sc.GetTokenAfter(openingBrace)))
					} else {
						fixes = append(fixes,
							f.RemoveRange(ast.Range{openingBrace.Range[0], firstValueToken.Range[0]}),
							f.RemoveRange(ast.Range{lastValueToken.Range[1], closingBrace.Range[1]}),
						)
					}
					// An object literal, a sequence, or an in operator in a
					// for loop initializer needs parentheses as a body.
					if astutils.IsOpeningBraceToken(firstValueToken) || ret.Argument.Type() == "SequenceExpression" ||
						(info.hasInOperator && isInsideForLoopInitializer(node)) {
						if !astutils.IsParenthesised(sc, ret.Argument) {
							fixes = append(fixes, f.InsertTextBefore(firstValueToken, "("), f.InsertTextAfter(lastValueToken, ")"))
						}
					}
					if astutils.IsSemicolonToken(lastValueToken) {
						fixes = append(fixes, f.Remove(lastValueToken))
					}
					return fixes
				},
			})
			return
		}
		if !(always || (asNeeded && requireReturnForObjectLiteral && arrowBody.Type() == "ObjectExpression")) {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			Loc:       linter.LocOf(arrowBody.GetLoc()),
			MessageID: "expectedBlock",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				arrowToken := sc.GetTokenBefore(arrowBody, linter.Filter(astutils.IsArrowToken))
				after := sc.GetTokensAfter(arrowToken, linter.Count(2))
				firstTokenAfterArrow := after[0]
				var secondTokenAfterArrow *linter.Token
				if len(after) > 1 {
					secondTokenAfterArrow = after[1]
				}
				lastToken := sc.GetLastToken(node)
				var parenthesisedObjectLiteral ast.Node
				if astutils.IsOpeningParenToken(firstTokenAfterArrow) && secondTokenAfterArrow != nil && astutils.IsOpeningBraceToken(secondTokenAfterArrow) {
					braceNode := sc.GetNodeByRangeIndex(secondTokenAfterArrow.Range[0])
					if braceNode.Type() == "ObjectExpression" {
						parenthesisedObjectLiteral = braceNode
					}
				}
				var fixes []linter.Fix
				if parenthesisedObjectLiteral != nil {
					if astutils.IsTokenOnSameLine(firstTokenAfterArrow, secondTokenAfterArrow) {
						fixes = append(fixes, f.ReplaceText(firstTokenAfterArrow, "{return "))
					} else {
						fixes = append(fixes, f.ReplaceText(firstTokenAfterArrow, "{"), f.InsertTextBefore(secondTokenAfterArrow, "return "))
					}
					fixes = append(fixes, f.Remove(findClosingParen(parenthesisedObjectLiteral)), f.InsertTextAfter(lastToken, "}"))
				} else {
					fixes = append(fixes, f.InsertTextBefore(firstTokenAfterArrow, "{return "), f.InsertTextAfter(lastToken, "}"))
				}
				return fixes
			},
		})
	}

	return linter.Listeners{
		"BinaryExpression[operator='in']": func(ast.Node) {
			for i := info; i != nil; i = i.upper {
				i.hasInOperator = true
			}
		},
		"ArrowFunctionExpression": func(ast.Node) {
			info = &funcInfo{upper: info}
		},
		"ArrowFunctionExpression:exit": func(n ast.Node) {
			validate(n.(*ast.ArrowFunctionExpression))
			info = info.upper
		},
	}
}
