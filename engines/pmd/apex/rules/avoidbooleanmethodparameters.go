package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidBooleanMethodParameters is AvoidBooleanMethodParametersRule
// (category design): each Boolean parameter of a public or global method.
type avoidBooleanMethodParameters struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.design.AvoidBooleanMethodParametersRule",
		New:   func(Properties) (Rule, error) { return avoidBooleanMethodParameters{}, nil },
	})
}

func (avoidBooleanMethodParameters) Apply(root *apex.Node, ctx *Context) {
	for _, method := range root.DescendantsCrossing("Method") {
		m := method.Modifiers()
		if !m.IsPublic() && !m.BoolAttr("Global") {
			continue
		}
		for _, p := range method.Descendants("Parameter") {
			if strings.EqualFold(p.Attr("Type"), "boolean") {
				ctx.AddViolation(p)
			}
		}
	}
}
