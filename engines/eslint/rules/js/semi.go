package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// semi ports semi.
func semi(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	options := ctx.ObjectOption(1)
	never := ctx.Option(0) == "never"
	exceptOneLine := optionBool(options, "omitLastInOneLineBlock", false)
	exceptOneLineClassBody := optionBool(options, "omitLastInOneLineClassBody", false)
	beforeStatementContinuationChars := optionString(options, "beforeStatementContinuationChars", "any")

	report := func(node ast.Node, missing bool) {
		lastToken := sc.GetLastToken(node)
		d := linter.ReportDescriptor{Node: node}
		if !missing {
			d.MessageID = "missingSemi"
			d.Loc = &linter.ReportLoc{Start: lastToken.Loc.End}
			if next, ok := astutils.GetNextLocation(sc, lastToken.Loc.End); ok {
				d.Loc.End = &next
			}
			d.Fix = func(f *linter.RuleFixer) []linter.Fix {
				return linter.Fixes(f.InsertTextAfter(lastToken, ";"))
			}
		} else {
			d.MessageID = "extraSemi"
			d.Loc = linter.LocOf(lastToken.Loc)
			d.Fix = func(f *linter.RuleFixer) []linter.Fix {
				// The replacement range includes the surrounding tokens so
				// that it does not combine with fixes of no-extra-semi.
				return linter.Fixes(astutils.NewFixTracker(f, sc).RetainSurroundingTokens(lastToken).Remove(lastToken))
			}
		}
		ctx.Report(d)
	}

	isRedundantSemi := func(semiToken *linter.Token) bool {
		nextToken := sc.GetTokenAfter(semiToken)
		return nextToken == nil || astutils.IsClosingBraceToken(nextToken) || astutils.IsSemicolonToken(nextToken)
	}

	isEndOfArrowBlock := func(lastToken *linter.Token) bool {
		if !astutils.IsClosingBraceToken(lastToken) {
			return false
		}
		node := sc.GetNodeByRangeIndex(lastToken.Range[0])
		if _, ok := node.(*ast.BlockStatement); !ok {
			return false
		}
		_, ok := node.GetParent().(*ast.ArrowFunctionExpression)
		return ok
	}

	maybeClassFieldAsiHazard := func(n ast.Node) bool {
		node, ok := n.(*ast.PropertyDefinition)
		if !ok {
			return false
		}
		if id, ok := node.Key.(*ast.Identifier); ok && !node.Computed && (id.Name == "get" || id.Name == "set" || id.Name == "static") {
			isStaticStatic := node.Static && id.Name == "static"
			if !isStaticStatic && node.Value == nil {
				return true
			}
		}
		followingToken := sc.GetTokenAfter(node)
		switch followingToken.Value {
		case "*", "in", "instanceof":
			return true
		}
		return false
	}

	isOnSameLineWithNextToken := func(node ast.Node) bool {
		prevToken := sc.GetLastToken(node, linter.Skip(1))
		nextToken := sc.GetTokenAfter(node)
		return nextToken != nil && astutils.IsTokenOnSameLine(prevToken, nextToken)
	}

	maybeAsiHazardAfter := func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.DoWhileStatement, *ast.BreakStatement, *ast.ContinueStatement, *ast.DebuggerStatement, *ast.ImportDeclaration, *ast.ExportAllDeclaration:
			return false
		case *ast.ReturnStatement:
			return n.Argument != nil
		case *ast.ExportNamedDeclaration:
			return n.Declaration != nil
		}
		return !isEndOfArrowBlock(sc.GetLastToken(node, linter.Skip(1)))
	}

	maybeAsiHazardBefore := func(token *linter.Token) bool {
		return token != nil && token.Value != "" && strings.ContainsAny(token.Value[:1], "-[(/+`") && token.Value != "++" && token.Value != "--"
	}

	canRemoveSemicolon := func(node ast.Node) bool {
		if isRedundantSemi(sc.GetLastToken(node)) {
			return true
		}
		if maybeClassFieldAsiHazard(node) {
			return false
		}
		if isOnSameLineWithNextToken(node) {
			return false
		}
		if _, isField := node.(*ast.PropertyDefinition); !isField && beforeStatementContinuationChars == "never" && !maybeAsiHazardAfter(node) {
			return true
		}
		return !maybeAsiHazardBefore(sc.GetTokenAfter(node))
	}

	isLastInOneLinerBlock := func(node ast.Node) bool {
		nextToken := sc.GetTokenAfter(node)
		if nextToken == nil || nextToken.Value != "}" {
			return false
		}
		switch parent := node.GetParent().(type) {
		case *ast.BlockStatement:
			return parent.Loc.Start.Line == parent.Loc.End.Line
		case *ast.StaticBlock:
			openingBrace := sc.GetFirstToken(parent, linter.Skip(1))
			return openingBrace.Loc.Start.Line == parent.Loc.End.Line
		}
		return false
	}

	isLastInOneLinerClassBody := func(node ast.Node) bool {
		nextToken := sc.GetTokenAfter(node)
		if nextToken == nil || nextToken.Value != "}" {
			return false
		}
		if parent, ok := node.GetParent().(*ast.ClassBody); ok {
			return parent.Loc.Start.Line == parent.Loc.End.Line
		}
		return false
	}

	checkForSemicolon := func(node ast.Node) {
		isSemi := astutils.IsSemicolonToken(sc.GetLastToken(node))
		_, isField := node.(*ast.PropertyDefinition)
		if never {
			if isSemi && canRemoveSemicolon(node) {
				report(node, true)
			} else if !isSemi && beforeStatementContinuationChars == "always" && !isField && maybeAsiHazardBefore(sc.GetTokenAfter(node)) {
				report(node, false)
			}
			return
		}
		oneLinerBlockOrClassBody := (exceptOneLine && isLastInOneLinerBlock(node)) || (exceptOneLineClassBody && isLastInOneLinerClassBody(node))
		if isSemi && oneLinerBlockOrClassBody {
			report(node, true)
		} else if !isSemi && !oneLinerBlockOrClassBody {
			report(node, false)
		}
	}

	listeners := linter.Listeners{
		"VariableDeclaration": func(node ast.Node) {
			switch parent := node.GetParent().(type) {
			case *ast.ForStatement:
				if parent.Init == node {
					return
				}
			case *ast.ForInStatement:
				if parent.Left == node {
					return
				}
			case *ast.ForOfStatement:
				if parent.Left == node {
					return
				}
			}
			checkForSemicolon(node)
		},
		"ExportNamedDeclaration": func(node ast.Node) {
			if node.(*ast.ExportNamedDeclaration).Declaration == nil {
				checkForSemicolon(node)
			}
		},
		"ExportDefaultDeclaration": func(node ast.Node) {
			switch node.(*ast.ExportDefaultDeclaration).Declaration.Type() {
			case "ClassDeclaration", "FunctionDeclaration":
				return
			}
			checkForSemicolon(node)
		},
	}
	for _, t := range []string{"ExpressionStatement", "ReturnStatement", "ThrowStatement", "DoWhileStatement", "DebuggerStatement", "BreakStatement", "ContinueStatement", "ImportDeclaration", "ExportAllDeclaration", "PropertyDefinition"} {
		listeners[t] = checkForSemicolon
	}
	return listeners
}
