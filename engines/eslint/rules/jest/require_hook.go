package jest

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("require-hook", requireHook) }

func requireHookIsNullOrUndefined(n ast.Node) bool {
	if lit, ok := n.(*ast.Literal); ok {
		return lit.Value == nil && lit.Regex == nil && lit.Bigint == ""
	}
	undefined := "undefined"
	return isIdentifier(n, &undefined)
}

func (p *parser) requireHookShouldBeInHook(n ast.Node, allowedFunctionCalls []string) bool {
	switch node := n.(type) {
	case *ast.ExpressionStatement:
		return p.requireHookShouldBeInHook(node.Expression, allowedFunctionCalls)
	case *ast.CallExpression:
		if p.parse(node) != nil {
			return false
		}
		name, ok := getNodeName(node)
		if ok && strings.HasPrefix(name, "jest.") {
			return false
		}
		if ok {
			for _, allowed := range allowedFunctionCalls {
				if allowed == name {
					return false
				}
			}
		}
		return true
	case *ast.VariableDeclaration:
		if node.Kind == "const" {
			return false
		}
		for _, d := range node.Declarations {
			if init := d.(*ast.VariableDeclarator).Init; init != nil && !requireHookIsNullOrUndefined(init) {
				return true
			}
		}
	}
	return false
}

// requireHook ports require-hook.
func requireHook(ctx *linter.RuleContext) linter.Listeners {
	p := newParser(ctx)
	allowedFunctionCalls := stringsOption(ctx.ObjectOption(0), "allowedFunctionCalls", nil)
	checkBlockBody := func(body []ast.Node) {
		for _, statement := range body {
			if p.requireHookShouldBeInHook(statement, allowedFunctionCalls) {
				ctx.Report(linter.ReportDescriptor{Node: statement, MessageID: "useHook"})
			}
		}
	}
	return linter.Listeners{
		"Program": func(n ast.Node) {
			checkBlockBody(n.(*ast.Program).Body)
		},
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			if !p.isType(node, "describe") || len(node.Arguments) < 2 {
				return
			}
			testFn := node.Arguments[1]
			if !isFunction(testFn) {
				return
			}
			if block, ok := functionBody(testFn).(*ast.BlockStatement); ok {
				checkBlockBody(block.Body)
			}
		},
	}
}
