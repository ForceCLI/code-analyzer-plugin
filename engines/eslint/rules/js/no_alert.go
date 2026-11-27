package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var prohibitedAlertName = regexp.MustCompile(`^(?:alert|confirm|prompt)$`)

// isShadowedReference reports whether the reference of node in s resolves
// to a declared variable.
func isShadowedReference(s *scope.Scope, node ast.Node) bool {
	var found *scope.Reference
	count := 0
	for _, ref := range s.References {
		if ref.Identifier.GetRange() == node.GetRange() {
			found = ref
			count++
		}
	}
	return count == 1 && found.Resolved != nil && len(found.Resolved.Defs) > 0
}

// noAlert ports no-alert.
func noAlert(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	isGlobalThisReferenceOrGlobalWindow := func(s *scope.Scope, node ast.Node) bool {
		if s.Type == scope.TypeGlobal && node.Type() == "ThisExpression" {
			return true
		}
		if id, ok := node.(*ast.Identifier); ok &&
			(id.Name == "window" || (id.Name == "globalThis" && astutils.GetVariableByName(s, "globalThis") != nil)) {
			return !isShadowedReference(s, node)
		}
		return false
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			callee := astutils.SkipChainExpression(node.Callee)
			currentScope := sc.GetScope(node)
			switch c := callee.(type) {
			case *ast.Identifier:
				if !isShadowedReference(currentScope, c) && prohibitedAlertName.MatchString(c.Name) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"name": c.Name}})
				}
			case *ast.MemberExpression:
				if !isGlobalThisReferenceOrGlobalWindow(currentScope, c.Object) {
					return
				}
				if name, ok := astutils.GetStaticPropertyName(c); ok && prohibitedAlertName.MatchString(name) {
					ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected", Data: map[string]any{"name": name}})
				}
			}
		},
	}
}
