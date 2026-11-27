package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// consistentThis ports consistent-this.
func consistentThis(ctx *linter.RuleContext) linter.Listeners {
	var aliases []string
	isAlias := map[string]bool{}
	for _, o := range ctx.Options {
		if s, ok := o.(string); ok {
			aliases = append(aliases, s)
			isAlias[s] = true
		}
	}
	sc := ctx.SourceCode
	reportBadAssignment := func(node ast.Node, name string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "aliasNotAssignedToThis", Data: map[string]any{"name": name}})
	}
	checkAssignment := func(node ast.Node, name string, value ast.Node) {
		isThis := value.Type() == "ThisExpression"
		if isAlias[name] {
			operator := stringProp(node, "operator")
			if !isThis || (operator != "" && operator != "=") {
				reportBadAssignment(node, name)
			}
		} else if isThis {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedAlias", Data: map[string]any{"name": name}})
		}
	}
	checkWasAssigned := func(alias string, s *scope.Scope) {
		variable := s.Set[alias]
		if variable == nil {
			return
		}
		for _, def := range variable.Defs {
			if d, ok := def.Node.(*ast.VariableDeclarator); ok && d.Init != nil {
				return
			}
		}
		// The alias must be assigned this in the scope that declares it.
		for _, reference := range variable.References {
			write := reference.WriteExpr
			if reference.From == s && write != nil && write.Type() == "ThisExpression" && stringProp(write.GetParent(), "operator") == "=" {
				return
			}
		}
		for _, def := range variable.Defs {
			reportBadAssignment(def.Node, alias)
		}
	}
	ensureWasAssigned := func(node ast.Node) {
		s := sc.GetScope(node)
		var extraScope *scope.Scope
		if p, ok := node.(*ast.Program); ok && p.SourceType == "module" && len(s.ChildScopes) > 0 {
			extraScope = s.ChildScopes[0]
		}
		for _, alias := range aliases {
			checkWasAssigned(alias, s)
			if extraScope != nil {
				checkWasAssigned(alias, extraScope)
			}
		}
	}
	return linter.Listeners{
		"Program:exit":             ensureWasAssigned,
		"FunctionExpression:exit":  ensureWasAssigned,
		"FunctionDeclaration:exit": ensureWasAssigned,
		"VariableDeclarator": func(n ast.Node) {
			node := n.(*ast.VariableDeclarator)
			if node.Init != nil && node.ID.Type() != "ArrayPattern" && node.ID.Type() != "ObjectPattern" {
				checkAssignment(node, identName(node.ID), node.Init)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			if id, ok := node.Left.(*ast.Identifier); ok {
				checkAssignment(node, id.Name, node.Right)
			}
		},
	}
}
