package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// operatorLinebreak ports operator-linebreak.
func operatorLinebreak(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	globalStyle, _ := ctx.Option(0).(string)
	usedDefaultGlobal := globalStyle == ""
	if usedDefaultGlobal {
		globalStyle = "after"
	}
	styleOverrides := map[string]string{}
	if overrides, ok := ctx.ObjectOption(1)["overrides"].(map[string]any); ok {
		for operator, style := range overrides {
			styleOverrides[operator], _ = style.(string)
		}
	}
	if usedDefaultGlobal && styleOverrides["?"] == "" {
		styleOverrides["?"] = "before"
	}
	if usedDefaultGlobal && styleOverrides[":"] == "" {
		styleOverrides[":"] = "before"
	}

	getFixer := func(operatorToken *linter.Token, desiredStyle string) func(*linter.RuleFixer) []linter.Fix {
		return func(f *linter.RuleFixer) []linter.Fix {
			tokenBefore := sc.GetTokenBefore(operatorToken)
			tokenAfter := sc.GetTokenAfter(operatorToken)
			textBefore := sc.Slice(tokenBefore.Range[1], operatorToken.Range[0])
			textAfter := sc.Slice(operatorToken.Range[1], tokenAfter.Range[0])
			hasLinebreakBefore := !astutils.IsTokenOnSameLine(tokenBefore, operatorToken)
			hasLinebreakAfter := !astutils.IsTokenOnSameLine(operatorToken, tokenAfter)
			var newTextBefore, newTextAfter string
			if hasLinebreakBefore != hasLinebreakAfter && desiredStyle != "none" {
				// No fix when comments are on both sides of the operator.
				if sc.GetTokenBefore(operatorToken, linter.IncludeComments()) != tokenBefore &&
					sc.GetTokenAfter(operatorToken, linter.IncludeComments()) != tokenAfter {
					return nil
				}
				// With one line break on the wrong side, the texts on the two
				// sides of the operator are swapped.
				newTextBefore = textAfter
				newTextAfter = textBefore
			} else {
				// The texts between adjacent tokens hold only whitespace and
				// comments, so they are blank unless they hold a comment.
				newTextBefore = textBefore
				if desiredStyle != "before" && !sc.CommentsExistBetween(tokenBefore, operatorToken) {
					newTextBefore = astutils.LineBreakPattern.ReplaceAllString(textBefore, "")
				}
				newTextAfter = textAfter
				if desiredStyle != "after" && !sc.CommentsExistBetween(operatorToken, tokenAfter) {
					newTextAfter = astutils.LineBreakPattern.ReplaceAllString(textAfter, "")
				}
				if newTextBefore == textBefore && newTextAfter == textAfter {
					return nil
				}
			}
			// A space keeps a + or - operator from joining a unary + or - after
			// it into ++ or --.
			if newTextAfter == "" && tokenAfter.Type == "Punctuator" && strings.Contains("+-", operatorToken.Value) && tokenAfter.Value == operatorToken.Value {
				newTextAfter += " "
			}
			return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBefore.Range[1], tokenAfter.Range[0]}, newTextBefore+operatorToken.Value+newTextAfter))
		}
	}

	validateNode := func(node, rightSide ast.Node, operator string) {
		// The operator is searched from the right side, skipping the
		// opening parentheses of the right side.
		operatorToken := sc.GetTokenBefore(rightSide, linter.Filter(func(t *linter.Token) bool { return t.Value == operator }))
		leftToken := sc.GetTokenBefore(operatorToken)
		rightToken := sc.GetTokenAfter(operatorToken)
		operatorStyleOverride := styleOverrides[operator]
		style := operatorStyleOverride
		if style == "" {
			style = globalStyle
		}
		report := func(messageID string) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(operatorToken.Loc),
				MessageID: messageID,
				Data:      map[string]any{"operator": operator},
				Fix:       getFixer(operatorToken, style),
			})
		}
		leftSame := astutils.IsTokenOnSameLine(leftToken, operatorToken)
		rightSame := astutils.IsTokenOnSameLine(operatorToken, rightToken)
		switch {
		case leftSame && rightSame:
		case operatorStyleOverride != "ignore" && !leftSame && !rightSame:
			report("badLinebreak")
		case style == "before" && leftSame:
			report("operatorAtBeginning")
		case style == "after" && rightSame:
			report("operatorAtEnd")
		case style == "none":
			report("noLinebreak")
		}
	}

	validateBinaryExpression := func(n ast.Node) {
		switch node := n.(type) {
		case *ast.BinaryExpression:
			validateNode(node, node.Right, node.Operator)
		case *ast.LogicalExpression:
			validateNode(node, node.Right, node.Operator)
		case *ast.AssignmentExpression:
			validateNode(node, node.Right, node.Operator)
		}
	}

	return linter.Listeners{
		"BinaryExpression":     validateBinaryExpression,
		"LogicalExpression":    validateBinaryExpression,
		"AssignmentExpression": validateBinaryExpression,
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if node.Init != nil {
				validateNode(node, node.Init, "=")
			}
		},
		"PropertyDefinition": func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			if node.Value != nil {
				validateNode(node, node.Value, "=")
			}
		},
		"ConditionalExpression": func(n ast.Node) {
			node := n.(*ast.ConditionalExpression)
			validateNode(node, node.Consequent, "?")
			validateNode(node, node.Alternate, ":")
		},
	}
}
