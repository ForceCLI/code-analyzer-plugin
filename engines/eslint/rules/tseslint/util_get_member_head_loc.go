package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// getMemberHeadLoc returns the location of a class member's modifiers and
// key, without its decorators.
func getMemberHeadLoc(sc *linter.SourceCode, node ast.Node) ast.SourceLocation {
	var start ast.Position
	decorators := tsutil.Decorators(node)
	if len(decorators) == 0 {
		start = node.GetLoc().Start
	} else {
		start = sc.GetTokenAfter(decorators[len(decorators)-1]).Loc.Start
	}
	key := tsutil.MemberKey(node)
	var end ast.Position
	if !tsutil.IsComputed(node) {
		end = key.GetLoc().End
	} else {
		end = sc.GetTokenAfter(key, linter.Filter(func(t *linter.Token) bool { return t.Value == "]" })).Loc.End
	}
	return ast.SourceLocation{Start: start, End: end}
}

// getParameterPropertyHeadLoc returns the location of a parameter
// property's modifiers and name, without its decorators.
func getParameterPropertyHeadLoc(sc *linter.SourceCode, node *ast.TSParameterProperty, nodeName string) ast.SourceLocation {
	var start ast.Position
	if len(node.Decorators) == 0 {
		start = node.Loc.Start
	} else {
		start = sc.GetTokenAfter(node.Decorators[len(node.Decorators)-1]).Loc.Start
	}
	end := sc.GetLocFromIndex(node.Parameter.GetRange()[0] + jsvalue.UTF16Len(nodeName))
	return ast.SourceLocation{Start: start, End: end}
}

// rangeToLoc converts a range to a location.
func rangeToLoc(sc *linter.SourceCode, r ast.Range) ast.SourceLocation {
	return ast.SourceLocation{Start: sc.GetLocFromIndex(r[0]), End: sc.GetLocFromIndex(r[1])}
}
