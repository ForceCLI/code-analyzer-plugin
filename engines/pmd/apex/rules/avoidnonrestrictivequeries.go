package rules

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
	"github.com/dlclark/regexp2"
)

// avoidNonRestrictiveQueries is AvoidNonRestrictiveQueriesRule (category
// performance): a SOQL or SOSL query without WHERE or LIMIT, after its
// subqueries are left out. In a test method, only a query that can see
// all data (seeAllData=true on the method's @IsTest, or on the class's
// @IsTest when the method's has no seeAllData) is checked.
type avoidNonRestrictiveQueries struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.performance.AvoidNonRestrictiveQueriesRule",
		New:   func(Properties) (Rule, error) { return avoidNonRestrictiveQueries{}, nil },
	})
}

var (
	// restrictivePattern is RESTRICTIVE_PATTERN. regexp2 decides word
	// boundaries by letters, digits and connector punctuation, as Java does
	// by Character.isLetterOrDigit and '_'; Go's \b only knows ASCII.
	restrictivePattern = regexp2.MustCompile(`\b(where|limit)\b`, regexp2.IgnoreCase)
	// selectOrFindPattern and subQueryPattern are SELECT_OR_FIND_PATTERN
	// and SUB_QUERY_PATTERN with CASE_INSENSITIVE, which folds ASCII
	// letters only.
	selectOrFindPattern = regexp.MustCompile(`(` + asciiFold("select") + javaSpace + `+|` + asciiFold("find") + javaSpace + `+)`)
	subQueryPattern     = regexp.MustCompile(`\(` + javaSpace + `*` + asciiFold("select") + javaSpace + `+[^)]+\)`)
)

func (avoidNonRestrictiveQueries) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing("SoqlExpression", "SoslExpression") {
		typ := "SOQL"
		if n.Kind == "SoslExpression" {
			typ = "SOSL"
		}
		if method := n.FirstAncestor("Method"); method != nil && method.Modifiers().BoolAttr("Test") && !seesAllData(method) {
			continue
		}
		query := subQueryPattern.ReplaceAllLiteralString(n.Attr("Query"), "(replaced_subquery)")
		if !selectOrFindPattern.MatchString(query) {
			continue
		}
		if ok, _ := restrictivePattern.MatchString(query); ok {
			continue
		}
		ctx.AddViolation(n, typ)
	}
}

// seesAllData reports whether a test method can see all data: the
// seeAllData parameter of the method's @IsTest annotation, or else of the
// @IsTest annotation of its class.
//
// PMD takes the class's first annotation whatever its name, so a class
// annotated @SuppressWarnings(...) @IsTest(SeeAllData=true) counts as not
// seeing all data; the port takes the class's @IsTest annotation.
func seesAllData(method *apex.Node) bool {
	if v, ok := seeAllDataOf(isTestAnnotation(method)); ok {
		return v
	}
	if class := method.FirstAncestor("UserClass"); class != nil {
		v, _ := seeAllDataOf(isTestAnnotation(class))
		return v
	}
	return false
}

// isTestAnnotation returns the first @IsTest annotation of a node's
// ModifierNode children, or nil.
func isTestAnnotation(n *apex.Node) *apex.Node {
	for _, m := range n.ChildrenOf("ModifierNode") {
		for _, a := range m.ChildrenOf("Annotation") {
			if strings.EqualFold(a.Attr("Name"), "isTest") {
				return a
			}
		}
	}
	return nil
}

// seeAllDataOf returns the boolean value of the seeAllData parameter of
// an annotation, with ok false when the annotation or the parameter is
// missing.
func seeAllDataOf(annotation *apex.Node) (value, ok bool) {
	if annotation == nil {
		return false, false
	}
	for _, p := range annotation.ChildrenOf("AnnotationParameter") {
		if strings.EqualFold(p.Attr("Name"), "seeAllData") {
			return p.AnnotationParameterBooleanValue(), true
		}
	}
	return false, false
}
