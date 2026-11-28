package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/prefer-read-only-props"] = detect(preferReadOnlyProps)
}

// preferReadOnlyProps ports prefer-read-only-props: a prop declared by a
// TypeScript property signature that is not readonly. The rule's Flow
// branch is left out: no parser of code analyzer produces Flow types.
func preferReadOnlyProps(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				if c.declaredPropTypes == nil {
					continue
				}
				for _, name := range c.declaredPropTypes.orderedKeys() {
					prop, _ := c.declaredPropTypes.get(name)
					sig, ok := prop.node.(*ast.TSPropertySignature)
					if !ok || (sig.TypeAnnotation != nil && sig.Readonly) {
						continue
					}
					ctx.Report(linter.ReportDescriptor{
						Node:      sig,
						MessageID: "readOnlyProp",
						Data:      map[string]any{"name": name},
						Fix: func(fixer *linter.RuleFixer) []linter.Fix {
							return linter.Fixes(fixer.InsertTextBefore(sig, "readonly "))
						},
					})
				}
			}
		},
	}
}
