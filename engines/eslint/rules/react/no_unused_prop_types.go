package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-unused-prop-types"] = detect(noUnusedPropTypes)
}

// noUnusedPropTypes ports no-unused-prop-types.
func noUnusedPropTypes(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	option := ctx.ObjectOption(0)
	skipShapeProps := true
	if v, ok := option["skipShapeProps"]; ok {
		skipShapeProps = truthy(v)
	}
	ignored := stringsOption(ctx, "ignore")
	isPropUsed := func(c *component, prop *propType) bool {
		for _, used := range c.used() {
			if prop.typ == "shape" || prop.typ == "exact" || prop.name == "__ANY_KEY__" || used.name == prop.name {
				return true
			}
		}
		return false
	}
	var reportUnused func(c *component, props []*propType)
	reportUnused = func(c *component, props []*propType) {
		for _, prop := range props {
			if (prop.typ == "shape" || prop.typ == "exact") && skipShapeProps {
				continue
			}
			if prop.node != nil {
				if ta := reactutil.Child(reactutil.Child(prop.node, "typeAnnotation"), "typeAnnotation"); ta != nil && ta.Type() == "TSNeverKeyword" {
					continue
				}
			}
			if prop.node != nil && !contains(ignored, prop.fullName) && !isPropUsed(c, prop) {
				node := reactutil.Child(prop.node, "key")
				if node == nil {
					node = prop.node
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unusedPropType", Data: map[string]any{"name": prop.fullName}})
			}
			if prop.children != nil {
				reportUnused(c, propList(prop.children))
			} else if prop.unionChildren != nil {
				reportUnused(c, prop.unionChildren)
			}
		}
	}
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				if c.ignoreUnusedPropTypesValidation || c.declaredPropTypes == nil {
					continue
				}
				reportUnused(c, propList(c.declaredPropTypes))
			}
		},
	}
}

// propList returns the values of a prop types object in JavaScript's key
// order.
func propList(m *propMap) []*propType {
	var out []*propType
	for _, k := range m.orderedKeys() {
		v, _ := m.get(k)
		out = append(out, v)
	}
	return out
}
