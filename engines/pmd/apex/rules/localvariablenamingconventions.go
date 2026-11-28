package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// localVariableNamingConventions is LocalVariableNamingConventionsRule
// (category codestyle): the names of local variables.
type localVariableNamingConventions struct{ namingChecker }

func init() {
	Register(namingDefinition("net.sourceforge.pmd.lang.apex.rule.codestyle.LocalVariableNamingConventionsRule",
		[]namingProperty{
			{"finalLocalPattern", "final local variable", camelCase},
			{"localPattern", "local variable", camelCase},
		},
		func(c namingChecker) Rule { return localVariableNamingConventions{c} }))
}

func (r localVariableNamingConventions) Apply(root *apex.Node, ctx *Context) {
	for _, v := range root.DescendantsCrossing("VariableDeclaration") {
		if v.FirstAncestor("VariableDeclarationStatements").Modifiers().BoolAttr("Final") {
			r.checkMatches("finalLocalPattern", v, ctx)
		} else {
			r.checkMatches("localPattern", v, ctx)
		}
	}
}
