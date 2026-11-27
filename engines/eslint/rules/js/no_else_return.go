package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var unsafeStatementStart = regexp.MustCompile("^[(\\[/+`-]")

// noElseReturn ports no-else-return.
func noElseReturn(ctx *linter.RuleContext) linter.Listeners {
	allowElseIf := jsTruthy(optionProperty(ctx.ObjectOption(0), "allowElseIf"))
	sc := ctx.SourceCode
	contains := func(names []string, name string) bool {
		for _, n := range names {
			if n == name {
				return true
			}
		}
		return false
	}
	// isSafeToDeclare reports whether names can be declared in scope
	// without changing what other references resolve to.
	isSafeToDeclare := func(names []string, s *scope.Scope) bool {
		if len(names) == 0 {
			return true
		}
		functionScope := s.VariableScope
		for _, v := range s.Variables {
			if len(v.Defs) > 0 && contains(names, v.Name) {
				return false
			}
		}
		if s != functionScope && s.Upper.Type == scope.TypeCatch {
			for _, v := range s.Upper.Variables {
				if contains(names, v.Name) {
					return false
				}
			}
		}
		for _, v := range s.Variables {
			if len(v.Defs) == 0 && len(v.References) > 0 && contains(names, v.Name) {
				return false
			}
		}
		for _, ref := range s.Through {
			if contains(names, ref.Name()) {
				return false
			}
		}
		if s != functionScope {
			r := s.Block.GetRange()
			for _, v := range functionScope.Variables {
				if !contains(names, v.Name) {
					continue
				}
				for _, d := range v.Defs {
					dr := d.Node.GetRange()
					if r[0] <= dr[0] && dr[1] <= r[1] {
						return false
					}
				}
			}
		}
		return true
	}
	isSafeFromNameCollisions := func(node ast.Node, s *scope.Scope) bool {
		if node.Type() == "FunctionDeclaration" {
			return false
		}
		if node.Type() != "BlockStatement" {
			return true
		}
		var elseBlockScope *scope.Scope
		for _, child := range s.ChildScopes {
			if child.Block == node {
				elseBlockScope = child
				break
			}
		}
		if elseBlockScope == nil {
			return true
		}
		var names []string
		for _, v := range elseBlockScope.Variables {
			names = append(names, v.Name)
		}
		return isSafeToDeclare(names, s)
	}
	displayReport := func(elseNode ast.Node) {
		currentScope := sc.GetScope(elseNode.GetParent())
		ctx.Report(linter.ReportDescriptor{
			Node:      elseNode,
			MessageID: "unexpected",
			Fix: func(f *linter.RuleFixer) []linter.Fix {
				if !isSafeFromNameCollisions(elseNode, currentScope) {
					return nil
				}
				startToken := sc.GetFirstToken(elseNode)
				elseToken := sc.GetTokenBefore(startToken)
				lastIfToken := sc.GetTokenBefore(elseToken)
				isBrace := startToken.Type == "Punctuator" && startToken.Value == "{"
				firstTokenOfElseBlock := startToken
				if isBrace {
					firstTokenOfElseBlock = sc.GetTokenAfter(startToken)
				}
				// Without the else, the code of the else block could
				// continue the last statement of the if block.
				ifBlockMaybeUnsafe := elseNode.GetParent().(*ast.IfStatement).Consequent.Type() != "BlockStatement" && lastIfToken.Value != ";"
				if ifBlockMaybeUnsafe && unsafeStatementStart.MatchString(firstTokenOfElseBlock.Value) {
					return nil
				}
				endToken := sc.GetLastToken(elseNode)
				lastTokenOfElseBlock := sc.GetTokenBefore(endToken)
				if lastTokenOfElseBlock.Value != ";" {
					nextToken := sc.GetTokenAfter(endToken)
					nextTokenUnsafe := nextToken != nil && unsafeStatementStart.MatchString(nextToken.Value)
					nextTokenOnSameLine := nextToken != nil && nextToken.Loc.Start.Line == lastTokenOfElseBlock.Loc.Start.Line
					if nextTokenUnsafe || (nextTokenOnSameLine && nextToken.Value != "}") {
						return nil
					}
				}
				r := elseNode.GetRange()
				fixedSource := sc.Slice(r[0], r[1])
				if isBrace {
					fixedSource = sc.Slice(r[0]+1, r[1]-1)
				}
				// The enclosing function is retained so that other fixes
				// cannot change the returns in the same pass.
				return linter.Fixes(astutils.NewFixTracker(f, sc).RetainEnclosingFunction(elseNode).ReplaceTextRange(ast.Range{elseToken.Range[0], r[1]}, fixedSource))
			},
		})
	}
	naiveHasReturn := func(node ast.Node) bool {
		if b, ok := node.(*ast.BlockStatement); ok {
			return len(b.Body) > 0 && b.Body[len(b.Body)-1].Type() == "ReturnStatement"
		}
		return node.Type() == "ReturnStatement"
	}
	checkForReturnOrIf := func(node ast.Node) bool {
		if node.Type() == "ReturnStatement" {
			return true
		}
		i, ok := node.(*ast.IfStatement)
		return ok && i.Alternate != nil && i.Consequent != nil && naiveHasReturn(i.Alternate) && naiveHasReturn(i.Consequent)
	}
	alwaysReturns := func(node ast.Node) bool {
		if b, ok := node.(*ast.BlockStatement); ok {
			for _, s := range b.Body {
				if checkForReturnOrIf(s) {
					return true
				}
			}
			return false
		}
		return checkForReturnOrIf(node)
	}
	checkIfWithoutElse := func(n ast.Node) {
		// An if that is not in a statement list cannot be followed by the
		// statements of its else.
		if !astutils.StatementListParents[n.GetParent().Type()] {
			return
		}
		var consequents []ast.Node
		var alternate ast.Node
		for current := n; current.Type() == "IfStatement"; current = current.(*ast.IfStatement).Alternate {
			i := current.(*ast.IfStatement)
			if i.Alternate == nil {
				return
			}
			consequents = append(consequents, i.Consequent)
			alternate = i.Alternate
		}
		for _, c := range consequents {
			if !alwaysReturns(c) {
				return
			}
		}
		displayReport(alternate)
	}
	checkIfWithElse := func(n ast.Node) {
		if !astutils.StatementListParents[n.GetParent().Type()] {
			return
		}
		node := n.(*ast.IfStatement)
		if node.Alternate != nil && alwaysReturns(node.Consequent) {
			displayReport(node.Alternate)
		}
	}
	if allowElseIf {
		return linter.Listeners{"IfStatement:exit": checkIfWithoutElse}
	}
	return linter.Listeners{"IfStatement:exit": checkIfWithElse}
}
