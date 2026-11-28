package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-redeclare", noRedeclare) }

type redeclaration struct {
	kind string
	node linter.Locatable
	loc  *linter.ReportLoc
}

// noRedeclare ports no-redeclare.
func noRedeclare(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	builtinGlobals, _ := options["builtinGlobals"].(bool)
	ignoreDeclarationMerge, _ := options["ignoreDeclarationMerge"].(bool)
	sc := ctx.SourceCode
	classMerge := map[string]bool{"ClassDeclaration": true, "TSInterfaceDeclaration": true, "TSModuleDeclaration": true}
	functionMerge := map[string]bool{"FunctionDeclaration": true, "TSModuleDeclaration": true}
	enumMerge := map[string]bool{"TSEnumDeclaration": true, "TSModuleDeclaration": true}

	iterateDeclarations := func(variable *scope.Variable) []redeclaration {
		var result []redeclaration
		if builtinGlobals && (variable.EslintImplicitGlobalSetting == "readonly" || variable.EslintImplicitGlobalSetting == "writable") {
			result = append(result, redeclaration{kind: "builtin"})
		}
		for _, c := range variable.EslintExplicitGlobalComments {
			comment := &linter.Token{Type: c.Type, Value: c.Value, Range: c.Range, Loc: c.Loc}
			result = append(result, redeclaration{
				kind: "comment",
				node: comment,
				loc:  linter.LocOf(astutils.GetNameLocationInGlobalDirectiveComment(sc, comment, variable.Name)),
			})
		}
		var identifiers []ast.Node
		for _, id := range variable.Identifiers {
			// TypeScript treats function declarations without a body as
			// overloads.
			if id.GetParent().Type() != "TSDeclareFunction" {
				identifiers = append(identifiers, id)
			}
		}
		syntax := func(ids []ast.Node) []redeclaration {
			for _, id := range ids {
				result = append(result, redeclaration{kind: "syntax", node: id, loc: linter.LocOf(id.GetLoc())})
			}
			return result
		}
		every := func(types map[string]bool) bool {
			for _, id := range identifiers {
				if !types[id.GetParent().Type()] {
					return false
				}
			}
			return true
		}
		ofType := func(typ string) []ast.Node {
			var out []ast.Node
			for _, id := range identifiers {
				if id.GetParent().Type() == typ {
					out = append(out, id)
				}
			}
			return out
		}
		if ignoreDeclarationMerge && len(identifiers) > 1 {
			if every(map[string]bool{"TSInterfaceDeclaration": true}) || every(map[string]bool{"TSModuleDeclaration": true}) {
				return result
			}
			for _, merge := range []struct {
				types map[string]bool
				typ   string
			}{{classMerge, "ClassDeclaration"}, {functionMerge, "FunctionDeclaration"}, {enumMerge, "TSEnumDeclaration"}} {
				if every(merge.types) {
					decls := ofType(merge.typ)
					if len(decls) == 1 {
						return result
					}
					return syntax(decls)
				}
			}
		}
		return syntax(identifiers)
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
				if d.node != nil || d.loc != nil {
					ctx.Report(linter.ReportDescriptor{Node: d.node, Loc: d.loc, MessageID: messageID, Data: map[string]any{"id": variable.Name}})
				}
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
		"ArrowFunctionExpression": checkForBlock,
		"BlockStatement":          checkForBlock,
		"ForInStatement":          checkForBlock,
		"ForOfStatement":          checkForBlock,
		"ForStatement":            checkForBlock,
		"FunctionDeclaration":     checkForBlock,
		"FunctionExpression":      checkForBlock,
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			findVariablesInScope(s)
			if s.Type == scope.TypeGlobal && len(s.ChildScopes) > 0 && s.Block == s.ChildScopes[0].Block {
				findVariablesInScope(s.ChildScopes[0])
			}
		},
		"SwitchStatement": checkForBlock,
	}
}
