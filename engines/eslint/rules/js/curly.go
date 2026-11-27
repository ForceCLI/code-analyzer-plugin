package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// curlyCheck is a prepared check of one body: expected is -1 when the
// body is not checked, 0 when it must not have braces, 1 when it must.
type curlyCheck struct {
	node, body ast.Node
	name       string
	condition  bool
	actual     bool
	expected   int
}

// curly ports curly.
func curly(ctx *linter.RuleContext) linter.Listeners {
	mode, _ := ctx.Option(0).(string)
	multiOnly, multiLine, multiOrNest := mode == "multi", mode == "multi-line", mode == "multi-or-nest"
	consistent := ctx.Option(1) == "consistent"
	sc := ctx.SourceCode

	lastExcludingSemicolon := func(node ast.Node) *linter.Token {
		last := sc.GetLastToken(node)
		if astutils.IsSemicolonToken(last) {
			return sc.GetTokenBefore(last)
		}
		return last
	}
	isCollapsedOneLiner := func(node ast.Node) bool {
		return sc.GetTokenBefore(node).Loc.Start.Line == lastExcludingSemicolon(node).Loc.End.Line
	}
	isOneLiner := func(node ast.Node) bool {
		if node.Type() == "EmptyStatement" {
			return true
		}
		return sc.GetFirstToken(node).Loc.Start.Line == lastExcludingSemicolon(node).Loc.End.Line
	}
	needsSemicolon := func(closingBracket *linter.Token) bool {
		tokenBefore := sc.GetTokenBefore(closingBracket)
		tokenAfter := sc.GetTokenAfter(closingBracket)
		lastBlockNode := sc.GetNodeByRangeIndex(tokenBefore.Range[0])
		if astutils.IsSemicolonToken(tokenBefore) || tokenAfter == nil {
			return false
		}
		// A block that is not a function body ends a statement without a
		// semicolon.
		if lastBlockNode.Type() == "BlockStatement" && lastBlockNode.GetParent().Type() != "FunctionExpression" && lastBlockNode.GetParent().Type() != "ArrowFunctionExpression" {
			return false
		}
		if tokenBefore.Loc.End.Line == tokenAfter.Loc.Start.Line {
			return true
		}
		if asiProblemPattern.MatchString(tokenAfter.Value) {
			return true
		}
		return tokenBefore.Type == "Punctuator" && (tokenBefore.Value == "++" || tokenBefore.Value == "--")
	}
	prepareCheck := func(node, body ast.Node, name string, condition bool) *curlyCheck {
		block, hasBlock := body.(*ast.BlockStatement)
		expected := -1
		b := func(v bool) int {
			if v {
				return 1
			}
			return 0
		}
		switch {
		case hasBlock && (len(block.Body) != 1 || astutils.AreBracesNecessary(block, sc)):
			expected = 1
		case multiOnly:
			expected = 0
		case multiLine:
			if !isCollapsedOneLiner(body) {
				expected = 1
			}
		case multiOrNest:
			if hasBlock {
				statement := block.Body[0]
				expected = b(!isOneLiner(statement) || len(sc.GetCommentsBefore(statement)) > 0)
			} else {
				expected = b(!isOneLiner(body))
			}
		default:
			expected = 1
		}
		return &curlyCheck{node: node, body: body, name: name, condition: condition, actual: hasBlock, expected: expected}
	}
	check := func(c *curlyCheck) {
		if c.expected == -1 || (c.expected == 1) == c.actual {
			return
		}
		node, body := c.node, c.body
		if c.expected == 1 {
			messageID := "missingCurlyAfter"
			if c.condition {
				messageID = "missingCurlyAfterCondition"
			}
			ctx.Report(linter.ReportDescriptor{
				Node: node, Loc: linter.LocOf(body.GetLoc()), MessageID: messageID, Data: map[string]any{"name": c.name},
				Fix: func(f *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(f.ReplaceText(body, "{"+sc.GetText(body)+"}"))
				},
			})
			return
		}
		messageID := "unexpectedCurlyAfter"
		if c.condition {
			messageID = "unexpectedCurlyAfterCondition"
		}
		ctx.Report(linter.ReportDescriptor{
			Node: node, Loc: linter.LocOf(body.GetLoc()), MessageID: messageID, Data: map[string]any{"name": c.name},
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				// `do{foo();}while(bar)` would become `dofoo();while(bar)`
				// without a space.
				needsPrecedingSpace := node.Type() == "DoWhileStatement" &&
					sc.GetTokenBefore(body).Range[1] == body.GetRange()[0] &&
					!astutils.CanTokensBeAdjacent(astutils.AdjacentToken{Type: "Keyword", Value: "do"}, astutils.TokenOf(sc.GetFirstToken(body, linter.Skip(1))))
				openingBracket := sc.GetFirstToken(body)
				closingBracket := sc.GetLastToken(body)
				lastTokenInBlock := sc.GetTokenBefore(closingBracket)
				// The fix could change the meaning of the code when the
				// statement after the block would continue the last one.
				if needsSemicolon(closingBracket) {
					return nil
				}
				text := sc.Slice(openingBracket.Range[1], lastTokenInBlock.Range[0]) + sc.GetText(lastTokenInBlock) + sc.Slice(lastTokenInBlock.Range[1], closingBracket.Range[0])
				if needsPrecedingSpace {
					text = " " + text
				}
				return linter.Fixes(f.ReplaceText(body, text))
			},
		})
	}
	prepareIfChecks := func(node *ast.IfStatement) []*curlyCheck {
		var checks []*curlyCheck
		for current := node; current != nil; {
			checks = append(checks, prepareCheck(current, current.Consequent, "if", true))
			if current.Alternate == nil {
				break
			}
			next, isIf := current.Alternate.(*ast.IfStatement)
			if !isIf {
				checks = append(checks, prepareCheck(current, current.Alternate, "else", false))
				break
			}
			current = next
		}
		if consistent {
			// All the bodies of the chain have braces when one of them
			// needs them.
			expected := 0
			for _, c := range checks {
				if (c.expected != -1 && c.expected == 1) || (c.expected == -1 && c.actual) {
					expected = 1
					break
				}
			}
			for _, c := range checks {
				c.expected = expected
			}
		}
		return checks
	}
	return linter.Listeners{
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			if parent, ok := node.GetParent().(*ast.IfStatement); ok && parent.Alternate == ast.Node(node) {
				return
			}
			for _, c := range prepareIfChecks(node) {
				check(c)
			}
		},
		"WhileStatement":   func(n ast.Node) { check(prepareCheck(n, n.(*ast.WhileStatement).Body, "while", true)) },
		"DoWhileStatement": func(n ast.Node) { check(prepareCheck(n, n.(*ast.DoWhileStatement).Body, "do", false)) },
		"ForStatement":     func(n ast.Node) { check(prepareCheck(n, n.(*ast.ForStatement).Body, "for", true)) },
		"ForInStatement":   func(n ast.Node) { check(prepareCheck(n, n.(*ast.ForInStatement).Body, "for-in", false)) },
		"ForOfStatement":   func(n ast.Node) { check(prepareCheck(n, n.(*ast.ForOfStatement).Body, "for-of", false)) },
	}
}
