package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// exampleJavaBasedRule is ExampleJavaBasedRule of sfca-pmd-rules 1.0.0
// (com.salesforce.sfca.pmdrules.examples, in the ruleset
// sfca/rulesets/examples.xml, which a configuration can list in
// custom_rulesets): a variable declaration named "foo", reported with the
// variable's name as the message argument.
type exampleJavaBasedRule struct{}

func init() {
	Register(&Definition{
		Class: "com.salesforce.sfca.pmdrules.examples.ExampleJavaBasedRule",
		New:   func(Properties) (Rule, error) { return exampleJavaBasedRule{}, nil },
	})
}

func (exampleJavaBasedRule) Apply(root *apex.Node, ctx *Context) {
	root.Walk(func(n *apex.Node) bool {
		if n.Kind == "VariableDeclaration" && n.Image() == "foo" {
			ctx.AddViolation(n, n.Image())
		}
		return true
	})
}
