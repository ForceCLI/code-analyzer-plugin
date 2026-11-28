package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// tooManyFields is TooManyFieldsRule (category design): a class with more
// than "maxfields" fields that are not both static and final.
type tooManyFields struct{ max int }

func init() {
	Register(&Definition{
		Class:      "net.sourceforge.pmd.lang.apex.rule.design.TooManyFieldsRule",
		Properties: []PropertyDescriptor{{Name: "maxfields", Type: "Integer", Default: "15"}},
		New:        func(p Properties) (Rule, error) { return tooManyFields{max: p.Int("maxfields")}, nil },
	})
}

func (r tooManyFields) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		count := 0
		for _, f := range class.ChildrenOf("Field") {
			if m := f.Modifiers(); m.IsFinal() && m.IsStatic() {
				continue
			}
			count++
		}
		if count > r.max {
			ctx.AddViolation(class)
		}
	}
}
