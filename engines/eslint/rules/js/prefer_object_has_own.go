package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// hasLeftHandObject reports whether the object of a member access is {},
// Object or Object.prototype.
func hasLeftHandObject(node *ast.MemberExpression) bool {
	if o, ok := node.Object.(*ast.ObjectExpression); ok && len(o.Properties) == 0 {
		return true
	}
	objectNodeToCheck := node.Object
	if m, ok := node.Object.(*ast.MemberExpression); ok {
		if name, ok := astutils.GetStaticPropertyName(m); ok && name == "prototype" {
			objectNodeToCheck = m.Object
		}
	}
	return astutils.IsSpecificID(objectNodeToCheck, "Object")
}

// preferObjectHasOwn ports prefer-object-has-own.
func preferObjectHasOwn(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			object, ok := callee.Object.(*ast.MemberExpression)
			if !ok {
				return
			}
			calleePropertyName, ok1 := astutils.GetStaticPropertyName(callee)
			objectPropertyName, ok2 := astutils.GetStaticPropertyName(object)
			variable := astutils.GetVariableByName(sc.GetScope(node), "Object")
			if !ok1 || !ok2 || calleePropertyName != "call" || objectPropertyName != "hasOwnProperty" || !hasLeftHandObject(object) ||
				variable == nil || variable.Scope.Type != scope.TypeGlobal {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "useHasOwn",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					if len(sc.GetCommentsInside(callee)) > 0 {
						return nil
					}
					tokenBefore := sc.GetTokenBefore(callee, linter.IncludeComments())
					first, _ := astutils.FirstTokenOf("Object.hasOwn")
					if tokenBefore != nil && tokenBefore.Range[1] == callee.GetRange()[0] &&
						!astutils.CanTokensBeAdjacent(astutils.TokenOf(tokenBefore), first) {
						return linter.Fixes(f.ReplaceText(callee, " Object.hasOwn"))
					}
					return linter.Fixes(f.ReplaceText(callee, "Object.hasOwn"))
				},
			})
		},
	}
}
