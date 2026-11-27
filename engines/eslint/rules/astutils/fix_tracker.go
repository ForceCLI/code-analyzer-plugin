package astutils

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// FixTracker ports ESLint 9.39.5's lib/rules/utils/fix-tracker.js: it
// widens a fix to a retained range, so that no other fix applies to that
// range in the same pass.
type FixTracker struct {
	fixer         *linter.RuleFixer
	sc            *linter.SourceCode
	retainedRange *ast.Range
}

// NewFixTracker returns a FixTracker for a fixer and a source code.
func NewFixTracker(fixer *linter.RuleFixer, sc *linter.SourceCode) *FixTracker {
	return &FixTracker{fixer: fixer, sc: sc}
}

// RetainRange marks a range as retained.
func (t *FixTracker) RetainRange(r ast.Range) *FixTracker {
	t.retainedRange = &r
	return t
}

// RetainEnclosingFunction retains the function that contains node, or the
// whole program.
func (t *FixTracker) RetainEnclosingFunction(node ast.Node) *FixTracker {
	if fn := GetUpperFunction(node); fn != nil {
		return t.RetainRange(fn.GetRange())
	}
	return t.RetainRange(t.sc.AST.GetRange())
}

// RetainSurroundingTokens retains the range from the token before
// nodeOrToken to the token after it.
func (t *FixTracker) RetainSurroundingTokens(nodeOrToken linter.Ranged) *FixTracker {
	start, end := nodeOrToken.GetRange()[0], nodeOrToken.GetRange()[1]
	if before := t.sc.GetTokenBefore(nodeOrToken); before != nil {
		start = before.Range[0]
	}
	if after := t.sc.GetTokenAfter(nodeOrToken); after != nil {
		end = after.Range[1]
	}
	return t.RetainRange(ast.Range{start, end})
}

// ReplaceTextRange replaces the text of a range, widened to the retained
// range.
func (t *FixTracker) ReplaceTextRange(r ast.Range, text string) linter.Fix {
	actual := r
	if t.retainedRange != nil {
		actual = ast.Range{min(t.retainedRange[0], r[0]), max(t.retainedRange[1], r[1])}
	}
	return t.fixer.ReplaceTextRange(actual, t.sc.Slice(actual[0], r[0])+text+t.sc.Slice(r[1], actual[1]))
}

// Remove removes a node or token.
func (t *FixTracker) Remove(nodeOrToken linter.Ranged) linter.Fix {
	return t.ReplaceTextRange(nodeOrToken.GetRange(), "")
}
