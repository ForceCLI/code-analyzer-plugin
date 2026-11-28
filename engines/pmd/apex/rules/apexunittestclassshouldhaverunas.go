package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// apexUnitTestClassShouldHaveRunAs is ApexUnitTestClassShouldHaveRunAsRule
// (category bestpractices): a test method of a test class without a
// System.runAs block.
type apexUnitTestClassShouldHaveRunAs struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.ApexUnitTestClassShouldHaveRunAsRule",
		New:   func(Properties) (Rule, error) { return apexUnitTestClassShouldHaveRunAs{}, nil },
	})
}

func (apexUnitTestClassShouldHaveRunAs) Apply(root *apex.Node, ctx *Context) {
	unitTestVisitor{visitMethod: func(method *apex.Node) {
		if isTestNode(method) && !method.HasDescendant("RunAsBlockStatement") {
			ctx.AddViolation(method)
		}
	}}.walk(root)
}
