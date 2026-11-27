package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// splitByLogicalOperator returns the operands of a chain of one logical
// operator.
func splitByLogicalOperator(operator string, node ast.Node) []ast.Node {
	if l, ok := node.(*ast.LogicalExpression); ok && l.Operator == operator {
		return append(splitByLogicalOperator(operator, l.Left), splitByLogicalOperator(operator, l.Right)...)
	}
	return []ast.Node{node}
}

// noDupeElseIf ports no-dupe-else-if.
func noDupeElseIf(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var equal func(a, b ast.Node) bool
	equal = func(a, b ast.Node) bool {
		if a.Type() != b.Type() {
			return false
		}
		if la, ok := a.(*ast.LogicalExpression); ok && (la.Operator == "||" || la.Operator == "&&") && la.Operator == b.(*ast.LogicalExpression).Operator {
			lb := b.(*ast.LogicalExpression)
			return (equal(la.Left, lb.Left) && equal(la.Right, lb.Right)) || (equal(la.Left, lb.Right) && equal(la.Right, lb.Left))
		}
		return astutils.EqualTokens(a, b, sc)
	}
	// isSubset reports whether every element of a has an equal element in b.
	isSubset := func(a, b []ast.Node) bool {
		for _, x := range a {
			found := false
			for _, y := range b {
				if equal(x, y) {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	splitOrThenAnd := func(node ast.Node) [][]ast.Node {
		var result [][]ast.Node
		for _, operand := range splitByLogicalOperator("||", node) {
			result = append(result, splitByLogicalOperator("&&", operand))
		}
		return result
	}
	return linter.Listeners{
		"IfStatement": func(n ast.Node) {
			node := n.(*ast.IfStatement)
			test := node.Test
			conditionsToCheck := []ast.Node{test}
			if l, ok := test.(*ast.LogicalExpression); ok && l.Operator == "&&" {
				conditionsToCheck = append([]ast.Node{test}, splitByLogicalOperator("&&", test)...)
			}
			var listToCheck [][][]ast.Node
			for _, c := range conditionsToCheck {
				listToCheck = append(listToCheck, splitOrThenAnd(c))
			}
			var current ast.Node = node
			for {
				parent, ok := current.GetParent().(*ast.IfStatement)
				if !ok || parent.Alternate != current {
					break
				}
				current = parent
				currentOrOperands := splitOrThenAnd(parent.Test)
				for i, orOperands := range listToCheck {
					var kept [][]ast.Node
					for _, orOperand := range orOperands {
						covered := false
						for _, currentOrOperand := range currentOrOperands {
							if isSubset(currentOrOperand, orOperand) {
								covered = true
								break
							}
						}
						if !covered {
							kept = append(kept, orOperand)
						}
					}
					listToCheck[i] = kept
				}
				for _, orOperands := range listToCheck {
					if len(orOperands) == 0 {
						ctx.Report(linter.ReportDescriptor{Node: test, MessageID: "unexpected"})
						return
					}
				}
			}
		},
	}
}
