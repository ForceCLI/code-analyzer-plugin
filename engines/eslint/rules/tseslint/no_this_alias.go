package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-this-alias", noThisAlias) }

// noThisAlias ports no-this-alias.
func noThisAlias(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	allowDestructuring, _ := options["allowDestructuring"].(bool)
	allowedNames, _ := options["allowedNames"].([]any)
	return linter.Listeners{
		"VariableDeclarator[init.type='ThisExpression'], AssignmentExpression[right.type='ThisExpression']": func(node ast.Node) {
			var id ast.Node
			if d, ok := node.(*ast.VariableDeclarator); ok {
				id = d.ID
			} else {
				id = node.(*ast.AssignmentExpression).Left
			}
			ident, isIdentifier := id.(*ast.Identifier)
			if allowDestructuring && !isIdentifier {
				return
			}
			if isIdentifier {
				for _, name := range allowedNames {
					if name == ident.Name {
						return
					}
				}
			}
			messageID := "thisDestructure"
			if isIdentifier {
				messageID = "thisAssignment"
			}
			ctx.Report(linter.ReportDescriptor{Node: id, MessageID: messageID})
		},
	}
}
