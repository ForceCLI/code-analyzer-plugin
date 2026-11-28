package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// NcssConstructorCountRule (category design, deprecated): a constructor
// whose count of AbstractNcssCountRule reaches "minimum".
func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.NcssConstructorCountRule",
		Properties: []PropertyDescriptor{minimumProperty("20")},
		New: func(p Properties) (Rule, error) {
			return &counterCheck{
				kinds:   []string{"Method"},
				minimum: p.Int("minimum"),
				ignored: func(n *apex.Node) bool { return !n.BoolAttr("Constructor") },
				metric:  ncssCountMetric,
			}, nil
		},
	})
}
