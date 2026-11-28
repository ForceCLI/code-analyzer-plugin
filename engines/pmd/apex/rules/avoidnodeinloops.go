package rules

import "github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex"

// This file ports AbstractAvoidNodeInLoopsRule, the base of
// OperationWithHighCostInLoopRule and OperationWithLimitsInLoopRule.

// checkNodeInLoop is checkForViolation: the node is reported when it is
// inside a loop and is not a direct child of a return statement, whose
// return leaves the loop.
func checkNodeInLoop(n *apex.Node, ctx *Context) {
	if insideLoop(n) && (n.Parent == nil || n.Parent.Kind != "ReturnStatement") {
		ctx.AddViolation(n)
	}
}

// insideLoop reports whether an ancestor of the node runs it more than
// once: the block of a for-each statement (not its iterated expression),
// or a do, while or for loop.
func insideLoop(n *apex.Node) bool {
	for p := n.Parent; p != nil; p = p.Parent {
		if p.Kind == "BlockStatement" && p.Parent != nil && p.Parent.Kind == "ForEachStatement" {
			return true
		}
		if p.Is("DoLoopStatement", "WhileLoopStatement", "ForLoopStatement") {
			return true
		}
	}
	return false
}
