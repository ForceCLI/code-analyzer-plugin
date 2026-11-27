package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils/regexpp"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noEmptyCharacterClass ports no-empty-character-class.
func noEmptyCharacterClass(ctx *linter.RuleContext) linter.Listeners {
	parser := regexpp.NewParser(regexpp.Options{})
	return linter.Listeners{
		"Literal[regex]": func(n ast.Node) {
			node := n.(*ast.Literal)
			pattern, flags := node.Regex.Pattern, node.Regex.Flags
			if !strings.Contains(pattern, "[]") {
				return
			}
			regExpAST, err := parser.ParsePattern(pattern, &regexpp.PatternFlags{Unicode: strings.Contains(flags, "u"), UnicodeSets: strings.Contains(flags, "v")})
			if err != nil {
				// Regular expressions that regexpp cannot parse are ignored.
				return
			}
			regexpp.Visit(regExpAST, regexpp.Handlers{
				OnCharacterClassEnter: func(class *regexpp.Node) {
					if !class.Negate && len(class.Elements) == 0 {
						ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpected"})
					}
				},
			})
		},
	}
}
