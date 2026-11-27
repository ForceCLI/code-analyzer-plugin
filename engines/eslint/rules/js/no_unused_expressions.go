package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUnusedExpressions ports no-unused-expressions.
func noUnusedExpressions(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	flag := func(key string) bool { b, _ := options[key].(bool); return b }
	allowShortCircuit := flag("allowShortCircuit")
	allowTernary := flag("allowTernary")
	allowTaggedTemplates := flag("allowTaggedTemplates")
	enforceForJSX := flag("enforceForJSX")
	ignoreDirectives := flag("ignoreDirectives")
	looksLikeDirective := func(node ast.Node) bool {
		s, ok := node.(*ast.ExpressionStatement)
		if !ok {
			return false
		}
		lit, ok := s.Expression.(*ast.Literal)
		if !ok {
			return false
		}
		_, isString := lit.Value.(string)
		return isString
	}
	isDirective := func(node ast.Node) bool {
		if !astutils.IsTopLevelExpressionStatement(node) {
			return false
		}
		var body []ast.Node
		switch p := node.GetParent().(type) {
		case *ast.Program:
			body = p.Body
		case *ast.BlockStatement:
			body = p.Body
		default:
			v, _ := p.Prop("body")
			body, _ = v.([]ast.Node)
		}
		for _, s := range body {
			if !looksLikeDirective(s) {
				return false
			}
			if s == node {
				return true
			}
		}
		return false
	}
	var isDisallowed func(node ast.Node) bool
	isDisallowed = func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.ArrayExpression, *ast.ArrowFunctionExpression, *ast.BinaryExpression, *ast.ClassExpression, *ast.FunctionExpression,
			*ast.Identifier, *ast.Literal, *ast.MemberExpression, *ast.MetaProperty, *ast.ObjectExpression, *ast.SequenceExpression,
			*ast.TemplateLiteral, *ast.ThisExpression:
			return true
		case *ast.ChainExpression:
			return isDisallowed(n.Expression)
		case *ast.ConditionalExpression:
			if allowTernary {
				return isDisallowed(n.Consequent) || isDisallowed(n.Alternate)
			}
			return true
		case *ast.JSXElement, *ast.JSXFragment:
			return enforceForJSX
		case *ast.LogicalExpression:
			if allowShortCircuit {
				return isDisallowed(n.Right)
			}
			return true
		case *ast.TaggedTemplateExpression:
			return !allowTaggedTemplates
		case *ast.UnaryExpression:
			return n.Operator != "void" && n.Operator != "delete"
		}
		switch node.Type() {
		case "TSAsExpression", "TSTypeAssertion", "TSNonNullExpression", "TSInstantiationExpression":
			return isDisallowed(nodeProp(node, "expression"))
		}
		return false
	}
	return linter.Listeners{
		"ExpressionStatement": func(n ast.Node) {
			node := n.(*ast.ExpressionStatement)
			if isDisallowed(node.Expression) && !astutils.IsDirective(node) && !(ignoreDirectives && isDirective(node)) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unusedExpression"})
			}
		},
	}
}
