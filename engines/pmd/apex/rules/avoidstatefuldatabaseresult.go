package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// avoidStatefulDatabaseResult is AvoidStatefulDatabaseResultRule (category
// errorprone): in a class implementing Database.Stateful, an instance
// field that is not transient and whose type contains a Database result
// type.
type avoidStatefulDatabaseResult struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.AvoidStatefulDatabaseResultRule",
		New:   func(Properties) (Rule, error) { return avoidStatefulDatabaseResult{}, nil },
	})
}

var databaseResultTypes = []string{
	"database.leadconvertresult", "database.deleteresult", "database.emptyrecyclebinresult",
	"database.mergeresult", "database.saveresult", "database.undeleteresult", "database.upsertresult",
}

func (avoidStatefulDatabaseResult) Apply(root *apex.Node, ctx *Context) {
	for _, class := range root.DescendantsCrossing("UserClass") {
		stateful := false
		for _, name := range class.ListAttr("InterfaceNames") {
			if strings.EqualFold(name, "database.stateful") {
				stateful = true
			}
		}
		if !stateful {
			continue
		}
		for _, field := range class.Descendants("Field") {
			m := field.Modifiers()
			if m == nil || m.IsStatic() || m.IsTransient() {
				continue
			}
			// A collection of results contains the type name too.
			typ := strings.ToLower(field.Attr("Type"))
			for _, t := range databaseResultTypes {
				if strings.Contains(typ, t) {
					ctx.AddViolation(field)
					break
				}
			}
		}
	}
}
