package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// visitComplexity walks the tree as CyclomaticComplexityRule and
// CognitiveComplexityRule do: it keeps the names of the enclosing classes
// and whether a trigger encloses the node, calls method for each method
// without visiting the method's children, and calls class for each class
// after its members. opType is the kind of operation PMD names in the
// messages: "trigger" in a trigger, "constructor" when the method's image
// is the name of the innermost enclosing class, else "method".
func visitComplexity(root *apex.Node, method func(m *apex.Node, opType string), class func(c *apex.Node)) {
	var classNames []string
	inTrigger := false
	var visit func(*apex.Node)
	visit = func(n *apex.Node) {
		switch n.Kind {
		case "UserTrigger":
			inTrigger = true
			for _, c := range n.Children {
				visit(c)
			}
			inTrigger = false
			return
		case "UserClass":
			classNames = append(classNames, n.Attr("SimpleName"))
			for _, c := range n.Children {
				visit(c)
			}
			classNames = classNames[:len(classNames)-1]
			class(n)
			return
		case "Method":
			opType := "method"
			if inTrigger {
				opType = "trigger"
			} else if len(classNames) > 0 && n.Image() == classNames[len(classNames)-1] {
				opType = "constructor"
			}
			method(n, opType)
			return
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(root)
}
