package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// arrayBracketSpacing ports array-bracket-spacing.
func arrayBracketSpacing(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	spaced := ctx.Option(0) == "always"
	isOptionSet := func(option string) bool {
		if ctx.Option(1) == nil {
			return false
		}
		b, ok := ctx.ObjectOption(1)[option].(bool)
		return ok && b == !spaced
	}
	singleElementException := isOptionSet("singleValue")
	objectsInArraysException := isOptionSet("objectsInArrays")
	arraysInArraysException := isOptionSet("arraysInArrays")

	report := func(node ast.Node, messageID string, token *linter.Token, loc ast.SourceLocation, fix linter.Fix) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			Loc:       linter.LocOf(loc),
			MessageID: messageID,
			Data:      map[string]any{"tokenValue": token.Value},
			Fix:       func(*linter.RuleFixer) []linter.Fix { return linter.Fixes(fix) },
		})
	}
	var f linter.RuleFixer
	isObjectType := func(node ast.Node) bool {
		switch node.(type) {
		case *ast.ObjectExpression, *ast.ObjectPattern:
			return true
		}
		return false
	}
	isArrayType := func(node ast.Node) bool {
		switch node.(type) {
		case *ast.ArrayExpression, *ast.ArrayPattern:
			return true
		}
		return false
	}

	validateArraySpacing := func(node ast.Node, elements []ast.Node, typeAnnotation ast.Node) {
		if spaced && len(elements) == 0 {
			return
		}
		first := sc.GetFirstToken(node)
		second := sc.GetFirstToken(node, linter.Skip(1))
		var last *linter.Token
		if typeAnnotation != nil {
			last = sc.GetTokenBefore(typeAnnotation)
		} else {
			last = sc.GetLastToken(node)
		}
		penultimate := sc.GetTokenBefore(last)
		var firstElement, lastElement ast.Node
		if len(elements) > 0 {
			firstElement, lastElement = elements[0], elements[len(elements)-1]
		}
		single := singleElementException && len(elements) == 1
		openingMustBeSpaced := spaced
		if (objectsInArraysException && isObjectType(firstElement)) || (arraysInArraysException && isArrayType(firstElement)) || single {
			openingMustBeSpaced = !spaced
		}
		closingMustBeSpaced := spaced
		if (objectsInArraysException && isObjectType(lastElement)) || (arraysInArraysException && isArrayType(lastElement)) || single {
			closingMustBeSpaced = !spaced
		}

		if astutils.IsTokenOnSameLine(first, second) {
			if openingMustBeSpaced && !sc.IsSpaceBetweenTokens(first, second) {
				report(node, "missingSpaceAfter", first, first.Loc, f.InsertTextAfter(first, " "))
			}
			if !openingMustBeSpaced && sc.IsSpaceBetweenTokens(first, second) {
				next := sc.GetTokenAfter(first)
				report(node, "unexpectedSpaceAfter", first, ast.SourceLocation{Start: first.Loc.End, End: next.Loc.Start}, f.RemoveRange(ast.Range{first.Range[1], next.Range[0]}))
			}
		}
		if first != penultimate && astutils.IsTokenOnSameLine(penultimate, last) {
			if closingMustBeSpaced && !sc.IsSpaceBetweenTokens(penultimate, last) {
				report(node, "missingSpaceBefore", last, last.Loc, f.InsertTextBefore(last, " "))
			}
			if !closingMustBeSpaced && sc.IsSpaceBetweenTokens(penultimate, last) {
				previous := sc.GetTokenBefore(last)
				report(node, "unexpectedSpaceBefore", last, ast.SourceLocation{Start: previous.Loc.End, End: last.Loc.Start}, f.RemoveRange(ast.Range{previous.Range[1], last.Range[0]}))
			}
		}
	}

	return linter.Listeners{
		"ArrayPattern": func(n ast.Node) {
			node := n.(*ast.ArrayPattern)
			validateArraySpacing(node, node.Elements, node.TypeAnnotation)
		},
		"ArrayExpression": func(n ast.Node) {
			validateArraySpacing(n, n.(*ast.ArrayExpression).Elements, nil)
		},
	}
}
