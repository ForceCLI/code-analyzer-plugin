package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// unusedMethod is UnusedMethodRule (category design). PMD reports a method
// when ApexLink, run through ApexMultifileAnalysis on the SFDX project
// named by the language property rootDirectory (environment variable
// PMD_APEX_ROOT_DIRECTORY), finds it unused. Code Analyzer does not set
// the property, and without it the analysis has no issues and the rule
// reports nothing, which is what the port does. The port has no ApexLink.
type unusedMethod struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.design.UnusedMethodRule",
		New:   func(Properties) (Rule, error) { return unusedMethod{}, nil },
	})
}

func (unusedMethod) Apply(*apex.Node, *Context) {}
