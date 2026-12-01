package jest

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-test-return-statement", noTestReturnStatement) }

func structure1FirstReturnStatement(body []ast.Node) ast.Node {
	for _, statement := range body {
		if statement.Type() == "ReturnStatement" {
			return statement
		}
	}
	return nil
}

// noTestReturnStatement ports no-test-return-statement.
func noTestReturnStatement(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			if !p.isType(n, "test") {
				return
			}
			args := n.(*ast.CallExpression).Arguments
			var body []ast.Node
			if len(args) > 1 && isFunction(args[1]) {
				if block, ok := functionBody(args[1]).(*ast.BlockStatement); ok {
					body = block.Body
				}
			}
			if returnStmt := structure1FirstReturnStatement(body); returnStmt != nil {
				ctx.Report(linter.ReportDescriptor{MessageID: "noReturnValue", Node: returnStmt})
			}
		},
		"FunctionDeclaration": func(n ast.Node) {
			if len(p.testCallsOfDeclaredVariables(ctx.SourceCode.GetDeclaredVariables(n))) == 0 {
				return
			}
			body := n.(*ast.FunctionDeclaration).Body.(*ast.BlockStatement)
			if returnStmt := structure1FirstReturnStatement(body.Body); returnStmt != nil {
				ctx.Report(linter.ReportDescriptor{MessageID: "noReturnValue", Node: returnStmt})
			}
		},
	}
}
