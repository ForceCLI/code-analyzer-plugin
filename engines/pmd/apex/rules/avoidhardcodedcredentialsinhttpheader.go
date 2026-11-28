package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidHardcodedCredentialsInHttpHeader is
// DetectHardcodedCredentialsInHttpRequests (AppExchange): a call
// setHeader(name, value) outside test code whose value has an interesting
// string literal (before any literal with a "{!$Credential." merge field)
// and whose name has a literal, or a variable, that contains an
// authentication word (SecretsInPackageUtils.AUTH_FIELD_MAPPINGS_LIST).
// A call can have one violation for the literals of the name and one for
// its variables.
//
// The Java rule's visit method does not visit the children of a call that
// is not setHeader; the port checks every call (see
// AvoidUnauthorizedGetSessionIdInApex).
type avoidHardcodedCredentialsInHttpHeader struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DetectHardcodedCredentialsInHttpRequests",
		New:   func(Properties) (Rule, error) { return avoidHardcodedCredentialsInHttpHeader{}, nil },
	})
}

const hardcodedSecretInHttpHeader = "Potentially hardcoded secret found in HTTP request header"

func (avoidHardcodedCredentialsInHttpHeader) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("MethodCallExpression") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		if !strings.EqualFold(n.Attr("MethodName"), "setHeader") || n.IntAttr("InputParametersSize") != 2 {
			continue
		}
		ref := n.FirstChild("ReferenceExpression")
		if ref == nil {
			ref = n.FirstChild("EmptyReferenceExpression")
		}
		if ref == nil {
			continue
		}
		first := ref.NextSibling()
		if first == nil {
			continue
		}
		second := first.NextSibling()
		if second == nil {
			continue
		}
		valid := false
		for _, l := range second.DescendantsOrSelf("LiteralExpression") {
			if !l.BoolAttr("String") {
				continue
			}
			value := l.Image()
			if javaStrip(value) == "" || notAnInterestingString(value) {
				continue
			}
			valid = !strings.Contains(value, "{!$Credential.")
			break
		}
		if !valid {
			continue
		}
		for _, l := range first.DescendantsOrSelf("LiteralExpression") {
			if isAPartialMatchInList(l.Image(), authFieldMappings) {
				ctx.AddViolationWithMessage(n, hardcodedSecretInHttpHeader)
				break
			}
		}
		for _, v := range first.DescendantsOrSelf("VariableExpression") {
			if isAPartialMatchInList(v.Image(), authFieldMappings) {
				ctx.AddViolationWithMessage(n, hardcodedSecretInHttpHeader)
				break
			}
		}
	}
}
