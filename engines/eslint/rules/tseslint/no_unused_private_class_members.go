package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-unused-private-class-members", noUnusedPrivateClassMembers) }

// noUnusedPrivateClassMembers ports no-unused-private-class-members.
func noUnusedPrivateClassMembers(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			for _, classScope := range analyzeClassMemberUsage(node.(*ast.Program), ctx.SourceCode.ScopeManager()) {
				members := append(classScope.instance.values(), classScope.static.values()...)
				for _, member := range members {
					if (!member.isPrivate() && !member.isHashPrivate()) || member.isUsed() {
						continue
					}
					ctx.Report(linter.ReportDescriptor{
						Node:      member.nameNode,
						MessageID: "unusedPrivateClassMember",
						Data:      map[string]any{"classMemberName": member.name},
					})
				}
			}
		},
	}
}
