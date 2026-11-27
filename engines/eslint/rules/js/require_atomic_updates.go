package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/codepath"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// createReferenceMap maps the identifiers of the resolved references of a
// scope and its child scopes, except function scopes, to the references.
func createReferenceMap(s *scope.Scope, out map[ast.Node]*scope.Reference) map[ast.Node]*scope.Reference {
	for _, ref := range s.References {
		if ref.Resolved == nil {
			continue
		}
		out[ref.Identifier] = ref
	}
	for _, child := range s.ChildScopes {
		if child.Type != scope.TypeFunction {
			createReferenceMap(child, out)
		}
	}
	return out
}

// getWriteExpr returns the expression written by a reference, including
// the right side of an assignment to a member of the variable.
func getWriteExpr(ref *scope.Reference) ast.Node {
	if ref.WriteExpr != nil {
		return ref.WriteExpr
	}
	node := ref.Identifier
	for node != nil {
		switch p := node.GetParent().(type) {
		case *ast.AssignmentExpression:
			if p.Left == node {
				return p.Right
			}
		case *ast.MemberExpression:
			if p.Object == node {
				node = p
				continue
			}
		}
		break
	}
	return nil
}

func isLocalVariableWithoutEscape(variable *scope.Variable, isMemberAccess bool) bool {
	if variable == nil {
		return false
	}
	if isMemberAccess {
		for _, d := range variable.Defs {
			if d.Type == scope.DefParameter {
				return false
			}
		}
	}
	functionScope := variable.Scope.VariableScope
	for _, ref := range variable.References {
		if ref.From.VariableScope != functionScope {
			return false
		}
	}
	return true
}

// requireAtomicUpdates ports require-atomic-updates.
func requireAtomicUpdates(ctx *linter.RuleContext) linter.Listeners {
	allowProperties, _ := ctx.ObjectOption(0)["allowProperties"].(bool)
	sc := ctx.SourceCode
	type varSet = map[*scope.Variable]bool
	type segInfo struct{ outdated, fresh varSet }
	infos := map[*codepath.CodePathSegment]*segInfo{}
	markAsRead := func(segments *segmentSet, v *scope.Variable) {
		for _, s := range segments.list() {
			if i := infos[s]; i != nil {
				i.fresh[v] = true
				delete(i.outdated, v)
			}
		}
	}
	makeOutdated := func(segments *segmentSet) {
		for _, s := range segments.list() {
			if i := infos[s]; i != nil {
				for v := range i.fresh {
					i.outdated[v] = true
				}
				i.fresh = varSet{}
			}
		}
	}
	isOutdated := func(segments *segmentSet, v *scope.Variable) bool {
		for _, s := range segments.list() {
			if i := infos[s]; i != nil && i.outdated[v] {
				return true
			}
		}
		return false
	}
	type frame struct {
		upper           *frame
		referenceMap    map[ast.Node]*scope.Reference
		currentSegments *segmentSet
	}
	var stack *frame
	assignmentReferences := map[ast.Node][]*scope.Reference{}
	return linter.Listeners{
		"onCodePathStart": func(_ *codepath.CodePath, node ast.Node) {
			s := sc.GetScope(node)
			async, generator := astutils.FunctionFlags(s.Block)
			f := &frame{upper: stack, currentSegments: &segmentSet{}}
			if s.Type == scope.TypeFunction && (async || generator) {
				f.referenceMap = createReferenceMap(s, map[ast.Node]*scope.Reference{})
			}
			stack = f
		},
		"onCodePathEnd": func() { stack = stack.upper },
		"onCodePathSegmentStart": func(segment *codepath.CodePathSegment) {
			i := &segInfo{outdated: varSet{}, fresh: varSet{}}
			for _, prev := range segment.PrevSegments {
				if p := infos[prev]; p != nil {
					for v := range p.outdated {
						i.outdated[v] = true
					}
					for v := range p.fresh {
						i.fresh[v] = true
					}
				}
			}
			infos[segment] = i
			stack.currentSegments.add(segment)
		},
		"onUnreachableCodePathSegmentStart": func(s *codepath.CodePathSegment) { stack.currentSegments.add(s) },
		"onUnreachableCodePathSegmentEnd":   func(s *codepath.CodePathSegment) { stack.currentSegments.delete(s) },
		"onCodePathSegmentEnd":              func(s *codepath.CodePathSegment) { stack.currentSegments.delete(s) },
		"Identifier": func(node ast.Node) {
			if stack.referenceMap == nil {
				return
			}
			ref := stack.referenceMap[node]
			if ref == nil {
				return
			}
			variable := ref.Resolved
			writeExpr := getWriteExpr(ref)
			isMemberAccess := ref.Identifier.GetParent().Type() == "MemberExpression"
			var writeParent ast.Node
			if writeExpr != nil {
				writeParent = writeExpr.GetParent()
			}
			if ref.IsRead() {
				operator, _ := propOf(writeParent, "operator").(string)
				if writeExpr == nil || operator != "=" {
					markAsRead(stack.currentSegments, variable)
				}
			}
			// Assignments whose right side is evaluated after an await or
			// yield are checked when the right side ends.
			if writeExpr != nil && propOf(writeParent, "right") == any(writeExpr) && !isLocalVariableWithoutEscape(variable, isMemberAccess) {
				assignmentReferences[writeExpr] = append(assignmentReferences[writeExpr], ref)
			}
		},
		":expression:exit": func(node ast.Node) {
			if stack.referenceMap == nil {
				return
			}
			if node.Type() == "AwaitExpression" || node.Type() == "YieldExpression" {
				makeOutdated(stack.currentSegments)
			}
			refs := assignmentReferences[node]
			if refs == nil {
				return
			}
			delete(assignmentReferences, node)
			for _, ref := range refs {
				variable := ref.Resolved
				if !isOutdated(stack.currentSegments, variable) {
					continue
				}
				parent := node.GetParent()
				left, _ := propOf(parent, "left").(ast.Node)
				if left == ref.Identifier {
					ctx.Report(linter.ReportDescriptor{Node: parent, MessageID: "nonAtomicUpdate", Data: map[string]any{"value": variable.Name}})
				} else if !allowProperties {
					ctx.Report(linter.ReportDescriptor{Node: parent, MessageID: "nonAtomicObjectUpdate", Data: map[string]any{"value": sc.GetText(left), "object": variable.Name}})
				}
			}
		},
	}
}

// propOf returns the value of a node's ESTree property, or nil.
func propOf(node ast.Node, name string) any {
	if node == nil {
		return nil
	}
	v, _ := node.Prop(name)
	return v
}
