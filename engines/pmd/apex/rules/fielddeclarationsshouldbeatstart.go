package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// fieldDeclarationsShouldBeAtStart is FieldDeclarationsShouldBeAtStartRule
// (category codestyle): a field declared after the first method, nested
// class or initializer block of its class. The tree puts the field
// declarations first, so the source positions are compared.
type fieldDeclarationsShouldBeAtStart struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.codestyle.FieldDeclarationsShouldBeAtStartRule",
		New:   func(Properties) (Rule, error) { return fieldDeclarationsShouldBeAtStart{}, nil },
	})
}

func (fieldDeclarationsShouldBeAtStart) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		var fields []*apex.Node
		for _, s := range class.ChildrenOf("FieldDeclarationStatements") {
			fields = append(fields, s.ChildrenOf("FieldDeclaration")...)
		}
		var nonFields []*apex.Node
		for _, m := range class.Descendants("Method") {
			if m.Parent.Kind != "Property" {
				nonFields = append(nonFields, m)
			}
		}
		nonFields = append(nonFields, class.ChildrenOf("UserClass")...)
		nonFields = append(nonFields, class.ChildrenOf("BlockStatement")...)
		var first *apex.Node
		for _, n := range nonFields {
			if n.HasRealLoc() && (first == nil || compareBegin(n, first) < 0) {
				first = n
			}
		}
		if first == nil {
			continue
		}
		for _, f := range fields {
			if compareBegin(f, first) > 0 {
				ctx.AddViolation(f, f.Attr("Name"))
			}
		}
	}
}

// compareBegin compares the begin positions of two nodes.
func compareBegin(a, b *apex.Node) int {
	if a.BeginLine != b.BeginLine {
		return a.BeginLine - b.BeginLine
	}
	return a.BeginColumn - b.BeginColumn
}
