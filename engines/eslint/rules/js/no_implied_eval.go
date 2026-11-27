package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var evalLikeFuncPattern = regexp.MustCompile(`^(?:set(?:Interval|Timeout)|execScript)$`)

// noImpliedEval ports no-implied-eval.
func noImpliedEval(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	var isEvaluatedString func(node ast.Node) bool
	isEvaluatedString = func(node ast.Node) bool {
		switch n := node.(type) {
		case *ast.Literal:
			_, ok := n.Value.(string)
			return ok
		case *ast.TemplateLiteral:
			return true
		case *ast.BinaryExpression:
			return n.Operator == "+" && (isEvaluatedString(n.Left) || isEvaluatedString(n.Right))
		}
		return false
	}
	reportCall := func(node *ast.CallExpression) {
		if len(node.Arguments) == 0 {
			return
		}
		firstArgument := node.Arguments[0]
		staticValue := astutils.GetStaticValue(firstArgument, sc.GetScope(node))
		isStaticString := false
		if staticValue != nil {
			_, isStaticString = staticValue.Value.(string)
		}
		if !isStaticString && !isEvaluatedString(firstArgument) {
			return
		}
		calleeName := ""
		if id, ok := node.Callee.(*ast.Identifier); ok {
			calleeName = id.Name
		} else if name, ok := astutils.GetStaticPropertyName(node.Callee); ok {
			calleeName = name
		}
		messageID := "impliedEval"
		if calleeName == "execScript" {
			messageID = "execScript"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID})
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if id, ok := node.Callee.(*ast.Identifier); ok && evalLikeFuncPattern.MatchString(id.Name) && sc.IsGlobalReference(id) {
				reportCall(node)
			}
		},
		"Program:exit": func(node ast.Node) {
			globalScope := sc.GetScope(node)
			for _, candidate := range []string{"global", "window", "globalThis"} {
				globalVar := astutils.GetVariableByName(globalScope, candidate)
				if globalVar == nil || len(globalVar.Defs) != 0 {
					continue
				}
				for _, ref := range globalVar.References {
					current := ref.Identifier.GetParent()
					for astutils.IsSpecificMemberAccess(current, "", globalVar.Name) {
						current = current.GetParent()
					}
					if !astutils.IsSpecificMemberAccessMatch(current, nil, evalLikeFuncPattern) {
						continue
					}
					callee := current
					if current.GetParent().Type() == "ChainExpression" {
						callee = current.GetParent()
					}
					if call, ok := callee.GetParent().(*ast.CallExpression); ok && call.Callee == callee {
						reportCall(call)
					}
				}
			}
		},
	}
}
