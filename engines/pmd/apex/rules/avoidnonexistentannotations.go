package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// avoidNonExistentAnnotations is AvoidNonExistentAnnotationsRule (category
// errorprone): an annotation of a class, interface, enum, method, property
// or field that is not one of the annotations Apex knows
// (ASTAnnotation.isResolved).
type avoidNonExistentAnnotations struct{}

func init() {
	Register(&Definition{
		Class: "net.sourceforge.pmd.lang.apex.rule.errorprone.AvoidNonExistentAnnotationsRule",
		New:   func(Properties) (Rule, error) { return avoidNonExistentAnnotations{}, nil },
	})
}

const nonExistentAnnotationMessage = "Use of non existent annotations will lead to broken Apex code which will not compile in the future."

func (avoidNonExistentAnnotations) Apply(root *apex.Node, ctx *Context) {
	root.Walk(func(n *apex.Node) bool {
		switch n.Kind {
		case "UserClass", "UserInterface", "UserEnum":
			checkForNonExistentAnnotation(n, ctx)
			return true
		case "Method", "Property", "Field":
			// The children of these are not visited: a property's
			// accessor methods and field are not checked on their own.
			checkForNonExistentAnnotation(n, ctx)
			return false
		}
		return true
	})
}

func checkForNonExistentAnnotation(n *apex.Node, ctx *Context) {
	m := n.Modifiers()
	if m == nil {
		return
	}
	for _, a := range m.ChildrenOf("Annotation") {
		if !a.BoolAttr("Resolved") {
			ctx.AddViolationWithMessage(n, nonExistentAnnotationMessage)
		}
	}
}
