package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// avoidDeeplyNestedIfStmts is AvoidDeeplyNestedIfStmtsRule (category
// design): an if block nested in exactly "problemDepth" - 1 if blocks.
type avoidDeeplyNestedIfStmts struct{ limit int }

func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.AvoidDeeplyNestedIfStmtsRule",
		Properties: []PropertyDescriptor{{Name: "problemDepth", Type: "Integer", Default: "3"}},
		New: func(p Properties) (Rule, error) {
			return avoidDeeplyNestedIfStmts{limit: p.Int("problemDepth")}, nil
		},
	})
}

func (r avoidDeeplyNestedIfStmts) Apply(root *apex.Node, ctx *Context) {
	var visit func(n *apex.Node, depth int)
	visit = func(n *apex.Node, depth int) {
		if n.Kind == "IfBlockStatement" {
			depth++
		}
		for _, c := range n.Children {
			visit(c, depth)
		}
		if n.Kind == "IfBlockStatement" && depth == r.limit {
			ctx.AddViolation(n)
		}
	}
	visit(root, 0)
}
