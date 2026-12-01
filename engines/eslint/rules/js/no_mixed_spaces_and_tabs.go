package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noMixedSpacesAndTabsMatch returns the length of the match of upstream's
// regular expression at the start of line, or -1. Without smart tabs the
// expression is /^(?=( +|\t+))\1(?:\t| )/u: a run of spaces followed by a
// tab, or a run of tabs followed by a space. With smart tabs it is
// /^(?=(\t*))\1(?=( +))\2\t/u: tabs, then spaces, then a tab.
func noMixedSpacesAndTabsMatch(line string, smartTabs bool) int {
	count := func(from int, c byte) int {
		n := from
		for n < len(line) && line[n] == c {
			n++
		}
		return n
	}
	if smartTabs {
		tabs := count(0, '\t')
		spaces := count(tabs, ' ')
		if spaces > tabs && spaces < len(line) && line[spaces] == '\t' {
			return spaces + 1
		}
		return -1
	}
	if line == "" {
		return -1
	}
	first, other := byte(' '), byte('\t')
	if line[0] == '\t' {
		first, other = '\t', ' '
	} else if line[0] != ' ' {
		return -1
	}
	n := count(0, first)
	if n < len(line) && line[n] == other {
		return n + 1
	}
	return -1
}

// noMixedSpacesAndTabs ports no-mixed-spaces-and-tabs.
func noMixedSpacesAndTabs(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	smartTabs := false
	switch ctx.Option(0) {
	case true, "smart-tabs":
		smartTabs = true
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			ignoredCommentLines := map[int]bool{}
			for _, comment := range sc.GetAllComments() {
				for i := comment.Loc.Start.Line + 1; i <= comment.Loc.End.Line; i++ {
					ignoredCommentLines[i] = true
				}
			}
			for i, line := range sc.Lines {
				length := noMixedSpacesAndTabsMatch(line, smartTabs)
				if length < 0 {
					continue
				}
				lineNumber := i + 1
				start := ast.Position{Line: lineNumber, Column: length - 2}
				end := ast.Position{Line: lineNumber, Column: length}
				if ignoredCommentLines[lineNumber] {
					continue
				}
				containing := sc.GetNodeByRangeIndex(sc.GetIndexFromLoc(start))
				if containing != nil && (containing.Type() == "Literal" || containing.Type() == "TemplateElement") {
					continue
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       &linter.ReportLoc{Start: start, End: &end},
					MessageID: "mixedSpacesAndTabs",
				})
			}
		},
	}
}
