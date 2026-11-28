package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("max-params", maxParams) }

// maxParams ports max-params, which runs ESLint's max-params. The core
// rule of ESLint 9.39.5 already reads countVoidThis and leaves out a
// `this: void` parameter when it is false, which is what upstream's
// wrapper does by removing the parameter before calling it.
//
// Upstream sends TSDeclareFunction and TSFunctionType nodes to the core
// rule's FunctionDeclaration listener.
func maxParams(ctx *linter.RuleContext) linter.Listeners {
	base := js.Rules["max-params"](ctx)
	functionDeclaration := base["FunctionDeclaration"].(func(ast.Node))
	return linter.Listeners{
		"ArrowFunctionExpression": base["ArrowFunctionExpression"],
		"FunctionDeclaration":     functionDeclaration,
		"FunctionExpression":      base["FunctionExpression"],
		"TSDeclareFunction":       functionDeclaration,
		"TSFunctionType":          functionDeclaration,
	}
}
