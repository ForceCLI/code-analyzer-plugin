package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isConcatenation(node ast.Node) bool {
	b, ok := node.(*ast.BinaryExpression)
	return ok && b.Operator == "+"
}

func getTopConcatBinaryExpression(node ast.Node) ast.Node {
	current := node
	for isConcatenation(current.GetParent()) {
		current = current.GetParent()
	}
	return current
}

func isStringValueLiteral(node ast.Node) (*ast.Literal, bool) {
	lit, ok := node.(*ast.Literal)
	if !ok {
		return nil, false
	}
	_, isString := lit.Value.(string)
	return lit, isString
}

func concatHasOctalEscape(node ast.Node) bool {
	if b, ok := node.(*ast.BinaryExpression); ok && b.Operator == "+" {
		return concatHasOctalEscape(b.Left) || concatHasOctalEscape(b.Right)
	}
	if lit, ok := isStringValueLiteral(node); ok {
		return astutils.HasOctalOrNonOctalDecimalEscapeSequence(lit.Raw)
	}
	return false
}

func concatHasStringLiteral(node ast.Node) bool {
	if b, ok := node.(*ast.BinaryExpression); ok && b.Operator == "+" {
		return concatHasStringLiteral(b.Right) || concatHasStringLiteral(b.Left)
	}
	return astutils.IsStringLiteral(node)
}

func concatHasNonStringLiteral(node ast.Node) bool {
	if b, ok := node.(*ast.BinaryExpression); ok && b.Operator == "+" {
		return concatHasNonStringLiteral(b.Right) || concatHasNonStringLiteral(b.Left)
	}
	return !astutils.IsStringLiteral(node)
}

func startsWithTemplateCurly(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.BinaryExpression:
		return startsWithTemplateCurly(n.Left)
	case *ast.TemplateLiteral:
		if len(n.Expressions) == 0 || len(n.Quasis) == 0 {
			return false
		}
		r := n.Quasis[0].GetRange()
		return r[0] == r[1]
	}
	_, ok := isStringValueLiteral(node)
	return !ok
}

func endsWithTemplateCurly(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.BinaryExpression:
		return startsWithTemplateCurly(n.Right)
	case *ast.TemplateLiteral:
		if len(n.Expressions) == 0 || len(n.Quasis) == 0 {
			return false
		}
		r := n.Quasis[len(n.Quasis)-1].GetRange()
		return r[0] == r[1]
	}
	_, ok := isStringValueLiteral(node)
	return !ok
}

var templateSpecialPattern = regexp.MustCompile("\\\\*(\\$\\{|`)")

// preferTemplate ports prefer-template.
func preferTemplate(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	done := map[int]bool{}
	getTextBetween := func(node1, node2 linter.Ranged) string {
		all := []linter.Ranged{node1}
		for _, t := range sc.GetTokensBetween(node1, node2) {
			all = append(all, t)
		}
		all = append(all, node2)
		var b strings.Builder
		for i := 0; i < len(all)-1; i++ {
			b.WriteString(sc.Slice(all[i].GetRange()[1], all[i+1].GetRange()[0]))
		}
		return b.String()
	}
	var getTemplateLiteral func(node ast.Node, textBefore, textAfter string) string
	getTemplateLiteral = func(node ast.Node, textBefore, textAfter string) string {
		if lit, ok := isStringValueLiteral(node); ok {
			// ${ and ` need a backslash in a template, unless they are
			// already escaped; escaped quotes do not.
			body := lit.Raw[1 : len(lit.Raw)-1]
			body = templateSpecialPattern.ReplaceAllStringFunc(body, func(matched string) string {
				if (strings.LastIndex(matched, `\`) % 2) != 0 {
					return `\` + matched
				}
				return matched
			})
			quote := lit.Raw[:1]
			body = strings.ReplaceAll(body, `\`+quote, quote)
			return "`" + body + "`"
		}
		if node.Type() == "TemplateLiteral" {
			return sc.GetText(node)
		}
		if b, ok := node.(*ast.BinaryExpression); ok && b.Operator == "+" && concatHasStringLiteral(b) {
			plusSign := sc.GetFirstTokenBetween(b.Left, b.Right, linter.Filter(func(t *linter.Token) bool { return t.Value == "+" }))
			textBeforePlus := getTextBetween(b.Left, plusSign)
			textAfterPlus := getTextBetween(plusSign, b.Right)
			if endsWithTemplateCurly(b.Left) {
				left := getTemplateLiteral(b.Left, textBefore, textBeforePlus+textAfterPlus)
				right := getTemplateLiteral(b.Right, "", textAfter)
				return left[:len(left)-1] + right[1:]
			}
			if startsWithTemplateCurly(b.Right) {
				left := getTemplateLiteral(b.Left, textBefore, "")
				right := getTemplateLiteral(b.Right, textBeforePlus+textAfterPlus, textAfter)
				return left[:len(left)-1] + right[1:]
			}
			// Both sides are string literals or templates without
			// expressions at the joint, so the plus stays.
			return getTemplateLiteral(b.Left, textBefore, "") + textBeforePlus + "+" + textAfterPlus + getTemplateLiteral(b.Right, textAfter, "")
		}
		return "`${" + textBefore + sc.GetText(node) + textAfter + "}`"
	}
	check := func(node ast.Node) {
		if !astutils.IsStringLiteral(node) || !isConcatenation(node.GetParent()) {
			return
		}
		top := getTopConcatBinaryExpression(node.GetParent())
		if done[top.GetRange()[0]] {
			return
		}
		done[top.GetRange()[0]] = true
		if !concatHasNonStringLiteral(top) {
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      top,
			MessageID: "unexpectedStringConcatenation",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if concatHasOctalEscape(top) {
					return nil
				}
				return linter.Fixes(f.ReplaceText(top, getTemplateLiteral(top, "", "")))
			},
		})
	}
	return linter.Listeners{
		"Program":         func(ast.Node) { done = map[int]bool{} },
		"Literal":         check,
		"TemplateLiteral": check,
	}
}
