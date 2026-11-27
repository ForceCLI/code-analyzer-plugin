package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var startsExpression = regexp.MustCompile(`^[(\[/+` + "`" + `-]`)

// noLonelyIf ports no-lonely-if.
func noLonelyIf(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	return linter.Listeners{
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			parent, ok := node.GetParent().(*ast.BlockStatement)
			if !ok || len(parent.Body) != 1 || astutils.AreBracesNecessary(parent, sc) {
				return
			}
			grandparent, ok := parent.GetParent().(*ast.IfStatement)
			if !ok || ast.Node(parent) != grandparent.Alternate {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				MessageID: "unexpectedLonelyIf",
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					openingElseCurly := sc.GetFirstToken(parent)
					closingElseCurly := sc.GetLastToken(parent)
					elseKeyword := sc.GetTokenBefore(openingElseCurly)
					tokenAfterElseBlock := sc.GetTokenAfter(closingElseCurly)
					lastIfToken := sc.GetLastToken(node.Consequent)
					r := node.GetRange()
					// Comments inside the else block would be lost.
					if jsvalue.Trim(sc.Slice(openingElseCurly.Range[1], r[0])) != "" ||
						jsvalue.Trim(sc.Slice(r[1], closingElseCurly.Range[0])) != "" {
						return nil
					}
					// Without the braces, the code after the block could
					// continue the last statement of the if.
					if node.Consequent.Type() != "BlockStatement" && lastIfToken.Value != ";" && tokenAfterElseBlock != nil &&
						(node.Consequent.GetLoc().End.Line == tokenAfterElseBlock.Loc.Start.Line ||
							startsExpression.MatchString(tokenAfterElseBlock.Value) ||
							lastIfToken.Value == "++" || lastIfToken.Value == "--") {
						return nil
					}
					prefix := ""
					if elseKeyword.Range[1] == openingElseCurly.Range[0] {
						prefix = " "
					}
					return linter.Fixes(f.ReplaceTextRange(ast.Range{openingElseCurly.Range[0], closingElseCurly.Range[1]}, prefix+sc.GetText(node)))
				},
			})
		},
	}
}
