package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// classNamingConventions is ClassNamingConventionsRule (category
// codestyle): the names of classes, interfaces and enums.
type classNamingConventions struct{ namingChecker }

func init() {
	Register(namingDefinition("net.sourceforge.pmd.lang.apex.rule.codestyle.ClassNamingConventionsRule",
		[]namingProperty{
			{"testClassPattern", "test class", pascalCaseWithUnderscores},
			{"innerClassPattern", "inner class", pascalCaseWithUnderscores},
			{"innerInterfacePattern", "inner interface", pascalCaseWithUnderscores},
			{"abstractClassPattern", "abstract class", pascalCaseWithUnderscores},
			{"classPattern", "class", pascalCaseWithUnderscores},
			{"interfacePattern", "interface", pascalCaseWithUnderscores},
			{"enumPattern", "enum", pascalCaseWithUnderscores},
		},
		func(c namingChecker) Rule { return classNamingConventions{c} }))
}

func (r classNamingConventions) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("UserClass", "UserInterface", "UserEnum") {
		switch n.Kind {
		case "UserClass":
			switch {
			case n.BoolAttr("Nested"):
				r.checkMatches("innerClassPattern", n, ctx)
			case n.Modifiers().BoolAttr("Test"):
				r.checkMatches("testClassPattern", n, ctx)
			case n.Modifiers().BoolAttr("Abstract"):
				r.checkMatches("abstractClassPattern", n, ctx)
			default:
				r.checkMatches("classPattern", n, ctx)
			}
		case "UserInterface":
			if n.BoolAttr("Nested") {
				r.checkMatches("innerInterfacePattern", n, ctx)
			} else {
				r.checkMatches("interfacePattern", n, ctx)
			}
		case "UserEnum":
			r.checkMatches("enumPattern", n, ctx)
		}
	}
}
