package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// literalTypeOf returns typeof of a literal's value.
func literalTypeOf(lit *ast.Literal) string {
	switch {
	case lit.Bigint != "":
		return "bigint"
	case lit.Regex != nil:
		return "object"
	}
	return jsvalue.TypeOf(lit.Value)
}

// eqeqeq ports eqeqeq.
func eqeqeq(ctx *linter.RuleContext) linter.Listeners {
	config, _ := ctx.Option(0).(string)
	if config == "" {
		config = "always"
	}
	nullOption := "ignore"
	if config == "always" {
		nullOption = optionString(ctx.ObjectOption(1), "null", "always")
	}
	enforceRuleForNull := nullOption == "always"
	enforceInverseRuleForNull := nullOption == "never"
	sc := ctx.SourceCode
	isTypeOf := func(node ast.Node) bool {
		u, ok := node.(*ast.UnaryExpression)
		return ok && u.Operator == "typeof"
	}
	isTypeOfBinary := func(node *ast.BinaryExpression) bool { return isTypeOf(node.Left) || isTypeOf(node.Right) }
	areLiteralsAndSameType := func(node *ast.BinaryExpression) bool {
		l, okL := node.Left.(*ast.Literal)
		r, okR := node.Right.(*ast.Literal)
		return okL && okR && literalTypeOf(l) == literalTypeOf(r)
	}
	isNullCheck := func(node *ast.BinaryExpression) bool {
		return astutils.IsNullLiteral(node.Right) || astutils.IsNullLiteral(node.Left)
	}
	report := func(node *ast.BinaryExpression, expectedOperator string) {
		operatorToken := sc.GetFirstTokenBetween(node.Left, node.Right, linter.Filter(func(t *linter.Token) bool { return t.Value == node.Operator }))
		data := map[string]any{"expectedOperator": expectedOperator, "actualOperator": node.Operator}
		fix := func(f *linter.RuleFixer) []linter.Fix {
			return linter.Fixes(f.ReplaceText(operatorToken, expectedOperator))
		}
		d := linter.ReportDescriptor{Node: node, Loc: linter.LocOf(operatorToken.Loc), MessageID: "unexpected", Data: data}
		if isTypeOfBinary(node) || areLiteralsAndSameType(node) {
			d.Fix = fix
		} else {
			d.Suggest = []linter.SuggestionDescriptor{{MessageID: "replaceOperator", Data: data, Fix: fix}}
		}
		ctx.Report(d)
	}
	return linter.Listeners{
		"BinaryExpression": func(n ast.Node) {
			node := n.(*ast.BinaryExpression)
			isNull := isNullCheck(node)
			if node.Operator != "==" && node.Operator != "!=" {
				if enforceInverseRuleForNull && isNull {
					report(node, node.Operator[:len(node.Operator)-1])
				}
				return
			}
			if config == "smart" && (isTypeOfBinary(node) || areLiteralsAndSameType(node) || isNull) {
				return
			}
			if !enforceRuleForNull && isNull {
				return
			}
			report(node, node.Operator+"=")
		},
	}
}
