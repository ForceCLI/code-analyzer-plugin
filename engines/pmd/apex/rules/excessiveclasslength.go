package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// ExcessiveClassLengthRule (category design, deprecated): a class that is
// not a test class whose line count (see lineLengthMetric) reaches
// "minimum".
func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.ExcessiveClassLengthRule",
		Properties: []PropertyDescriptor{minimumProperty("1000")},
		New: func(p Properties) (Rule, error) {
			return &counterCheck{
				kinds:   []string{"UserClass"},
				minimum: p.Int("minimum"),
				ignored: func(n *apex.Node) bool { return n.Modifiers().BoolAttr("Test") },
				metric:  lineLengthMetric,
			}, nil
		},
	})
}
