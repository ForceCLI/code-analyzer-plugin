// Package vf builds the tree PMD 7.29.0 builds for Visualforce pages and
// components (pmd-visualforce): the parser JavaCC 5.0 generates from
// Vf.jjt with JJTree, the AST node classes with their XPath attributes, and
// the data types VfExpressionTypeVisitor gives identifiers and literals
// from Apex controllers and object metadata. See "Visualforce tree" in
// engines/pmd/PORT_NOTES.md.
package vf

import "strconv"

// NodeKind is the class of a node, named as PMD names it in XPath
// (getXPathNodeName: VfParserImplTreeConstants.jjtNodeName).
type NodeKind int

const (
	CompilationUnit NodeKind = iota
	Content
	Text
	ElExpression
	Expression
	NegationExpression
	DotExpression
	Arguments
	Literal
	Identifier
	CData
	Element
	Attribute
	AttributeValue
	Declaration
	DoctypeDeclaration
	DoctypeExternalID
	HtmlScript
)

var nodeNames = [...]string{
	CompilationUnit:    "CompilationUnit",
	Content:            "Content",
	Text:               "Text",
	ElExpression:       "ElExpression",
	Expression:         "Expression",
	NegationExpression: "NegationExpression",
	DotExpression:      "DotExpression",
	Arguments:          "Arguments",
	Literal:            "Literal",
	Identifier:         "Identifier",
	CData:              "CData",
	Element:            "Element",
	Attribute:          "Attribute",
	AttributeValue:     "AttributeValue",
	Declaration:        "Declaration",
	DoctypeDeclaration: "DoctypeDeclaration",
	DoctypeExternalID:  "DoctypeExternalId",
	HtmlScript:         "HtmlScript",
}

func (k NodeKind) String() string { return nodeNames[k] }

// Node is a node of PMD's Visualforce tree.
type Node struct {
	Kind     NodeKind
	Parent   *Node
	Children []*Node
	// index is the node's index in its parent's children.
	index int

	// Image is the node's image (null unless HasImage): the text of a
	// Text, CData, Literal or Identifier.
	Image    string
	HasImage bool
	// Name is the name of an Element, Attribute, Declaration or
	// DoctypeDeclaration.
	Name string
	// Empty and Unclosed are the flags of an Element.
	Empty, Unclosed bool
	// URI and PublicID are the identifiers of a DoctypeExternalId;
	// HasPublicID tells whether it has a public identifier.
	URI, PublicID string
	HasPublicID   bool
	// DataType is the type of an Identifier or Literal, nil when none was
	// found.
	DataType *DataType

	// First and Last are the first and last tokens of the node (PMD's
	// JjtreeNode); the region of the node goes from the start of First to
	// the end of Last.
	First, Last *Token

	BeginLine, BeginColumn, EndLine, EndColumn int

	doc *document
}

// XPathName is the node's name in XPath.
func (n *Node) XPathName() string { return n.Kind.String() }

// IndexInParent is the node's index among its parent's children.
func (n *Node) IndexInParent() int { return n.index }

// FirstChild returns the first child of the kind, or nil
// (Node.firstChild).
func (n *Node) FirstChild(kind NodeKind) *Node {
	for _, c := range n.Children {
		if c.Kind == kind {
			return c
		}
	}
	return nil
}

// ChildrenOf returns the children of the kind.
func (n *Node) ChildrenOf(kind NodeKind) []*Node {
	var out []*Node
	for _, c := range n.Children {
		if c.Kind == kind {
			out = append(out, c)
		}
	}
	return out
}

// Descendants returns the descendants of the kind in document order
// (Node.descendants: the Visualforce tree has no find boundaries).
func (n *Node) Descendants(kind NodeKind) []*Node {
	var out []*Node
	var walk func(*Node)
	walk = func(m *Node) {
		for _, c := range m.Children {
			if c.Kind == kind {
				out = append(out, c)
			}
			walk(c)
		}
	}
	walk(n)
	return out
}

// FirstDescendant returns the first descendant of the kind, or nil.
func (n *Node) FirstDescendant(kind NodeKind) *Node {
	for _, c := range n.Children {
		if c.Kind == kind {
			return c
		}
		if d := c.FirstDescendant(kind); d != nil {
			return d
		}
	}
	return nil
}

// Text is the source text of the node's region (Node.getText).
func (n *Node) Text() string { return n.doc.slice(n.First.Start, n.Last.End) }

// HasNamespacePrefix, NamespacePrefix and LocalName are the getters of
// ASTElement and ASTAttribute: the parts of the name around its first
// colon.
func (n *Node) HasNamespacePrefix() bool {
	_, _, ok := cutColon(n.Name)
	return ok
}

func (n *Node) NamespacePrefix() string {
	prefix, _, _ := cutColon(n.Name)
	return prefix
}

func (n *Node) LocalName() string {
	_, local, _ := cutColon(n.Name)
	return local
}

func cutColon(name string) (prefix, local string, ok bool) {
	for i := 0; i < len(name); i++ {
		if name[i] == ':' {
			return name[:i], name[i+1:], true
		}
	}
	return "", name, false
}

// Getter is an XPath attribute of a node: a getter of its class that
// AttributeAxisIterator finds.
type Getter struct {
	Name  string
	Value string
	// Integer marks an int getter, Boolean a boolean getter and Null a
	// getter that returns null.
	Integer, Boolean, Null bool
}

// Getters returns the node's XPath attributes in the order
// AttributeAxisIterator gives them (the order of PMD's tree dumps, which
// sort them by name): the coordinates and Image of every node, and the
// getters of its class.
func (n *Node) Getters() []Getter {
	g := []Getter{
		{Name: "BeginColumn", Value: strconv.Itoa(n.BeginColumn), Integer: true},
		{Name: "BeginLine", Value: strconv.Itoa(n.BeginLine), Integer: true},
		{Name: "EndColumn", Value: strconv.Itoa(n.EndColumn), Integer: true},
		{Name: "EndLine", Value: strconv.Itoa(n.EndLine), Integer: true},
		{Name: "Image", Value: n.Image, Null: !n.HasImage},
	}
	switch n.Kind {
	case Element:
		g = append(g,
			boolGetter("Empty", n.Empty),
			boolGetter("HasNamespacePrefix", n.HasNamespacePrefix()),
			Getter{Name: "LocalName", Value: n.LocalName()},
			Getter{Name: "Name", Value: n.Name},
			Getter{Name: "NamespacePrefix", Value: n.NamespacePrefix()},
			boolGetter("Unclosed", n.Unclosed))
	case Attribute:
		g = append(g,
			boolGetter("HasNamespacePrefix", n.HasNamespacePrefix()),
			Getter{Name: "LocalName", Value: n.LocalName()},
			Getter{Name: "Name", Value: n.Name},
			Getter{Name: "NamespacePrefix", Value: n.NamespacePrefix()})
	case Declaration, DoctypeDeclaration:
		g = append(g, Getter{Name: "Name", Value: n.Name})
	case DoctypeExternalID:
		g = append(g,
			boolGetter("HasPublicId", n.HasPublicID),
			Getter{Name: "PublicId", Value: n.PublicID},
			Getter{Name: "Uri", Value: n.URI})
	case Identifier, Literal:
		if n.DataType == nil {
			g = append(g, Getter{Name: "DataType", Null: true})
		} else {
			g = append(g, Getter{Name: "DataType", Value: n.DataType.Name})
		}
	}
	return g
}

func boolGetter(name string, v bool) Getter {
	return Getter{Name: name, Value: strconv.FormatBool(v), Boolean: true}
}
