package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidGlobalModifier is AvoidGlobalModifierRule (category bestpractices):
// a top-level class or interface declared global, without @RestResource
// and without webservice methods.
type avoidGlobalModifier struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.AvoidGlobalModifierRule",
		New:   func(Properties) (Rule, error) { return avoidGlobalModifier{}, nil },
	})
}

func (avoidGlobalModifier) Apply(root *apex.Node, ctx *Context) {
	// The rule does not visit the members of a class or interface: only
	// the outermost type needs to be global.
	root.Walk(func(n *apex.Node) bool {
		if !n.Is("UserClass", "UserInterface") {
			return true
		}
		m := n.Modifiers()
		if m != nil && m.BoolAttr("Global") && !hasRestAnnotation(m) && !hasWebServices(n) {
			ctx.AddViolation(n)
		}
		return false
	})
}

func hasWebServices(n *apex.Node) bool {
	for _, method := range n.ChildrenOf("Method") {
		if m := method.Modifiers(); m != nil && m.BoolAttr("WebService") {
			return true
		}
	}
	return false
}

func hasRestAnnotation(modifiers *apex.Node) bool {
	for _, a := range modifiers.ChildrenOf("Annotation") {
		if strings.EqualFold(a.Attr("Name"), "RestResource") {
			return true
		}
	}
	return false
}
