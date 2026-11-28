package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unused-expressions", noUnusedExpressions) }

// noUnusedExpressions ports no-unused-expressions, which runs the core
// rule's ExpressionStatement listener on the statements it does not allow
// itself, with the expression inside a TypeScript type assertion, non-null
// assertion or instantiation expression.
func noUnusedExpressions(ctx *linter.RuleContext) linter.Listeners {
	rules := js.Rules["no-unused-expressions"](ctx)
	base := rules["ExpressionStatement"].(func(ast.Node))
	options := ctx.ObjectOption(0)
	allowShortCircuit := truthy(options["allowShortCircuit"])
	allowTernary := truthy(options["allowTernary"])
	var isValidExpression func(node ast.Node) bool
	isValidExpression = func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.LogicalExpression:
			if allowShortCircuit {
				return isValidExpression(n.Right)
			}
		case *ast.ConditionalExpression:
			if allowTernary {
				return isValidExpression(n.Alternate) && isValidExpression(n.Consequent)
			}
		case *ast.ChainExpression:
			return n.Expression.Type() == "CallExpression"
		case *ast.ImportExpression:
			return true
		}
		return false
	}
	return linter.Listeners{
		"ExpressionStatement": func(n ast.Node) {
			node := n.(*ast.ExpressionStatement)
			if (node.Directive != nil && *node.Directive != "") || isValidExpression(node.Expression) {
				return
			}
			switch node.Expression.Type() {
			case "TSInstantiationExpression", "TSAsExpression", "TSNonNullExpression", "TSTypeAssertion":
				inner, _ := node.Expression.Prop("expression")
				copied := *node
				copied.Expression = inner.(ast.Node)
				base(&copied)
				return
			}
			base(node)
		},
	}
}
