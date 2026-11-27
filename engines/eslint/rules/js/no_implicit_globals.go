package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noImplicitGlobals ports no-implicit-globals.
func noImplicitGlobals(ctx *linter.RuleContext) linter.Listeners {
	checkLexicalBindings, _ := ctx.ObjectOption(0)["lexicalBindings"].(bool)
	sc := ctx.SourceCode
	report := func(node ast.Node, messageID, kind string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"kind": kind}})
	}
	declarationKind := func(def *scope.Definition) string {
		if d, ok := def.Parent.(*ast.VariableDeclaration); ok {
			return d.Kind
		}
		return ""
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			for _, variable := range s.Variables {
				isReadonly := variable.Writeable != nil && !*variable.Writeable
				if (variable.Writeable != nil && *variable.Writeable) || variable.EslintExported {
					continue
				}
				for _, def := range variable.Defs {
					kind := declarationKind(def)
					if def.Type == scope.DefFunctionName || (def.Type == scope.DefVariable && kind == "var") {
						if isReadonly {
							report(def.Node, "redeclarationOfReadonlyGlobal", "")
						} else if def.Type == scope.DefFunctionName {
							report(def.Node, "globalNonLexicalBinding", "function")
						} else {
							report(def.Node, "globalNonLexicalBinding", "'"+kind+"'")
						}
					}
					if checkLexicalBindings && (def.Type == scope.DefClassName || (def.Type == scope.DefVariable && (kind == "let" || kind == "const"))) {
						if isReadonly {
							report(def.Node, "redeclarationOfReadonlyGlobal", "")
						} else if def.Type == scope.DefClassName {
							report(def.Node, "globalLexicalBinding", "class")
						} else {
							report(def.Node, "globalLexicalBinding", "'"+kind+"'")
						}
					}
				}
				if isReadonly && len(variable.Defs) == 0 {
					for _, reference := range variable.References {
						if !reference.IsWrite() || reference.IsRead() {
							continue
						}
						var target ast.Node = reference.Identifier
						for p := reference.Identifier.GetParent(); p != nil; p = p.GetParent() {
							if t := p.Type(); t == "AssignmentExpression" || t == "ForInStatement" || t == "ForOfStatement" {
								target = p
								break
							}
						}
						report(target, "assignmentToReadonlyGlobal", "")
					}
				}
			}
			if s.Implicit != nil {
				for _, variable := range s.Implicit.Variables {
					for _, def := range variable.Defs {
						report(def.Node, "globalVariableLeak", "")
					}
				}
			}
		},
	}
}
