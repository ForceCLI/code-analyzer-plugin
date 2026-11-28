package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexDangerousMethods is ApexDangerousMethodsRule (category security):
// calls of Configuration.disableTriggerCRUDSecurity, and System.debug
// calls with an argument containing a variable whose name looks like a
// secret, unless the variable is a Boolean variable or field.
type apexDangerousMethods struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexDangerousMethodsRule",
		New:   func(Properties) (Rule, error) { return apexDangerousMethods{}, nil },
	})
}

func (apexDangerousMethods) Apply(root *apex.Node, ctx *Context) {
	for _, class := range userClasses(root) {
		if isTestMethodOrClass(class) {
			continue
		}
		// whiteListedVariables: the Boolean fields and variables.
		booleans := map[string]bool{}
		for _, f := range class.Descendants("Field") {
			if strings.EqualFold(f.Attr("Type"), "boolean") {
				booleans[fqVariableName(f)] = true
			}
		}
		for _, d := range class.Descendants("VariableDeclaration") {
			if strings.EqualFold(d.Attr("Type"), "boolean") {
				booleans[fqVariableName(d)] = true
			}
		}
		for _, call := range class.Descendants("MethodCallExpression") {
			if isMethodNameOf(call, "Configuration", "disableTriggerCRUDSecurity") {
				ctx.AddViolation(call)
			}
			if isMethodNameOf(call, "System", "debug") {
				for _, v := range call.Descendants("VariableExpression") {
					if looksLikeSecret(v.Image()) && !booleans[fqVariableName(v)] {
						ctx.AddViolation(call)
					}
				}
			}
		}
	}
}

// secretWords are the words of the rule's pattern
// "^.*?(pass|pwd|crypt|auth|session|token|saml)(?!id|user).*?$".
var secretWords = []string{"pass", "pwd", "crypt", "auth", "session", "token", "saml"}

// looksLikeSecret reports whether the pattern
// "^.*?(pass|pwd|crypt|auth|session|token|saml)(?!id|user).*?$", compiled
// with CASE_INSENSITIVE, matches the whole name: the name contains one of
// the words, in any case of the ASCII letters, not directly followed by
// "id" or "user", and no line terminator (which "." does not match).
func looksLikeSecret(name string) bool {
	if hasJavaLineTerminator(name) {
		return false
	}
	lower := lowerASCII(name)
	for i := range lower {
		for _, w := range secretWords {
			if !strings.HasPrefix(lower[i:], w) {
				continue
			}
			rest := lower[i+len(w):]
			if !strings.HasPrefix(rest, "id") && !strings.HasPrefix(rest, "user") {
				return true
			}
		}
	}
	return false
}
