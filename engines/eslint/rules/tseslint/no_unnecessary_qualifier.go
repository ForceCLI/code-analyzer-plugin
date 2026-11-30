package tseslint

import (
	"slices"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unnecessary-qualifier", noUnnecessaryQualifier) }

// noUnnecessaryQualifier ports no-unnecessary-qualifier.
func noUnnecessaryQualifier(ctx *linter.RuleContext) linter.Listeners {
	var namespacesInScope []*tsapi.Node
	var currentFailedNamespaceExpression ast.Node
	services := tu.GetParserServices(ctx)
	sc := ctx.SourceCode

	var symbolIsNamespaceInScope func(symbol *tsapi.Symbol) bool
	symbolIsNamespaceInScope = func(symbol *tsapi.Symbol) bool {
		for _, decl := range symbol.Declarations {
			if slices.Contains(namespacesInScope, decl) {
				return true
			}
		}
		if symbol.Flags&tsapi.SymbolFlagsAlias == 0 {
			return false
		}
		alias := services.Checker().GetAliasedSymbol(symbol)
		return alias != nil && symbolIsNamespaceInScope(alias)
	}
	qualifierIsUnnecessary := func(qualifier, name ast.Node) bool {
		namespaceSymbol := services.GetSymbolAtLocation(qualifier)
		if namespaceSymbol == nil || !symbolIsNamespaceInScope(namespaceSymbol) {
			return false
		}
		accessedSymbol := services.GetSymbolAtLocation(name)
		if accessedSymbol == nil {
			return false
		}
		checker := services.Checker()
		text := sc.GetText(name)
		for _, s := range checker.GetSymbolsInScope(services.ESTreeNodeToTSNode(qualifier), accessedSymbol.Flags) {
			if s.Name == text {
				return accessedSymbol == checker.GetExportSymbolOfSymbol(s)
			}
		}
		return false
	}
	visitNamespaceAccess := func(node, qualifier, name ast.Node) {
		if currentFailedNamespaceExpression != nil || !qualifierIsUnnecessary(qualifier, name) {
			return
		}
		currentFailedNamespaceExpression = node
		ctx.Report(linter.ReportDescriptor{
			Node:      qualifier,
			MessageID: "unnecessaryQualifier",
			Data:      map[string]any{"name": sc.GetText(name)},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.RemoveRange(ast.Range{qualifier.GetRange()[0], name.GetRange()[0]}))
			},
		})
	}
	enterDeclaration := func(n ast.Node) {
		namespacesInScope = append(namespacesInScope, services.ESTreeNodeToTSNode(n))
	}
	exitDeclaration := func(ast.Node) {
		if len(namespacesInScope) > 0 {
			namespacesInScope = namespacesInScope[:len(namespacesInScope)-1]
		}
	}
	resetCurrentNamespaceExpression := func(n ast.Node) {
		if n == currentFailedNamespaceExpression {
			currentFailedNamespaceExpression = nil
		}
	}
	var isEntityNameExpression func(n ast.Node) bool
	isEntityNameExpression = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.Identifier:
			return true
		case *ast.MemberExpression:
			return !n.Computed && isEntityNameExpression(n.Object)
		}
		return false
	}
	return linter.Listeners{
		`ExportNamedDeclaration[declaration.type="TSEnumDeclaration"]`:        enterDeclaration,
		`ExportNamedDeclaration[declaration.type="TSEnumDeclaration"]:exit`:   exitDeclaration,
		`ExportNamedDeclaration[declaration.type="TSModuleDeclaration"]`:      enterDeclaration,
		`ExportNamedDeclaration[declaration.type="TSModuleDeclaration"]:exit`: exitDeclaration,
		"MemberExpression:exit": resetCurrentNamespaceExpression,
		"MemberExpression[computed=false]": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			if isEntityNameExpression(node.Object) {
				visitNamespaceAccess(node, node.Object, node.Property)
			}
		},
		"TSEnumDeclaration":        enterDeclaration,
		"TSEnumDeclaration:exit":   exitDeclaration,
		"TSModuleDeclaration:exit": exitDeclaration,
		"TSModuleDeclaration > TSModuleBlock": func(n ast.Node) {
			enterDeclaration(n.GetParent())
		},
		"TSQualifiedName": func(n ast.Node) {
			node := n.(*ast.TSQualifiedName)
			visitNamespaceAccess(node, node.Left, node.Right)
		},
		"TSQualifiedName:exit": resetCurrentNamespaceExpression,
	}
}
