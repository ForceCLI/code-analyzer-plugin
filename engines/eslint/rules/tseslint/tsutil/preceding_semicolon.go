package tsutil

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var (
	npsBreakOrContinue = map[string]bool{"BreakStatement": true, "ContinueStatement": true}
	npsDeclarations    = map[string]bool{"ExportAllDeclaration": true, "ExportNamedDeclaration": true, "ImportDeclaration": true}
	npsNodeTypeByKw    = map[string]string{"break": "BreakStatement", "continue": "ContinueStatement", "debugger": "DebuggerStatement", "do": "DoWhileStatement", "else": "IfStatement", "return": "ReturnStatement", "yield": "YieldExpression"}
	npsPunctuators     = map[string]bool{"--": true, ";": true, ":": true, "{": true, "++": true, "=>": true}
	npsStatements      = map[string]bool{"DoWhileStatement": true, "ForInStatement": true, "ForOfStatement": true, "ForStatement": true, "IfStatement": true, "WhileStatement": true, "WithStatement": true}
)

// NeedsPrecedingSemicolon is the plugin's needsPrecedingSemicolon
// (util/needsPrecedingSemiColon.js): whether a "(", "[" or "`" inserted
// at node would continue the previous statement without a semicolon. It
// is a copy of an earlier version of ESLint's function, without the
// checks of TypeScript declarations and of a declarator without an
// initializer that astutils.NeedsPrecedingSemicolon (ESLint 9.39) has.
func NeedsPrecedingSemicolon(sc *linter.SourceCode, node ast.Node) bool {
	prevToken := sc.GetTokenBefore(node)
	if prevToken == nil || prevToken.Type == "Punctuator" && npsPunctuators[prevToken.Value] {
		return false
	}
	prevNode := sc.GetNodeByRangeIndex(prevToken.Range[0])
	if prevNode == nil {
		return false
	}
	if astutils.IsClosingParenToken(prevToken) {
		return !npsStatements[prevNode.Type()]
	}
	parentType := func(n ast.Node) string {
		if n == nil || n.GetParent() == nil {
			return ""
		}
		return n.GetParent().Type()
	}
	if astutils.IsClosingBraceToken(prevToken) {
		return prevNode.Type() == "BlockStatement" && parentType(prevNode) == "FunctionExpression" && parentType(prevNode.GetParent()) != "MethodDefinition" ||
			prevNode.Type() == "ClassBody" && parentType(prevNode) == "ClassExpression" ||
			prevNode.Type() == "ObjectExpression"
	}
	if prevNode.GetParent() == nil {
		return false
	}
	if prevToken.Type == "Identifier" || prevToken.Type == "Keyword" {
		if npsBreakOrContinue[parentType(prevNode)] {
			return false
		}
		return prevNode.Type() != npsNodeTypeByKw[prevToken.Value]
	}
	if prevToken.Type == "String" {
		return !npsDeclarations[parentType(prevNode)]
	}
	return true
}
