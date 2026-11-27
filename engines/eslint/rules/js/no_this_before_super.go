package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noThisBeforeSuper ports no-this-before-super.
func noThisBeforeSuper(ctx *linter.RuleContext) linter.Listeners {
	type segmentInfo struct {
		superCalled  bool
		invalidNodes []ast.Node
	}
	type funcInfo struct {
		upper                     *funcInfo
		isConstructor, hasExtends bool
		codePath                  *codepath.CodePath
		currentSegments           *segmentSet
	}
	var info *funcInfo
	segInfoMap := map[string]*segmentInfo{}
	isCalled := func(s *codepath.CodePathSegment) bool {
		if !s.Reachable {
			return true
		}
		si := segInfoMap[s.ID]
		return si != nil && si.superCalled
	}
	inDerivedConstructor := func() bool { return info != nil && info.isConstructor && info.hasExtends }
	everyPrevCalled := func(s *codepath.CodePathSegment) bool {
		if len(s.PrevSegments) == 0 {
			return false
		}
		for _, p := range s.PrevSegments {
			if !isCalled(p) {
				return false
			}
		}
		return true
	}
	isBeforeCallOfSuper := func() bool {
		if !inDerivedConstructor() {
			return false
		}
		for _, s := range info.currentSegments.list() {
			if !isCalled(s) {
				return true
			}
		}
		return false
	}
	setInvalid := func(node ast.Node) {
		for _, s := range info.currentSegments.list() {
			if s.Reachable {
				segInfoMap[s.ID].invalidNodes = append(segInfoMap[s.ID].invalidNodes, node)
			}
		}
	}
	return linter.Listeners{
		"onCodePathStart": func(cp *codepath.CodePath, node ast.Node) {
			next := &funcInfo{upper: info, codePath: cp, currentSegments: &segmentSet{}}
			if isConstructorFunction(node) {
				superClass := classSuperClass(node.GetParent().GetParent().GetParent())
				next.isConstructor = true
				next.hasExtends = superClass != nil && !astutils.IsNullOrUndefined(superClass)
			}
			info = next
		},
		"onCodePathEnd": func(cp *codepath.CodePath) {
			isDerivedClass := info.hasExtends
			info = info.upper
			if !isDerivedClass {
				return
			}
			reported := map[ast.Node]bool{}
			cp.TraverseSegments(nil, func(segment *codepath.CodePathSegment, controller *codepath.TraverseController) {
				si := segInfoMap[segment.ID]
				if si == nil {
					return
				}
				for _, n := range si.invalidNodes {
					if reported[n] {
						continue
					}
					reported[n] = true
					kind := "this"
					if n.Type() == "Super" {
						kind = "super"
					}
					ctx.Report(linter.ReportDescriptor{MessageID: "noBeforeSuper", Node: n, Data: map[string]any{"kind": kind}})
				}
				if si.superCalled {
					controller.Skip()
				}
			})
		},
		"onCodePathSegmentStart": func(segment *codepath.CodePathSegment) {
			info.currentSegments.add(segment)
			if !inDerivedConstructor() {
				return
			}
			segInfoMap[segment.ID] = &segmentInfo{superCalled: everyPrevCalled(segment)}
		},
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) { info.currentSegments.add(s) },
		"onUnreachableCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"onCodePathSegmentEnd":              func(s *codepath.CodePathSegment) { info.currentSegments.delete(s) },
		"onCodePathSegmentLoop": func(from, to *codepath.CodePathSegment) {
			if !inDerivedConstructor() {
				return
			}
			info.codePath.TraverseSegments(&codepath.TraverseOptions{First: to, Last: from}, func(segment *codepath.CodePathSegment, controller *codepath.TraverseController) {
				si := segInfoMap[segment.ID]
				if si == nil {
					si = &segmentInfo{}
				}
				if si.superCalled {
					controller.Skip()
				} else if everyPrevCalled(segment) {
					si.superCalled = true
				}
				segInfoMap[segment.ID] = si
			})
		},
		"ThisExpression": func(node ast.Node) {
			if isBeforeCallOfSuper() {
				setInvalid(node)
			}
		},
		"Super": func(node ast.Node) {
			if !astutils.IsCallee(node) && isBeforeCallOfSuper() {
				setInvalid(node)
			}
		},
		"CallExpression:exit": func(n ast.Node) {
			if n.(*ast.CallExpression).Callee.Type() == "Super" && isBeforeCallOfSuper() {
				for _, s := range info.currentSegments.list() {
					if s.Reachable {
						segInfoMap[s.ID].superCalled = true
					}
				}
			}
		},
		"Program:exit": func(ast.Node) { segInfoMap = map[string]*segmentInfo{} },
	}
}
