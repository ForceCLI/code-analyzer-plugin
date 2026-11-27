package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func isConstructorFunction(node ast.Node) bool {
	if node.Type() != "FunctionExpression" {
		return false
	}
	m, ok := node.GetParent().(*ast.MethodDefinition)
	return ok && m.Kind == "constructor"
}

// isPossibleConstructor reports whether a class heritage may be a
// constructor.
func isPossibleConstructor(node ast.Node) bool {
	if node == nil {
		return false
	}
	switch n := node.(type) {
	case *ast.ClassExpression, *ast.FunctionExpression, *ast.ThisExpression, *ast.MemberExpression, *ast.CallExpression,
		*ast.NewExpression, *ast.ChainExpression, *ast.YieldExpression, *ast.TaggedTemplateExpression, *ast.MetaProperty:
		return true
	case *ast.Identifier:
		return n.Name != "undefined"
	case *ast.AssignmentExpression:
		switch n.Operator {
		case "=", "&&=":
			return isPossibleConstructor(n.Right)
		case "||=", "??=":
			return isPossibleConstructor(n.Left) || isPossibleConstructor(n.Right)
		}
		return false
	case *ast.LogicalExpression:
		if n.Operator == "&&" {
			return isPossibleConstructor(n.Right)
		}
		return isPossibleConstructor(n.Left) || isPossibleConstructor(n.Right)
	case *ast.ConditionalExpression:
		return isPossibleConstructor(n.Alternate) || isPossibleConstructor(n.Consequent)
	case *ast.SequenceExpression:
		return isPossibleConstructor(n.Expressions[len(n.Expressions)-1])
	}
	return false
}

func classSuperClass(node ast.Node) ast.Node {
	switch c := node.(type) {
	case *ast.ClassDeclaration:
		return c.SuperClass
	case *ast.ClassExpression:
		return c.SuperClass
	}
	return nil
}

// constructorSuper ports constructor-super.
func constructorSuper(ctx *linter.RuleContext) linter.Listeners {
	type segmentInfo struct {
		calledInEveryPaths, calledInSomePaths bool
		validNodes                            []ast.Node
	}
	type funcInfo struct {
		upper                                  *funcInfo
		isConstructor, hasExtends, superIsCtor bool
		codePath                               *codepath.CodePath
		currentSegments                        *segmentSet
	}
	var info *funcInfo
	segInfoMap := map[string]*segmentInfo{}
	isCalledInSomePath := func(s *codepath.CodePathSegment) bool {
		return s.Reachable && segInfoMap[s.ID].calledInSomePaths
	}
	hasSegmentBeenSeen := func(s *codepath.CodePathSegment) bool { return segInfoMap[s.ID] != nil }
	isCalledInEveryPath := func(s *codepath.CodePathSegment) bool {
		return s.Reachable && segInfoMap[s.ID].calledInEveryPaths
	}
	seenPrev := func(s *codepath.CodePathSegment) []*codepath.CodePathSegment {
		var seen []*codepath.CodePathSegment
		for _, p := range s.PrevSegments {
			if hasSegmentBeenSeen(p) {
				seen = append(seen, p)
			}
		}
		return seen
	}
	some := func(list []*codepath.CodePathSegment, f func(*codepath.CodePathSegment) bool) bool {
		for _, x := range list {
			if f(x) {
				return true
			}
		}
		return false
	}
	every := func(list []*codepath.CodePathSegment, f func(*codepath.CodePathSegment) bool) bool {
		for _, x := range list {
			if !f(x) {
				return false
			}
		}
		return true
	}
	active := func() bool { return info.isConstructor && info.hasExtends }

	return linter.Listeners{
		"onCodePathStart": func(cp *codepath.CodePath, node ast.Node) {
			next := &funcInfo{upper: info, codePath: cp, currentSegments: &segmentSet{}}
			if isConstructorFunction(node) {
				superClass := classSuperClass(node.GetParent().GetParent().GetParent())
				next.isConstructor = true
				next.hasExtends = superClass != nil
				next.superIsCtor = isPossibleConstructor(superClass)
			}
			info = next
		},
		"onCodePathEnd": func(cp *codepath.CodePath, node ast.Node) {
			hasExtends := info.hasExtends
			info = info.upper
			if !hasExtends {
				return
			}
			returned := cp.ReturnedSegments()
			if !every(returned, isCalledInEveryPath) {
				messageID := "missingAll"
				if some(returned, isCalledInSomePath) {
					messageID = "missingSome"
				}
				ctx.Report(linter.ReportDescriptor{MessageID: messageID, Node: node.GetParent()})
			}
		},
		"onCodePathSegmentStart": func(segment *codepath.CodePathSegment, node ast.Node) {
			info.currentSegments.add(segment)
			if !active() {
				return
			}
			si := &segmentInfo{}
			segInfoMap[segment.ID] = si
			if seen := seenPrev(segment); len(seen) > 0 {
				si.calledInSomePaths = some(seen, isCalledInSomePath)
				si.calledInEveryPaths = every(seen, isCalledInEveryPath)
			}
			// The update of a for loop is reached only from the end of its
			// body, where super() was called if it was called in every path
			// of the body.
			if parent, ok := node.GetParent().(*ast.ForStatement); ok && parent.Update == node {
				si.calledInEveryPaths = true
			}
		},
		"onUnreachableCodePathSegmentStart": func(segment *codepath.CodePathSegment) {
			info.currentSegments.add(segment)
		},
		"onUnreachableCodePathSegmentEnd": func(segment *codepath.CodePathSegment) {
			info.currentSegments.delete(segment)
		},
		"onCodePathSegmentEnd": func(segment *codepath.CodePathSegment) {
			info.currentSegments.delete(segment)
		},
		"onCodePathSegmentLoop": func(from, to *codepath.CodePathSegment) {
			if !active() {
				return
			}
			info.codePath.TraverseSegments(&codepath.TraverseOptions{First: to, Last: from}, func(segment *codepath.CodePathSegment, controller *codepath.TraverseController) {
				si := segInfoMap[segment.ID]
				if si == nil {
					controller.Skip()
					return
				}
				seen := seenPrev(segment)
				calledInSome := some(seen, isCalledInSomePath)
				calledInEvery := every(seen, isCalledInEveryPath)
				si.calledInSomePaths = si.calledInSomePaths || calledInSome
				si.calledInEveryPaths = si.calledInEveryPaths || calledInEvery
				if calledInSome {
					nodes := si.validNodes
					si.validNodes = nil
					for _, n := range nodes {
						ctx.Report(linter.ReportDescriptor{MessageID: "duplicate", Node: n})
					}
				}
			})
		},
		"CallExpression:exit": func(n ast.Node) {
			if !active() {
				return
			}
			node := n.(*ast.CallExpression)
			if node.Callee.Type() != "Super" {
				return
			}
			duplicate := false
			var si *segmentInfo
			for _, segment := range info.currentSegments.list() {
				if segment.Reachable {
					si = segInfoMap[segment.ID]
					duplicate = duplicate || si.calledInSomePaths
					si.calledInSomePaths, si.calledInEveryPaths = true, true
				}
			}
			if si == nil {
				return
			}
			switch {
			case duplicate:
				ctx.Report(linter.ReportDescriptor{MessageID: "duplicate", Node: node})
			case !info.superIsCtor:
				ctx.Report(linter.ReportDescriptor{MessageID: "badSuper", Node: node})
			default:
				si.validNodes = append(si.validNodes, node)
			}
		},
		"ReturnStatement": func(n ast.Node) {
			if !active() || n.(*ast.ReturnStatement).Argument == nil {
				return
			}
			for _, segment := range info.currentSegments.list() {
				if segment.Reachable {
					si := segInfoMap[segment.ID]
					si.calledInSomePaths, si.calledInEveryPaths = true, true
				}
			}
		},
	}
}
