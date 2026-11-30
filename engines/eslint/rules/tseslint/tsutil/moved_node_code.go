package tsutil

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// GetMovedNodeCode is the plugin's getMovedNodeCode: the code of
// nodeToMove for its move to the place of destination, in parentheses
// when the move may change its precedence.
func GetMovedNodeCode(sc *linter.SourceCode, destination, nodeToMove ast.Node) string {
	code := sc.GetText(nodeToMove)
	if IsStrongPrecedenceNode(nodeToMove) || !IsWeakPrecedenceParent(destination) {
		return code
	}
	return "(" + code + ")"
}
