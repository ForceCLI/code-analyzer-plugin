package rules

import (
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// cognitiveComplexity is CognitiveComplexityRule (category design): a
// method whose cognitive complexity reaches "methodReportLevel" and a class
// whose cognitive complexity reaches "classReportLevel".
type cognitiveComplexity struct{ classLevel, methodLevel int }

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.design.CognitiveComplexityRule",
		Properties: []PropertyDescriptor{
			{Name: "classReportLevel", Type: "Integer", Default: "50"},
			{Name: "methodReportLevel", Type: "Integer", Default: "15"},
		},
		New: func(p Properties) (Rule, error) {
			return cognitiveComplexity{classLevel: p.Int("classReportLevel"), methodLevel: p.Int("methodReportLevel")}, nil
		},
	})
}

func (r cognitiveComplexity) Apply(root *apex.Node, ctx *Context) {
	visitComplexity(root, func(m *apex.Node, opType string) {
		if cognitive := cognitiveMetric(m); cognitive >= r.methodLevel {
			ctx.AddViolation(m, opType, methodOperation(m), "", strconv.Itoa(cognitive), strconv.Itoa(r.methodLevel))
		}
	}, func(c *apex.Node) {
		if cognitive := cognitiveMetric(c); cognitive >= r.classLevel {
			highest := highestOfMethods(c, cognitiveMetric)
			ctx.AddViolation(c, "class", c.Attr("SimpleName"), " total",
				strconv.Itoa(cognitive)+" (highest "+strconv.Itoa(highest)+")", strconv.Itoa(r.classLevel))
		}
	})
}
