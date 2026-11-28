package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// methodNamingConventions is MethodNamingConventionsRule (category
// codestyle): the names of methods, except overriding methods, property
// accessors, constructors, static initializers and the methods of enums.
type methodNamingConventions struct{ namingChecker }

func init() {
	Register(namingDefinition("net.sourceforge.pmd.lang.apex.rule.codestyle.MethodNamingConventionsRule",
		[]namingProperty{
			{"testPattern", "test method", camelCase},
			{"staticPattern", "static method", camelCase},
			{"instancePattern", "instance method", camelCase},
		},
		func(c namingChecker) Rule { return methodNamingConventions{c} }))
}

func (r methodNamingConventions) Apply(root *apex.Node, ctx *Context) {
	for _, m := range root.DescendantsCrossing("Method") {
		modifiers := m.Modifiers()
		if modifiers.BoolAttr("Override") || m.FirstAncestor("Property") != nil || m.BoolAttr("Constructor") {
			continue
		}
		if m.BoolAttr("StaticInitializer") || m.FirstAncestor("UserEnum") != nil {
			continue
		}
		switch {
		case modifiers.BoolAttr("Test"):
			r.checkMatches("testPattern", m, ctx)
		case modifiers.BoolAttr("Static"):
			r.checkMatches("staticPattern", m, ctx)
		default:
			r.checkMatches("instancePattern", m, ctx)
		}
	}
}
