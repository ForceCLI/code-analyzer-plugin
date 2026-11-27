package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUnusedPrivateClassMembers ports no-unused-private-class-members.
func noUnusedPrivateClassMembers(ctx *linter.RuleContext) linter.Listeners {
	type member struct {
		declaredNode ast.Node
		key          ast.Node
		isAccessor   bool
		isUsed       bool
	}
	type classMembers struct {
		names   []string
		members map[string]*member
	}
	var trackedClasses []*classMembers
	isWriteOnlyAssignment := func(node ast.Node) bool {
		parentStatement := node.GetParent().GetParent()
		switch parentStatement.Type() {
		case "AssignmentExpression", "ForInStatement", "ForOfStatement", "AssignmentPattern":
		default:
			return false
		}
		if nodeProp(parentStatement, "left") != node.GetParent() {
			return false
		}
		// A compound assignment reads the member, unless its value is
		// discarded.
		if a, ok := parentStatement.(*ast.AssignmentExpression); ok && a.Operator != "=" {
			return a.GetParent().Type() == "ExpressionStatement"
		}
		return true
	}
	return linter.Listeners{
		"ClassBody": func(n ast.Node) {
			privateMembers := &classMembers{members: map[string]*member{}}
			trackedClasses = append([]*classMembers{privateMembers}, trackedClasses...)
			for _, bodyMember := range n.(*ast.ClassBody).Body {
				var key ast.Node
				isAccessor := false
				switch m := bodyMember.(type) {
				case *ast.PropertyDefinition:
					key = m.Key
				case *ast.MethodDefinition:
					key = m.Key
					isAccessor = m.Kind == "set" || m.Kind == "get"
				default:
					continue
				}
				id, ok := key.(*ast.PrivateIdentifier)
				if !ok {
					continue
				}
				if _, exists := privateMembers.members[id.Name]; !exists {
					privateMembers.names = append(privateMembers.names, id.Name)
				}
				privateMembers.members[id.Name] = &member{declaredNode: bodyMember, key: key, isAccessor: isAccessor}
			}
		},
		"PrivateIdentifier": func(n ast.Node) {
			node := n.(*ast.PrivateIdentifier)
			var memberDefinition *member
			for _, c := range trackedClasses {
				if m, ok := c.members[node.Name]; ok {
					memberDefinition = m
					break
				}
			}
			if memberDefinition == nil || memberDefinition.isUsed {
				return
			}
			parent := node.GetParent()
			if parent.Type() == "PropertyDefinition" || parent.Type() == "MethodDefinition" {
				return
			}
			// Any use of an accessor counts, since it may have effects.
			if memberDefinition.isAccessor {
				memberDefinition.isUsed = true
				return
			}
			if isWriteOnlyAssignment(node) {
				return
			}
			wrapping := parent.GetParent()
			if wrapping.Type() == "UpdateExpression" && wrapping.GetParent().Type() == "ExpressionStatement" {
				return
			}
			// Destructuring assignments write the member.
			if p, ok := wrapping.(*ast.Property); ok && p.GetParent().Type() == "ObjectPattern" && p.Value == parent {
				return
			}
			if wrapping.Type() == "RestElement" || wrapping.Type() == "ArrayPattern" {
				return
			}
			memberDefinition.isUsed = true
		},
		"ClassBody:exit": func(ast.Node) {
			unused := trackedClasses[0]
			trackedClasses = trackedClasses[1:]
			for _, name := range unused.names {
				m := unused.members[name]
				if m.isUsed {
					continue
				}
				ctx.Report(linter.ReportDescriptor{
					Node:      m.declaredNode,
					Loc:       linter.LocOf(m.key.GetLoc()),
					MessageID: "unusedPrivateClassMember",
					Data:      map[string]any{"classMemberName": "#" + name},
				})
			}
		},
	}
}
