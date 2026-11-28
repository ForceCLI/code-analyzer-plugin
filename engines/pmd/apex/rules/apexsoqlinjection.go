package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexSOQLInjection is ApexSOQLInjectionRule (category security): the
// variables concatenated into the query of Database.query or
// Database.countQuery, and the query variables built by concatenating a
// SELECT literal with unsafe values, unless the variables are of a safe
// type, were assigned a literal or String.escapeSingleQuotes(...), or are
// in a condition.
type apexSOQLInjection struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexSOQLInjectionRule",
		New:   func(Properties) (Rule, error) { return apexSOQLInjection{}, nil },
	})
}

// safeVariableTypes are the types whose values cannot change a query.
var safeVariableTypes = map[string]bool{
	"double": true, "long": true, "decimal": true, "boolean": true, "id": true, "integer": true,
	"sobjecttype": true, "schema.sobjecttype": true, "sobjectfield": true, "schema.sobjectfield": true,
}

func isSafeVariableType(typeName string) bool {
	return safeVariableTypes[strings.ToLower(typeName)]
}

// soqlState holds the sets the Java class keeps in fields for one class.
type soqlState struct {
	safe map[string]bool
	// selects maps a variable holding a SELECT statement to true when it
	// is a literal and to false when it concatenates unsafe values.
	selects map[string]bool
}

func (apexSOQLInjection) Apply(root *apex.Node, ctx *Context) {
	for _, class := range userClasses(root) {
		if isTestMethodOrClass(class) || isSystemLevelClass(class) {
			continue
		}
		s := &soqlState{safe: map[string]bool{}, selects: map[string]bool{}}
		for _, m := range class.Descendants("Method") {
			for _, p := range m.ChildrenOf("Parameter") {
				if isSafeVariableType(p.Attr("Type")) {
					s.safe[fqVariableName(p)] = true
				}
			}
		}
		for _, kind := range []string{"FieldDeclaration", "VariableDeclaration", "AssignmentExpression"} {
			for _, a := range class.Descendants(kind) {
				s.findSanitizedVariables(a)
				s.findSelectContainingVariables(a)
			}
		}
		for _, m := range class.Descendants("MethodCallExpression") {
			if isMethodNameOf(m, "Database", "query") || isMethodNameOf(m, "Database", "countQuery") {
				s.reportStrings(m, ctx)
				s.reportVariables(m, ctx)
			}
		}
	}
}

func (s *soqlState) findSanitizedVariables(n *apex.Node) {
	left := n.FirstChild("VariableExpression")
	literal := n.FirstChild("LiteralExpression")
	right := n.FirstChild("MethodCallExpression")
	if literal != nil && left != nil {
		if literal.BoolAttr("Integer") || literal.BoolAttr("Boolean") || literal.BoolAttr("Double") {
			s.safe[fqVariableName(left)] = true
		}
		if isStringLiteral(literal) {
			if isSelectStatement(literal.Image()) {
				s.selects[fqVariableName(left)] = true
			} else {
				s.safe[fqVariableName(left)] = true
			}
		}
	}
	if right != nil && isMethodNameOf(right, "String", "escapeSingleQuotes") && left != nil {
		s.safe[fqVariableName(left)] = true
	}
	if n.Kind == "VariableDeclaration" && isSafeVariableType(n.Attr("Type")) {
		s.safe[fqVariableName(left)] = true
	}
}

func (s *soqlState) findSelectContainingVariables(n *apex.Node) {
	left := n.FirstChild("VariableExpression")
	right := n.FirstChild("BinaryExpression")
	if left != nil && right != nil {
		s.checkForSelect(left, right)
	}
}

// checkForSelect is recursivelyCheckForSelect.
func (s *soqlState) checkForSelect(variable, n *apex.Node) {
	if right := n.FirstChild("BinaryExpression"); right != nil {
		s.checkForSelect(variable, right)
	}
	safe := false
	if concatenated := n.FirstChild("VariableExpression"); concatenated != nil && s.safe[fqVariableName(concatenated)] {
		safe = true
	}
	if call := n.FirstChild("MethodCallExpression"); call != nil && isMethodNameOf(call, "String", "escapeSingleQuotes") {
		safe = true
	}
	// A concatenation of literals only is safe too.
	if n.Attr("Op") == "+" && len(n.DescendantsMatching(func(d *apex.Node) bool { return d.Kind != "LiteralExpression" }, false)) == 0 {
		safe = true
	}
	literal := n.FirstChild("LiteralExpression")
	if literal != nil {
		if isStringLiteral(literal) && isSelectStatement(literal.Image()) {
			if !safe {
				s.selects[fqVariableName(variable)] = false
			} else {
				s.safe[fqVariableName(variable)] = true
			}
		}
	} else if !safe {
		s.selects[fqVariableName(variable)] = false
	}
}

func (s *soqlState) reportStrings(m *apex.Node, ctx *Context) {
	inConditions := map[*apex.Node]bool{}
	for _, c := range m.Descendants("StandardCondition") {
		for _, v := range c.Descendants("VariableExpression") {
			inConditions[v] = true
		}
	}
	for _, b := range m.ChildrenOf("BinaryExpression") {
		for _, v := range b.Descendants("VariableExpression") {
			name := fqVariableName(v)
			if isLiteral, ok := s.selects[name]; ok && isLiteral {
				continue
			}
			if inConditions[v] || s.safe[name] {
				continue
			}
			parentCall := v.FirstAncestor("MethodCallExpression")
			if !isMethodNameOf(parentCall, "String", "escapeSingleQuotes") && !isMethodNameOf(parentCall, "String", "join") {
				ctx.AddViolation(v)
			}
		}
	}
}

func (s *soqlState) reportVariables(m *apex.Node, ctx *Context) {
	if v := m.FirstChild("VariableExpression"); v != nil {
		if isLiteral, ok := s.selects[fqVariableName(v)]; ok && !isLiteral {
			ctx.AddViolation(v)
		}
	}
}

// isSelectStatement reports whether the pattern "^select[\s]+?.*?$",
// compiled with CASE_INSENSITIVE, matches the whole string: "select" in
// any case, at least one white space character, and no line terminator
// after the white space that follows "select".
func isSelectStatement(s string) bool {
	if !hasPrefixFoldASCII(s, "select") {
		return false
	}
	i := len("select")
	for i < len(s) && isJavaWhitespace(s[i]) {
		i++
	}
	return i > len("select") && !hasJavaLineTerminator(s[i:])
}
