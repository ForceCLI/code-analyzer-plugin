package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noRedeclare ports no-redeclare.
func noRedeclare(ctx *linter.RuleContext) linter.Listeners {
	builtinGlobals, _ := ctx.ObjectOption(0)["builtinGlobals"].(bool)
	sc := ctx.SourceCode
	type declaration struct {
		kind string
		node linter.Locatable
		loc  *linter.ReportLoc
	}
	iterateDeclarations := func(variable *scope.Variable) []declaration {
		var result []declaration
		if builtinGlobals && (variable.EslintImplicitGlobalSetting == "readonly" || variable.EslintImplicitGlobalSetting == "writable") {
			result = append(result, declaration{kind: "builtin"})
		}
		for _, id := range variable.Identifiers {
			result = append(result, declaration{kind: "syntax", node: id, loc: linter.LocOf(id.GetLoc())})
		}
		for _, c := range variable.EslintExplicitGlobalComments {
			comment := &linter.Token{Type: c.Type, Value: c.Value, Range: c.Range, Loc: c.Loc}
			result = append(result, declaration{
				kind: "comment",
				node: comment,
				loc:  linter.LocOf(astutils.GetNameLocationInGlobalDirectiveComment(sc, comment, variable.Name)),
			})
		}
		return result
	}
	findVariablesInScope := func(s *scope.Scope) {
		for _, variable := range s.Variables {
			declarations := iterateDeclarations(variable)
			if len(declarations) < 2 {
				continue
			}
			first := declarations[0]
			detailMessageID := "redeclaredBySyntax"
			if first.kind == "builtin" {
				detailMessageID = "redeclaredAsBuiltin"
			}
			for _, d := range declarations[1:] {
				messageID := detailMessageID
				if d.kind == first.kind {
					messageID = "redeclared"
				}
				ctx.Report(linter.ReportDescriptor{Node: d.node, Loc: d.loc, MessageID: messageID, Data: map[string]any{"id": variable.Name}})
			}
		}
	}
	checkForBlock := func(node ast.Node) {
		s := sc.GetScope(node)
		if s.Block == node {
			findVariablesInScope(s)
		}
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			findVariablesInScope(s)
			// Node.js and ES modules have a scope whose block is the Program.
			if s.Type == scope.TypeGlobal && len(s.ChildScopes) > 0 && s.Block == s.ChildScopes[0].Block {
				findVariablesInScope(s.ChildScopes[0])
			}
		},
		"FunctionDeclaration":     checkForBlock,
		"FunctionExpression":      checkForBlock,
		"ArrowFunctionExpression": checkForBlock,
		"StaticBlock":             checkForBlock,
		"BlockStatement":          checkForBlock,
		"ForStatement":            checkForBlock,
		"ForInStatement":          checkForBlock,
		"ForOfStatement":          checkForBlock,
		"SwitchStatement":         checkForBlock,
	}
}
