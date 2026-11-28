package rules

import (
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// cyclomaticComplexity is CyclomaticComplexityRule (category design): a
// method whose cyclomatic complexity reaches "methodReportLevel" and a
// class whose weighted method count reaches "classReportLevel".
type cyclomaticComplexity struct{ classLevel, methodLevel int }

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.design.CyclomaticComplexityRule",
		Properties: []PropertyDescriptor{
			{Name: "classReportLevel", Type: "Integer", Default: "40"},
			{Name: "methodReportLevel", Type: "Integer", Default: "10"},
		},
		New: func(p Properties) (Rule, error) {
			return cyclomaticComplexity{classLevel: p.Int("classReportLevel"), methodLevel: p.Int("methodReportLevel")}, nil
		},
	})
}

func (r cyclomaticComplexity) Apply(root *apex.Node, ctx *Context) {
	visitComplexity(root, func(m *apex.Node, opType string) {
		if cyclo := cycloMetric(m); cyclo >= r.methodLevel {
			ctx.AddViolation(m, opType, methodOperation(m), "", strconv.Itoa(cyclo))
		}
	}, func(c *apex.Node) {
		if wmc := wmcMetric(c); wmc >= r.classLevel {
			highest := highestOfMethods(c, cycloMetric)
			ctx.AddViolation(c, "class", c.Attr("SimpleName"), " total",
				strconv.Itoa(wmc)+" (highest "+strconv.Itoa(highest)+")")
		}
	})
}
