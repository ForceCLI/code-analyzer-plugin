package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidChangeProtectionUnprotected is DangerousChangeProtectionMethods
// (AppExchange): a call of FeatureManagement.changeProtection or
// System.FeatureManagement.changeProtection in a controller method (see
// isMethodInvokedInsideAController) with three arguments, the last a
// string literal "Unprotected" in any case.
//
// The Java rule runs on each class with a visitor that also visits the
// nested classes, so a call in a nested class is reported once for each
// enclosing class; the port reports each call once (see PORT_NOTES.md,
// "Upstream bugs not reproduced"). Calls outside classes (in triggers)
// are not checked, as in the Java rule.
type avoidChangeProtectionUnprotected struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DangerousChangeProtectionMethods",
		New:   func(Properties) (Rule, error) { return avoidChangeProtectionUnprotected{}, nil },
	})
}

func (avoidChangeProtectionUnprotected) Apply(root *apex.Node, ctx *Context) {
	for _, n := range callsInClasses(root) {
		name := n.Attr("FullMethodName")
		if !strings.EqualFold(name, "FeatureManagement.changeProtection") && !strings.EqualFold(name, "System.FeatureManagement.changeProtection") {
			continue
		}
		if !isMethodInvokedInsideAController(n) || n.IntAttr("InputParametersSize") != 3 {
			continue
		}
		last := n.LastChild()
		if last == nil || last.Kind != "LiteralExpression" || !last.BoolAttr("String") {
			continue
		}
		if strings.EqualFold(last.Image(), "Unprotected") {
			ctx.AddViolationWithMessage(n, "Object/Custom Permission changed to Unprotected inside a controller")
		}
	}
}

// callsInClasses returns the method calls that have an enclosing class,
// each once: the calls a rule with the target selector
// RuleTargetSelector.forTypes(ASTUserClass.class) and a visitor that
// visits all children reaches.
func callsInClasses(root *apex.Node) []*apex.Node {
	var out []*apex.Node
	for _, n := range root.DescendantsCrossing("MethodCallExpression") {
		if n.FirstAncestor("UserClass") != nil {
			out = append(out, n)
		}
	}
	return out
}
