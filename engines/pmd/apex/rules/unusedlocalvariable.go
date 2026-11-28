package rules

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// unusedLocalVariable is UnusedLocalVariableRule (category bestpractices):
// a local variable whose name (ignoring case) occurs in no variable or
// reference expression of its enclosing block and in no bind variable of
// a SOSL query or of a string passed to Database.query,
// Database.getQueryLocator or Database.countQuery.
type unusedLocalVariable struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.bestpractices.UnusedLocalVariableRule",
		New:   func(Properties) (Rule, error) { return unusedLocalVariable{}, nil },
	})
}

// databaseQueryMethods are the full names of the methods whose string
// arguments are searched for bind variables, in lower case.
var databaseQueryMethods = map[string]bool{
	"database.query": true, "database.getquerylocator": true, "database.countquery": true,
}

// bindingVariable is the pattern (?i):\s*+([_a-z0-9]+) of the Java rule.
// Java's \s is ASCII white space including the vertical tab, and its
// case-insensitive matching is ASCII only, so the classes are written out.
var bindingVariable = regexp.MustCompile(`:[ \t\n\x0B\f\r]*([_a-zA-Z0-9]+)`)

func (unusedLocalVariable) Apply(root *apex.Node, ctx *Context) {
	for _, v := range root.DescendantsCrossing("VariableDeclaration") {
		name := v.Image()
		block := v.FirstAncestor("BlockStatement")
		if block == nil {
			// For example a variable of a trigger body outside a block.
			continue
		}
		if isUsedIn(v, name, block) {
			continue
		}
		bindings := bindingsInSOQLStringLiterals(block)
		for _, sosl := range block.Descendants("SoslExpression") {
			bindings = append(bindings, bindVariables(sosl.Attr("Query"))...)
		}
		lower := strings.ToLower(name)
		used := false
		for _, b := range bindings {
			if b == lower {
				used = true
				break
			}
		}
		if !used {
			ctx.AddViolation(v, name)
		}
	}
}

// isUsedIn reports whether a variable or reference expression of the
// block, other than the children of the declaration, has the name.
func isUsedIn(decl *apex.Node, name string, block *apex.Node) bool {
	usages := append(block.Descendants("VariableExpression"), block.Descendants("ReferenceExpression")...)
	for _, u := range usages {
		if u.Parent == decl {
			continue
		}
		if strings.EqualFold(name, u.Image()) {
			return true
		}
	}
	return false
}

// bindingsInSOQLStringLiterals is findBindingsInSOQLStringLiterals: the
// bind variables of the string literals passed to the Database query
// methods, and of the string literals in the parents of the other uses of
// the variables passed to them.
func bindingsInSOQLStringLiterals(block *apex.Node) []string {
	var literals []string
	for _, call := range block.Descendants("MethodCallExpression") {
		if !databaseQueryMethods[strings.ToLower(call.Attr("FullMethodName"))] {
			continue
		}
		literals = append(literals, stringLiterals(call)...)
		for _, variable := range call.Descendants("VariableExpression") {
			referenced := variable.Image()
			for _, usage := range block.Descendants("VariableExpression") {
				if strings.EqualFold(referenced, usage.Image()) {
					literals = append(literals, stringLiterals(usage.Parent)...)
				}
			}
		}
	}
	var vars []string
	for _, l := range literals {
		vars = append(vars, bindVariables(l)...)
	}
	return vars
}

// stringLiterals returns the images of the string literals below the node.
func stringLiterals(n *apex.Node) []string {
	var out []string
	for _, l := range n.Descendants("LiteralExpression") {
		if l.BoolAttr("String") {
			out = append(out, l.Image())
		}
	}
	return out
}

// bindVariables is extractBindindVars: the names after each colon, in
// lower case.
func bindVariables(query string) []string {
	var vars []string
	for _, m := range bindingVariable.FindAllStringSubmatch(query, -1) {
		vars = append(vars, strings.ToLower(m[1]))
	}
	return vars
}
