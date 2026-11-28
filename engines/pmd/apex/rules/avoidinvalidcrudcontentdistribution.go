package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidInvalidCrudContentDistribution is
// DetectInvalidCRUDContentDistribution (AppExchange): a call of
// Schema.SObjectType.ContentDistribution.isCreateable, isDeletable,
// isUpdateable or isAccessible outside test code.
//
// As in AvoidUnauthorizedGetSessionIdInApex, the Java rule does not check
// calls below another call; the port checks every call.
type avoidInvalidCrudContentDistribution struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DetectInvalidCRUDContentDistribution",
		New:   func(Properties) (Rule, error) { return avoidInvalidCrudContentDistribution{}, nil },
	})
}

var contentDistributionCrudMethods = []string{
	"Schema.SObjectType.ContentDistribution.isAccessible",
	"Schema.SObjectType.ContentDistribution.isCreateable",
	"Schema.SObjectType.ContentDistribution.isDeletable",
	"Schema.SObjectType.ContentDistribution.isUpdateable",
}

func (avoidInvalidCrudContentDistribution) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("MethodCallExpression") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		name := n.Attr("FullMethodName")
		for _, m := range contentDistributionCrudMethods {
			if strings.EqualFold(name, m) {
				ctx.AddViolationWithMessage(n, "Do not use Schema.DescribeSObjectResult methods to enforce CRUD check on ContentDistribution")
				break
			}
		}
	}
}
