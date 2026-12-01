package reactcompiler

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"

// This file is HIR/FindContextIdentifiers.ts.

type identifierInfo struct {
	reassigned          bool
	reassignedByInnerFn bool
	referencedByInnerFn bool
}

type findContextIdentifierState struct {
	currentFn   []*babel.NodePath
	identifiers *JSMap[*babel.Node, *identifierInfo]
}

func (s *findContextIdentifierState) current() *babel.NodePath {
	if n := len(s.currentFn); n > 0 {
		return s.currentFn[n-1]
	}
	return nil
}

// FindContextIdentifiers returns the declaring identifiers of the
// variables of func that a nested function reassigns, or that are
// reassigned and referenced by a nested function, in the order in which
// the traversal first meets them.
func FindContextIdentifiers(fn *babel.NodePath) *JSSet[*babel.Node] {
	state := &findContextIdentifierState{identifiers: NewJSMap[*babel.Node, *identifierInfo]()}

	enterFunction := func(path *babel.NodePath, _ any) {
		state.currentFn = append(state.currentFn, path)
	}
	exitFunction := func(_ *babel.NodePath, _ any) {
		state.currentFn = state.currentFn[:len(state.currentFn)-1]
	}
	visitor := babel.NewVisitor()
	for _, t := range []string{"FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression", "ObjectMethod"} {
		visitor.Enter(t, enterFunction).Exit(t, exitFunction)
	}
	visitor.Enter("AssignmentExpression", func(path *babel.NodePath, _ any) {
		left := path.Get("left")
		if left.Is("LVal") {
			handleContextAssignment(state.current(), state.identifiers, left)
		} else {
			// An optional member expression on the left side of an
			// assignment is a stage 1 proposal.
			ThrowTodo(CompilerErrorDetailOptions{
				Reason:      "Unsupported syntax on the left side of an AssignmentExpression",
				Description: Str("Expected an LVal, got: " + left.Type),
				Loc:         LocOf(left.Node),
			})
		}
	})
	visitor.Enter("UpdateExpression", func(path *babel.NodePath, _ any) {
		argument := path.Get("argument")
		currentFn := state.current()
		if argument.Is("LVal") {
			handleContextAssignment(currentFn, state.identifiers, argument)
		}
	})
	visitor.Enter("Identifier", func(path *babel.NodePath, _ any) {
		currentFn := state.current()
		if path.IsReferencedIdentifier() {
			handleContextIdentifier(currentFn, state.identifiers, path)
		}
	})
	fn.Traverse(visitor, state)

	result := NewJSSet[*babel.Node]()
	for id, info := range state.identifiers.All() {
		if info.reassignedByInnerFn {
			result.Add(id)
		} else if info.reassigned && info.referencedByInnerFn {
			result.Add(id)
		}
	}
	return result
}

func contextIdentifierInfo(identifiers *JSMap[*babel.Node, *identifierInfo], node *babel.Node) *identifierInfo {
	info, ok := identifiers.Get(node)
	if !ok {
		info = &identifierInfo{}
		identifiers.Set(node, info)
	}
	return info
}

// handleContextIdentifier is FindContextIdentifiers.ts's handleIdentifier.
func handleContextIdentifier(currentFn *babel.NodePath, identifiers *JSMap[*babel.Node, *identifierInfo], path *babel.NodePath) {
	name := path.Node.Name()
	binding := path.Scope.GetBinding(name)
	if binding == nil {
		return
	}
	identifier := contextIdentifierInfo(identifiers, binding.Identifier)
	if currentFn != nil {
		bindingAboveLambdaScope := currentFn.Scope.Parent().GetBinding(name)
		if binding == bindingAboveLambdaScope {
			identifier.referencedByInnerFn = true
		}
	}
}

// handleContextAssignment is FindContextIdentifiers.ts's handleAssignment:
// it records the reassignments of the identifiers of an lvalue, following
// destructuring as BuildHIR does.
func handleContextAssignment(currentFn *babel.NodePath, identifiers *JSMap[*babel.Node, *identifierInfo], lvalPath *babel.NodePath) {
	lvalNode := lvalPath.Node
	switch lvalNode.Type {
	case "Identifier":
		name := lvalNode.Name()
		binding := lvalPath.Scope.GetBinding(name)
		if binding == nil {
			break
		}
		state := contextIdentifierInfo(identifiers, binding.Identifier)
		state.reassigned = true
		if currentFn != nil {
			bindingAboveLambdaScope := currentFn.Scope.Parent().GetBinding(name)
			if binding == bindingAboveLambdaScope {
				state.reassignedByInnerFn = true
			}
		}
	case "ArrayPattern":
		for _, element := range lvalPath.GetList("elements") {
			if element.Node != nil {
				handleContextAssignment(currentFn, identifiers, element)
			}
		}
	case "ObjectPattern":
		for _, property := range lvalPath.GetList("properties") {
			if property.Is("ObjectProperty") {
				valuePath := property.Get("value")
				Invariant(valuePath.Is("LVal"), InvariantOptions{
					Reason: "[FindContextIdentifiers] Expected object property value to be an LVal, got: " + valuePath.Type,
					Loc:    LocOrGenerated(valuePath.Node),
				})
				handleContextAssignment(currentFn, identifiers, valuePath)
			} else {
				Invariant(property.Is("RestElement"), InvariantOptions{
					Reason: "[FindContextIdentifiers] Invalid assumptions for babel types.",
					Loc:    LocOrGenerated(property.Node),
				})
				handleContextAssignment(currentFn, identifiers, property)
			}
		}
	case "AssignmentPattern":
		handleContextAssignment(currentFn, identifiers, lvalPath.Get("left"))
	case "RestElement":
		handleContextAssignment(currentFn, identifiers, lvalPath.Get("argument"))
	case "MemberExpression":
		// A property assignment mutates the object; it does not reassign.
	default:
		ThrowTodo(CompilerErrorDetailOptions{
			Reason:      "[FindContextIdentifiers] Cannot handle Object destructuring assignment target " + lvalNode.Type,
			Description: nil,
			Loc:         LocOrGenerated(lvalNode),
		})
	}
}
