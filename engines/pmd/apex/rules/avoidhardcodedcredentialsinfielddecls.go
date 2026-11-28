package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// avoidHardcodedCredentialsInFieldDecls is
// DetectHardcodedCredentialsInFieldDecls (AppExchange): a field outside
// test code whose name contains a potential secret name and whose
// declaration has a string literal that is not a method call argument and
// not an uninteresting string. Each such literal is one violation on the
// field declaration.
type avoidHardcodedCredentialsInFieldDecls struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DetectHardcodedCredentialsInFieldDecls",
		New:   func(Properties) (Rule, error) { return avoidHardcodedCredentialsInFieldDecls{}, nil },
	})
}

func (avoidHardcodedCredentialsInFieldDecls) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("FieldDeclaration") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		varName := n.Image()
		token := isAnAuthToken(varName)
		if token == "" {
			continue
		}
		for range hardcodedStringLiterals(n) {
			ctx.AddViolationWithMessage(n, hardcodedCredentialsFoundMessage(varName, token))
		}
	}
}
