package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidGetInstanceWithTaint is CustomSettingsGetInstanceMisuse
// (AppExchange): a call <Name>__c.getInstance(x) outside test code, in a
// controller method (see isMethodInvokedInsideAController), whose first
// variable below the call names a parameter of that method
// (case-sensitive).
//
// As in AvoidUnauthorizedGetSessionIdInApex, the Java rule does not check
// calls below another call; the port checks every call.
type avoidGetInstanceWithTaint struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "CustomSettingsGetInstanceMisuse",
		New:   func(Properties) (Rule, error) { return avoidGetInstanceWithTaint{}, nil },
	})
}

func (avoidGetInstanceWithTaint) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("MethodCallExpression") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		if !strings.EqualFold(n.Attr("MethodName"), "getInstance") || n.IntAttr("InputParametersSize") != 1 {
			continue
		}
		parts := javaSplitDot(n.Attr("FullMethodName"))
		if len(parts) != 2 {
			continue
		}
		object := parts[0]
		if !strings.HasSuffix(object, "__c") && !strings.HasSuffix(object, "__C") {
			continue
		}
		if isMethodInvokedInsideAController(n) && getInstanceHighConfidence(n) {
			ctx.AddViolationWithMessage(n, "getInstance() is invoked with tainted parameter")
		}
	}
}

// getInstanceHighConfidence is
// CustomSettingsGetInstanceMisuse.getInstanceHighConfidence and
// DangerousPasswordMethods.isSetPasswordHighConfidence: the first
// variable below the call names a parameter of the enclosing method.
func getInstanceHighConfidence(call *apex.Node) bool {
	method := call.FirstAncestor("Method")
	v := call.FirstDescendant("VariableExpression")
	if v == nil || method == nil {
		return false
	}
	for _, p := range method.ChildrenOf("Parameter") {
		if p.Image() == v.Image() {
			return true
		}
	}
	return false
}

// javaSplitDot is String.split("\\.") : the parts between the dots, with
// trailing empty parts removed.
func javaSplitDot(s string) []string {
	parts := strings.Split(s, ".")
	for len(parts) > 1 && parts[len(parts)-1] == "" {
		parts = parts[:len(parts)-1]
	}
	return parts
}
