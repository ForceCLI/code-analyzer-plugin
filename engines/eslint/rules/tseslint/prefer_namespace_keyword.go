package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("prefer-namespace-keyword", preferNamespaceKeyword) }

// preferNamespaceKeyword ports prefer-namespace-keyword.
func preferNamespaceKeyword(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"TSModuleDeclaration": func(n ast.Node) {
			node := n.(*ast.TSModuleDeclaration)
			if node.ID.Type() == "Literal" {
				return
			}
			moduleType := ctx.SourceCode.GetTokenBefore(node.ID)
			if moduleType != nil && moduleType.Type == "Identifier" && moduleType.Value == "module" {
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					MessageID: "useNamespace",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						return linter.Fixes(f.ReplaceText(moduleType, "namespace"))
					},
				})
			}
		},
	}
}
