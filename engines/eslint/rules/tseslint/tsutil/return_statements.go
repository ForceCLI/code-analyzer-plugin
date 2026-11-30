package tsutil

import "github.com/microsoft/typescript-go/pkg/tsapi"

// ForEachReturnStatement is the plugin's forEachReturnStatement (a copy
// of TypeScript's): it calls visitor for each return statement of a
// function body, outside nested functions and classes, and stops when
// visitor returns true.
func ForEachReturnStatement(body *tsapi.Node, visitor func(*tsapi.Node) bool) bool {
	var traverse func(node *tsapi.Node) bool
	traverse = func(node *tsapi.Node) bool {
		switch node.Kind {
		case tsapi.KindReturnStatement:
			return visitor(node)
		case tsapi.KindCaseBlock, tsapi.KindBlock, tsapi.KindIfStatement, tsapi.KindDoStatement,
			tsapi.KindWhileStatement, tsapi.KindForStatement, tsapi.KindForInStatement,
			tsapi.KindForOfStatement, tsapi.KindWithStatement, tsapi.KindSwitchStatement,
			tsapi.KindCaseClause, tsapi.KindDefaultClause, tsapi.KindLabeledStatement,
			tsapi.KindTryStatement, tsapi.KindCatchClause:
			return node.ForEachChild(traverse)
		}
		return false
	}
	return traverse(body)
}
