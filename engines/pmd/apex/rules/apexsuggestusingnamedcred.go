package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexSuggestUsingNamedCred is ApexSuggestUsingNamedCredRule (category
// security): setHeader calls that set the Authorization header to a value
// that does not come from a named credential ("{!$Credential.").
type apexSuggestUsingNamedCred struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexSuggestUsingNamedCredRule",
		New:   func(Properties) (Rule, error) { return apexSuggestUsingNamedCred{}, nil },
	})
}

const credentialPrefix = "{!$Credential."

type namedCredState struct {
	authorization map[string]bool
	credential    map[string]bool
}

func (apexSuggestUsingNamedCred) Apply(root *apex.Node, ctx *Context) {
	for _, class := range userClasses(root) {
		if isTestMethodOrClass(class) {
			continue
		}
		s := &namedCredState{authorization: map[string]bool{}, credential: map[string]bool{}}
		for _, d := range class.Descendants("VariableDeclaration") {
			literal := d.FirstChild("LiteralExpression")
			variable := d.FirstChild("VariableExpression")
			if literal == nil || variable == nil {
				continue
			}
			if isAuthorizationLiteral(literal) {
				s.authorization[fqVariableName(variable)] = true
			}
			if isCredentialLiteral(literal) {
				s.credential[fqVariableName(variable)] = true
			}
		}
		for _, f := range class.Descendants("Field") {
			if f.Attr("Type") != "String" {
				continue
			}
			value, ok := f.FieldValue()
			if ok && strings.EqualFold(value, "Authorization") {
				s.authorization[fqVariableName(f)] = true
			}
			if ok && strings.Contains(value, credentialPrefix) {
				s.credential[fqVariableName(f)] = true
			}
		}
		for _, call := range class.Descendants("MethodCallExpression") {
			if !isMethodName(call, "setHeader") {
				continue
			}
			key, value := call.Child(1), call.Child(2)
			if key == nil || !s.isAuthorizationReference(key) {
				continue
			}
			if value == nil || !s.isCredentialReference(value) {
				ctx.AddViolation(key)
			}
		}
	}
}

func (s *namedCredState) isAuthorizationReference(n *apex.Node) bool {
	switch n.Kind {
	case "LiteralExpression":
		return isAuthorizationLiteral(n)
	case "VariableExpression":
		return s.authorization[fqVariableName(n)]
	case "BinaryExpression":
		// getChild(0) of a binary expression always exists.
		return s.isAuthorizationReference(n.Child(0))
	}
	return false
}

func isAuthorizationLiteral(l *apex.Node) bool {
	return isStringLiteral(l) && strings.EqualFold(l.Image(), "Authorization")
}

func (s *namedCredState) isCredentialReference(n *apex.Node) bool {
	switch n.Kind {
	case "LiteralExpression":
		return isCredentialLiteral(n)
	case "VariableExpression":
		return s.credential[fqVariableName(n)]
	case "BinaryExpression":
		for _, c := range n.Children {
			if s.isCredentialReference(c) {
				return true
			}
		}
	}
	return false
}

func isCredentialLiteral(l *apex.Node) bool {
	return isStringLiteral(l) && strings.Contains(l.Image(), credentialPrefix)
}
