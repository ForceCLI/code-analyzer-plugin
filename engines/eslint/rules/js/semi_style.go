package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// semiStyleIsLastChild reports whether a statement is the last statement
// of its block, or is followed by the else or while keyword of its parent.
func semiStyleIsLastChild(node ast.Node) bool {
	var nodeList []ast.Node
	switch parent := node.GetParent().(type) {
	case *ast.IfStatement:
		if parent.Consequent == node && parent.Alternate != nil {
			return true
		}
		return false
	case *ast.DoWhileStatement:
		return true
	case *ast.BlockStatement:
		nodeList = parent.Body
	case *ast.StaticBlock:
		nodeList = parent.Body
	case *ast.Program:
		nodeList = parent.Body
	case *ast.ClassBody:
		nodeList = parent.Body
	case *ast.SwitchCase:
		nodeList = parent.Consequent
	default:
		return false
	}
	return len(nodeList) > 0 && nodeList[len(nodeList)-1] == node
}

// semiStyle ports semi-style.
func semiStyle(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option, _ := ctx.Option(0).(string)
	if option == "" {
		option = "last"
	}

	check := func(semiToken *linter.Token, expected string) {
		prevToken := sc.GetTokenBefore(semiToken)
		nextToken := sc.GetTokenAfter(semiToken)
		prevIsSameLine := prevToken == nil || astutils.IsTokenOnSameLine(prevToken, semiToken)
		nextIsSameLine := nextToken == nil || astutils.IsTokenOnSameLine(semiToken, nextToken)
		if (expected == "last" && prevIsSameLine) || (expected == "first" && nextIsSameLine) {
			return
		}
		pos := "the beginning of the next line"
		if expected == "last" {
			pos = "the end of the previous line"
		}
		ctx.Report(linter.ReportDescriptor{
			Loc:       linter.LocOf(semiToken.Loc),
			MessageID: "expectedSemiColon",
			Data:      map[string]any{"pos": pos},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if prevToken != nil && nextToken != nil && sc.CommentsExistBetween(prevToken, nextToken) {
					return nil
				}
				start, end := semiToken.Range[0], semiToken.Range[1]
				if prevToken != nil {
					start = prevToken.Range[1]
				}
				if nextToken != nil {
					end = nextToken.Range[0]
				}
				text := "\n;"
				if expected == "last" {
					text = ";\n"
				}
				return linter.Fixes(f.ReplaceTextRange(ast.Range{start, end}, text))
			},
		})
	}

	checkStatement := func(node ast.Node) {
		if option == "first" && semiStyleIsLastChild(node) {
			return
		}
		if lastToken := sc.GetLastToken(node); astutils.IsSemicolonToken(lastToken) {
			check(lastToken, option)
		}
	}

	listeners := linter.Listeners{
		"ForStatement": func(n ast.Node) {
			node := n.(*ast.ForStatement)
			var firstSemi, secondSemi *linter.Token
			if node.Init != nil {
				firstSemi = sc.GetTokenAfter(node.Init, linter.Filter(astutils.IsSemicolonToken))
			}
			if node.Test != nil {
				secondSemi = sc.GetTokenAfter(node.Test, linter.Filter(astutils.IsSemicolonToken))
			}
			if firstSemi != nil {
				check(firstSemi, "last")
			}
			if secondSemi != nil {
				check(secondSemi, "last")
			}
		},
	}
	for _, t := range []string{"BreakStatement", "ContinueStatement", "DebuggerStatement", "DoWhileStatement", "ExportAllDeclaration", "ExportDefaultDeclaration", "ExportNamedDeclaration", "ExpressionStatement", "ImportDeclaration", "ReturnStatement", "ThrowStatement", "VariableDeclaration", "PropertyDefinition"} {
		listeners[t] = checkStatement
	}
	return listeners
}
