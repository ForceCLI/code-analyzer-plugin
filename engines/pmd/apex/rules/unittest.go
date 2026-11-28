package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// This file ports AbstractApexUnitTestRule, the base of the unit test
// rules of category bestpractices.

// unitTestVisitor holds the visit methods of a unit test rule. A nil
// method is not overridden.
type unitTestVisitor struct {
	// visitTestClass is called for a test class before its children are
	// visited.
	visitTestClass func(class *apex.Node)
	// visitMethod is called for each method the visitor reaches; the
	// method's children are not visited.
	visitMethod func(method *apex.Node)
	// visitCall is called for each method call the visitor reaches; the
	// call's children are not visited.
	visitCall func(call *apex.Node)
}

// walk visits the tree as AbstractApexUnitTestRule's visitor does: from
// the root down, without visiting a class that is not a test class
// (@IsTest or testMethod), so that a nested class is visited only when it
// and its enclosing classes are test classes.
func (v unitTestVisitor) walk(root *apex.Node) {
	root.Walk(func(n *apex.Node) bool {
		switch n.Kind {
		case "UserClass":
			if !isTestNode(n) {
				return false
			}
			if v.visitTestClass != nil {
				v.visitTestClass(n)
			}
		case "Method":
			if v.visitMethod != nil {
				v.visitMethod(n)
				return false
			}
		case "MethodCallExpression":
			if v.visitCall != nil {
				v.visitCall(n)
				return false
			}
		}
		return true
	})
}

// isTestNode is AbstractApexUnitTestRule.isTestMethodOrClass: the node's
// first ModifierNode child is a test (@IsTest or testMethod).
func isTestNode(n *apex.Node) bool {
	m := n.Modifiers()
	return m != nil && m.BoolAttr("Test")
}
