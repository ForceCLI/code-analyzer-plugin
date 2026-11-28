package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// formalParameterNamingConventions is
// FormalParameterNamingConventionsRule (category codestyle): the names of
// method parameters.
type formalParameterNamingConventions struct{ namingChecker }

func init() {
	Register(namingDefinition("net.sourceforge.pmd.lang.apex.rule.codestyle.FormalParameterNamingConventionsRule",
		[]namingProperty{
			{"finalMethodParameterPattern", "final method parameter", camelCase},
			{"methodParameterPattern", "method parameter", camelCase},
		},
		func(c namingChecker) Rule { return formalParameterNamingConventions{c} }))
}

func (r formalParameterNamingConventions) Apply(root *apex.Node, ctx *Context) {
	for _, p := range root.DescendantsCrossing("Parameter") {
		if p.Modifiers().BoolAttr("Final") {
			r.checkMatches("finalMethodParameterPattern", p, ctx)
		} else {
			r.checkMatches("methodParameterPattern", p, ctx)
		}
	}
}
