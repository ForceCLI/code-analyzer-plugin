package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// apexInsecureEndpoint is ApexInsecureEndpointRule (category security):
// setEndpoint calls whose argument is an http:// string literal, or a
// variable that was assigned or initialized with one earlier in the file.
type apexInsecureEndpoint struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexInsecureEndpointRule",
		New:   func(Properties) (Rule, error) { return apexInsecureEndpoint{}, nil },
	})
}

// Apply visits the file in document order, as the rule's visitor does.
// The visitor does not descend into assignments, variable and field
// declarations and method calls, so a call inside one of them is not
// checked. The Java class keeps the http variables in a field that is
// never cleared, so they carry over to the next files PMD's thread
// analyzes; the port keeps them for one file.
func (apexInsecureEndpoint) Apply(root *apex.Node, ctx *Context) {
	httpVariables := map[string]bool{}
	findInner := func(n, variable *apex.Node) {
		literal := n.FirstChild("LiteralExpression")
		if literal != nil && variable != nil && isStringLiteral(literal) && isHTTPURL(literal.Image()) {
			httpVariables[fqVariableName(variable)] = true
		}
	}
	runChecks := func(n *apex.Node) {
		if literal := n.FirstChild("LiteralExpression"); isStringLiteral(literal) && isHTTPURL(literal.Image()) {
			ctx.AddViolation(literal)
		}
		if variable := n.FirstChild("VariableExpression"); variable != nil && httpVariables[fqVariableName(variable)] {
			ctx.AddViolation(variable)
		}
	}
	root.Walk(func(n *apex.Node) bool {
		switch n.Kind {
		case "AssignmentExpression", "VariableDeclaration", "FieldDeclaration":
			variable := n.FirstChild("VariableExpression")
			findInner(n, variable)
			if binary := n.FirstChild("BinaryExpression"); binary != nil {
				findInner(binary, variable)
			}
			return false
		case "MethodCallExpression":
			if isMethodName(n, "setEndpoint") {
				if binary := n.FirstChild("BinaryExpression"); binary != nil {
					runChecks(binary)
				}
				runChecks(n)
			}
			return false
		}
		return true
	})
}

// isHTTPURL reports whether the pattern "^http://.+?$", compiled with
// CASE_INSENSITIVE, matches the whole string: it starts with "http://" in
// any case, has at least one more character and has no line terminator.
func isHTTPURL(s string) bool {
	return len(s) > len("http://") && hasPrefixFoldASCII(s, "http://") && !hasJavaLineTerminator(s)
}
