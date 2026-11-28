package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexOpenRedirect is ApexOpenRedirectRule (category security): a variable
// as first argument of new PageReference(...), directly or in a
// concatenation, unless it was assigned a string literal (first operand)
// or is a String field with a literal value.
type apexOpenRedirect struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexOpenRedirectRule",
		New:   func(Properties) (Rule, error) { return apexOpenRedirect{}, nil },
	})
}

func (apexOpenRedirect) Apply(root *apex.Node, ctx *Context) {
	for _, class := range userClasses(root) {
		if isTestMethodOrClass(class) || isSystemLevelClass(class) {
			continue
		}
		// listOfStringLiteralVariables
		literals := map[string]bool{}
		for _, a := range class.Descendants("AssignmentExpression") {
			findSafeLiterals(a, literals)
		}
		for _, d := range class.Descendants("VariableDeclaration") {
			findSafeLiterals(d, literals)
		}
		for _, f := range class.Descendants("Field") {
			findSafeLiterals(f, literals)
		}
		for _, newObj := range class.Descendants("NewObjectExpression") {
			if method := newObj.FirstAncestor("Method"); method != nil && isTestMethodOrClass(method) {
				continue
			}
			if strings.EqualFold(newObj.Attr("Type"), "PageReference") {
				pageReferenceValue(newObj, literals, ctx)
			}
		}
	}
}

func findSafeLiterals(n *apex.Node, literals map[string]bool) {
	if binary := n.FirstChild("BinaryExpression"); binary != nil {
		findSafeLiterals(binary, literals)
	}
	literal := n.FirstChild("LiteralExpression")
	if literal != nil {
		if literal.IndexInParent() != 0 {
			return
		}
		switch n.Kind {
		case "VariableDeclaration":
			addLiteralVariable(n.FirstChild("VariableExpression"), literals)
		case "BinaryExpression":
			if d := n.FirstAncestor("VariableDeclaration"); d != nil {
				addLiteralVariable(d.FirstChild("VariableExpression"), literals)
			}
			if a := n.FirstAncestor("AssignmentExpression"); a != nil {
				addLiteralVariable(a.FirstChild("VariableExpression"), literals)
			}
		}
		return
	}
	if n.Kind == "Field" && strings.EqualFold(n.Attr("Type"), "String") {
		if _, ok := n.FieldValue(); ok {
			literals[fqVariableName(n)] = true
		}
	}
}

func addLiteralVariable(v *apex.Node, literals map[string]bool) {
	if v != nil {
		literals[fqVariableName(v)] = true
	}
}

// pageReferenceValue is getObjectValue: the variables that are the first
// child of the PageReference constructor or of a concatenation in it.
func pageReferenceValue(n *apex.Node, literals map[string]bool, ctx *Context) {
	for _, v := range n.ChildrenOf("VariableExpression") {
		if v.IndexInParent() == 0 && !literals[fqVariableName(v)] {
			ctx.AddViolation(v)
		}
	}
	for _, b := range n.ChildrenOf("BinaryExpression") {
		pageReferenceValue(b, literals, ctx)
	}
}
