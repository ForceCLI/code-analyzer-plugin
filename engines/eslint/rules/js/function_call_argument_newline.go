package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// functionCallArgumentNewline ports function-call-argument-newline.
func functionCallArgumentNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option, _ := ctx.Option(0).(string)
	if option == "" {
		option = "always"
	}
	// checkArguments reports each argument after the first that a line
	// break separates from the argument before it when unexpected is true,
	// or that no line break separates from it when unexpected is false.
	checkArguments := func(node ast.Node, args []ast.Node, unexpected bool) {
		messageID, text := "missingLineBreak", "\n"
		if unexpected {
			messageID, text = "unexpectedLineBreak", " "
		}
		for i := 1; i < len(args); i++ {
			prevArgToken := sc.GetLastToken(args[i-1])
			currentArgToken := sc.GetFirstToken(args[i])
			onSameLine := prevArgToken.Loc.End.Line == currentArgToken.Loc.Start.Line
			if onSameLine == unexpected {
				continue
			}
			tokenBefore := sc.GetTokenBefore(currentArgToken, linter.IncludeComments())
			end := currentArgToken.Loc.Start
			d := linter.ReportDescriptor{
				Node:      node,
				Loc:       &linter.ReportLoc{Start: tokenBefore.Loc.End, End: &end},
				MessageID: messageID,
			}
			if tokenBefore.Type != "Line" {
				d.Fix = func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBefore.Range[1], currentArgToken.Range[0]}, text))
				}
			}
			ctx.Report(d)
		}
	}
	check := func(node ast.Node, args []ast.Node) {
		if len(args) < 2 {
			return
		}
		switch option {
		case "never":
			checkArguments(node, args, true)
		case "always":
			checkArguments(node, args, false)
		case "consistent":
			first := sc.GetLastToken(args[0])
			second := sc.GetFirstToken(args[1])
			checkArguments(node, args, first.Loc.End.Line == second.Loc.Start.Line)
		}
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) { check(n, n.(*ast.CallExpression).Arguments) },
		"NewExpression":  func(n ast.Node) { check(n, n.(*ast.NewExpression).Arguments) },
	}
}
