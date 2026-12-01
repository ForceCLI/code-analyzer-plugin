package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// spaceBeforeBlocks ports space-before-blocks.
func spaceBeforeBlocks(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	alwaysFunctions, alwaysKeywords, alwaysClasses := true, true, true
	neverFunctions, neverKeywords, neverClasses := false, false, false
	switch config := ctx.Option(0).(type) {
	case map[string]any:
		alwaysFunctions = config["functions"] == "always"
		alwaysKeywords = config["keywords"] == "always"
		alwaysClasses = config["classes"] == "always"
		neverFunctions = config["functions"] == "never"
		neverKeywords = config["keywords"] == "never"
		neverClasses = config["classes"] == "never"
	case string:
		if config == "never" {
			alwaysFunctions, alwaysKeywords, alwaysClasses = false, false, false
			neverFunctions, neverKeywords, neverClasses = true, true, true
		}
	}

	// isFunctionBody takes a node or the opening brace token of a switch.
	isFunctionBody := func(node linter.Locatable) bool {
		block, ok := node.(*ast.BlockStatement)
		if !ok {
			return false
		}
		parent := block.GetParent()
		return astutils.IsFunction(parent) && astutils.FunctionBody(parent) == ast.Node(block)
	}
	isConflicted := func(preceding *linter.Token, node linter.Locatable) bool {
		if astutils.IsArrowToken(preceding) || (astutils.IsKeywordToken(preceding) && !isFunctionBody(node)) {
			return true
		}
		if n, ok := node.(ast.Node); ok && astutils.IsColonToken(preceding) {
			if switchCase, ok := n.GetParent().(*ast.SwitchCase); ok && preceding == astutils.GetSwitchCaseColonToken(switchCase, sc) {
				return true
			}
		}
		return false
	}
	checkPrecedingSpace := func(node interface {
		linter.Locatable
		linter.Ranged
	}) {
		preceding := sc.GetTokenBefore(node)
		if preceding == nil || isConflicted(preceding, node) || !astutils.IsTokenOnSameLine(preceding, node) {
			return
		}
		hasSpace := sc.IsSpaceBetweenTokens(preceding, node)
		var requireSpace, requireNoSpace bool
		if isFunctionBody(node) {
			requireSpace, requireNoSpace = alwaysFunctions, neverFunctions
		} else if _, ok := node.(*ast.ClassBody); ok {
			requireSpace, requireNoSpace = alwaysClasses, neverClasses
		} else {
			requireSpace, requireNoSpace = alwaysKeywords, neverKeywords
		}
		if requireSpace && !hasSpace {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "missingSpace",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.InsertTextBefore(node, " "))
				},
			})
		} else if requireNoSpace && hasSpace {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpectedSpace",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.RemoveRange(ast.Range{preceding.Range[1], node.GetRange()[0]}))
				},
			})
		}
	}

	return linter.Listeners{
		"BlockStatement": func(n ast.Node) { checkPrecedingSpace(n) },
		"ClassBody":      func(n ast.Node) { checkPrecedingSpace(n) },
		"SwitchStatement": func(n ast.Node) {
			node := n.(*ast.SwitchStatement)
			var openingBrace *linter.Token
			if len(node.Cases) > 0 {
				openingBrace = sc.GetTokenBefore(node.Cases[0])
			} else {
				openingBrace = sc.GetLastToken(node, linter.Skip(1))
			}
			checkPrecedingSpace(openingBrace)
		},
	}
}
