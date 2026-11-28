package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// avoidInterfaceAsMapKey is AvoidInterfaceAsMapKeyRule (category
// errorprone). PMD reports a Map key type that is an interface with an
// abstract implementing class defining equals or hashCode, which it finds
// in the type summaries of ApexLink's multifile analysis
// (ApexMultifileAnalysis.getTypeSummaries). That analysis needs the
// language property rootDirectory (the environment variable
// PMD_APEX_ROOT_DIRECTORY); code-analyzer does not set it, so the type
// summaries are empty and the rule reports no violation. The port has no
// ApexLink and reports no violation either.
type avoidInterfaceAsMapKey struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.AvoidInterfaceAsMapKeyRule",
		New:   func(Properties) (Rule, error) { return avoidInterfaceAsMapKey{}, nil },
	})
}

func (avoidInterfaceAsMapKey) Apply(*apex.Node, *Context) {}
