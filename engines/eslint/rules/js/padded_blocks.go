package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// paddedBlocks ports padded-blocks.
func paddedBlocks(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	// options holds only the keys that the configuration sets.
	options := map[string]bool{}
	switch typeOptions := ctx.Option(0).(type) {
	case nil:
		options["blocks"], options["switches"], options["classes"] = true, true, true
	case string:
		shouldHavePadding := typeOptions == "always"
		options["blocks"], options["switches"], options["classes"] = shouldHavePadding, shouldHavePadding, shouldHavePadding
	case map[string]any:
		for _, key := range []string{"blocks", "switches", "classes"} {
			if v, ok := typeOptions[key]; ok {
				options[key] = v == "always"
			}
		}
	}
	allowSingleLineBlocks := false
	if v, ok := ctx.ObjectOption(1)["allowSingleLineBlocks"]; ok {
		allowSingleLineBlocks = v == true
	}

	getOpenBrace := func(node ast.Node) *linter.Token {
		switch node := node.(type) {
		case *ast.SwitchStatement:
			return sc.GetTokenBefore(node.Cases[0])
		case *ast.StaticBlock:
			// The first token is the static keyword.
			return sc.GetFirstToken(node, linter.Skip(1))
		}
		return sc.GetFirstToken(node)
	}
	isComment := func(t *linter.Token) bool { return t.Type == "Line" || t.Type == "Block" }
	isPaddingBetweenTokens := func(first, second *linter.Token) bool {
		return second.Loc.Start.Line-first.Loc.End.Line >= 2
	}
	// getFirstBlockToken returns the first token or comment after a token
	// that is not a comment on the line of the token before it.
	getFirstBlockToken := func(token *linter.Token) *linter.Token {
		first := token
		for {
			prev := first
			first = sc.GetTokenAfter(first, linter.IncludeComments())
			if !isComment(first) || first.Loc.Start.Line != prev.Loc.End.Line {
				return first
			}
		}
	}
	getLastBlockToken := func(token *linter.Token) *linter.Token {
		last := token
		for {
			next := last
			last = sc.GetTokenBefore(last, linter.IncludeComments())
			if !isComment(last) || last.Loc.End.Line != next.Loc.Start.Line {
				return last
			}
		}
	}
	requirePaddingFor := func(node ast.Node) bool {
		switch node.(type) {
		case *ast.SwitchStatement:
			return options["switches"]
		case *ast.ClassBody:
			return options["classes"]
		}
		return options["blocks"]
	}
	between := func(start, end ast.Position) *linter.ReportLoc {
		return &linter.ReportLoc{Start: start, End: &end}
	}

	checkPadding := func(node ast.Node) {
		openBrace := getOpenBrace(node)
		firstBlockToken := getFirstBlockToken(openBrace)
		tokenBeforeFirst := sc.GetTokenBefore(firstBlockToken, linter.IncludeComments())
		closeBrace := sc.GetLastToken(node)
		lastBlockToken := getLastBlockToken(closeBrace)
		tokenAfterLast := sc.GetTokenAfter(lastBlockToken, linter.IncludeComments())
		blockHasTopPadding := isPaddingBetweenTokens(tokenBeforeFirst, firstBlockToken)
		blockHasBottomPadding := isPaddingBetweenTokens(lastBlockToken, tokenAfterLast)

		if allowSingleLineBlocks && astutils.IsTokenOnSameLine(tokenBeforeFirst, tokenAfterLast) {
			return
		}
		if requirePaddingFor(node) {
			if !blockHasTopPadding {
				ctx.Report(linter.ReportDescriptor{
					Node: node,
					Loc:  between(tokenBeforeFirst.Loc.Start, firstBlockToken.Loc.Start),
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextAfter(tokenBeforeFirst, "\n"))
					},
					MessageID: "alwaysPadBlock",
				})
			}
			if !blockHasBottomPadding {
				ctx.Report(linter.ReportDescriptor{
					Node: node,
					Loc:  between(lastBlockToken.Loc.End, tokenAfterLast.Loc.Start),
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.InsertTextBefore(tokenAfterLast, "\n"))
					},
					MessageID: "alwaysPadBlock",
				})
			}
			return
		}
		if blockHasTopPadding {
			ctx.Report(linter.ReportDescriptor{
				Node: node,
				Loc:  between(tokenBeforeFirst.Loc.Start, firstBlockToken.Loc.Start),
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{tokenBeforeFirst.Range[1], firstBlockToken.Range[0] - firstBlockToken.Loc.Start.Column}, "\n"))
				},
				MessageID: "neverPadBlock",
			})
		}
		if blockHasBottomPadding {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       between(lastBlockToken.Loc.End, tokenAfterLast.Loc.Start),
				MessageID: "neverPadBlock",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceTextRange(ast.Range{lastBlockToken.Range[1], tokenAfterLast.Range[0] - tokenAfterLast.Loc.Start.Column}, "\n"))
				},
			})
		}
	}

	listeners := linter.Listeners{}
	if _, ok := options["switches"]; ok {
		listeners["SwitchStatement"] = func(n ast.Node) {
			if len(n.(*ast.SwitchStatement).Cases) > 0 {
				checkPadding(n)
			}
		}
	}
	if _, ok := options["blocks"]; ok {
		listeners["BlockStatement"] = func(n ast.Node) {
			if len(n.(*ast.BlockStatement).Body) > 0 {
				checkPadding(n)
			}
		}
		listeners["StaticBlock"] = func(n ast.Node) {
			if len(n.(*ast.StaticBlock).Body) > 0 {
				checkPadding(n)
			}
		}
	}
	if _, ok := options["classes"]; ok {
		listeners["ClassBody"] = func(n ast.Node) {
			if len(n.(*ast.ClassBody).Body) > 0 {
				checkPadding(n)
			}
		}
	}
	return listeners
}
