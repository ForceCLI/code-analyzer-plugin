package rules

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"
)

// This file ports the metrics of net.sourceforge.pmd.lang.apex.metrics
// (ApexMetrics and the visitors of metrics.internal) and the counting
// bases of the design rules (AbstractCounterCheckRule and
// AbstractNcssCountRule).

// cycloMetric is ApexMetrics.CYCLO: 1 plus the decision points that
// StandardCycloVisitor counts in the node and all its descendants.
func cycloMetric(n *apex.Node) int {
	result := 1
	var visit func(*apex.Node)
	visit = func(x *apex.Node) {
		switch x.Kind {
		case "IfBlockStatement", "ForLoopStatement", "WhileLoopStatement", "DoLoopStatement", "TernaryExpression":
			result += 1 + booleanExpressionComplexity(ownCondition(x))
		case "CatchBlockStatement", "ForEachStatement", "ThrowStatement":
			result++
		}
		for _, c := range x.Children {
			visit(c)
		}
	}
	visit(n)
	return result
}

// ownCondition returns the StandardCondition child of an if block, loop or
// ternary expression, or nil when the statement has none (a for loop
// without a condition).
//
// StandardCycloVisitor takes node.descendants(ASTStandardCondition.class)
// .first() instead. For an if block, a while or do loop and a ternary
// expression the condition is the first child, so both agree. For a for
// loop the first descendant can be the condition of a ternary expression
// in the initializer or of a statement in the body when the loop has no
// condition, and when there is none at all PMD throws a
// NullPointerException; the port does not reproduce either (see
// PORT_NOTES.md, "Upstream bugs not reproduced").
func ownCondition(n *apex.Node) *apex.Node {
	return n.FirstChild("StandardCondition")
}

// booleanExpressionComplexity is ApexMetricsHelper.booleanExpressionComplexity:
// the number of && and || operators in the condition.
func booleanExpressionComplexity(condition *apex.Node) int {
	if condition == nil {
		return 0
	}
	complexity := 0
	for _, b := range condition.Descendants("BooleanExpression") {
		if op := b.Attr("Op"); op == "&&" || op == "||" {
			complexity++
		}
	}
	return complexity
}

// cognitiveState is CognitiveComplexityVisitor.State. op is the current
// boolean operator, "" for none (null in Java).
type cognitiveState struct {
	complexity    int
	nestingLevel  int
	op            string
	methodName    string
	hasMethodName bool
}

func (s *cognitiveState) hybridComplexity() {
	s.complexity++
	s.nestingLevel++
}

func (s *cognitiveState) structureComplexity() {
	s.complexity++
	s.complexity += s.nestingLevel
	s.nestingLevel++
}

func (s *cognitiveState) booleanOperation(op string) {
	if s.op != op {
		if op != "" {
			s.complexity++
		}
		s.op = op
	}
}

// cognitiveMetric is ApexMetrics.COGNITIVE_COMPLEXITY, computed by
// CognitiveComplexityVisitor.
func cognitiveMetric(n *apex.Node) int {
	s := &cognitiveState{}
	var visit func(*apex.Node)
	children := func(x *apex.Node) {
		for _, c := range x.Children {
			visit(c)
		}
	}
	visit = func(x *apex.Node) {
		switch x.Kind {
		case "IfElseBlockStatement":
			hasElse := x.BoolAttr("ElseStatement")
			for _, c := range x.Children {
				// Without an else, the last child is an empty block
				// statement, which is not counted.
				if !hasElse && c.Kind == "BlockStatement" {
					break
				}
				if c.IndexInParent() == 0 {
					s.structureComplexity()
				} else {
					s.hybridComplexity()
				}
				visit(c)
				s.nestingLevel--
			}
		case "ForLoopStatement", "ForEachStatement", "WhileLoopStatement", "CatchBlockStatement",
			"DoLoopStatement", "TernaryExpression", "SwitchStatement":
			s.structureComplexity()
			children(x)
			s.nestingLevel--
		case "BooleanExpression":
			if op := x.Attr("Op"); op == "&&" || op == "||" {
				s.booleanOperation(op)
			}
			children(x)
		case "PrefixExpression":
			if x.Attr("Op") == "!" {
				s.booleanOperation("")
			}
			children(x)
		case "BlockStatement":
			for _, c := range x.Children {
				// A statement ends the current run of boolean operators.
				s.booleanOperation("")
				visit(c)
			}
		case "Method":
			s.methodName = x.Attr("CanonicalName")
			s.hasMethodName = true
			children(x)
		case "MethodCallExpression":
			if s.hasMethodName && x.Attr("MethodName") == s.methodName {
				s.structureComplexity()
			}
			children(x)
		default:
			children(x)
		}
	}
	visit(n)
	return s.complexity
}

// ncssMetric is ApexMetrics.NCSS, computed by
// metrics.internal.NcssVisitor.
func ncssMetric(n *apex.Node) int {
	result := 0
	var visit func(*apex.Node)
	visit = func(x *apex.Node) {
		switch x.Kind {
		case "ForLoopStatement", "ForEachStatement", "DoLoopStatement", "IfBlockStatement",
			"WhileLoopStatement", "BreakStatement", "CatchBlockStatement", "ContinueStatement",
			"ReturnStatement", "ThrowStatement", "SwitchStatement", "ValueWhenBlock", "ElseWhenBlock",
			"TypeWhenBlock", "ExpressionStatement", "Method", "FieldDeclarationStatements",
			"UserClass", "UserInterface", "UserEnum", "UserTrigger":
			result++
		case "IfElseBlockStatement":
			if x.BoolAttr("ElseStatement") {
				result++
			}
		case "TryCatchFinallyBlockStatement":
			if finallyBlock(x) != nil {
				result++
			}
		case "VariableDeclarationStatements":
			// A declaration in a for loop initializer or a type when
			// block does not count.
			if !x.Parent.Is("ForLoopStatement", "TypeWhenBlock") {
				result++
			}
		}
		for _, c := range x.Children {
			visit(c)
		}
	}
	visit(n)
	return result
}

// finallyBlock is ASTTryCatchFinallyBlockStatement.getFinallyBlock: the
// last child when there are at least two children and it is a block.
func finallyBlock(n *apex.Node) *apex.Node {
	if n.NumChildren() >= 2 {
		if last := n.LastChild(); last.Kind == "BlockStatement" {
			return last
		}
	}
	return nil
}

// wmcMetric is ApexMetrics.WEIGHED_METHOD_COUNT: the sum of the
// cyclomatic complexity of the class's methods.
func wmcMetric(class *apex.Node) int {
	sum := 0
	for _, m := range class.ChildrenOf("Method") {
		sum += cycloMetric(m)
	}
	return sum
}

// highestOfMethods is
// (int) MetricsUtil.computeStatistics(metric, node.getMethods()).getMax():
// the highest value of the metric over the methods that are children of
// the type, and ok false when the type has none.
//
// For a type without methods, DoubleSummaryStatistics.getMax returns
// negative infinity, which the cast turns into Integer.MIN_VALUE, and PMD
// reports "highest -2147483648"; callers report 0 instead (see
// PORT_NOTES.md, "Upstream bugs not reproduced").
func highestOfMethods(n *apex.Node, metric func(*apex.Node) int) int {
	highest := math.MinInt
	for _, m := range n.ChildrenOf("Method") {
		if v := metric(m); v > highest {
			highest = v
		}
	}
	if highest == math.MinInt {
		return 0
	}
	return highest
}

// methodOperation is ApexQualifiedName.ofMethod(node).getOperation(): the
// method's image and parameter types, as in "foo(String, Integer)", or for
// a method of a trigger the trigger's name.
func methodOperation(m *apex.Node) string {
	if m.FirstAncestor("UserEnum") == nil {
		if t := m.FirstAncestorMatching((*apex.Node).IsUserClassOrInterface); t != nil && t.Kind == "UserTrigger" {
			return t.Attr("SimpleName")
		}
	}
	var b strings.Builder
	b.WriteString(m.Image())
	b.WriteByte('(')
	for i, p := range m.ChildrenOf("Parameter") {
		if i > 0 {
			b.WriteString(", ")
		}
		b.WriteString(p.Attr("Type"))
	}
	b.WriteByte(')')
	return b.String()
}

// typeQualifiedName is ApexQualifiedName.toString of a type's qualified
// name: the outermost class and, for a nested type, its name after a dot
// (more levels are not printed).
func typeQualifiedName(t *apex.Node) string {
	var classes []string
	cur := t
	for {
		classes = append([]string{cur.Attr("SimpleName")}, classes...)
		parent := cur.FirstAncestor("UserClass")
		if parent == nil {
			break
		}
		cur = parent
	}
	s := classes[0]
	if len(classes) > 1 {
		s += "." + classes[1]
	}
	return s
}

// methodQualifiedName is ApexQualifiedName.toString of
// ASTMethod.getQualifiedName.
func methodQualifiedName(m *apex.Node) string {
	if e := m.FirstAncestor("UserEnum"); e != nil {
		return typeQualifiedName(e) + "#" + methodOperation(m)
	}
	t := m.FirstAncestorMatching((*apex.Node).IsUserClassOrInterface)
	if t.Kind == "UserTrigger" {
		return "trigger." + t.Attr("TargetName") + "#" + t.Attr("SimpleName")
	}
	return typeQualifiedName(t) + "#" + methodOperation(m)
}

// counterCheck is AbstractCounterCheckRule: for each node of the kinds
// that is not ignored, a violation when the metric reaches the property
// "minimum". params gives the message arguments and location the report
// location (the node's when nil).
type counterCheck struct {
	kinds    []string
	minimum  int
	ignored  func(*apex.Node) bool
	metric   func(*apex.Node) int
	params   func(n *apex.Node, metric, limit int) []any
	location func(*apex.Node) (beginLine, beginColumn, endLine, endColumn int)
}

// minimumProperty is CommonPropertyDescriptors.reportLevelProperty with a
// rule's default.
func minimumProperty(def string) PropertyDescriptor {
	return PropertyDescriptor{Name: "minimum", Type: "Integer", Default: def}
}

func (r *counterCheck) Apply(root *apex.Node, ctx *Context) {
	for _, n := range root.DescendantsCrossing(r.kinds...) {
		if r.ignored != nil && r.ignored(n) {
			continue
		}
		metric := r.metric(n)
		if metric < r.minimum {
			continue
		}
		args := []any{metric, r.minimum}
		if r.params != nil {
			args = r.params(n, metric, r.minimum)
		}
		bl, bc, el, ec := n.BeginLine, n.BeginColumn, n.EndLine, n.EndColumn
		if r.location != nil {
			bl, bc, el, ec = r.location(n)
		}
		ctx.AddViolationAt(n, bl, bc, el, ec, "", args...)
	}
}

// lineLengthMetric is AbstractLineLengthCheckRule.getMetric: the number of
// lines of the node minus one; for a top-level class, of the file.
func lineLengthMetric(n *apex.Node) int {
	measured := n
	if n.Kind == "UserClass" && n.Parent != nil && n.Parent.Kind == "ApexFile" {
		measured = n.Parent
	}
	return measured.EndLine - measured.BeginLine
}

// ncssCountMetric is AbstractNcssCountRule.getMetric: the count of its
// NcssVisitor plus one.
func ncssCountMetric(n *apex.Node) int {
	return ncssCount(n) + 1
}

// ncssCount is the NcssVisitor nested in AbstractNcssCountRule, which
// counts differently from metrics.internal.NcssVisitor.
func ncssCount(x *apex.Node) int {
	sum := func() int {
		v := 0
		for _, c := range x.Children {
			v += ncssCount(c)
		}
		return v
	}
	switch x.Kind {
	case "ForLoopStatement", "ForEachStatement", "DoLoopStatement", "IfBlockStatement",
		"WhileLoopStatement", "TryCatchFinallyBlockStatement", "ReturnStatement",
		"ThrowStatement", "UserClass", "UserEnum", "UserInterface":
		return sum() + 1
	case "IfElseBlockStatement":
		return sum() + 2
	case "BreakStatement", "ContinueStatement", "MethodCallExpression", "FieldDeclaration":
		return 1
	}
	return sum()
}
