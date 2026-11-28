package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// apexSharingViolations is ApexSharingViolationsRule (category security):
// a class without with sharing, without sharing or inherited sharing that
// runs DML, SOQL, SOSL or a Database method, unless the class (for a
// nested class, its outer class) is a test or the class is a Queueable,
// Batchable or InstallHandler. The violation is on the class's modifiers,
// once per class.
type apexSharingViolations struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexSharingViolationsRule",
		New:   func(Properties) (Rule, error) { return apexSharingViolations{}, nil },
	})
}

func (apexSharingViolations) Apply(root *apex.Node, ctx *Context) {
	// localCacheOfReportedNodes
	reported := map[*apex.Node]bool{}
	targets := root.DescendantsMatching(func(n *apex.Node) bool {
		switch n.Kind {
		case "DmlDeleteStatement", "DmlInsertStatement", "DmlMergeStatement", "DmlUndeleteStatement",
			"DmlUpdateStatement", "DmlUpsertStatement", "SoqlExpression", "SoslExpression":
			return true
		case "MethodCallExpression":
			return isAnyDatabaseMethodCall(n)
		}
		return false
	}, true)
	for _, n := range targets {
		class := n.FirstAncestor("UserClass")
		if class == nil {
			// A trigger.
			continue
		}
		testClass := class
		if outer := class.FirstAncestor("UserClass"); outer != nil {
			testClass = outer
		}
		if isTestMethodOrClass(testClass) || isSystemLevelClass(class) || isSharingPresent(class) {
			continue
		}
		report := class
		if m := class.Modifiers(); m != nil {
			report = m
		}
		if !reported[report] {
			reported[report] = true
			ctx.AddViolation(report)
		}
	}
}

func isSharingPresent(class *apex.Node) bool {
	m := class.Modifiers()
	return m.BoolAttr("WithoutSharing") || m.BoolAttr("WithSharing") || m.BoolAttr("InheritedSharing")
}
