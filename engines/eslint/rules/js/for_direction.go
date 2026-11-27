package js

import (
	"math"
	"math/big"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// forDirection ports for-direction.
func forDirection(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	report := func(node *ast.ForStatement) {
		end := sc.GetTokenBefore(node.Body).Loc.End
		ctx.Report(linter.ReportDescriptor{
			Loc:       &linter.ReportLoc{Start: node.GetLoc().Start, End: &end},
			MessageID: "incorrectDirection",
		})
	}
	getRightDirection := func(update *ast.AssignmentExpression, dir int) int {
		staticValue := astutils.GetStaticValue(update.Right, sc.GetScope(update))
		if staticValue == nil {
			return 0
		}
		var n float64
		switch v := staticValue.Value.(type) {
		case *big.Int:
			n = float64(v.Sign())
		case bool:
			if v {
				n = 1
			}
		case float64:
			n = v
		default:
			return 0
		}
		sign := 0
		switch {
		case math.IsNaN(n) || n == 0:
		case n > 0:
			sign = 1
		default:
			sign = -1
		}
		return dir * sign
	}
	getUpdateDirection := func(update *ast.UpdateExpression, counter string) int {
		if astutils.IsSpecificID(update.Argument, counter) {
			switch update.Operator {
			case "++":
				return 1
			case "--":
				return -1
			}
		}
		return 0
	}
	getAssignmentDirection := func(update *ast.AssignmentExpression, counter string) int {
		if astutils.IsSpecificID(update.Left, counter) {
			switch update.Operator {
			case "+=":
				return getRightDirection(update, 1)
			case "-=":
				return getRightDirection(update, -1)
			}
		}
		return 0
	}
	return linter.Listeners{
		"ForStatement": func(n ast.Node) {
			node := n.(*ast.ForStatement)
			test, ok := node.Test.(*ast.BinaryExpression)
			if !ok || node.Update == nil {
				return
			}
			for _, position := range []string{"left", "right"} {
				side := test.Left
				if position == "right" {
					side = test.Right
				}
				id, ok := side.(*ast.Identifier)
				if !ok {
					continue
				}
				counter := id.Name
				var wrongDirection int
				switch test.Operator {
				case "<", "<=":
					wrongDirection = 1
					if position == "left" {
						wrongDirection = -1
					}
				case ">", ">=":
					wrongDirection = -1
					if position == "left" {
						wrongDirection = 1
					}
				default:
					return
				}
				switch update := node.Update.(type) {
				case *ast.UpdateExpression:
					if getUpdateDirection(update, counter) == wrongDirection {
						report(node)
					}
				case *ast.AssignmentExpression:
					if getAssignmentDirection(update, counter) == wrongDirection {
						report(node)
					}
				}
			}
		},
	}
}
