package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// varsOnTop ports vars-on-top.
func varsOnTop(ctx *linter.RuleContext) linter.Listeners {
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
	looksLikeImport := func(node ast.Node) bool {
		switch node.Type() {
		case "ImportDeclaration", "ImportSpecifier", "ImportDefaultSpecifier", "ImportNamespaceSpecifier":
			return true
		}
		return false
	}
	isVariableDeclaration := func(node ast.Node) bool {
		if node.Type() == "VariableDeclaration" {
			return true
		}
		e, ok := node.(*ast.ExportNamedDeclaration)
		return ok && e.Declaration != nil && e.Declaration.Type() == "VariableDeclaration"
	}
	isVarOnTop := func(node ast.Node, statements []ast.Node) bool {
		i := 0
		if node.GetParent().Type() != "StaticBlock" {
			for ; i < len(statements); i++ {
				if !looksLikeDirective(statements[i]) && !looksLikeImport(statements[i]) {
					break
				}
			}
		}
		for ; i < len(statements); i++ {
			if !isVariableDeclaration(statements[i]) {
				return false
			}
			if statements[i] == node {
				return true
			}
		}
		return false
	}
	report := func(node ast.Node) { ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "top"}) }
	body := func(node ast.Node) []ast.Node {
		switch n := node.(type) {
		case *ast.Program:
			return n.Body
		case *ast.BlockStatement:
			return n.Body
		case *ast.StaticBlock:
			return n.Body
		}
		return nil
	}
	return linter.Listeners{
		"VariableDeclaration[kind='var']": func(node ast.Node) {
			parent := node.GetParent()
			switch parent.Type() {
			case "ExportNamedDeclaration":
				if !isVarOnTop(parent, body(parent.GetParent())) {
					report(parent)
				}
			case "Program":
				if !isVarOnTop(node, body(parent)) {
					report(node)
				}
			default:
				if parent.Type() == "BlockStatement" && strings.Contains(parent.GetParent().Type(), "Function") && isVarOnTop(node, body(parent)) {
					return
				}
				if parent.Type() == "StaticBlock" && isVarOnTop(node, body(parent)) {
					return
				}
				report(node)
			}
		},
	}
}
