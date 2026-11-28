package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidHardcodedCredentialsInSetPassword is
// DetectHardcodedCredentialsInPasswordMethods (AppExchange): a call of
// setPassword or System.setPassword whose last child is a literal or has
// a literal below it.
type avoidHardcodedCredentialsInSetPassword struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DetectHardcodedCredentialsInPasswordMethods",
		New:   func(Properties) (Rule, error) { return avoidHardcodedCredentialsInSetPassword{}, nil },
	})
}

func (avoidHardcodedCredentialsInSetPassword) Apply(root *apex.Node, ctx *Context) {
	// The Java rule checks Helper.isTestMethodOrClass on the call itself,
	// which has no modifiers, so test code is not left out.
	for _, n := range root.DescendantsCrossing("MethodCallExpression") {
		name := n.Attr("FullMethodName")
		if !strings.EqualFold(name, "setPassword") && !strings.EqualFold(name, "System.setPassword") {
			continue
		}
		last := n.LastChild()
		if last == nil {
			continue
		}
		if last.Kind == "LiteralExpression" || last.HasDescendant("LiteralExpression") {
			ctx.AddViolationWithMessage(n, "setPassword invoked with hardcoded password")
		}
	}
}
