package tseslint

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() { register("no-wrapper-object-types", noWrapperObjectTypes) }

var wrapperClassNames = map[string]bool{"BigInt": true, "Boolean": true, "Number": true, "Object": true, "String": true, "Symbol": true}

// noWrapperObjectTypes ports no-wrapper-object-types.
func noWrapperObjectTypes(ctx *linter.RuleContext) linter.Listeners {
	check := func(node ast.Node, includeFix bool) {
		id, ok := node.(*ast.Identifier)
		if !ok || id.Name == "" || !wrapperClassNames[id.Name] || !tsutil.IsReferenceToGlobalFunction(id.Name, node, ctx.SourceCode) {
			return
		}
		preferred := strings.ToLower(id.Name)
		d := linter.ReportDescriptor{
			Node:      node,
			MessageID: "bannedClassType",
			Data:      map[string]any{"preferred": preferred, "typeName": id.Name},
		}
		if includeFix {
			d.Fix = func(f *linter.RuleFixer) []linter.Fix { return linter.Fixes(f.ReplaceText(node, preferred)) }
		}
		ctx.Report(d)
	}
	return linter.Listeners{
		"TSClassImplements":   func(n ast.Node) { check(n.(*ast.TSClassImplements).Expression, false) },
		"TSInterfaceHeritage": func(n ast.Node) { check(n.(*ast.TSInterfaceHeritage).Expression, false) },
		"TSTypeReference":     func(n ast.Node) { check(n.(*ast.TSTypeReference).TypeName, true) },
	}
}
