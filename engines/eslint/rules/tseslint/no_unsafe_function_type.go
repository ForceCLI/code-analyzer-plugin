package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unsafe-function-type", noUnsafeFunctionType) }

// noUnsafeFunctionType ports no-unsafe-function-type.
func noUnsafeFunctionType(ctx *linter.RuleContext) linter.Listeners {
	check := func(node ast.Node) {
		if id, ok := node.(*ast.Identifier); ok && id.Name == "Function" && tsutil.IsReferenceToGlobalFunction("Function", node, ctx.SourceCode) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "bannedFunctionType"})
		}
	}
	return linter.Listeners{
		"TSClassImplements":   func(n ast.Node) { check(n.(*ast.TSClassImplements).Expression) },
		"TSInterfaceHeritage": func(n ast.Node) { check(n.(*ast.TSInterfaceHeritage).Expression) },
		"TSTypeReference":     func(n ast.Node) { check(n.(*ast.TSTypeReference).TypeName) },
	}
}
