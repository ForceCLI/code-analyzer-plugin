package apex

import (
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
)

// This file holds the methods PMD's Java rules call on nodes: the getters
// of the node classes and the navigation methods of PMD's Node interface.
// The rules of package rules use them.

// Image returns getImage() of the node.
func (n *Node) Image() string { return n.image() }

// Attr returns the string value of an attribute, "" when the node has no
// attribute of that name.
func (n *Node) Attr(name string) string {
	v, _ := n.Attribute(name)
	return v
}

// BoolAttr returns the value of a boolean attribute.
func (n *Node) BoolAttr(name string) bool { return n.Attr(name) == "true" }

// IntAttr returns the value of an integer attribute.
func (n *Node) IntAttr(name string) int {
	v, _ := strconv.Atoi(n.Attr(name))
	return v
}

// ListAttr returns the items of a list attribute.
func (n *Node) ListAttr(name string) []string {
	for _, a := range n.attributes {
		if a.Name == name {
			return a.List
		}
	}
	return nil
}

// DefiningType returns getDefiningType(): the qualified name of the
// enclosing class, interface, enum or trigger.
func (n *Node) DefiningType() string { return n.Attr("DefiningType") }

// Is reports whether the node is of one of the kinds.
func (n *Node) Is(kinds ...string) bool {
	for _, k := range kinds {
		if n.Kind == k {
			return true
		}
	}
	return false
}

// IndexInParent returns getIndexInParent().
func (n *Node) IndexInParent() int { return n.index }

// Root returns getRoot(), the ApexFile node.
func (n *Node) Root() *Node {
	r := n
	for r.Parent != nil {
		r = r.Parent
	}
	return r
}

// Child returns getChild(i), or nil when i is out of range.
func (n *Node) Child(i int) *Node {
	if i < 0 || i >= len(n.Children) {
		return nil
	}
	return n.Children[i]
}

// NumChildren returns getNumChildren().
func (n *Node) NumChildren() int { return len(n.Children) }

// FirstChild returns firstChild(kind): the first child of the kind, or nil.
func (n *Node) FirstChild(kind string) *Node { return n.firstChild(kind) }

// LastChild returns getLastChild(), or nil.
func (n *Node) LastChild() *Node {
	if len(n.Children) == 0 {
		return nil
	}
	return n.Children[len(n.Children)-1]
}

// ChildrenOf returns children(kind): the children of the kind.
func (n *Node) ChildrenOf(kind string) []*Node {
	var out []*Node
	for _, c := range n.Children {
		if c.Kind == kind {
			out = append(out, c)
		}
	}
	return out
}

// NextSibling returns getNextSibling(), or nil.
func (n *Node) NextSibling() *Node {
	if n.Parent == nil {
		return nil
	}
	return n.Parent.Child(n.index + 1)
}

// PreviousSibling returns getPreviousSibling(), or nil.
func (n *Node) PreviousSibling() *Node {
	if n.Parent == nil {
		return nil
	}
	return n.Parent.Child(n.index - 1)
}

// IsFindBoundary returns isFindBoundary(): true for classes, interfaces,
// enums and triggers (BaseApexClass).
func (n *Node) IsFindBoundary() bool { return n.isBaseApexClass() }

// IsUserClassOrInterface reports "instanceof ASTUserClassOrInterface":
// a class, interface, enum or trigger.
func (n *Node) IsUserClassOrInterface() bool { return n.isBaseApexClass() }

// DescendantsMatching returns the descendants for which match returns
// true, in document order. As PMD's descendants(), it does not look into
// the nodes below a find boundary (a nested class, interface, enum or
// trigger) unless cross is true; the boundary node itself is included.
func (n *Node) DescendantsMatching(match func(*Node) bool, cross bool) []*Node {
	var out []*Node
	var walk func(*Node)
	walk = func(p *Node) {
		for _, c := range p.Children {
			if match(c) {
				out = append(out, c)
			}
			if cross || !c.IsFindBoundary() {
				walk(c)
			}
		}
	}
	walk(n)
	return out
}

// Descendants returns descendants(kind): the descendants of the kinds in
// document order, without crossing find boundaries.
func (n *Node) Descendants(kinds ...string) []*Node {
	return n.DescendantsMatching(func(c *Node) bool { return c.Is(kinds...) }, false)
}

// DescendantsCrossing returns descendants(kind).crossFindBoundaries().
func (n *Node) DescendantsCrossing(kinds ...string) []*Node {
	return n.DescendantsMatching(func(c *Node) bool { return c.Is(kinds...) }, true)
}

// FirstDescendant returns descendants(kind).first(), or nil.
func (n *Node) FirstDescendant(kinds ...string) *Node {
	var found *Node
	var walk func(*Node) bool
	walk = func(p *Node) bool {
		for _, c := range p.Children {
			if c.Is(kinds...) {
				found = c
				return true
			}
			if !c.IsFindBoundary() && walk(c) {
				return true
			}
		}
		return false
	}
	walk(n)
	return found
}

// HasDescendant returns descendants(kind).nonEmpty().
func (n *Node) HasDescendant(kinds ...string) bool { return n.FirstDescendant(kinds...) != nil }

// DescendantsOrSelf returns descendantsOrSelf().filterIs(kind), without
// crossing find boundaries below the node.
func (n *Node) DescendantsOrSelf(kinds ...string) []*Node {
	var out []*Node
	if n.Is(kinds...) {
		out = append(out, n)
	}
	return append(out, n.Descendants(kinds...)...)
}

// FirstAncestor returns ancestors(kind).first(): the nearest ancestor of
// one of the kinds, or nil.
func (n *Node) FirstAncestor(kinds ...string) *Node {
	return n.firstAncestor(func(a *Node) bool { return a.Is(kinds...) })
}

// FirstAncestorMatching returns the nearest ancestor for which match
// returns true, or nil.
func (n *Node) FirstAncestorMatching(match func(*Node) bool) *Node {
	return n.firstAncestor(match)
}

// Ancestors returns ancestors(): the parent, its parent and so on.
func (n *Node) Ancestors() []*Node {
	var out []*Node
	for p := n.Parent; p != nil; p = p.Parent {
		out = append(out, p)
	}
	return out
}

// Modifiers returns the ModifierNode child that getModifiers() of a
// class, method, field, property, parameter or variable declaration
// statement returns, or nil.
func (n *Node) Modifiers() *Node { return n.firstChild("ModifierNode") }

// ModifierNode methods (AccessNode).

// IsPublic returns isPublic() of a ModifierNode.
func (n *Node) IsPublic() bool { return n.modifiers()&accessPublic == accessPublic }

// IsProtected returns isProtected() of a ModifierNode.
func (n *Node) IsProtected() bool { return n.modifiers()&accessProtected == accessProtected }

// IsPrivate returns isPrivate() of a ModifierNode.
func (n *Node) IsPrivate() bool { return n.modifiers()&accessPrivate == accessPrivate }

// IsAbstract returns isAbstract() of a ModifierNode.
func (n *Node) IsAbstract() bool { return n.modifiers()&accessAbstract == accessAbstract }

// IsStatic returns isStatic() of a ModifierNode.
func (n *Node) IsStatic() bool { return n.modifiers()&accessStatic == accessStatic }

// IsFinal returns isFinal() of a ModifierNode.
func (n *Node) IsFinal() bool { return n.modifiers()&accessFinal == accessFinal }

// IsTransient returns isTransient() of a ModifierNode.
func (n *Node) IsTransient() bool { return n.modifiers()&accessTransient == accessTransient }

// ModifierBits returns getModifiers() of a ModifierNode.
func (n *Node) ModifierBits() int { return n.modifiers() }

// ReferenceNames returns ASTReferenceExpression.getNames(): the names of
// the identifiers of the reference.
func (n *Node) ReferenceNames() []string {
	if n.Kind != "ReferenceExpression" {
		return nil
	}
	names := make([]string, len(n.many))
	for i, m := range n.many {
		names[i] = m.(*summit.Identifier).String
	}
	return names
}

// HasRealLoc returns hasRealLoc().
func (n *Node) HasRealLoc() bool { return n.RealLoc() }

// SourceText returns the text of the file the node was parsed from, with
// line endings normalized as PMD normalizes them. Only the root has it.
func (n *Node) SourceText() string {
	if r := n.Root(); r.doc != nil {
		return r.doc.text
	}
	return ""
}

// AnnotationParameterBooleanValue returns
// ASTAnnotationParameter.getBooleanValue(): the value of a boolean literal
// given as the parameter's value, and false for any other value.
func (n *Node) AnnotationParameterBooleanValue() bool {
	if n.Kind != "AnnotationParameter" {
		return false
	}
	arg := n.single.(*summit.ElementArgument)
	if ev, ok := arg.Value.(*summit.ExpressionValue); ok {
		if l, ok := ev.Value.(*summit.LiteralExpression); ok && l.Kind == summit.LiteralBoolean {
			return l.BoolValue
		}
	}
	return false
}

// RunAsMode returns AbstractDmlStatement.getRunAsMode() of a DML
// statement: "USER_MODE" or "SYSTEM_MODE" for "insert as user" and
// "insert as system" (the name of Summit's DmlStatement.AccessLevel), and
// ok false when the statement names no access level (Optional.empty()).
// PMD does not expose it as an XPath attribute.
func (n *Node) RunAsMode() (mode string, ok bool) {
	d, isDML := n.single.(*summit.DmlStatement)
	if !isDML {
		return "", false
	}
	switch d.Access {
	case summit.AccessUserMode:
		return "USER_MODE", true
	case summit.AccessSystemMode:
		return "SYSTEM_MODE", true
	}
	return "", false
}

// FieldValue returns ASTField.getValue(): the value of the field's
// initializer when it is a literal, converted as literalToString converts
// it, and ok false when the Java method returns null (no initializer, or
// an initializer that is not a literal). The Value attribute gives "" in
// both cases.
func (n *Node) FieldValue() (value string, ok bool) {
	if n.Kind != "Field" || n.field == nil {
		return "", false
	}
	if l, isLiteral := n.field.value.(*summit.LiteralExpression); isLiteral {
		return literalToString(l), true
	}
	return "", false
}
