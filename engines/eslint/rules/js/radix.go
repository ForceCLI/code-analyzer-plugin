package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// radix ports radix.
func radix(ctx *linter.RuleContext) linter.Listeners {
	mode, _ := ctx.Option(0).(string)
	sc := ctx.SourceCode
	isValidRadix := func(r ast.Node) bool {
		if lit, ok := r.(*ast.Literal); ok {
			v, isNumber := lit.Value.(float64)
			return isNumber && v >= 2 && v <= 36 && v == float64(int(v))
		}
		return !astutils.IsSpecificID(r, "undefined")
	}
	isDefaultRadix := func(r ast.Node) bool {
		lit, ok := r.(*ast.Literal)
		return ok && lit.Value == float64(10)
	}
	checkArguments := func(node *ast.CallExpression) {
		args := node.Arguments
		switch len(args) {
		case 0:
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "missingParameters"})
		case 1:
			if mode != "always" {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "missingRadix",
				Suggest: []linter.SuggestionDescriptor{{
					MessageID: "addRadixParameter10",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						tokens := sc.GetTokens(node)
						lastToken := tokens[len(tokens)-1]
						secondToLast := tokens[len(tokens)-2]
						text := ", 10"
						if secondToLast.Type == "Punctuator" && secondToLast.Value == "," {
							text = " 10,"
						}
						return linter.Fixes(f.InsertTextBefore(lastToken, text))
					},
				}},
			})
		default:
			if mode == "as-needed" && isDefaultRadix(args[1]) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "redundantRadix"})
			} else if !isValidRadix(args[1]) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalidRadix"})
			}
		}
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			s := sc.GetScope(node)
			if variable := astutils.GetVariableByName(s, "parseInt"); variable != nil && len(variable.Defs) == 0 {
				for _, ref := range variable.References {
					if astutils.IsCallee(ref.Identifier) {
						checkArguments(ref.Identifier.GetParent().(*ast.CallExpression))
					}
				}
			}
			if variable := astutils.GetVariableByName(s, "Number"); variable != nil && len(variable.Defs) == 0 {
				for _, ref := range variable.References {
					parentNode := ref.Identifier.GetParent()
					maybeCallee := parentNode
					if parentNode.GetParent().Type() == "ChainExpression" {
						maybeCallee = parentNode.GetParent()
					}
					member, ok := parentNode.(*ast.MemberExpression)
					if ok && !member.Computed && astutils.IsSpecificID(member.Property, "parseInt") && astutils.IsCallee(maybeCallee) {
						checkArguments(maybeCallee.GetParent().(*ast.CallExpression))
					}
				}
			}
		},
	}
}
