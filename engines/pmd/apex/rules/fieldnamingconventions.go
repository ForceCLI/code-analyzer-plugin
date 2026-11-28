package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// fieldNamingConventions is FieldNamingConventionsRule (category
// codestyle): the names of fields and enum constants. The violation of a
// field is reported on its FieldDeclaration node.
type fieldNamingConventions struct{ namingChecker }

func init() {
	Register(namingDefinition("net.sourceforge.pmd.lang.apex.rule.codestyle.FieldNamingConventionsRule",
		[]namingProperty{
			{"enumConstantPattern", "enum constant field", allCaps},
			{"constantPattern", "constant field", allCaps},
			{"finalPattern", "final field", camelCase},
			{"staticPattern", "static field", camelCase},
			{"instancePattern", "instance field", camelCase},
		},
		func(c namingChecker) Rule { return fieldNamingConventions{c} }))
}

func (r fieldNamingConventions) Apply(root *apex.Node, ctx *Context) {
	for _, field := range root.DescendantsCrossing("Field") {
		if field.FirstAncestor("Property") != nil {
			continue
		}
		if field.FirstAncestor("UserEnum") != nil {
			// Enum constants have no FieldDeclaration node.
			r.checkMatches("enumConstantPattern", field, ctx)
			continue
		}
		reportNode := fieldDeclarationOf(field)
		if reportNode == nil {
			// PMD fails with a NullPointerException here; the trees of
			// valid Apex always have the declaration.
			continue
		}
		m := field.Modifiers()
		switch {
		case m == nil:
			r.checkMatches("instancePattern", reportNode, ctx)
		case m.BoolAttr("Final") && m.BoolAttr("Static"):
			r.checkMatches("constantPattern", reportNode, ctx)
		case m.BoolAttr("Final"):
			r.checkMatches("finalPattern", reportNode, ctx)
		case m.BoolAttr("Static"):
			r.checkMatches("staticPattern", reportNode, ctx)
		default:
			r.checkMatches("instancePattern", reportNode, ctx)
		}
	}
}

// fieldDeclarationOf is FieldNamingConventionsRule.getFieldDeclaration:
// the first FieldDeclaration below the field's parent with the field's
// name (compared case-sensitively).
func fieldDeclarationOf(field *apex.Node) *apex.Node {
	name := field.Attr("Name")
	for _, d := range field.Parent.Descendants("FieldDeclaration") {
		if d.Attr("Name") == name {
			return d
		}
	}
	return nil
}
