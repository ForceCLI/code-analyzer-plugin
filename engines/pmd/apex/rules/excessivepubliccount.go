package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// ExcessivePublicCountRule (category design): a class whose public
// methods, public non-static fields and public non-static properties
// reach "minimum".
func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.ExcessivePublicCountRule",
		Properties: []PropertyDescriptor{minimumProperty("20")},
		New: func(p Properties) (Rule, error) {
			return &counterCheck{
				kinds:   []string{"UserClass"},
				minimum: p.Int("minimum"),
				metric:  publicCount,
				params: func(n *apex.Node, metric, limit int) []any {
					return []any{n.Attr("SimpleName"), metric, limit}
				},
			}, nil
		},
	})
}

func publicCount(class *apex.Node) int {
	count := 0
	for _, m := range class.ChildrenOf("Method") {
		if m.Modifiers().IsPublic() {
			count++
		}
	}
	for _, kind := range []string{"FieldDeclarationStatements", "Property"} {
		for _, f := range class.ChildrenOf(kind) {
			if m := f.Modifiers(); m.IsPublic() && !m.IsStatic() {
				count++
			}
		}
	}
	return count
}
