package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// objectCurlySpacing ports object-curly-spacing.
func objectCurlySpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	spaced := ctx.Option(0) == "always"
	isOptionSet := func(option string) bool {
		if ctx.Option(1) == nil {
			return false
		}
		b, ok := ctx.ObjectOption(1)[option].(bool)
		return ok && b == !spaced
	}
	arraysInObjectsException := isOptionSet("arraysInObjects")
	objectsInObjectsException := isOptionSet("objectsInObjects")

	report := func(node ast.Node, messageID string, token *linter.Token, loc ast.SourceLocation, fix linter.Fix) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			Loc:       linter.LocOf(loc),
			MessageID: messageID,
			Data:      map[string]any{"token": token.Value},
			Fix:       func(*linter.RuleFixer) []linter.Fix { return linter.Fixes(fix) },
		})
	}
	var f linter.RuleFixer
	reportNoBeginningSpace := func(node ast.Node, token *linter.Token) {
		next := sc.GetTokenAfter(token, linter.IncludeComments())
		report(node, "unexpectedSpaceAfter", token, ast.SourceLocation{Start: token.Loc.End, End: next.Loc.Start}, f.RemoveRange(ast.Range{token.Range[1], next.Range[0]}))
	}
	reportNoEndingSpace := func(node ast.Node, token *linter.Token) {
		previous := sc.GetTokenBefore(token, linter.IncludeComments())
		report(node, "unexpectedSpaceBefore", token, ast.SourceLocation{Start: previous.Loc.End, End: token.Loc.Start}, f.RemoveRange(ast.Range{previous.Range[1], token.Range[0]}))
	}

	validateBraceSpacing := func(node ast.Node, first, second, penultimate, last *linter.Token) {
		if astutils.IsTokenOnSameLine(first, second) {
			firstSpaced := sc.IsSpaceBetweenTokens(first, second)
			if spaced && !firstSpaced {
				report(node, "requireSpaceAfter", first, first.Loc, f.InsertTextAfter(first, " "))
			}
			if !spaced && firstSpaced && second.Type != "Line" {
				reportNoBeginningSpace(node, first)
			}
		}
		if astutils.IsTokenOnSameLine(penultimate, last) {
			shouldCheckPenultimate := (arraysInObjectsException && astutils.IsClosingBracketToken(penultimate)) ||
				(objectsInObjectsException && astutils.IsClosingBraceToken(penultimate))
			penultimateType := ""
			if shouldCheckPenultimate {
				penultimateType = sc.GetNodeByRangeIndex(penultimate.Range[0]).Type()
			}
			closingMustBeSpaced := spaced
			if (arraysInObjectsException && penultimateType == "ArrayExpression") ||
				(objectsInObjectsException && (penultimateType == "ObjectExpression" || penultimateType == "ObjectPattern")) {
				closingMustBeSpaced = !spaced
			}
			lastSpaced := sc.IsSpaceBetweenTokens(penultimate, last)
			if closingMustBeSpaced && !lastSpaced {
				report(node, "requireSpaceBefore", last, last.Loc, f.InsertTextBefore(last, " "))
			}
			if !closingMustBeSpaced && lastSpaced {
				reportNoEndingSpace(node, last)
			}
		}
	}

	checkForObject := func(node ast.Node, properties []ast.Node) {
		if len(properties) == 0 {
			return
		}
		first := sc.GetFirstToken(node)
		last := sc.GetTokenAfter(properties[len(properties)-1], linter.Filter(astutils.IsClosingBraceToken))
		second := sc.GetTokenAfter(first, linter.IncludeComments())
		penultimate := sc.GetTokenBefore(last, linter.IncludeComments())
		validateBraceSpacing(node, first, second, penultimate, last)
	}
	checkSpecifiers := func(node ast.Node, firstSpecifier, lastSpecifier ast.Node) {
		first := sc.GetTokenBefore(firstSpecifier)
		last := sc.GetTokenAfter(lastSpecifier, linter.Filter(astutils.Not(astutils.IsCommaToken)))
		second := sc.GetTokenAfter(first, linter.IncludeComments())
		penultimate := sc.GetTokenBefore(last, linter.IncludeComments())
		validateBraceSpacing(node, first, second, penultimate, last)
	}

	return linter.Listeners{
		"ObjectPattern": func(n ast.Node) {
			checkForObject(n, n.(*ast.ObjectPattern).Properties)
		},
		"ObjectExpression": func(n ast.Node) {
			checkForObject(n, n.(*ast.ObjectExpression).Properties)
		},
		"ImportDeclaration": func(n ast.Node) {
			specifiers := n.(*ast.ImportDeclaration).Specifiers
			if len(specifiers) == 0 {
				return
			}
			firstSpecifier, lastSpecifier := specifiers[0], specifiers[len(specifiers)-1]
			if _, ok := lastSpecifier.(*ast.ImportSpecifier); !ok {
				return
			}
			if _, ok := firstSpecifier.(*ast.ImportSpecifier); !ok {
				firstSpecifier = specifiers[1]
			}
			checkSpecifiers(n, firstSpecifier, lastSpecifier)
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			specifiers := n.(*ast.ExportNamedDeclaration).Specifiers
			if len(specifiers) == 0 {
				return
			}
			checkSpecifiers(n, specifiers[0], specifiers[len(specifiers)-1])
		},
	}
}
