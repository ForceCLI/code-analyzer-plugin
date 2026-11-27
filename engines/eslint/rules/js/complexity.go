package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// complexity ports complexity.
func complexity(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	option := ctx.Option(0)
	threshold := maximumOption(option, float64(20))
	modified := false
	if m, ok := option.(map[string]any); ok {
		if v, ok := m["variant"]; ok {
			modified = v == "modified"
		}
	}
	var complexities []int
	increase := func(ast.Node) { complexities[len(complexities)-1]++ }
	return linter.Listeners{
		"onCodePathStart":       func() { complexities = append(complexities, 1) },
		"CatchClause":           increase,
		"ConditionalExpression": increase,
		"LogicalExpression":     increase,
		"ForStatement":          increase,
		"ForInStatement":        increase,
		"ForOfStatement":        increase,
		"IfStatement":           increase,
		"WhileStatement":        increase,
		"DoWhileStatement":      increase,
		"AssignmentPattern":     increase,
		"SwitchCase[test]": func(n ast.Node) {
			if !modified {
				increase(n)
			}
		},
		"SwitchStatement": func(n ast.Node) {
			if modified {
				increase(n)
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			if astutils.IsLogicalAssignmentOperator(n.(*ast.AssignmentExpression).Operator) {
				increase(n)
			}
		},
		"MemberExpression": func(n ast.Node) {
			if n.(*ast.MemberExpression).Optional {
				increase(n)
			}
		},
		"CallExpression": func(n ast.Node) {
			if n.(*ast.CallExpression).Optional {
				increase(n)
			}
		},
		"onCodePathEnd": func(cp *codepath.CodePath, node ast.Node) {
			c := complexities[len(complexities)-1]
			complexities = complexities[:len(complexities)-1]
			// The complexity of the program and of other code paths is not
			// checked.
			if cp.Origin != codepath.OriginFunction && cp.Origin != codepath.OriginClassFieldInitializer && cp.Origin != codepath.OriginClassStaticBlock {
				return
			}
			if !jsvalue.GreaterThan(float64(c), threshold) {
				return
			}
			var name string
			loc := node.GetLoc()
			switch cp.Origin {
			case codepath.OriginClassFieldInitializer:
				name = "class field initializer"
			case codepath.OriginClassStaticBlock:
				name = "class static block"
				loc = sc.GetFirstToken(node).Loc
			default:
				name = astutils.GetFunctionNameWithKind(node)
				loc = astutils.GetFunctionHeadLoc(node, sc)
			}
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(loc),
				MessageID: "complex",
				Data:      map[string]any{"name": upperCaseFirst(name), "complexity": c, "max": threshold},
			})
		},
	}
}
