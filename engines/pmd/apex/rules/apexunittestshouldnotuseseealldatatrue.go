package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexUnitTestShouldNotUseSeeAllDataTrue is
// ApexUnitTestShouldNotUseSeeAllDataTrueRule (category bestpractices): a
// test class or test method with an annotation parameter seeAllData that
// is true, reported on the parameter.
type apexUnitTestShouldNotUseSeeAllDataTrue struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.ApexUnitTestShouldNotUseSeeAllDataTrueRule",
		New:   func(Properties) (Rule, error) { return apexUnitTestShouldNotUseSeeAllDataTrue{}, nil },
	})
}

func (apexUnitTestShouldNotUseSeeAllDataTrue) Apply(root *apex.Node, ctx *Context) {
	check := func(n *apex.Node) {
		m := n.Modifiers()
		if m == nil {
			return
		}
		for _, p := range m.Descendants("AnnotationParameter") {
			// getBooleanValue() is true only for the literal true, whose
			// value is "true"; getValue() is compared ignoring case.
			if strings.EqualFold(p.Attr("Name"), "seeAllData") && strings.EqualFold(p.Attr("Value"), "true") {
				ctx.AddViolation(p)
				return
			}
		}
	}
	unitTestVisitor{
		visitTestClass: check,
		visitMethod: func(method *apex.Node) {
			if isTestNode(method) {
				check(method)
			}
		},
	}.walk(root)
}
