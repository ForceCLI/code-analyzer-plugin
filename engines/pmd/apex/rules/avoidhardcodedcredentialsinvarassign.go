package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// avoidHardcodedCredentialsInVarAssign is
// DetectHardcodedCredentialsInVarAssign (AppExchange): an assignment
// outside test code to a variable whose name contains a potential secret
// name, with string literals as for AvoidHardcodedCredentialsInFieldDecls;
// each literal is one violation on the assigned variable.
//
// The Java rule's visit method does not visit the children of an
// assignment, so the inner assignment of "a = b = 'x'" is not checked;
// the port checks every assignment (see PORT_NOTES.md, "Upstream bugs not
// reproduced").
type avoidHardcodedCredentialsInVarAssign struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DetectHardcodedCredentialsInVarAssign",
		New:   func(Properties) (Rule, error) { return avoidHardcodedCredentialsInVarAssign{}, nil },
	})
}

func (avoidHardcodedCredentialsInVarAssign) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("AssignmentExpression") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		target := n.FirstChild("VariableExpression")
		if target == nil {
			continue
		}
		varName := target.Image()
		token := isAnAuthToken(varName)
		if token == "" {
			continue
		}
		for range hardcodedStringLiterals(n) {
			ctx.AddViolationWithMessage(target, hardcodedCredentialsFoundMessage(varName, token))
		}
	}
}
