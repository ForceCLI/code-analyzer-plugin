package apex

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/summit"
)

// Node is a node of PMD's Apex syntax tree. Kind is the XPath name PMD gives
// the node: the class name of the AST node without the "AST" prefix, such as
// "UserClass" or "MethodCallExpression".
type Node struct {
	Kind     string
	Parent   *Node
	Children []*Node

	// BeginLine, BeginColumn, EndLine and EndColumn are the coordinates PMD
	// reports: lines and columns start at 1 and the end column is the column
	// after the last character. Nodes without a source location of their own
	// (RealLoc false) take the coordinates of their parent.
	BeginLine   int
	BeginColumn int
	EndLine     int
	EndColumn   int

	// attributes holds the XPath attributes, sorted by name.
	attributes []Attribute
	// index is the position of the node among its parent's children.
	index int

	// The fields below hold what the PMD node class wraps.
	wrap wrapKind
	// single is the Summit node of an AbstractApexNode.Single.
	single summit.Node
	// many are the Summit nodes of an AbstractApexNode.Many.
	many []summit.Node

	region    textRegion
	hasRegion bool

	method *methodInfo
	field  *fieldInfo

	referenceType      string
	safe               bool
	receiverComponents []*summit.Identifier
	hasElseStatement   bool
	curlyBrace         bool
	containsComment    bool
	commentText        string
	suppressions       []SuppressionComment
	// doc is the document of the file; only the root has it.
	doc *document
}

type wrapKind int

const (
	wrapSingle wrapKind = iota
	wrapMany
	wrapEmpty
	wrapMethod
	wrapField
	wrapFormalComment
	wrapRoot
)

// methodInfo holds the details ASTMethod stores instead of a Summit node, so
// that synthetic methods are possible.
type methodInfo struct {
	name           string
	internalName   string
	parameterTypes []string
	returnType     string
	loc            summit.SourceLocation
}

// fieldInfo holds the details of an ASTField.
type fieldInfo struct {
	name     *summit.Identifier
	value    summit.Expression
	typeName string
	isEnum   bool
}

const (
	constructorID = "<init>"
	staticInitID  = "<clinit>"
	triggerInvoke = "<invoke>"
)

func newNode(kind string, wrap wrapKind) *Node {
	return &Node{Kind: kind, wrap: wrap}
}

func newSingle(kind string, n summit.Node) *Node {
	return &Node{Kind: kind, wrap: wrapSingle, single: n}
}

func newMany(kind string, nodes []summit.Node) *Node {
	return &Node{Kind: kind, wrap: wrapMany, many: nodes}
}

func (n *Node) addChild(c *Node) {
	c.Parent = n
	n.Children = append(n.Children, c)
}

func (n *Node) insertChild(c *Node, index int) {
	c.Parent = n
	n.Children = append(n.Children, nil)
	copy(n.Children[index+1:], n.Children[index:])
	n.Children[index] = c
}

// firstChild returns the first child of a kind.
func (n *Node) firstChild(kind string) *Node {
	for _, c := range n.Children {
		if c.Kind == kind {
			return c
		}
	}
	return nil
}

// firstAncestor returns the nearest ancestor for which match returns true.
func (n *Node) firstAncestor(match func(*Node) bool) *Node {
	for p := n.Parent; p != nil; p = p.Parent {
		if match(p) {
			return p
		}
	}
	return nil
}

// isBaseApexClass reports whether the node is a BaseApexClass: a class,
// interface, enum or trigger.
func (n *Node) isBaseApexClass() bool {
	switch n.Kind {
	case "UserClass", "UserInterface", "UserEnum", "UserTrigger":
		return true
	}
	return false
}

// isUserClassOrInterface mirrors "instanceof ASTUserClassOrInterface", which
// every BaseApexClass implements.
func (n *Node) isUserClassOrInterface() bool { return n.isBaseApexClass() }

// RealLoc mirrors ApexNode.hasRealLoc: whether the node has a location of
// its own in the source.
func (n *Node) RealLoc() bool {
	switch n.wrap {
	case wrapRoot:
		return true
	case wrapSingle:
		return !n.single.SourceLocation().IsUnknown()
	case wrapMany:
		if n.Kind == "ReferenceExpression" {
			return len(n.many) > 0
		}
		if len(n.many) == 0 {
			return false
		}
		for _, m := range n.many {
			if m.SourceLocation().IsUnknown() {
				return false
			}
		}
		return true
	case wrapField:
		if n.field.isEnum {
			for _, m := range n.many {
				if m.SourceLocation().IsUnknown() {
					return false
				}
			}
			return true
		}
		typeRef := n.many[0].(*summit.TypeRef)
		all := true
		for _, c := range typeRef.Components {
			if c.ID.SourceLocation().IsUnknown() {
				all = false
			}
		}
		for _, m := range n.many[1:] {
			if m.SourceLocation().IsUnknown() {
				all = false
			}
		}
		return all
	case wrapMethod:
		return !n.method.loc.IsUnknown()
	}
	return false
}

// Attributes returns the XPath attributes of the node, sorted by name. They
// include the coordinates (BeginLine and so on), which PMD's XML dump omits.
func (n *Node) Attributes() []Attribute { return n.attributes }

// Attribute returns the value of an attribute as PMD's XPath sees it as a
// string.
func (n *Node) Attribute(name string) (string, bool) {
	for _, a := range n.attributes {
		if a.Name == name {
			return a.Value, true
		}
	}
	return "", false
}

// Walk calls fn for the node and its descendants in document order. If fn
// returns false, the children of that node are skipped.
func (n *Node) Walk(fn func(*Node) bool) {
	if !fn(n) {
		return
	}
	for _, c := range n.Children {
		c.Walk(fn)
	}
}
