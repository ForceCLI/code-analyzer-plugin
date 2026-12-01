package importplugin

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// importNoEmptyNamedBlocks ports rules/no-empty-named-blocks.js.
func importNoEmptyNamedBlocks(ctx *linter.RuleContext) linter.Listeners {
	var importsWithoutNamed []*ast.ImportDeclaration
	// emptyBlockRange ports getEmptyBlockRange: the range of the braces at
	// index, with the comma or type keyword before them.
	emptyBlockRange := func(tokens []*linter.Token, index int) ast.Range {
		start := tokens[index].Range[0]
		end := tokens[index+1].Range[1]
		if index > 0 {
			switch tokens[index-1].Value {
			case ",", "type", "typeof":
				start = tokens[index-1].Range[0]
			}
		}
		return ast.Range{start, end}
	}
	return linter.Listeners{
		"ImportDeclaration": func(n ast.Node) {
			node := n.(*ast.ImportDeclaration)
			for _, s := range node.Specifiers {
				if s.Type() == "ImportSpecifier" {
					return
				}
			}
			importsWithoutNamed = append(importsWithoutNamed, node)
		},
		"Program:exit": func(ast.Node) {
			programTokens := ctx.SourceCode.Tokens()
			for _, node := range importsWithoutNamed {
				r := node.GetRange()
				var tokens []*linter.Token
				first := -1
				for i, t := range programTokens {
					if t.Range[0] >= r[0] && t.Range[1] <= r[1] {
						if first < 0 {
							first = i
						}
						tokens = append(tokens, t)
					}
				}
				for i, token := range tokens {
					idx := first + i
					if idx+1 >= len(programTokens) || token.Value != "{" || programTokens[idx+1].Value != "}" {
						continue
					}
					hasOtherIdentifiers := false
					for _, t := range tokens {
						if t.Type == "Identifier" && t.Value != "from" && t.Value != "type" && t.Value != "typeof" {
							hasOtherIdentifiers = true
							break
						}
					}
					if hasOtherIdentifiers {
						blockRange := emptyBlockRange(programTokens, idx)
						ctx.Report(linter.ReportDescriptor{Node: node, Message: "Unexpected empty named import block", Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(fixer.RemoveRange(blockRange))
						}})
						continue
					}
					ctx.Report(linter.ReportDescriptor{Node: node, Message: "Unexpected empty named import block", Suggest: []linter.SuggestionDescriptor{
						{Desc: "Remove unused import", Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(fixer.Remove(node))
						}},
						{Desc: "Remove empty import block", Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							// Upstream takes the first "import" and "from"
							// tokens of the whole file, which belong to
							// another declaration when this one is not the
							// first; the port takes this declaration's.
							var fromToken, importToken *linter.Token
							for _, t := range tokens {
								if fromToken == nil && t.Value == "from" {
									fromToken = t
								}
								if importToken == nil && t.Value == "import" {
									importToken = t
								}
							}
							afterFrom := ctx.SourceCode.GetTokenAfter(fromToken)
							hasSpaceAfterFrom := ctx.SourceCode.IsSpaceBetween(fromToken, afterFrom)
							hasSpaceAfterImport := ctx.SourceCode.IsSpaceBetween(importToken, afterFrom)
							start := emptyBlockRange(programTokens, idx)[0]
							end := fromToken.Range[1]
							if hasSpaceAfterFrom {
								end++
							}
							text := " "
							if hasSpaceAfterImport {
								text = ""
							}
							return linter.Fixes(fixer.ReplaceTextRange(ast.Range{start, end}, text))
						}},
					}})
				}
			}
		},
	}
}
