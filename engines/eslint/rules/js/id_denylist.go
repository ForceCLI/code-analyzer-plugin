package js

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// nameOf returns the name of an Identifier, PrivateIdentifier or
// JSXIdentifier, which is undefined for other nodes.
func nameOf(node ast.Node) jsName {
	switch n := node.(type) {
	case *ast.Identifier:
		return jsName{n.Name, true}
	case *ast.PrivateIdentifier:
		return jsName{n.Name, true}
	case *ast.JSXIdentifier:
		return jsName{n.Name, true}
	}
	return jsName{}
}

// isReferenceToUndeclaredGlobal reports whether node is a reference to a
// global variable that the code does not declare.
func isReferenceToUndeclaredGlobal(globalScope *scope.Scope, node ast.Node) bool {
	variable := globalScope.Set[nameOf(node).name]
	if variable == nil || len(variable.Defs) != 0 {
		return false
	}
	for _, ref := range variable.References {
		if ref.Identifier == node {
			return true
		}
	}
	return false
}

func isAssignmentTarget(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case *ast.AssignmentExpression:
		return parent.Left == node
	case *ast.ArrayPattern, *ast.RestElement:
		return true
	case *ast.Property:
		return parent.Value == node && parent.GetParent().Type() == "ObjectPattern"
	case *ast.AssignmentPattern:
		return parent.Left == node
	}
	return false
}

func isRenamedImport(node ast.Node) bool {
	switch parent := node.GetParent().(type) {
	case *ast.ImportSpecifier:
		return parent.Imported != parent.Local && parent.Imported == node
	case *ast.ExportSpecifier:
		export, _ := parent.GetParent().(*ast.ExportNamedDeclaration)
		return export != nil && export.Source != nil && parent.Local != parent.Exported && parent.Local == node
	}
	return false
}

func isPropertyNameInDestructuring(node ast.Node) bool {
	parent, ok := node.GetParent().(*ast.Property)
	return ok && !parent.Computed && parent.GetParent().Type() == "ObjectPattern" && parent.Key == node
}

// idDenylist ports id-denylist.
func idDenylist(ctx *linter.RuleContext) linter.Listeners {
	denyList := map[string]bool{}
	for _, o := range ctx.Options {
		if s, ok := o.(string); ok {
			denyList[s] = true
		}
	}
	reported := map[string]bool{}
	sc := ctx.SourceCode
	var globalScope *scope.Scope
	shouldCheck := func(node ast.Node) bool {
		if astutils.IsImportAttributeKey(node) {
			return false
		}
		parent := node.GetParent()
		// A property of a member access is checked only when it is
		// assigned.
		if m, ok := parent.(*ast.MemberExpression); ok && m.Property == node && !m.Computed {
			return isAssignmentTarget(parent)
		}
		return parent.Type() != "CallExpression" && parent.Type() != "NewExpression" &&
			!isRenamedImport(node) && !isPropertyNameInDestructuring(node) && !isReferenceToUndeclaredGlobal(globalScope, node)
	}
	check := func(node ast.Node) {
		name := nameOf(node).name
		if !denyList[name] || !shouldCheck(node) {
			return
		}
		// Shorthand properties and similar nodes appear twice in the
		// tree; they are reported once.
		key := fmt.Sprint(node.GetRange())
		if reported[key] {
			return
		}
		reported[key] = true
		messageID := "restricted"
		if node.Type() == "PrivateIdentifier" {
			messageID = "restrictedPrivate"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"name": name}})
	}
	return linter.Listeners{
		"Program":           func(node ast.Node) { globalScope = sc.GetScope(node) },
		"Identifier":        check,
		"PrivateIdentifier": check,
	}
}
