package rules

import (
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// ncssCountRule is NcssCountRule (category design): a class, interface,
// enum or trigger whose NCSS reaches "classReportLevel", and a method
// whose NCSS reaches "methodReportLevel".
type ncssCountRule struct{ methodLevel, classLevel int }

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.design.NcssCountRule",
		Properties: []PropertyDescriptor{
			{Name: "methodReportLevel", Type: "Integer", Default: "40"},
			{Name: "classReportLevel", Type: "Integer", Default: "500"},
		},
		New: func(p Properties) (Rule, error) {
			return ncssCountRule{methodLevel: p.Int("methodReportLevel"), classLevel: p.Int("classReportLevel")}, nil
		},
	})
}

var printableTypeKinds = map[string]string{
	"UserClass":     "class",
	"UserInterface": "interface",
	"UserEnum":      "enum",
	"UserTrigger":   "trigger",
}

func (r ncssCountRule) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("UserClass", "UserInterface", "UserEnum", "UserTrigger", "Method") {
		if n.Kind == "Method" {
			size := ncssMetric(n)
			if size >= r.methodLevel {
				kind := "method"
				if n.BoolAttr("Constructor") {
					kind = "constructor"
				}
				ctx.AddViolation(n, kind, ncssSignature(n), size, r.methodLevel)
			}
			continue
		}
		size := ncssMetric(n)
		if size >= r.classLevel {
			highest := highestOfMethods(n, ncssMetric)
			// The limit is a String argument, so it has no grouping separators.
			ctx.AddViolation(n, printableTypeKinds[n.Kind], n.Attr("SimpleName"), size,
				strconv.Itoa(r.classLevel)+", highest: "+strconv.Itoa(highest))
		}
	}
}

// ncssSignature is NcssCountRule.displaySignature: the canonical name and
// the parameter types separated by commas without spaces.
func ncssSignature(m *apex.Node) string {
	var types []string
	for _, p := range m.ChildrenOf("Parameter") {
		types = append(types, p.Attr("Type"))
	}
	return m.Attr("CanonicalName") + "(" + strings.Join(types, ",") + ")"
}
