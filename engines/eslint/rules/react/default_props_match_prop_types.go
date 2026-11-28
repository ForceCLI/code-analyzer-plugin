package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/default-props-match-prop-types"] = detect(defaultPropsMatchPropTypes)
}

// defaultPropsMatchPropTypes ports default-props-match-prop-types: a
// default prop without a prop type, or for a required prop type (unless
// allowRequiredDefaults).
func defaultPropsMatchPropTypes(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	allowRequiredDefaults := boolOption(ctx, "allowRequiredDefaults")
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				if !c.defaultPropsUnresolved && c.defaultProps == nil {
					continue
				}
				if c.defaultPropsUnresolved || c.declaredPropTypes == nil || c.declaredPropTypes.len() == 0 {
					continue
				}
				for _, name := range c.defaultProps.orderedKeys() {
					defaultProp, _ := c.defaultProps.get(name)
					prop, found, prototypeFunction := lookupDeclared(c.declaredPropTypes, name)
					if found && (allowRequiredDefaults || prototypeFunction || !prop.isRequired) {
						continue
					}
					if found {
						ctx.Report(linter.ReportDescriptor{Node: defaultProp.node, MessageID: "requiredHasDefault", Data: map[string]any{"name": name}})
					} else {
						ctx.Report(linter.ReportDescriptor{Node: defaultProp.node, MessageID: "defaultHasNoType", Data: map[string]any{"name": name}})
					}
				}
			}
		},
	}
}
