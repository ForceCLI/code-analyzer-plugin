package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-namespace", noNamespace) }

// noNamespace ports no-namespace.
func noNamespace(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowDeclarations, _ := options["allowDeclarations"].(bool)
	allowDefinitionFiles, _ := options["allowDefinitionFiles"].(bool)
	var isDeclaration func(node ast.Node) bool
	isDeclaration = func(node ast.Node) bool {
		if m, ok := node.(*ast.TSModuleDeclaration); ok && m.Declare {
			return true
		}
		return node.GetParent() != nil && isDeclaration(node.GetParent())
	}
	return linter.Listeners{
		"TSModuleDeclaration[global!=true][id.type!='Literal']": func(node ast.Node) {
			if node.GetParent().Type() == "TSModuleDeclaration" ||
				(allowDefinitionFiles && tsutil.IsDefinitionFile(ctx.Filename)) ||
				(allowDeclarations && isDeclaration(node)) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "moduleSyntaxIsPreferred"})
		},
	}
}
