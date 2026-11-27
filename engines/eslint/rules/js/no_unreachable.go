package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUnreachable ports no-unreachable.
func noUnreachable(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type constructorInfo struct {
		upper        *constructorInfo
		hasSuperCall bool
	}
	var ctorInfo *constructorInfo
	// The range of consecutive unreachable statements.
	var startNode, endNode linter.Locatable
	contains := func(n linter.Ranged) bool {
		r := n.GetRange()
		return r[0] >= startNode.GetRange()[0] && r[1] <= endNode.GetRange()[1]
	}
	var codePathSegments []*segmentSet
	current := &segmentSet{}
	allUnreachable := func() bool {
		return !current.anyReachable()
	}
	reportIfUnreachable := func(node ast.Node) {
		var nextNode linter.Locatable
		if node != nil && (node.Type() == "PropertyDefinition" || allUnreachable()) {
			if startNode == nil {
				startNode, endNode = node, node
				return
			}
			if contains(node) {
				return
			}
			if before := sc.GetTokenBefore(node); before != nil && contains(before) {
				endNode = node
				return
			}
			nextNode = node
		}
		if startNode != nil {
			ctx.Report(linter.ReportDescriptor{
				MessageID: "unreachableCode",
				Loc:       linter.LocOf(ast.SourceLocation{Start: startNode.GetLoc().Start, End: endNode.GetLoc().End}),
				Node:      startNode,
			})
		}
		startNode, endNode = nextNode, nextNode
	}
	listeners := linter.Listeners{
		"onCodePathStart": func() {
			codePathSegments = append(codePathSegments, current)
			current = &segmentSet{}
		},
		"onCodePathEnd": func() {
			current = codePathSegments[len(codePathSegments)-1]
			codePathSegments = codePathSegments[:len(codePathSegments)-1]
		},
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) { current.add(s) },
		"onUnreachableCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { current.delete(s) },
		"onCodePathSegmentEnd":              func(s *codepath.CodePathSegment) { current.delete(s) },
		"onCodePathSegmentStart":            func(s *codepath.CodePathSegment) { current.add(s) },
		"VariableDeclaration": func(n ast.Node) {
			node := n.(*ast.VariableDeclaration)
			initialized := false
			for _, d := range node.Declarations {
				if d.(*ast.VariableDeclarator).Init != nil {
					initialized = true
				}
			}
			if node.Kind != "var" || initialized {
				reportIfUnreachable(node)
			}
		},
		"Program:exit": func(ast.Node) { reportIfUnreachable(nil) },
		// Instance fields of a derived class are unreachable when the
		// constructor never calls super().
		"MethodDefinition[kind='constructor']": func(ast.Node) {
			ctorInfo = &constructorInfo{upper: ctorInfo}
		},
		"MethodDefinition[kind='constructor']:exit": func(n ast.Node) {
			hasSuperCall := ctorInfo.hasSuperCall
			ctorInfo = ctorInfo.upper
			fn, ok := n.(*ast.MethodDefinition).Value.(*ast.FunctionExpression)
			if !ok || fn.Body == nil {
				return
			}
			classDefinition := n.GetParent().GetParent()
			if classSuperClass(classDefinition) != nil && !hasSuperCall {
				var body []ast.Node
				switch c := classDefinition.(type) {
				case *ast.ClassDeclaration:
					body = c.Body.(*ast.ClassBody).Body
				case *ast.ClassExpression:
					body = c.Body.(*ast.ClassBody).Body
				}
				for _, element := range body {
					if pd, ok := element.(*ast.PropertyDefinition); ok && !pd.Static {
						reportIfUnreachable(element)
					}
				}
			}
		},
		"CallExpression > Super.callee": func(ast.Node) {
			if ctorInfo != nil {
				ctorInfo.hasSuperCall = true
			}
		},
	}
	for _, t := range []string{"BlockStatement", "BreakStatement", "ClassDeclaration", "ContinueStatement", "DebuggerStatement",
		"DoWhileStatement", "ExpressionStatement", "ForInStatement", "ForOfStatement", "ForStatement", "IfStatement",
		"ImportDeclaration", "LabeledStatement", "ReturnStatement", "SwitchStatement", "ThrowStatement", "TryStatement",
		"WhileStatement", "WithStatement", "ExportNamedDeclaration", "ExportDefaultDeclaration", "ExportAllDeclaration"} {
		listeners[t] = reportIfUnreachable
	}
	return listeners
}
