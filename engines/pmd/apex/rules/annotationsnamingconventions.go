package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// annotationsNamingConventions is AnnotationsNamingConventionsRule
// (category codestyle): an annotation of the platform written in another
// case than its PascalCase name. The copies of field annotations below
// Field nodes are not checked, since the FieldDeclarationStatements node
// holds the same annotations.
type annotationsNamingConventions struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.codestyle.AnnotationsNamingConventionsRule",
		New:   func(Properties) (Rule, error) { return annotationsNamingConventions{}, nil },
	})
}

func (annotationsNamingConventions) Apply(root *apex.Node, ctx *Context) {
	for _, a := range root.DescendantsCrossing("Annotation") {
		if !a.BoolAttr("Resolved") || a.Parent.Parent.Kind == "Field" {
			continue
		}
		if raw, name := a.Attr("RawName"), a.Attr("Name"); raw != name {
			ctx.AddViolation(a, raw, name)
		}
	}
}
