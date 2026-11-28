package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidHardcodedCredentialsInVarDecls is
// DetectHardcodedCredentialsInVarDecls (AppExchange): as
// AvoidHardcodedCredentialsInFieldDecls, for local variable declarations
// of type String.
type avoidHardcodedCredentialsInVarDecls struct{}

func init() {
	Register(&Definition{
		Class: appExchangeClassPrefix + "DetectHardcodedCredentialsInVarDecls",
		New:   func(Properties) (Rule, error) { return avoidHardcodedCredentialsInVarDecls{}, nil },
	})
}

func (avoidHardcodedCredentialsInVarDecls) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("VariableDeclaration") {
		if isTestBlock(n, ctx.File) {
			continue
		}
		if !strings.EqualFold(n.Attr("Type"), "String") {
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
