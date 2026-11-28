package rules

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// apexXSSFromURLParam is ApexXSSFromURLParamRule (category security):
// values of ApexPages.currentPage().getParameters().get(...) that are
// used without escaping: passed to a method, concatenated, assigned to
// another variable or returned.
type apexXSSFromURLParam struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.security.ApexXSSFromURLParamRule",
		New:   func(Properties) (Rule, error) { return apexXSSFromURLParam{}, nil },
	})
}

var (
	urlParameterMethod = []string{"ApexPages", "currentPage", "getParameters", "get"}
	escapingMethods    = [][]string{
		{"ESAPI", "encoder", "SFDC_HTMLENCODE"},
		{"ESAPI", "encoder", "SFDC_JSENCODE"},
		{"ESAPI", "encoder", "SFDC_JSINHTMLENCODE"},
		{"ESAPI", "encoder", "SFDC_URLENCODE"},
		{"String", "escapeHtml3"},
		{"String", "escapeHtml4"},
		{"String", "escapeXml"},
		{"String", "escapeEcmaScript"},
		// Conversions that leave no room for injection.
		{"Integer", "valueOf"},
		{"Double", "valueOf"},
		{"Boolean", "valueOf"},
		{"ID", "valueOf"},
		// Methods that return a Boolean.
		{"String", "isEmpty"},
		{"String", "isBlank"},
		{"String", "isNotBlank"},
	}
)

// xssURLState holds the variables assigned a URL parameter (the Java
// class's urlParameterStrings).
type xssURLState struct {
	urlParameters map[string]bool
	ctx           *Context
}

// Apply visits the file in document order, as the rule's visitor does:
// it skips test classes and Queueable, Batchable and InstallHandler
// classes with their nested classes, and does not descend into
// assignments, variable and field declarations, method calls and return
// statements. The Java class keeps urlParameterStrings in a field that is
// never cleared, so the variables carry over to the next files PMD's
// thread analyzes; the port keeps them for one file.
func (apexXSSFromURLParam) Apply(root *apex.Node, ctx *Context) {
	s := &xssURLState{urlParameters: map[string]bool{}, ctx: ctx}
	root.Walk(func(n *apex.Node) bool {
		switch n.Kind {
		case "UserClass":
			return !isTestMethodOrClass(n) && !isSystemLevelClass(n)
		case "AssignmentExpression":
			s.findTaintedVariables(n)
			s.processVariableAssignments(n, false)
			return false
		case "VariableDeclaration", "FieldDeclaration":
			s.findTaintedVariables(n)
			s.processVariableAssignments(n, true)
			return false
		case "MethodCallExpression":
			s.processEscapingMethodCalls(n)
			s.processInlineMethodCalls(n, false)
			return false
		case "ReturnStatement":
			s.visitReturn(n)
			return false
		}
		return true
	})
}

func (s *xssURLState) visitReturn(n *apex.Node) {
	if binary := n.FirstChild("BinaryExpression"); binary != nil {
		s.processBinaryExpression(binary)
	}
	if call := n.FirstChild("MethodCallExpression"); call != nil {
		returnType := ""
		if method := n.FirstAncestor("Method"); method != nil {
			returnType = method.Attr("ReturnType")
		}
		if strings.EqualFold(returnType, "string") {
			s.processInlineMethodCalls(call, true)
		}
	}
	variables := n.ChildrenOf("VariableExpression")
	for _, v := range variables {
		if s.urlParameters[fqVariableName(v)] {
			s.ctx.AddViolation(variables[0])
		}
	}
}

func isEscapingMethod(call *apex.Node) bool {
	for _, chain := range escapingMethods {
		if isMethodCallChain(call, chain...) {
			return true
		}
	}
	return false
}

func (s *xssURLState) processInlineMethodCalls(call *apex.Node, nested bool) {
	if inner := call.FirstChild("MethodCallExpression"); inner != nil && !isEscapingMethod(call) {
		s.processInlineMethodCalls(inner, true)
	}
	if isMethodCallChain(call, urlParameterMethod...) && nested {
		s.ctx.AddViolation(call)
	}
}

func (s *xssURLState) findTaintedVariables(n *apex.Node) {
	right := n.FirstChild("MethodCallExpression")
	if right == nil {
		return
	}
	if isMethodCallChain(right, urlParameterMethod...) {
		left := n.FirstChild("VariableExpression")
		isID := n.Kind == "VariableDeclaration" && strings.EqualFold(n.Attr("Type"), "id")
		if left != nil && !isID {
			s.urlParameters[fqVariableName(left)] = true
		}
	}
	s.processEscapingMethodCalls(right)
}

func (s *xssURLState) processEscapingMethodCalls(call *apex.Node) {
	if inner := call.FirstChild("MethodCallExpression"); inner != nil {
		s.processEscapingMethodCalls(inner)
	}
	if v := call.FirstChild("VariableExpression"); v != nil && s.urlParameters[fqVariableName(v)] && !isEscapingMethod(call) {
		s.ctx.AddViolation(v)
	}
}

func (s *xssURLState) processVariableAssignments(n *apex.Node, reverseOrder bool) {
	if call := n.FirstChild("MethodCallExpression"); call != nil {
		isID := n.Kind == "VariableDeclaration" && strings.EqualFold(n.Attr("Type"), "id")
		if !isID {
			s.processInlineMethodCalls(call, false)
		}
	}
	variables := n.ChildrenOf("VariableExpression")
	switch len(variables) {
	case 1:
		// foo + bar
		for _, b := range n.ChildrenOf("BinaryExpression") {
			s.processBinaryExpression(b)
		}
	case 2:
		// foo = bar
		right := variables[1]
		if reverseOrder {
			right = variables[0]
		}
		if s.urlParameters[fqVariableName(right)] {
			s.ctx.AddViolation(right)
		}
	}
}

func (s *xssURLState) processBinaryExpression(n *apex.Node) {
	if nested := n.FirstChild("BinaryExpression"); nested != nil {
		s.processBinaryExpression(nested)
	}
	if call := n.FirstChild("MethodCallExpression"); call != nil {
		s.processInlineMethodCalls(call, true)
	}
	for _, v := range n.ChildrenOf("VariableExpression") {
		if s.urlParameters[fqVariableName(v)] {
			s.ctx.AddViolation(v)
		}
	}
}
