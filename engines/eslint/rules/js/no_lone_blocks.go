package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noLoneBlocks ports no-lone-blocks.
func noLoneBlocks(ctx *linter.RuleContext) linter.Listeners {
	var loneBlocks []ast.Node
	sc := ctx.SourceCode
	report := func(node ast.Node) {
		messageID := "redundantBlock"
		if t := node.GetParent().Type(); t == "BlockStatement" || t == "StaticBlock" {
			messageID = "redundantNestedBlock"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
	}
	isLoneBlock := func(node ast.Node) bool {
		switch parent := node.GetParent().(type) {
		case *ast.BlockStatement, *ast.StaticBlock, *ast.Program:
			return true
		case *ast.SwitchCase:
			return !(len(parent.Consequent) == 1 && parent.Consequent[0] == node)
		}
		return false
	}
	if ctx.LanguageOptions == nil || ctx.LanguageOptions.EcmaVersion < 2015 {
		return linter.Listeners{
			"BlockStatement": func(node ast.Node) {
				if isLoneBlock(node) {
					report(node)
				}
			},
		}
	}
	// A block with a block-scoped declaration is not lone.
	markLoneBlock := func(node ast.Node) {
		if len(loneBlocks) > 0 && loneBlocks[len(loneBlocks)-1] == node.GetParent() {
			loneBlocks = loneBlocks[:len(loneBlocks)-1]
		}
	}
	bodyLength := func(node ast.Node) int {
		switch n := node.(type) {
		case *ast.BlockStatement:
			return len(n.Body)
		case *ast.StaticBlock:
			return len(n.Body)
		}
		return -1
	}
	return linter.Listeners{
		"BlockStatement": func(node ast.Node) {
			if isLoneBlock(node) {
				loneBlocks = append(loneBlocks, node)
			}
		},
		"BlockStatement:exit": func(node ast.Node) {
			if len(loneBlocks) > 0 && loneBlocks[len(loneBlocks)-1] == node {
				loneBlocks = loneBlocks[:len(loneBlocks)-1]
				report(node)
			} else if bodyLength(node.GetParent()) == 1 {
				report(node)
			}
		},
		"VariableDeclaration": func(node ast.Node) {
			if node.(*ast.VariableDeclaration).Kind != "var" {
				markLoneBlock(node)
			}
		},
		"FunctionDeclaration": func(node ast.Node) {
			if sc.GetScope(node).IsStrict {
				markLoneBlock(node)
			}
		},
		"ClassDeclaration": markLoneBlock,
	}
}
