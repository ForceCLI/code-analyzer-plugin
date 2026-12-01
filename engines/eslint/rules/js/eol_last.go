package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var eolLastFinalEOLs = regexp.MustCompile(`(?:\r?\n)+$`)

// eolLast ports eol-last.
func eolLast(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program": func(node ast.Node) {
			src := sc.Text
			lastLine := sc.Lines[len(sc.Lines)-1]
			endsWithNewline := strings.HasSuffix(src, "\n")
			if src == "" {
				return
			}
			mode, _ := ctx.Option(0).(string)
			if mode == "" {
				mode = "always"
			}
			appendCRLF := false
			if mode == "unix" {
				mode = "always"
			}
			if mode == "windows" {
				mode = "always"
				appendCRLF = true
			}
			if mode == "always" && !endsWithNewline {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocAt(ast.Position{Line: len(sc.Lines), Column: jsvalue.UTF16Len(lastLine)}),
					MessageID: "missing",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						text := "\n"
						if appendCRLF {
							text = "\r\n"
						}
						return linter.Fixes(f.InsertTextAfterRange(ast.Range{0, sc.Length()}, text))
					},
				})
			} else if mode == "never" && endsWithNewline {
				secondLastLine := sc.Lines[len(sc.Lines)-2]
				end := ast.Position{Line: len(sc.Lines), Column: 0}
				ctx.Report(linter.ReportDescriptor{
					Node: node,
					Loc: &linter.ReportLoc{
						Start: ast.Position{Line: len(sc.Lines) - 1, Column: jsvalue.UTF16Len(secondLastLine)},
						End:   &end,
					},
					MessageID: "unexpected",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						m := eolLastFinalEOLs.FindStringIndex(src)
						return linter.Fixes(f.ReplaceTextRange(ast.Range{utf16Index(src, m[0]), sc.Length()}, ""))
					},
				})
			}
		},
	}
}
