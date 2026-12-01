package babel

import "slices"

// Binding is a Binding of @babel/traverse 7.29.7 (scope/binding.js).
type Binding struct {
	// Identifier is the declaring identifier. The compiler uses it as the
	// identity of the variable.
	Identifier *Node
	Scope      *Scope
	Path       *NodePath
	// Kind is var, let, const, param, hoisted, module, local or unknown.
	Kind               string
	ConstantViolations []*NodePath
	Constant           bool
	ReferencePaths     []*NodePath
	Referenced         bool
	References         int
}

func newBinding(identifier *Node, scope *Scope, path *NodePath, kind string) *Binding {
	b := &Binding{Identifier: identifier, Scope: scope, Path: path, Kind: kind, Constant: true}
	if (kind == "var" || kind == "hoisted") && isInitInLoop(path) {
		b.Reassign(path)
	}
	return b
}

// Reassign is binding.reassign(path).
func (b *Binding) Reassign(path *NodePath) {
	b.Constant = false
	if slices.Contains(b.ConstantViolations, path) {
		return
	}
	b.ConstantViolations = append(b.ConstantViolations, path)
}

// Reference is binding.reference(path).
func (b *Binding) Reference(path *NodePath) {
	if slices.Contains(b.ReferencePaths, path) {
		return
	}
	b.Referenced = true
	b.References++
	b.ReferencePaths = append(b.ReferencePaths, path)
}

// Dereference is binding.dereference().
func (b *Binding) Dereference() {
	b.References--
	b.Referenced = b.References != 0
}

func isInitInLoop(path *NodePath) bool {
	isFunctionDeclarationOrHasInit := !path.Is("VariableDeclarator") || path.Node.Child("init") != nil
	key, listKey := path.Key, path.ListKey
	for parentPath := path.ParentPath; parentPath != nil; parentPath = parentPath.ParentPath {
		if parentPath.Is("FunctionParent") {
			return false
		}
		if listKey == "" && key == "left" && parentPath.Is("ForXStatement") ||
			isFunctionDeclarationOrHasInit && listKey == "" && key == "body" && parentPath.Is("Loop") {
			return true
		}
		key, listKey = parentPath.Key, parentPath.ListKey
	}
	return false
}
