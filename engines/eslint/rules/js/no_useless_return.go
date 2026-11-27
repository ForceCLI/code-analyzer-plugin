package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isInFinally(node ast.Node) bool {
	for current := node; current != nil && current.GetParent() != nil && !astutils.IsFunction(current); current = current.GetParent() {
		if t, ok := current.GetParent().(*ast.TryStatement); ok && t.Finalizer == current {
			return true
		}
	}
	return false
}

func removeNode(list []ast.Node, node ast.Node) []ast.Node {
	for i, n := range list {
		if n == node {
			return append(list[:i:i], list[i+1:]...)
		}
	}
	return list
}

// noUselessReturn ports no-useless-return.
func noUselessReturn(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type segmentInfo struct {
		uselessReturns []ast.Node
		returned       bool
	}
	type scopeInfo struct {
		upper                       *scopeInfo
		uselessReturns              []ast.Node
		traversedTryBlockStatements []ast.Node
		currentSegments             *segmentSet
	}
	segmentInfoMap := map[*codepath.CodePathSegment]*segmentInfo{}
	var info *scopeInfo
	isReturned := func(s *codepath.CodePathSegment) bool {
		si := segmentInfoMap[s]
		return si == nil || si.returned
	}
	var getUselessReturns func(useless []ast.Node, prevSegments []*codepath.CodePathSegment, traversed map[*codepath.CodePathSegment]bool) []ast.Node
	getUselessReturns = func(useless []ast.Node, prevSegments []*codepath.CodePathSegment, traversed map[*codepath.CodePathSegment]bool) []ast.Node {
		if traversed == nil {
			traversed = map[*codepath.CodePathSegment]bool{}
		}
		for _, segment := range prevSegments {
			if !segment.Reachable {
				if !traversed[segment] {
					traversed[segment] = true
					var returned []*codepath.CodePathSegment
					for _, p := range segment.AllPrevSegments {
						if isReturned(p) {
							returned = append(returned, p)
						}
					}
					useless = getUselessReturns(useless, returned, traversed)
				}
				continue
			}
			if si := segmentInfoMap[segment]; si != nil {
				useless = append(useless, si.uselessReturns...)
			}
		}
		return useless
	}
	var markUsed func(segment *codepath.CodePathSegment, usedUnreachable map[*codepath.CodePathSegment]bool)
	markUsed = func(segment *codepath.CodePathSegment, usedUnreachable map[*codepath.CodePathSegment]bool) {
		if !segment.Reachable {
			usedUnreachable[segment] = true
			var prevs []*codepath.CodePathSegment
			for _, p := range segment.AllPrevSegments {
				if isReturned(p) && !usedUnreachable[p] {
					prevs = append(prevs, p)
				}
			}
			for _, p := range prevs {
				markUsed(p, usedUnreachable)
			}
			return
		}
		si := segmentInfoMap[segment]
		if si == nil {
			return
		}
		var kept []ast.Node
		for _, node := range si.uselessReturns {
			// A return inside a try block may be needed to skip the code
			// after the try statement.
			inTryBlock := false
			r := node.GetRange()
			for _, block := range info.traversedTryBlockStatements {
				br := block.GetRange()
				if r[0] >= br[0] && r[1] <= br[1] {
					inTryBlock = true
					break
				}
			}
			if inTryBlock {
				kept = append(kept, node)
				continue
			}
			info.uselessReturns = removeNode(info.uselessReturns, node)
		}
		si.uselessReturns = kept
	}
	markCurrentSegmentsAsUsed := func(ast.Node) {
		for _, s := range info.currentSegments.list() {
			markUsed(s, map[*codepath.CodePathSegment]bool{})
		}
	}
	listeners := linter.Listeners{
		"onCodePathStart": func() {
			info = &scopeInfo{upper: info, currentSegments: &segmentSet{}}
		},
		"onCodePathEnd": func() {
			for _, n := range info.uselessReturns {
				node := n
				ctx.Report(linter.ReportDescriptor{
					Node:      node,
					Loc:       linter.LocOf(node.GetLoc()),
					MessageID: "unnecessaryReturn",
					Fix: func(f *linter.RuleFixer) []linter.Fix {
						if astutils.StatementListParents[node.GetParent().Type()] && len(sc.GetCommentsInside(node)) == 0 {
							// The enclosing function is retained so that
							// other fixes cannot make the return
							// necessary in the same pass.
							return linter.Fixes(astutils.NewFixTracker(f, sc).RetainEnclosingFunction(node).Remove(node))
						}
						return nil
					},
				})
			}
			info = info.upper
		},
		// A segment starts with the useless returns of the segments
		// before it; a statement in the segment makes them useful.
		"onCodePathSegmentStart": func(s *codepath.CodePathSegment) {
			info.currentSegments.add(s)
			segmentInfoMap[s] = &segmentInfo{uselessReturns: getUselessReturns(nil, s.AllPrevSegments, nil)}
		},
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) { info.currentSegments.add(s) },
		"onUnreachableCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"onCodePathSegmentEnd":              func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"ReturnStatement": func(n ast.Node) {
			node := n.(*ast.ReturnStatement)
			if node.Argument != nil {
				markCurrentSegmentsAsUsed(n)
			}
			if node.Argument != nil || astutils.IsInLoop(node) || isInFinally(node) || !info.currentSegments.anyReachable() {
				return
			}
			for _, s := range info.currentSegments.list() {
				if si := segmentInfoMap[s]; si != nil {
					si.uselessReturns = append(si.uselessReturns, node)
					si.returned = true
				}
			}
			info.uselessReturns = append(info.uselessReturns, node)
		},
		"TryStatement > BlockStatement.block:exit": func(node ast.Node) {
			info.traversedTryBlockStatements = append(info.traversedTryBlockStatements, node)
		},
		"TryStatement:exit": func(ast.Node) {
			if l := len(info.traversedTryBlockStatements); l > 0 {
				info.traversedTryBlockStatements = info.traversedTryBlockStatements[:l-1]
			}
		},
	}
	for _, t := range []string{"ClassDeclaration", "ContinueStatement", "DebuggerStatement", "DoWhileStatement", "EmptyStatement",
		"ExpressionStatement", "ForInStatement", "ForOfStatement", "ForStatement", "IfStatement", "ImportDeclaration",
		"LabeledStatement", "SwitchStatement", "ThrowStatement", "TryStatement", "VariableDeclaration", "WhileStatement",
		"WithStatement", "ExportNamedDeclaration", "ExportDefaultDeclaration", "ExportAllDeclaration"} {
		listeners[t] = markCurrentSegmentsAsUsed
	}
	return listeners
}
