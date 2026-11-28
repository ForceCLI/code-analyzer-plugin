package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// inaccessibleAuraEnabledGetter is InaccessibleAuraEnabledGetterRule
// (category errorprone): an @AuraEnabled property whose getter is private
// or protected. The property is reported once for each such getter.
type inaccessibleAuraEnabledGetter struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.InaccessibleAuraEnabledGetterRule",
		New:   func(Properties) (Rule, error) { return inaccessibleAuraEnabledGetter{}, nil },
	})
}

func (inaccessibleAuraEnabledGetter) Apply(root *apex.Node, ctx *Context) {
	for _, prop := range root.DescendantsCrossing("Property") {
		if !hasAnnotationNamed(prop.Modifiers(), "AuraEnabled") {
			continue
		}
		for _, method := range prop.ChildrenOf("Method") {
			// The getter is the accessor that does not return void.
			if method.Attr("ReturnType") == "void" {
				continue
			}
			if m := method.Modifiers(); m != nil && (m.IsPrivate() || m.IsProtected()) {
				ctx.AddViolation(prop)
			}
		}
	}
}

// hasAnnotationNamed reports whether a ModifierNode has an annotation of
// the name, compared without regard to case.
func hasAnnotationNamed(modifiers *apex.Node, name string) bool {
	if modifiers == nil {
		return false
	}
	for _, a := range modifiers.ChildrenOf("Annotation") {
		if strings.EqualFold(a.Attr("Name"), name) {
			return true
		}
	}
	return false
}
