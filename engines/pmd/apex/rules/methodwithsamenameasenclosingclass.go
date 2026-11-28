package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// methodWithSameNameAsEnclosingClass is
// MethodWithSameNameAsEnclosingClassRule (category errorprone): a method
// that is not a constructor and has the name of its class, in any case.
type methodWithSameNameAsEnclosingClass struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.MethodWithSameNameAsEnclosingClassRule",
		New:   func(Properties) (Rule, error) { return methodWithSameNameAsEnclosingClass{}, nil },
	})
}

func (methodWithSameNameAsEnclosingClass) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		name := class.Attr("SimpleName")
		for _, m := range class.Descendants("Method") {
			if !m.BoolAttr("Constructor") && strings.EqualFold(m.Image(), name) {
				ctx.AddViolation(m)
			}
		}
	}
}
