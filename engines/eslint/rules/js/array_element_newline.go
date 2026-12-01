package js

import (
	"math"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// arrayElementNewlineNormalize normalizes a basic option of
// array-element-newline: "always" (the default), "never", "consistent" or
// an object with multiline and minItems.
func arrayElementNewlineNormalize(option any) arrayBracketNewlineOptions {
	inf := math.Inf(1)
	if !arrayBracketNewlineTruthy(option) {
		option = "always"
	}
	switch v := option.(type) {
	case string:
		switch v {
		case "always":
			return arrayBracketNewlineOptions{minItems: 0}
		case "consistent":
			return arrayBracketNewlineOptions{consistent: true, minItems: inf}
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

// arrayElementNewline ports array-element-newline.
func arrayElementNewline(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var expressionOptions, patternOptions *arrayBracketNewlineOptions
	option := ctx.Option(0)
	if m, ok := option.(map[string]any); ok && (arrayBracketNewlineTruthy(m["ArrayExpression"]) || arrayBracketNewlineTruthy(m["ArrayPattern"])) {
		if arrayBracketNewlineTruthy(m["ArrayExpression"]) {
			o := arrayElementNewlineNormalize(m["ArrayExpression"])
			expressionOptions = &o
		}
		if arrayBracketNewlineTruthy(m["ArrayPattern"]) {
			o := arrayElementNewlineNormalize(m["ArrayPattern"])
			patternOptions = &o
		}
	} else {
		o := arrayElementNewlineNormalize(option)
		expressionOptions, patternOptions = &o, &o
	}

	reportNoLineBreak := func(token *linter.Token) {
		tokenBefore := sc.GetTokenBefore(token, linter.IncludeComments())
		end := token.Loc.Start
		ctx.Report(linter.ReportDescriptor{
			Loc:       &linter.ReportLoc{Start: tokenBefore.Loc.End, End: &end},
			MessageID: "unexpectedLineBreak",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if astutils.IsCommentToken(tokenBefore) {
					return nil
				}
				if !astutils.IsTokenOnSameLine(tokenBefore, token) {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBefore.Range[1], token.Range[0]}, " "))
				}
				// The token before is a comma on the line of the element,
				// after a line break: remove the line break before the
				// comma.
				twoTokensBefore := sc.GetTokenBefore(tokenBefore, linter.IncludeComments())
				if astutils.IsCommentToken(twoTokensBefore) {
					return nil
				}
				return linter.Fixes(f.ReplaceTextRange(ast.Range{twoTokensBefore.Range[1], tokenBefore.Range[0]}, ""))
			},
		})
	}
	reportRequiredLineBreak := func(token *linter.Token) {
		tokenBefore := sc.GetTokenBefore(token, linter.IncludeComments())
		end := token.Loc.Start
		ctx.Report(linter.ReportDescriptor{
			Loc:       &linter.ReportLoc{Start: tokenBefore.Loc.End, End: &end},
			MessageID: "missingLineBreak",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBefore.Range[1], token.Range[0]}, "\n"))
			},
		})
	}

	// tokensAround returns the last token of the element before element i
	// and the first token of element i, on either side of the comma
	// between them.
	tokensAround := func(elements []ast.Node, i int) (*linter.Token, *linter.Token) {
		commaToken := sc.GetFirstTokenBetween(elements[i-1], elements[i], linter.Filter(astutils.IsCommaToken))
		return sc.GetTokenBefore(commaToken), sc.GetTokenAfter(commaToken)
	}

	check := func(elements []ast.Node, options *arrayBracketNewlineOptions) {
		if options == nil {
			return
		}
		elementBreak := false
		if options.multiline {
			for _, element := range elements {
				if element != nil && element.GetLoc().Start.Line != element.GetLoc().End.Line {
					elementBreak = true
					break
				}
			}
		}
		linebreaksCount := 0
		for i := range elements {
			if i == 0 || elements[i] == nil || elements[i-1] == nil {
				continue
			}
			last, first := tokensAround(elements, i)
			if !astutils.IsTokenOnSameLine(last, first) {
				linebreaksCount++
			}
		}
		needsLinebreaks := float64(len(elements)) >= options.minItems ||
			(options.multiline && elementBreak) ||
			(options.consistent && linebreaksCount > 0 && linebreaksCount < len(elements))
		for i := range elements {
			if i == 0 || elements[i] == nil || elements[i-1] == nil {
				continue
			}
			last, first := tokensAround(elements, i)
			if needsLinebreaks {
				if astutils.IsTokenOnSameLine(last, first) {
					reportRequiredLineBreak(first)
				}
			} else if !astutils.IsTokenOnSameLine(last, first) {
				reportNoLineBreak(first)
			}
		}
	}

	return linter.Listeners{
		"ArrayPattern":    func(n ast.Node) { check(n.(*ast.ArrayPattern).Elements, patternOptions) },
		"ArrayExpression": func(n ast.Node) { check(n.(*ast.ArrayExpression).Elements, expressionOptions) },
	}
}
