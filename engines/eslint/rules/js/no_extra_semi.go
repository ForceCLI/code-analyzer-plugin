package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noExtraSemi ports no-extra-semi.
func noExtraSemi(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode

	// isFixable reports whether removing nodeOrToken cannot turn a
	// following statement into a directive.
	isFixable := func(nodeOrToken linter.Ranged) bool {
		nextToken := sc.GetTokenAfter(nodeOrToken)
		if nextToken == nil || nextToken.Type != "String" {
			return true
		}
		stringNode := sc.GetNodeByRangeIndex(nextToken.Range[0])
		return !astutils.IsTopLevelExpressionStatement(stringNode.GetParent())
	}
	report := func(nodeOrToken linter.Locatable) {
		d := linter.ReportDescriptor{Node: nodeOrToken, MessageID: "unexpected"}
		if isFixable(nodeOrToken) {
			// The fix keeps the surrounding tokens, so that it does not
			// conflict with semi (https://github.com/eslint/eslint/issues/7928).
			d.Fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(astutils.NewFixTracker(f, sc).RetainSurroundingTokens(nodeOrToken).Remove(nodeOrToken))
			}
		}
		ctx.Report(d)
	}
	checkForPartOfClassBody := func(firstToken *linter.Token) {
		for token := firstToken; token != nil && token.Type == "Punctuator" && !astutils.IsClosingBraceToken(token); token = sc.GetTokenAfter(token) {
			if astutils.IsSemicolonToken(token) {
				report(token)
			}
		}
	}

	return linter.Listeners{
		"EmptyStatement": func(n ast.Node) {
			switch n.GetParent().(type) {
			case *ast.ForStatement, *ast.ForInStatement, *ast.ForOfStatement, *ast.WhileStatement, *ast.DoWhileStatement, *ast.IfStatement, *ast.LabeledStatement, *ast.WithStatement:
				return
			}
			report(n)
		},
		"ClassBody": func(n ast.Node) {
			checkForPartOfClassBody(sc.GetFirstToken(n, linter.Skip(1)))
		},
		"MethodDefinition, PropertyDefinition, StaticBlock": func(n ast.Node) {
			checkForPartOfClassBody(sc.GetTokenAfter(n))
		},
	}
}
