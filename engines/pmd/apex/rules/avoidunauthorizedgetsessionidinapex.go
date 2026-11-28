package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidUnauthorizedGetSessionIdInApex is UnauthorizedUseOfGetSessionId
// (AppExchange): a call of UserInfo.getSessionId or
// System.UserInfo.getSessionId outside test code.
//
// The Java rule's visit method does not visit the children of a method
// call, so a call in the arguments or the receiver of another call
// (setHeader('Authorization', 'Bearer ' + UserInfo.getSessionId())) is
// not checked; the port checks every call (see PORT_NOTES.md, "Upstream
// bugs not reproduced").
type avoidUnauthorizedGetSessionIdInApex struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "UnauthorizedUseOfGetSessionId",
		New:   func(Properties) (Rule, error) { return avoidUnauthorizedGetSessionIdInApex{}, nil },
	})
}

func (avoidUnauthorizedGetSessionIdInApex) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("MethodCallExpression") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		name := n.Attr("FullMethodName")
		if strings.EqualFold(name, "UserInfo.getSessionId") || strings.EqualFold(name, "System.UserInfo.getSessionId") {
			ctx.AddViolationWithMessage(n, "User of UserInfo.getSessionId might not be authorized")
		}
	}
}
