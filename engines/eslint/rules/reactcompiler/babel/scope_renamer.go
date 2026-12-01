package babel

import "sync"

// This file ports the Renamer of @babel/traverse 7.29.7
// (scope/lib/renamer.js).

type renamer struct {
	binding *Binding
	oldName string
	newName string
}

// renameVisitor is the renameVisitor of renamer.js, exploded once.
func renameVisitor() *explodedVisitor {
	renameVisitorOnce.Do(func() { renameVisitorValue = newRenameVisitor() })
	return renameVisitorValue
}

var (
	renameVisitorOnce  sync.Once
	renameVisitorValue *explodedVisitor
)

func newRenameVisitor() *explodedVisitor {
	v := NewVisitor()
	v.Enter("ReferencedIdentifier", func(path *NodePath, state any) {
		r := state.(*renamer)
		if path.Node.Name() == r.oldName {
			path.Node.Set("name", r.newName)
		}
	})
	v.Enter("Scope", func(path *NodePath, state any) {
		r := state.(*renamer)
		if !path.Scope.BindingIdentifierEquals(r.oldName, r.binding.Identifier) {
			path.Skip()
			if path.Is("Method") {
				path.requeueComputedKeyAndDecorators()
			}
			if path.Is("SwitchStatement") {
				path.context.maybeQueue(path.Get("discriminant"))
			}
		}
	})
	v.Enter("ObjectProperty", func(path *NodePath, state any) {
		r := state.(*renamer)
		node := path.Node
		name := node.Child("key").Name()
		if node.Bool("shorthand") && (name == r.oldName || name == r.newName) && path.Scope.GetBindingIdentifier(name) == r.binding.Identifier {
			node.Set("shorthand", false)
			if extra := node.Obj("extra"); extra != nil {
				if v, _ := extra.Get("shorthand"); Truthy(v) {
					extra.Set("shorthand", false)
				}
			}
		}
	})
	v.Enter("AssignmentExpression|Declaration|VariableDeclarator", func(path *NodePath, state any) {
		r := state.(*renamer)
		if path.Is("VariableDeclaration") {
			return
		}
		if path.Is("AssignmentExpression") {
			ids := GetAssignmentIdentifiers(path.Node)
			if id := ids.Ids[r.oldName]; id != nil {
				id.Set("name", r.newName)
			}
			return
		}
		if id := path.GetOuterBindingIdentifiers().First(r.oldName); id != nil {
			id.Set("name", r.newName)
		}
	})
	return v.explode()
}

// rename is Renamer.rename() without its block argument.
//
// When the binding is declared by an export declaration, Babel first
// splits the declaration (splitExportDeclaration), which changes the tree.
// That is not ported: the compiler renames only bindings declared in the
// function it compiles, which no export declaration declares.
func (r *renamer) rename() {
	binding := r.binding
	scope := binding.Scope
	blockToTraverse := scope.Block
	skipKeys := map[string]bool{"discriminant": true}
	if Installed.Is("Method", blockToTraverse) {
		if Truthy(prop(blockToTraverse, "computed")) {
			skipKeys["key"] = true
		}
		if !Installed.Is("ObjectMethod", blockToTraverse) {
			skipKeys["decorators"] = true
		}
	}
	traverseNode(scope.Path.cache, blockToTraverse, renameVisitor(), scope, r, scope.Path, skipKeys)
	scope.RemoveOwnBinding(r.oldName)
	scope.Bindings.Set(r.newName, binding)
	binding.Identifier.Set("name", r.newName)
}
