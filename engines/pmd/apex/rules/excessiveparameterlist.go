package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// ExcessiveParameterListRule (category design): a method whose number of
// parameters reaches "minimum", reported from the start of the method to
// the end of its last parameter.
func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.ExcessiveParameterListRule",
		Properties: []PropertyDescriptor{minimumProperty("4")},
		New: func(p Properties) (Rule, error) {
			return &counterCheck{
				kinds:   []string{"Method"},
				minimum: p.Int("minimum"),
				metric:  func(n *apex.Node) int { return n.IntAttr("Arity") },
				location: func(n *apex.Node) (int, int, int, int) {
					last := n
					if params := n.ChildrenOf("Parameter"); len(params) > 0 {
						last = params[len(params)-1]
					}
					return n.BeginLine, n.BeginColumn, last.EndLine, last.EndColumn
				},
			}, nil
		},
	})
}
