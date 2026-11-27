package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUndefined ports no-undefined.
func noUndefined(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	report := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedUndefined"})
	}
	checkScope := func(s *scope.Scope) {
		undefinedVar := s.Set["undefined"]
		if undefinedVar == nil {
			return
		}
		// Initializations are reported through the definitions.
		for _, ref := range undefinedVar.References {
			if !ref.Init {
				report(ref.Identifier)
			}
		}
		for _, def := range undefinedVar.Defs {
			report(def.Name)
		}
	}
	return linter.Listeners{
		"Program:exit": func(node ast.Node) {
			stack := []*scope.Scope{sc.GetScope(node)}
			for len(stack) > 0 {
				s := stack[len(stack)-1]
				stack = append(stack[:len(stack)-1], s.ChildScopes...)
				checkScope(s)
			}
		},
	}
}
