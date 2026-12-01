package reactcompiler

import "strings"

// This file is HIR/DeriveMinimalDependenciesHIR.ts.

// propertyAccessType is the access type of a property on its parent object
// in a dependency tree, on two independent axes: an optional load (within
// an optional chain) or an unconditional one, and a property that is only
// read on the way to a dependency (access) or is a dependency itself.
type propertyAccessType string

const (
	optionalAccess          propertyAccessType = "OptionalAccess"
	unconditionalAccess     propertyAccessType = "UnconditionalAccess"
	optionalDependency      propertyAccessType = "OptionalDependency"
	unconditionalDependency propertyAccessType = "UnconditionalDependency"
)

// The access types of the nodes of the tree of hoistable objects.
const (
	hoistableOptional propertyAccessType = "Optional"
	hoistableNonNull  propertyAccessType = "NonNull"
)

// dependencyTreeNode is a TreeNode: a node of the tree of hoistable
// objects or of the tree of dependencies. reactive is only set on roots.
type dependencyTreeNode struct {
	properties *JSMap[PropertyLiteral, *dependencyTreeNode]
	accessType propertyAccessType
	loc        *SourceLocation
	reactive   bool
}

// ReactiveScopeDependencyTreeHIR derives the minimal set of dependencies
// of a scope from the dependencies it reads and the objects from which
// property loads can be hoisted.
type ReactiveScopeDependencyTreeHIR struct {
	// hoistableObjects are the paths from which property loads can be
	// hoisted: if identifier, identifier.path or identifier?.path is in
	// this tree, non-optional property loads from it are safe to evaluate.
	hoistableObjects *JSMap[*Identifier, *dependencyTreeNode]
	deps             *JSMap[*Identifier, *dependencyTreeNode]
}

// NewReactiveScopeDependencyTreeHIR builds the tree of hoistable objects.
// They are expected not to contain duplicates such as both a?.b and a.b,
// which CollectHoistablePropertyLoads merges.
func NewReactiveScopeDependencyTreeHIR(hoistableObjects []*ReactiveScopeDependency) *ReactiveScopeDependencyTreeHIR {
	t := &ReactiveScopeDependencyTreeHIR{
		hoistableObjects: NewJSMap[*Identifier, *dependencyTreeNode](),
		deps:             NewJSMap[*Identifier, *dependencyTreeNode](),
	}
	for _, object := range hoistableObjects {
		path := object.Path
		defaultAccessType := hoistableNonNull
		if len(path) > 0 && path[0].Optional {
			defaultAccessType = hoistableOptional
		}
		currNode := dependencyTreeGetOrCreateRoot(object.Identifier, object.Reactive, t.hoistableObjects, defaultAccessType, object.Loc)
		for i := range path {
			accessType := hoistableNonNull
			if i+1 < len(path) && path[i+1].Optional {
				accessType = hoistableOptional
			}
			prev, hasPrev := currNode.properties.Get(path[i].Property)
			Invariant(!hasPrev || prev.accessType == accessType, InvariantOptions{
				Reason: "Conflicting access types",
				Loc:    GeneratedSource,
			})
			nextNode := prev
			if !hasPrev {
				nextNode = &dependencyTreeNode{
					properties: NewJSMap[PropertyLiteral, *dependencyTreeNode](),
					accessType: accessType,
					loc:        path[i].Loc,
				}
				currNode.properties.Set(path[i].Property, nextNode)
			}
			currNode = nextNode
		}
	}
	return t
}

func dependencyTreeGetOrCreateRoot(identifier *Identifier, reactive bool, roots *JSMap[*Identifier, *dependencyTreeNode], defaultAccessType propertyAccessType, loc *SourceLocation) *dependencyTreeNode {
	// Roots can always be accessed unconditionally in JavaScript.
	rootNode, ok := roots.Get(identifier)
	if !ok {
		rootNode = &dependencyTreeNode{
			properties: NewJSMap[PropertyLiteral, *dependencyTreeNode](),
			reactive:   reactive,
			accessType: defaultAccessType,
			loc:        loc,
		}
		roots.Set(identifier, rootNode)
	} else {
		Invariant(reactive == rootNode.reactive, InvariantOptions{
			Reason:      "[DeriveMinimalDependenciesHIR] Conflicting reactive root flag",
			Description: Str("Identifier " + PrintIdentifier(identifier)),
			Loc:         GeneratedSource,
		})
	}
	return rootNode
}

// AddDependency joins a dependency with the hoistable objects, which
// truncates it to its longest subpath that is safe to evaluate.
func (t *ReactiveScopeDependencyTreeHIR) AddDependency(dep *ReactiveScopeDependency) {
	depCursor := dependencyTreeGetOrCreateRoot(dep.Identifier, dep.Reactive, t.deps, unconditionalAccess, dep.Loc)
	// hoistableCursor is nil when property loads cannot be hoisted from
	// depCursor; otherwise it is the same node in the hoistable tree.
	hoistableCursor, _ := t.hoistableObjects.Get(dep.Identifier)

	// Every property read on the way to a dependency is an access.
	for _, entry := range dep.Path {
		var nextHoistableCursor, nextDepCursor *dependencyTreeNode
		if entry.Optional {
			// a?.b<rest> is hoistable if a.b<rest> is, so the access type
			// of the hoistable node does not matter here.
			if hoistableCursor != nil {
				nextHoistableCursor, _ = hoistableCursor.properties.Get(entry.Property)
			}
			var accessType propertyAccessType
			if hoistableCursor != nil && hoistableCursor.accessType == hoistableNonNull {
				// For a dependency a?.b where the hoistable tree has a,
				// either a?.b or a.b can be kept; a.b is.
				accessType = unconditionalAccess
			} else {
				// depCursor is safe to evaluate and an optional load never
				// throws, so depCursor?.entry is safe as well.
				accessType = optionalAccess
			}
			nextDepCursor = makeOrMergeDependencyProperty(depCursor, entry.Property, accessType, entry.Loc)
		} else if hoistableCursor != nil && hoistableCursor.accessType == hoistableNonNull {
			nextHoistableCursor, _ = hoistableCursor.properties.Get(entry.Property)
			nextDepCursor = makeOrMergeDependencyProperty(depCursor, entry.Property, unconditionalAccess, entry.Loc)
		} else {
			// The dependency ends before its first non-optional entry
			// from which property loads cannot be hoisted.
			break
		}
		depCursor = nextDepCursor
		hoistableCursor = nextHoistableCursor
	}
	depCursor.accessType = mergePropertyAccessTypes(depCursor.accessType, optionalDependency)
}

// DeriveMinimalDependencies returns the minimal dependencies, in the
// order of the roots and then of their properties.
func (t *ReactiveScopeDependencyTreeHIR) DeriveMinimalDependencies() *JSSet[*ReactiveScopeDependency] {
	results := NewJSSet[*ReactiveScopeDependency]()
	for rootId, rootNode := range t.deps.All() {
		collectMinimalDependenciesInSubtree(rootNode, rootNode.reactive, rootId, nil, results)
	}
	return results
}

// PrintDeps prints the dependency tree for debugging.
func (t *ReactiveScopeDependencyTreeHIR) PrintDeps(includeAccesses bool) string {
	var res []string
	for rootId, rootNode := range t.deps.All() {
		for _, result := range printDependencySubtree(rootNode, includeAccesses) {
			res = append(res, PrintIdentifier(rootId)+"."+result)
		}
	}
	return strings.Join(res, "\n")
}

func isOptionalAccessType(access propertyAccessType) bool {
	return access == optionalAccess || access == optionalDependency
}

func isDependencyAccessType(access propertyAccessType) bool {
	return access == optionalDependency || access == unconditionalDependency
}

// mergePropertyAccessTypes is a bitwise or of the two axes: the result is
// unconditional unless both are optional, and a dependency if either is.
// An unconditional access merged with an optional dependency gives an
// unconditionally accessed dependency, which is used as an unconditional
// one.
func mergePropertyAccessTypes(access1, access2 propertyAccessType) propertyAccessType {
	resultIsUnconditional := !(isOptionalAccessType(access1) && isOptionalAccessType(access2))
	resultIsDependency := isDependencyAccessType(access1) || isDependencyAccessType(access2)
	if resultIsUnconditional {
		if resultIsDependency {
			return unconditionalDependency
		}
		return unconditionalAccess
	}
	if resultIsDependency {
		return optionalDependency
	}
	return optionalAccess
}

func collectMinimalDependenciesInSubtree(node *dependencyTreeNode, reactive bool, rootIdentifier *Identifier, path DependencyPath, results *JSSet[*ReactiveScopeDependency]) {
	if isDependencyAccessType(node.accessType) {
		if path == nil {
			path = DependencyPath{}
		}
		results.Add(&ReactiveScopeDependency{Identifier: rootIdentifier, Reactive: reactive, Path: path, Loc: node.loc})
		return
	}
	for childName, childNode := range node.properties.All() {
		childPath := make(DependencyPath, len(path), len(path)+1)
		copy(childPath, path)
		childPath = append(childPath, DependencyPathEntry{
			Property: childName,
			Optional: isOptionalAccessType(childNode.accessType),
			Loc:      childNode.loc,
		})
		collectMinimalDependenciesInSubtree(childNode, reactive, rootIdentifier, childPath, results)
	}
}

func printDependencySubtree(node *dependencyTreeNode, includeAccesses bool) []string {
	var results []string
	for propertyName, propertyNode := range node.properties.All() {
		if includeAccesses || isDependencyAccessType(propertyNode.accessType) {
			results = append(results, propertyName.Text()+" ("+string(propertyNode.accessType)+")")
		}
		for _, result := range printDependencySubtree(propertyNode, includeAccesses) {
			results = append(results, propertyName.Text()+"."+result)
		}
	}
	return results
}

func makeOrMergeDependencyProperty(node *dependencyTreeNode, property PropertyLiteral, accessType propertyAccessType, loc *SourceLocation) *dependencyTreeNode {
	child, ok := node.properties.Get(property)
	if !ok {
		child = &dependencyTreeNode{
			properties: NewJSMap[PropertyLiteral, *dependencyTreeNode](),
			accessType: accessType,
			loc:        loc,
		}
		node.properties.Set(property, child)
	} else {
		child.accessType = mergePropertyAccessTypes(child.accessType, accessType)
	}
	return child
}
