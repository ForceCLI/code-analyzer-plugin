package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// overrideBothEqualsAndHashcode is OverrideBothEqualsAndHashcodeRule
// (category errorprone): a class that declares equals(Object) without
// hashCode(), or hashCode() without equals(Object).
type overrideBothEqualsAndHashcode struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.OverrideBothEqualsAndHashcodeRule",
		New:   func(Properties) (Rule, error) { return overrideBothEqualsAndHashcode{}, nil },
	})
}

func (overrideBothEqualsAndHashcode) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		var equalsNode, hashNode *apex.Node
		for _, m := range class.ChildrenOf("Method") {
			if equalsNode == nil && isEqualsMethod(m) {
				equalsNode = m
			}
			if hashNode == nil && isHashCodeMethod(m) {
				hashNode = m
			}
			if equalsNode != nil && hashNode != nil {
				break
			}
		}
		if equalsNode != nil && hashNode == nil {
			ctx.AddViolation(equalsNode)
		} else if hashNode != nil && equalsNode == nil {
			ctx.AddViolation(hashNode)
		}
	}
}

func isEqualsMethod(m *apex.Node) bool {
	params := m.ChildrenOf("Parameter")
	return len(params) == 1 && strings.EqualFold(m.Image(), "equals") && strings.EqualFold(params[0].Attr("Type"), "Object")
}

func isHashCodeMethod(m *apex.Node) bool {
	return len(m.ChildrenOf("Parameter")) == 0 && strings.EqualFold(m.Image(), "hashCode")
}
