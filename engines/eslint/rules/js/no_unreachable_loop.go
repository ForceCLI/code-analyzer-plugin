package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// isLoopingTarget reports whether node is where a loop continues: the
// segment that starts at it is the target of the loop's back edge.
func isLoopingTarget(node ast.Node) bool {
	parent := node.GetParent()
	switch p := parent.(type) {
	case *ast.WhileStatement:
		return node == p.Test
	case *ast.DoWhileStatement:
		return node == p.Body
	case *ast.ForStatement:
		target := p.Update
		if target == nil {
			target = p.Test
		}
		if target == nil {
			target = p.Body
		}
		return node == target
	case *ast.ForInStatement:
		return node == p.Left
	case *ast.ForOfStatement:
		return node == p.Left
	}
	return false
}

// noUnreachableLoop ports no-unreachable-loop.
func noUnreachableLoop(ctx *linter.RuleContext) linter.Listeners {
	ignored := map[string]bool{}
	if list, ok := ctx.ObjectOption(0)["ignore"].([]any); ok {
		for _, t := range list {
			if s, ok := t.(string); ok {
				ignored[s] = true
			}
		}
	}
	var loopTypes []string
	for _, t := range []string{"WhileStatement", "DoWhileStatement", "ForStatement", "ForInStatement", "ForOfStatement"} {
		if !ignored[t] {
			loopTypes = append(loopTypes, t)
		}
	}
	loopsByTargetSegments := map[*codepath.CodePathSegment]ast.Node{}
	var loopsToReport []ast.Node
	removeLoop := func(loop ast.Node) {
		for i, l := range loopsToReport {
			if l == loop {
				loopsToReport = append(loopsToReport[:i:i], loopsToReport[i+1:]...)
				return
			}
		}
	}
	var codePathSegments []*segmentSet
	current := &segmentSet{}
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
		"onCodePathSegmentStart": func(s *codepath.CodePathSegment, node ast.Node) {
			current.add(s)
			if isLoopingTarget(node) {
				loopsByTargetSegments[s] = node.GetParent()
			}
		},
		"onCodePathSegmentLoop": func(_ *codepath.CodePathSegment, to *codepath.CodePathSegment, node ast.Node) {
			loop := loopsByTargetSegments[to]
			if (loop != nil && node == loop) || node.Type() == "ContinueStatement" {
				removeLoop(loop)
			}
		},
		"Program:exit": func(ast.Node) {
			for _, node := range loopsToReport {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "invalid"})
			}
		},
	}
	if len(loopTypes) > 0 {
		listeners[strings.Join(loopTypes, ",")] = func(node ast.Node) {
			if current.anyReachable() {
				for _, l := range loopsToReport {
					if l == node {
						return
					}
				}
				loopsToReport = append(loopsToReport, node)
			}
		}
	}
	return listeners
}
