package tseslint

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("ban-tslint-comment", banTslintComment) }

// jsWhitespace is the set of characters of JavaScript's \s, for character
// classes of Go regular expressions.
const jsWhitespace = `\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}`

var tslintEnableDisable = regexp.MustCompile(`^[` + jsWhitespace + `]*tslint:(enable|disable)(?:-(line|next-line))?(:|[` + jsWhitespace + `]|$)`)

// banTslintComment ports ban-tslint-comment.
func banTslintComment(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program": func(ast.Node) {
			for _, c := range sc.GetAllComments() {
				if !tslintEnableDisable.MatchString(c.Value) {
					continue
				}
				text := strings.Join([]string{"/*", jsvalue.Trim(c.Value), "*/"}, " ")
				if c.Type == "Line" {
					text = "// " + jsvalue.Trim(c.Value)
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      c,
					MessageID: "commentDetected",
					Data:      map[string]any{"text": text},
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						column := 0
						if c.Loc.Start.Column > 0 {
							column = c.Loc.Start.Column - 1
						}
						start := sc.GetIndexFromLoc(ast.Position{Line: c.Loc.Start.Line, Column: column})
						end := sc.GetIndexFromLoc(ast.Position{Line: c.Loc.End.Line, Column: c.Loc.End.Column})
						return linter.Fixes(f.RemoveRange(ast.Range{start, end + 1}))
					},
				})
			}
		},
	}
}
