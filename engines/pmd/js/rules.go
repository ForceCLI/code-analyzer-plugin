package js

// ConsistentReturn ports PMD's ConsistentReturnRule
// (pmd-javascript/.../rule/bestpractices/ConsistentReturnRule.java): it
// returns each function whose own return statements, those whose nearest
// enclosing function is the function, include both a return with a result
// and one without.
func ConsistentReturn(root *Node) []*Node {
	var out []*Node
	var visit func(n *Node)
	visit = func(n *Node) {
		if n.Kind == "FunctionNode" {
			if inconsistentReturns(n) {
				out = append(out, n)
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(root)
	return out
}

func inconsistentReturns(fn *Node) bool {
	var hasResult *bool
	found := false
	var walk func(n *Node)
	walk = func(n *Node) {
		for _, c := range n.Children {
			if found {
				return
			}
			if c.Kind == "FunctionNode" {
				// Its returns belong to that function.
				continue
			}
			if c.Kind == "ReturnStatement" {
				r := c.HasResult()
				if hasResult == nil {
					hasResult = &r
				} else if *hasResult != r {
					found = true
					return
				}
			}
			walk(c)
		}
	}
	walk(fn)
	return found
}
