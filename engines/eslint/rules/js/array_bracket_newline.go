package js

import (
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// arrayBracketNewlineOptions is the normalized option of
// array-bracket-newline.
type arrayBracketNewlineOptions struct {
	consistent bool
	multiline  bool
	minItems   float64
}

// arrayBracketNewlineNormalize normalizes the option of
// array-bracket-newline: "always", "never", "consistent" or an object
// with multiline and minItems.
func arrayBracketNewlineNormalize(option any) arrayBracketNewlineOptions {
	inf := math.Inf(1)
	switch v := option.(type) {
	case nil:
		return arrayBracketNewlineOptions{multiline: true, minItems: inf}
	case string:
		switch v {
		case "consistent":
			return arrayBracketNewlineOptions{consistent: true, minItems: inf}
		case "always":
			return arrayBracketNewlineOptions{minItems: 0}
		case "":
			return arrayBracketNewlineOptions{multiline: true, minItems: inf}
		}
		return arrayBracketNewlineOptions{minItems: inf}
	case map[string]any:
		if n, ok := v["minItems"].(float64); ok && n == 0 {
			return arrayBracketNewlineOptions{minItems: 0}
		}
		o := arrayBracketNewlineOptions{multiline: arrayBracketNewlineTruthy(v["multiline"]), minItems: inf}
		if n, ok := v["minItems"].(float64); ok && n != 0 && !math.IsNaN(n) {
			o.minItems = n
		}
		return o
	}
	return arrayBracketNewlineOptions{minItems: inf}
}

// arrayBracketNewline ports array-bracket-newline.
func arrayBracketNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := arrayBracketNewlineNormalize(ctx.Option(0))

	check := func(node ast.Node, elementCount int) {
		openBracket := sc.GetFirstToken(node)
		closeBracket := sc.GetLastToken(node)
		firstIncComment := sc.GetTokenAfter(openBracket, linter.IncludeComments())
		lastIncComment := sc.GetTokenBefore(closeBracket, linter.IncludeComments())
		first := sc.GetTokenAfter(openBracket)
		last := sc.GetTokenBefore(closeBracket)

		needsLinebreaks := float64(elementCount) >= options.minItems ||
			(options.multiline && elementCount > 0 && firstIncComment.Loc.Start.Line != lastIncComment.Loc.End.Line) ||
			(elementCount == 0 && firstIncComment.Type == "Block" && firstIncComment.Loc.Start.Line != lastIncComment.Loc.End.Line && firstIncComment == lastIncComment) ||
			(options.consistent && openBracket.Loc.End.Line != first.Loc.Start.Line)

		if needsLinebreaks {
			if astutils.IsTokenOnSameLine(openBracket, first) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocOf(openBracket.Loc),
					MessageID: "missingOpeningLinebreak",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(openBracket, "\n"))
					},
				})
			}
			if astutils.IsTokenOnSameLine(last, closeBracket) {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocOf(closeBracket.Loc),
					MessageID: "missingClosingLinebreak",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextBefore(closeBracket, "\n"))
					},
				})
			}
			return
		}
		if !astutils.IsTokenOnSameLine(openBracket, first) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(openBracket.Loc),
				MessageID: "unexpectedOpeningLinebreak",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					nextToken := sc.GetTokenAfter(openBracket, linter.IncludeComments())
					if astutils.IsCommentToken(nextToken) {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{openBracket.Range[1], nextToken.Range[0]}))
				},
			})
		}
		if !astutils.IsTokenOnSameLine(last, closeBracket) {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(closeBracket.Loc),
				MessageID: "unexpectedClosingLinebreak",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					previousToken := sc.GetTokenBefore(closeBracket, linter.IncludeComments())
					if astutils.IsCommentToken(previousToken) {
						return nil
					}
					return linter.Fixes(f.RemoveRange(ast.Range{previousToken.Range[1], closeBracket.Range[0]}))
				},
			})
		}
	}

	return linter.Listeners{
		"ArrayPattern":    func(n ast.Node) { check(n, len(n.(*ast.ArrayPattern).Elements)) },
		"ArrayExpression": func(n ast.Node) { check(n, len(n.(*ast.ArrayExpression).Elements)) },
	}
}

// arrayBracketNewlineTruthy reports whether an option value is truthy in JavaScript.
func arrayBracketNewlineTruthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	}
	return true
}
