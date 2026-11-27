package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var indexOfPattern = regexp.MustCompile(`^(?:i|lastI)ndexOf$`)

func isDoubleLogicalNegating(node *ast.UnaryExpression) bool {
	arg, ok := node.Argument.(*ast.UnaryExpression)
	return node.Operator == "!" && ok && arg.Operator == "!"
}

func isBinaryNegatingOfIndexOf(node *ast.UnaryExpression) bool {
	if node.Operator != "~" {
		return false
	}
	call, ok := astutils.SkipChainExpression(node.Argument).(*ast.CallExpression)
	return ok && astutils.IsSpecificMemberAccessMatch(call.Callee, nil, indexOfPattern)
}

func isLiteralOne(node ast.Node) bool {
	lit, ok := node.(*ast.Literal)
	return ok && lit.Value == float64(1)
}

func isMultiplyByOne(node *ast.BinaryExpression) bool {
	return node.Operator == "*" && (isLiteralOne(node.Left) || isLiteralOne(node.Right))
}

func isMultiplyByFractionOfOne(node *ast.BinaryExpression, sc *linter.SourceCode) bool {
	parent, ok := node.GetParent().(*ast.BinaryExpression)
	return node.Operator == "*" && isLiteralOne(node.Right) && ok && parent.Operator == "/" && parent.Left == node &&
		!astutils.IsParenthesised(sc, node)
}

func isNumericOperand(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Literal:
		_, ok := n.Value.(float64)
		return ok
	case *ast.CallExpression:
		return astutils.IsSpecificID(n.Callee, "Number") || astutils.IsSpecificID(n.Callee, "parseInt") || astutils.IsSpecificID(n.Callee, "parseFloat")
	}
	return false
}

func getNonNumericOperand(node *ast.BinaryExpression) ast.Node {
	if node.Right.Type() != "BinaryExpression" && !isNumericOperand(node.Right) {
		return node.Right
	}
	if node.Left.Type() != "BinaryExpression" && !isNumericOperand(node.Left) {
		return node.Left
	}
	return nil
}

func isStringType(node ast.Node) bool {
	if astutils.IsStringLiteral(node) {
		return true
	}
	call, ok := node.(*ast.CallExpression)
	return ok && astutils.IsSpecificID(call.Callee, "String")
}

func isEmptyString(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.Literal:
		return n.Value == ""
	case *ast.TemplateLiteral:
		if len(n.Quasis) != 1 {
			return false
		}
		cooked := n.Quasis[0].(*ast.TemplateElement).Value.Cooked
		return cooked != nil && *cooked == ""
	}
	return false
}

func isConcatWithEmptyString(node *ast.BinaryExpression) bool {
	return node.Operator == "+" &&
		((isEmptyString(node.Left) && !isStringType(node.Right)) || (isEmptyString(node.Right) && !isStringType(node.Left)))
}

// noImplicitCoercion ports no-implicit-coercion.
func noImplicitCoercion(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	sc := ctx.SourceCode
	allow := map[string]bool{}
	if list, ok := options["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	optBoolean, _ := options["boolean"].(bool)
	optNumber, _ := options["number"].(bool)
	optString, _ := options["string"].(bool)
	disallowTemplateShorthand, _ := options["disallowTemplateShorthand"].(bool)

	report := func(node ast.Node, recommendation string, shouldSuggest, shouldFix bool) {
		fix := func(f *linter.RuleFixer) []linter.Fix {
			tokenBefore := sc.GetTokenBefore(node)
			if tokenBefore != nil && tokenBefore.Range[1] == node.GetRange()[0] {
				first, _ := astutils.FirstTokenOf(recommendation)
				if !astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBefore), first) {
					return linter.Fixes(f.ReplaceText(node, " "+recommendation))
				}
			}
			return linter.Fixes(f.ReplaceText(node, recommendation))
		}
		data := map[string]any{"recommendation": recommendation}
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "implicitCoercion",
			Data:      data,
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if !shouldFix {
					return nil
				}
				return fix(f)
			},
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "useRecommendation",
				Data:      data,
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if shouldFix || !shouldSuggest {
						return nil
					}
					return fix(f)
				},
			}},
		})
	}
	listeners := linter.Listeners{
		"UnaryExpression": func(n ast.Node) {
			node := n.(*ast.UnaryExpression)
			if !allow["!!"] && optBoolean && isDoubleLogicalNegating(node) {
				recommendation := "Boolean(" + sc.GetText(node.Argument.(*ast.UnaryExpression).Argument) + ")"
				variable := astutils.GetVariableByName(sc.GetScope(node), "Boolean")
				booleanExists := variable != nil && len(variable.Identifiers) == 0
				report(node, recommendation, true, booleanExists)
			}
			if !allow["~"] && optBoolean && isBinaryNegatingOfIndexOf(node) {
				comparison := "!== -1"
				if node.Argument.Type() == "ChainExpression" {
					comparison = ">= 0"
				}
				report(node, sc.GetText(node.Argument)+" "+comparison, false, false)
			}
			if !allow["+"] && optNumber && node.Operator == "+" && !isNumericOperand(node.Argument) {
				report(node, "Number("+sc.GetText(node.Argument)+")", true, false)
			}
			if arg, ok := node.Argument.(*ast.UnaryExpression); !allow["- -"] && optNumber && node.Operator == "-" && ok && arg.Operator == "-" &&
				!isNumericOperand(arg.Argument) {
				report(node, "Number("+sc.GetText(arg.Argument)+")", true, false)
			}
		},
		"BinaryExpression:exit": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			if !allow["*"] && optNumber && isMultiplyByOne(node) && !isMultiplyByFractionOfOne(node, sc) {
				if operand := getNonNumericOperand(node); operand != nil {
					report(node, "Number("+sc.GetText(operand)+")", true, false)
				}
			}
			if right, ok := node.Right.(*ast.Literal); !allow["-"] && optNumber && node.Operator == "-" && ok && right.Value == float64(0) &&
				!isNumericOperand(node.Left) {
				report(node, "Number("+sc.GetText(node.Left)+")", true, false)
			}
			if !allow["+"] && optString && isConcatWithEmptyString(node) {
				operand := node.Left
				if isEmptyString(node.Left) {
					operand = node.Right
				}
				report(node, "String("+sc.GetText(operand)+")", true, false)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			if !allow["+"] && optString && node.Operator == "+=" && isEmptyString(node.Right) {
				operand := node.Left
				if isEmptyString(node.Left) {
					operand = node.Right
				}
				code := sc.GetText(operand)
				report(node, code+" = String("+code+")", true, false)
			}
		},
	}
	if disallowTemplateShorthand {
		listeners["TemplateLiteral"] = func(n ast.Node) {
			node := n.(*ast.TemplateLiteral)
			if node.GetParent().Type() == "TaggedTemplateExpression" || len(node.Expressions) != 1 {
				return
			}
			for _, q := range node.Quasis {
				cooked := q.(*ast.TemplateElement).Value.Cooked
				if cooked == nil || *cooked != "" {
					return
				}
			}
			if isStringType(node.Expressions[0]) {
				return
			}
			report(node, "String("+sc.GetText(node.Expressions[0])+")", true, false)
		}
	}
	return listeners
}
