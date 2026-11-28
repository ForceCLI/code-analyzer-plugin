package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-as-const", preferAsConst) }

// preferAsConst ports prefer-as-const.
func preferAsConst(ctx *linter.RuleContext) linter.Listeners {
	compareTypes := func(valueNode, typeNode ast.Node, canFix bool) {
		value, ok := valueNode.(*ast.Literal)
		if !ok {
			return
		}
		literalType, ok := typeNode.(*ast.TSLiteralType)
		if !ok {
			return
		}
		literal, ok := literalType.Literal.(*ast.Literal)
		if !ok || value.Raw != literal.Raw {
			return
		}
		if canFix {
			ctx.Report(linter.ReportDescriptor{
				Node:      typeNode,
				MessageID: "preferConstAssertion",
				Fix:       func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.ReplaceText(typeNode, "const")) },
			})
			return
		}
		ctx.Report(linter.ReportDescriptor{
			Node:      typeNode,
			MessageID: "variableConstAssertion",
			Suggest: []linter.SuggestionDescriptor{{
				MessageID: "variableSuggest",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.Remove(typeNode.GetParent()), f.InsertTextAfter(valueNode, " as const"))
				},
			}},
		})
	}
	typeAnnotationOf := func(n ast.Node) ast.Node {
		if a, ok := n.(*ast.TSTypeAnnotation); ok {
			return a.TypeAnnotation
		}
		return nil
	}
	return linter.Listeners{
		"PropertyDefinition": func(n ast.Node) {
			node := n.(*ast.PropertyDefinition)
			if node.Value != nil && node.TypeAnnotation != nil {
				compareTypes(node.Value, typeAnnotationOf(node.TypeAnnotation), false)
			}
		},
		"TSAsExpression": func(n ast.Node) {
			node := n.(*ast.TSAsExpression)
			compareTypes(node.Expression, node.TypeAnnotation, true)
		},
		"TSTypeAssertion": func(n ast.Node) {
			node := n.(*ast.TSTypeAssertion)
			compareTypes(node.Expression, node.TypeAnnotation, true)
		},
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if node.Init == nil {
				return
			}
			if annotation, _ := node.ID.Prop("typeAnnotation"); annotation != nil {
				if a, ok := annotation.(ast.Node); ok && a != nil {
					compareTypes(node.Init, typeAnnotationOf(a), false)
				}
			}
		},
	}
}
