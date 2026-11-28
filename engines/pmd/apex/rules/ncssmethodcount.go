package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// NcssMethodCountRule (category design, deprecated): a method that is not
// a constructor whose count of AbstractNcssCountRule reaches "minimum".
func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.NcssMethodCountRule",
		Properties: []PropertyDescriptor{minimumProperty("40")},
		New: func(p Properties) (Rule, error) {
			return &counterCheck{
				kinds:   []string{"Method"},
				minimum: p.Int("minimum"),
				ignored: func(n *apex.Node) bool { return n.BoolAttr("Constructor") },
				metric:  ncssCountMetric,
				params: func(n *apex.Node, metric, limit int) []any {
					return []any{n.Image(), metric, limit}
				},
			}, nil
		},
	})
}
