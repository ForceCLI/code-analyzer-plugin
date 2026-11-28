package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// propertyNamingConventions is PropertyNamingConventionsRule (category
// codestyle): the names of properties, which the tree holds as Field
// nodes below Property nodes.
type propertyNamingConventions struct{ namingChecker }

func init() {
	Register(namingDefinition("net.sourceforge.pmd.lang.apex.rule.codestyle.PropertyNamingConventionsRule",
		[]namingProperty{
			{"staticPattern", "static property", camelCase},
			{"instancePattern", "instance property", camelCase},
		},
		func(c namingChecker) Rule { return propertyNamingConventions{c} }))
}

func (r propertyNamingConventions) Apply(root *apex.Node, ctx *Context) {
	for _, f := range root.DescendantsCrossing("Field") {
		if f.FirstAncestor("Property") == nil {
			continue
		}
		if f.Modifiers().BoolAttr("Static") {
			r.checkMatches("staticPattern", f, ctx)
		} else {
			r.checkMatches("instancePattern", f, ctx)
		}
	}
}
