package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidUnauthorizedApiSessionIdInApex is UnauthorizedUseOfApiSessionId
// (AppExchange): a literal outside test code that contains
// "{!API.Session_ID}" in any case.
type avoidUnauthorizedApiSessionIdInApex struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "UnauthorizedUseOfApiSessionId",
		New:   func(Properties) (Rule, error) { return avoidUnauthorizedApiSessionIdInApex{}, nil },
	})
}

func (avoidUnauthorizedApiSessionIdInApex) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("LiteralExpression") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		if strings.Contains(strings.ToUpper(n.Image()), "{!API.SESSION_ID}") {
			ctx.AddViolationWithMessage(n, "Use of API.Session_Id might not be authorized")
		}
	}
}
