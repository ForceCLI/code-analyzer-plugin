package js

import (
	"sort"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// extractIdentifiersFromPattern returns the identifiers that a pattern
// assigns.
func extractIdentifiersFromPattern(pattern ast.Node) []*ast.Identifier {
	switch p := pattern.(type) {
	case *ast.Identifier:
		return []*ast.Identifier{p}
	case *ast.ObjectPattern:
		var ids []*ast.Identifier
		for _, property := range p.Properties {
			if prop, ok := property.(*ast.Property); ok {
				ids = append(ids, extractIdentifiersFromPattern(prop.Value)...)
			} else {
				ids = append(ids, extractIdentifiersFromPattern(property)...)
			}
		}
		return ids
	case *ast.ArrayPattern:
		var ids []*ast.Identifier
		for _, element := range p.Elements {
			if element != nil {
				ids = append(ids, extractIdentifiersFromPattern(element)...)
			}
		}
		return ids
	case *ast.RestElement:
		return extractIdentifiersFromPattern(p.Argument)
	case *ast.AssignmentPattern:
		return extractIdentifiersFromPattern(p.Left)
	}
	return nil
}

// innermostScope ports getInnermostScope of eslint-utils.
func innermostScope(initial *scope.Scope, node ast.Node) *scope.Scope {
	location := node.GetRange()[0]
	s := initial
	for found := true; found; {
		found = false
		for _, child := range s.ChildScopes {
			r := child.Block.GetRange()
			if r[0] <= location && location < r[1] {
				s, found = child, true
				break
			}
		}
	}
	return s
}

// findVariableOfIdentifier ports findVariable of eslint-utils for an
// identifier node.
func findVariableOfIdentifier(initial *scope.Scope, id *ast.Identifier) *scope.Variable {
	for s := innermostScope(initial, id); s != nil; s = s.Upper {
		if v := s.Set[id.Name]; v != nil {
			return v
		}
	}
	return nil
}

func rangeContains(outer, inner ast.Range) bool {
	return outer[0] <= inner[0] && inner[1] <= outer[1]
}

type uselessAssignment struct {
	variable   *scope.Variable
	identifier *ast.Identifier
	expression ast.Node
	segments   []*codepath.CodePathSegment
}

func (a *uselessAssignment) inSegment(s *codepath.CodePathSegment) bool {
	for _, x := range a.segments {
		if x == s {
			return true
		}
	}
	return false
}

// isIdentifierEvaluatedAfterAssignment reports whether identifier is
// evaluated after the assignment's value is assigned.
func isIdentifierEvaluatedAfterAssignment(a *uselessAssignment, identifier ast.Node) bool {
	if identifier.GetRange()[0] < a.identifier.GetRange()[1] {
		return false
	}
	// In `x = x + 1` the x on the right side is read before the
	// assignment.
	if a.expression != nil && rangeContains(a.expression.GetRange(), identifier.GetRange()) {
		return false
	}
	return true
}

// isIdentifierUsedBetweenAssignedAndEqualSign reports whether identifier
// is between the assigned identifier and the value, as in `({ a = a } = obj)`.
func isIdentifierUsedBetweenAssignedAndEqualSign(a *uselessAssignment, identifier ast.Node) bool {
	if a.expression == nil {
		return false
	}
	return a.identifier.GetRange()[1] <= identifier.GetRange()[0] && identifier.GetRange()[1] <= a.expression.GetRange()[0]
}

// noUselessAssignment ports no-useless-assignment.
func noUselessAssignment(ctx *linter.RuleContext) linter.Listeners {
	sc := ctx.SourceCode
	type segmentInfo struct{ first, last ast.Node }
	type scopeFrame struct {
		upper              *scopeFrame
		scope              *scope.Scope
		segments           map[*codepath.CodePathSegment]*segmentInfo
		currentSegments    *segmentSet
		variables          []*scope.Variable
		assignments        map[*scope.Variable][]*uselessAssignment
		tryStatementBlocks []ast.Node
	}
	var stack *scopeFrame
	codePathStartScopes := map[*scope.Scope]bool{}
	getCodePathStartScope := func(s *scope.Scope) *scope.Scope {
		for t := s; t != nil; t = t.Upper {
			if codePathStartScopes[t] {
				return t
			}
		}
		return nil
	}

	verify := func(target *scopeFrame) {
		isIdentifierUsedInSegment := func(segment *codepath.CodePathSegment, identifier ast.Node) bool {
			info := target.segments[segment]
			return info != nil && info.first != nil && info.last != nil &&
				info.first.GetRange()[0] <= identifier.GetRange()[0] && identifier.GetRange()[1] <= info.last.GetRange()[1]
		}
		type subsequent struct {
			segment    *codepath.CodePathSegment
			assignment *uselessAssignment
		}
		verifyAssignmentIsUsed := func(targetAssignment *uselessAssignment, all []*uselessAssignment) {
			for _, block := range target.tryStatementBlocks {
				if rangeContains(block.GetRange(), targetAssignment.identifier.GetRange()) {
					return
				}
			}
			// The segments after the assignment, computed lazily and
			// cached across references as the generator in ESLint does.
			var results []subsequent
			seen := map[*codepath.CodePathSegment]bool{}
			var queue []*codepath.CodePathSegment
			for _, s := range targetAssignment.segments {
				queue = append(queue, s.NextSegments...)
			}
			nextSubsequent := func() (subsequent, bool) {
				for len(queue) > 0 {
					next := queue[0]
					queue = queue[1:]
					if seen[next] {
						continue
					}
					seen[next] = true
					var inSegment *uselessAssignment
					for _, other := range all {
						if other.inSegment(next) && !isIdentifierUsedBetweenAssignedAndEqualSign(other, targetAssignment.identifier) {
							inSegment = other
							break
						}
					}
					// A segment with another assignment ends the search
					// along its path.
					if inSegment == nil {
						queue = append(queue, next.NextSegments...)
					}
					r := subsequent{segment: next, assignment: inSegment}
					results = append(results, r)
					return r, true
				}
				return subsequent{}, false
			}
			for _, ref := range targetAssignment.variable.References {
				if ref.Identifier.Type() != "Identifier" {
					return
				}
			}
			var readReferences []*scope.Reference
			for _, ref := range targetAssignment.variable.References {
				if ref.IsRead() {
					readReferences = append(readReferences, ref)
				}
			}
			// A variable that is never read is reported by no-unused-vars.
			if len(readReferences) == 0 {
				return
			}
			var otherAfter *uselessAssignment
			for _, a := range all {
				if a == targetAssignment {
					continue
				}
				if len(a.segments) > 0 {
					shares := false
					for _, s := range a.segments {
						if targetAssignment.inSegment(s) {
							shares = true
							break
						}
					}
					if !shares {
						continue
					}
				}
				if isIdentifierEvaluatedAfterAssignment(targetAssignment, a.identifier) {
					otherAfter = a
					break
				}
				if a.expression != nil && rangeContains(a.expression.GetRange(), targetAssignment.identifier.GetRange()) {
					otherAfter = a
					break
				}
			}
			for _, ref := range readReferences {
				// A read in another function may happen at any time.
				if target.scope != getCodePathStartScope(ref.From) {
					return
				}
				if isIdentifierEvaluatedAfterAssignment(targetAssignment, ref.Identifier) {
					usedInSegment := isIdentifierUsedBetweenAssignedAndEqualSign(targetAssignment, ref.Identifier)
					for _, s := range targetAssignment.segments {
						if usedInSegment {
							break
						}
						usedInSegment = isIdentifierUsedInSegment(s, ref.Identifier)
					}
					if usedInSegment {
						if otherAfter != nil && isIdentifierEvaluatedAfterAssignment(otherAfter, ref.Identifier) {
							continue
						}
						return
					}
				}
				if otherAfter != nil {
					continue
				}
				for i := 0; ; i++ {
					var s subsequent
					if i < len(results) {
						s = results[i]
					} else {
						var ok bool
						if s, ok = nextSubsequent(); !ok {
							break
						}
					}
					if isIdentifierUsedInSegment(s.segment, ref.Identifier) {
						if s.assignment != nil && isIdentifierEvaluatedAfterAssignment(s.assignment, ref.Identifier) {
							continue
						}
						return
					}
				}
			}
			ctx.Report(linter.ReportDescriptor{Node: targetAssignment.identifier, MessageID: "unnecessaryAssignment"})
		}
		for _, v := range target.variables {
			assignments := target.assignments[v]
			sort.SliceStable(assignments, func(i, j int) bool {
				return assignments[i].identifier.GetRange()[0] < assignments[j].identifier.GetRange()[0]
			})
			for _, a := range assignments {
				verifyAssignmentIsUsed(a, assignments)
			}
		}
	}

	isExportedDeclaration := func(def *scope.Definition) bool {
		switch def.Type {
		case scope.DefVariable:
			return def.Parent != nil && def.Parent.GetParent() != nil && def.Parent.GetParent().Type() == "ExportNamedDeclaration"
		case scope.DefFunctionName, scope.DefClassName:
			t := def.Node.GetParent().Type()
			return t == "ExportNamedDeclaration" || t == "ExportDefaultDeclaration"
		}
		return false
	}

	return linter.Listeners{
		"onCodePathStart": func(_ *codepath.CodePath, node ast.Node) {
			stack = &scopeFrame{
				upper:           stack,
				scope:           sc.GetScope(node),
				segments:        map[*codepath.CodePathSegment]*segmentInfo{},
				currentSegments: &segmentSet{},
				assignments:     map[*scope.Variable][]*uselessAssignment{},
			}
			codePathStartScopes[stack.scope] = true
		},
		"onCodePathEnd": func() {
			verify(stack)
			stack = stack.upper
		},
		"onCodePathSegmentStart": func(s *codepath.CodePathSegment) {
			stack.segments[s] = &segmentInfo{}
			stack.currentSegments.add(s)
		},
		"onCodePathSegmentEnd": func(s *codepath.CodePathSegment) { stack.currentSegments.delete(s) },
		"TryStatement": func(n ast.Node) {
			stack.tryStatementBlocks = append(stack.tryStatementBlocks, n.(*ast.TryStatement).Block)
		},
		"Identifier": func(node ast.Node) {
			for _, s := range stack.currentSegments.list() {
				info := stack.segments[s]
				if info.first == nil {
					info.first = node
				}
				info.last = node
			}
		},
		":matches(VariableDeclarator[init!=null], AssignmentExpression, UpdateExpression):exit": func(node ast.Node) {
			if len(stack.currentSegments.list()) == 0 {
				return
			}
			var pattern, expression ast.Node
			switch n := node.(type) {
			case *ast.VariableDeclarator:
				pattern, expression = n.ID, n.Init
			case *ast.AssignmentExpression:
				pattern, expression = n.Left, n.Right
			case *ast.UpdateExpression:
				pattern = n.Argument
			}
			for _, identifier := range extractIdentifiersFromPattern(pattern) {
				variable := findVariableOfIdentifier(sc.GetScope(identifier), identifier)
				if variable == nil {
					continue
				}
				if variable.Scope.Type == scope.TypeGlobal && len(variable.Defs) == 0 {
					continue
				}
				// Variables of an outer function may be read later by
				// code that this function's code paths do not cover.
				if stack.scope != getCodePathStartScope(variable.Scope) {
					continue
				}
				if variable.EslintUsed {
					continue
				}
				if variable.Scope.Type == scope.TypeModule {
					exported := false
					for _, def := range variable.Defs {
						if isExportedDeclaration(def) {
							exported = true
						}
					}
					for _, ref := range variable.References {
						if ref.Identifier.GetParent().Type() == "ExportSpecifier" {
							exported = true
						}
					}
					if exported {
						continue
					}
				}
				if _, ok := stack.assignments[variable]; !ok {
					stack.variables = append(stack.variables, variable)
				}
				segments := append([]*codepath.CodePathSegment(nil), stack.currentSegments.list()...)
				stack.assignments[variable] = append(stack.assignments[variable], &uselessAssignment{
					variable: variable, identifier: identifier, expression: expression, segments: segments,
				})
			}
		},
	}
}
