// Package xpath evaluates PMD XPath rules over syntax trees.
//
// PMD 7 evaluates XPath 3.1 with Saxon over a view of its syntax tree
// (net.sourceforge.pmd.lang.rule.xpath.internal): a document node whose only
// child is the root node, one element per syntax tree node named by the
// node's XPath name, and one attribute per XPath attribute with a typed value.
// This package builds the same view as an XDM tree of
// github.com/knroy/go-xml, which implements XPath 3.1, and evaluates compiled
// rule expressions over it with rule properties bound as variables and PMD's
// XPath functions (pmd:fileName, pmd:startLine, pmd:endLine,
// pmd:startColumn, pmd:endColumn) registered.
package xpath

import (
	"errors"
	"fmt"
	"runtime"
	"slices"
	"strconv"
	"sync"
	"weak"

	"github.com/knroy/go-xml/v2/xdm"
	gx "github.com/knroy/go-xml/v2/xpath"
)

// Kind is the XDM node kind a syntax tree node is exposed as. PMD exposes
// nodes implementing its TextNode and CommentNode interfaces as text and
// comment nodes, and all other nodes as elements.
type Kind int

const (
	Element Kind = iota
	Text
	Comment
)

// Type is the type of an attribute value. PMD derives it from the Java
// return type of the attribute's getter (DomainConversion).
type Type int

const (
	// String is a java.lang.String, Character, Class, Pattern or enum
	// value: xs:string.
	String Type = iota
	// Untyped is a null value: xs:untypedAtomic with an empty string.
	Untyped
	// Boolean is xs:boolean.
	Boolean
	// Integer is a Java int or long: xs:integer.
	Integer
	// Double is a Java double or float: xs:double.
	Double
	// List is a java.util.Collection: a sequence of xs:string, one per
	// element.
	List
)

// Attribute is an XPath attribute of a node.
type Attribute struct {
	Name string
	Type Type
	// Value is the attribute's string value, the lexical form of its typed
	// value for the atomic types.
	Value string
	// Items holds the elements of a List attribute.
	Items []string
}

// Info is what XPath sees of one syntax tree node.
type Info struct {
	Kind Kind
	// Name is the element name (PMD's getXPathNodeName).
	Name string
	// Text is the string value of a text or comment node.
	Text       string
	Attributes []Attribute
	// The coordinates returned by pmd:startLine and the other coordinate
	// functions.
	BeginLine, BeginColumn, EndLine, EndColumn int
}

// Tree gives Build access to a syntax tree with nodes of type N.
type Tree[N comparable] interface {
	Children(n N) []N
	// Info returns what XPath sees of n. attrs has length zero; Info may
	// append n's attributes to it and return the result as Attributes.
	// Build reads the attributes before it calls Info again, and passes
	// the same array to every call, so a tree that appends to attrs
	// allocates no slice per node.
	Info(n N, attrs []Attribute) Info
}

// Document is the XDM view of one syntax tree. It is read-only once built
// and can be queried from several goroutines.
type Document[N comparable] struct {
	root N
	tree *xdm.Tree
	// xdmIndex holds the xdm.Node.Index of the document node and of each
	// element, text and comment node, in ascending order; nodes and info
	// hold the syntax tree node and Info at the same position. Attribute
	// nodes, which outnumber the others several times over, have no
	// entry.
	xdmIndex []uint32
	nodes    []N
	info     []Info
	funcs    *gx.Library
	// rootElement is the element of the syntax tree's root node, the
	// context item of every evaluation.
	rootElement *xdm.Node

	// index maps the syntax tree nodes to their position in nodes, for
	// Matches.
	indexOnce sync.Once
	index     map[N]int
}

// Namespaces declared in every expression: the standard XPath 3.1 prefixes,
// and pmd for PMD's functions.
const (
	nsFn    = "http://www.w3.org/2005/xpath-functions"
	nsPMD   = "http://pmd.sourceforge.net/pmd-core"
	nsXS    = "http://www.w3.org/2001/XMLSchema"
	nsXSI   = "http://www.w3.org/2001/XMLSchema-instance"
	nsXML   = "http://www.w3.org/XML/1998/namespace"
	nsMath  = "http://www.w3.org/2005/xpath-functions/math"
	nsMap   = "http://www.w3.org/2005/xpath-functions/map"
	nsArray = "http://www.w3.org/2005/xpath-functions/array"
	nsErr   = "http://www.w3.org/2005/xqt-errors"
)

// listType is the type annotation of List attributes. Their typed value is
// supplied with xdm.Typing.TypedValue, so it is not derived from the string
// value.
const listType = "{" + nsPMD + "}List"

var builtins = gx.Builtins()

func init() {
	// Saxon evaluates backreferences to groups of variable width, such as
	// "(a*)\1"; go-xml does so only with its backtracking matcher enabled.
	// The patterns come from rulesets, not from the analyzed source, and the
	// matcher's step budget turns a match that runs too long into the error
	// XPDY0130.
	gx.SetBacktrackingRegex(true)
}

// Build builds the XDM view of the tree under root. fileName is what
// pmd:fileName() returns; PMD returns the file name without directories.
func Build[N comparable](t Tree[N], root N, fileName string) *Document[N] {
	x := xdm.NewTree()
	d := &Document[N]{root: root, tree: x}
	d.set(x.Root, root, Info{})
	var attrs []Attribute
	var add func(parent *xdm.Node, n N)
	add = func(parent *xdm.Node, n N) {
		info := t.Info(n, attrs[:0])
		var e *xdm.Node
		switch info.Kind {
		case Text:
			e = parent.AppendText(info.Text)
		case Comment:
			e = parent.AppendComment(info.Text)
		default:
			e = parent.AppendElement(xdm.QName{Local: info.Name})
			for _, a := range info.Attributes {
				appendAttribute(e, a)
			}
		}
		if cap(info.Attributes) > cap(attrs) {
			attrs = info.Attributes
		}
		info.Attributes = nil
		d.set(e, n, info)
		if info.Kind == Element {
			for _, c := range t.Children(n) {
				add(e, c)
			}
		}
	}
	add(x.Root, root)
	x.Finalize()
	d.rootElement = x.Root.FirstChild()
	d.funcs = d.library(fileName)
	return d
}

// set records the syntax tree node of an XDM node. Build calls it in
// document order, so xdmIndex stays sorted.
func (d *Document[N]) set(e *xdm.Node, n N, info Info) {
	d.xdmIndex = append(d.xdmIndex, uint32(e.Index()))
	d.nodes = append(d.nodes, n)
	d.info = append(d.info, info)
}

// position returns the position in nodes and info of the XDM node with
// index i.
func (d *Document[N]) position(i int) (int, bool) {
	return slices.BinarySearch(d.xdmIndex, uint32(i))
}

func appendAttribute(e *xdm.Node, a Attribute) {
	name := xdm.QName{Local: a.Name}
	switch a.Type {
	case Untyped:
		e.AppendAttr(name, a.Value)
	case Boolean:
		e.AppendAttr(name, a.Value).SetTypeAnnotation("boolean")
	case Integer:
		e.AppendAttr(name, a.Value).SetTypeAnnotation("integer")
	case Double:
		e.AppendAttr(name, javaDoubleToXSD(a.Value)).SetTypeAnnotation("double")
	case List:
		items := make([]*xdm.Atomic, len(a.Items))
		for i, item := range a.Items {
			items[i] = xdm.NewString(item)
		}
		e.AppendAttr(name, a.Value).ApplyTyping(xdm.Typing{TypeAnnotation: listType, TypedValue: xdm.NewTypedValue(items...)})
	default:
		e.AppendAttr(name, a.Value).SetTypeAnnotation("string")
	}
}

// javaDoubleToXSD converts the infinite values of Double.toString to the
// lexical forms of xs:double.
func javaDoubleToXSD(v string) string {
	switch v {
	case "Infinity":
		return "INF"
	case "-Infinity":
		return "-INF"
	}
	return v
}

// node returns the syntax tree node of an XDM node of the document.
func (d *Document[N]) node(n *xdm.Node) (N, Info, bool) {
	var zero N
	if n.Tree() != d.tree {
		return zero, Info{}, false
	}
	switch n.Kind() {
	case xdm.KindDocument, xdm.KindElement, xdm.KindText, xdm.KindComment:
	default:
		return zero, Info{}, false
	}
	if n.Kind() == xdm.KindDocument {
		n = d.rootElement
	}
	p, ok := d.position(n.Index())
	if !ok {
		return zero, Info{}, false
	}
	return d.nodes[p], d.info[p], true
}

// library returns the function library of the document: the XPath 3.1
// functions and PMD's default XPath functions (DefaultXPathFunctions).
//
// The functions refer to the document through a weak pointer. go-xml
// caches, on each function call of a compiled expression, the library the
// call was first resolved with, and keeps it as long as the expression;
// a strong reference would keep the first document each rule ran on, and
// its syntax tree, until the end of the run. Select, Matches and Strings
// keep the document alive while they evaluate.
func (d *Document[N]) library(fileName string) *gx.Library {
	ref := weak.Make(d)
	lib := gx.NewLibrary(builtins)
	lib.Add(gx.Function{
		Name:  xdm.QName{URI: nsPMD, Local: "fileName"},
		Arity: 0,
		Call: func(ctx *gx.Context, _ []xdm.Sequence) (xdm.Sequence, error) {
			if ctx.Item == nil {
				return nil, errors.New("cannot call function 'fileName' without context item")
			}
			return xdm.Sequence{xdm.NewString(fileName)}, nil
		},
	})
	coordinate := func(name string, get func(Info) int) {
		lib.Add(gx.Function{
			Name:  xdm.QName{URI: nsPMD, Local: name},
			Arity: 1,
			Call: func(_ *gx.Context, args []xdm.Sequence) (xdm.Sequence, error) {
				if len(args[0]) == 1 {
					if n, ok := args[0][0].(*xdm.Node); ok {
						if d := ref.Value(); d != nil {
							if _, info, ok := d.node(n); ok {
								return xdm.Sequence{xdm.NewInteger(int64(get(info)))}, nil
							}
						}
					}
				}
				return nil, fmt.Errorf("cannot call function '%s' on argument %v", name, args[0])
			},
		})
	}
	coordinate("startLine", func(i Info) int { return i.BeginLine })
	coordinate("endLine", func(i Info) int { return i.EndLine })
	coordinate("startColumn", func(i Info) int { return i.BeginColumn })
	coordinate("endColumn", func(i Info) int { return i.EndColumn })
	return lib
}

type namespaces struct{}

func (namespaces) ResolvePrefix(prefix string) (string, bool) {
	switch prefix {
	case "fn":
		return nsFn, true
	case "pmd":
		return nsPMD, true
	case "xs":
		return nsXS, true
	case "xsi":
		return nsXSI, true
	case "xml":
		return nsXML, true
	case "math":
		return nsMath, true
	case "map":
		return nsMap, true
	case "array":
		return nsArray, true
	case "err":
		return nsErr, true
	}
	return "", false
}

func (namespaces) DefaultElementNamespace() string  { return "" }
func (namespaces) DefaultFunctionNamespace() string { return nsFn }

// Query is a compiled rule expression with its rule properties. It can be
// evaluated from several goroutines.
type Query struct {
	src  string
	expr *gx.Compiled
	vars []variable
}

type variable struct {
	name  xdm.QName
	value xdm.Sequence
}

// Compile compiles a rule's XPath 3.1 expression. properties are the rule's
// properties other than xpath, with their configured or default values; each
// is bound to the variable of the same name. Values are converted as PMD's
// DomainConversion converts them: nil, string, bool, int, int64, float32,
// float64, fmt.Stringer (for regular expressions and enums) and slices of
// these (as sequences).
func Compile(expr string, properties map[string]any) (*Query, error) {
	c, err := gx.CompileWith(expr, gx.CompileOptions{Namespaces: namespaces{}, Version: gx.XPath31})
	if err != nil {
		return nil, err
	}
	q := &Query{src: expr, expr: c}
	for name, v := range properties {
		seq, err := convert(v)
		if err != nil {
			return nil, fmt.Errorf("property %s: %w", name, err)
		}
		q.vars = append(q.vars, variable{name: xdm.QName{Local: name}, value: seq})
	}
	return q, nil
}

// String returns the source of the expression.
func (q *Query) String() string { return q.src }

func convert(v any) (xdm.Sequence, error) {
	switch v := v.(type) {
	case []any:
		var seq xdm.Sequence
		for _, e := range v {
			s, err := convert(e)
			if err != nil {
				return nil, err
			}
			seq = append(seq, s...)
		}
		return seq, nil
	case []string:
		seq := make(xdm.Sequence, len(v))
		for i, e := range v {
			seq[i] = xdm.NewString(e)
		}
		return seq, nil
	case []int:
		seq := make(xdm.Sequence, len(v))
		for i, e := range v {
			seq[i] = xdm.NewInteger(int64(e))
		}
		return seq, nil
	}
	a, err := atomic(v)
	if err != nil {
		return nil, err
	}
	return xdm.Sequence{a}, nil
}

func atomic(v any) (*xdm.Atomic, error) {
	switch v := v.(type) {
	case nil:
		return xdm.NewUntypedAtomic(""), nil
	case string:
		return xdm.NewString(v), nil
	case bool:
		return xdm.NewBoolean(v), nil
	case int:
		return xdm.NewInteger(int64(v)), nil
	case int64:
		return xdm.NewInteger(v), nil
	case float32:
		return xdm.NewFloat(float64(v)), nil
	case float64:
		return xdm.NewDouble(v), nil
	case fmt.Stringer:
		return xdm.NewString(v.String()), nil
	}
	return nil, fmt.Errorf("unsupported value type %T", v)
}

func (q *Query) eval(funcs *gx.Library, item *xdm.Node) (xdm.Sequence, error) {
	ctx := gx.NewContext(item, funcs)
	for _, v := range q.vars {
		ctx = ctx.WithVar(v.name, v.value)
	}
	return q.expr.Eval(ctx)
}

// Select evaluates the query with the root node of the tree as context item
// and returns the selected nodes in document order without duplicates, as
// PMD's SaxonXPathRuleQuery.evaluate does. The document node stands for the
// root node. A result item that is not a node of the tree, such as an
// attribute or an atomic value, is an error, as in PMD.
func Select[N comparable](q *Query, d *Document[N]) ([]N, error) {
	seq, err := q.eval(d.funcs, d.rootElement)
	runtime.KeepAlive(d)
	if err != nil {
		return nil, err
	}
	seen := map[int]bool{}
	var positions []int
	for _, it := range seq {
		n, ok := it.(*xdm.Node)
		if !ok {
			return nil, fmt.Errorf("XPath rule expression returned a non-node: %s", describe(it))
		}
		if _, _, ok := d.node(n); !ok {
			return nil, fmt.Errorf("XPath rule expression returned a non-node: %s", describe(it))
		}
		if n.Kind() == xdm.KindDocument {
			n = d.rootElement
		}
		p, _ := d.position(n.Index())
		if !seen[p] {
			seen[p] = true
			positions = append(positions, p)
		}
	}
	slices.Sort(positions)
	out := make([]N, len(positions))
	for k, p := range positions {
		out[k] = d.nodes[p]
	}
	return out, nil
}

// Matches evaluates the query with a node of the tree as context item and
// reports whether the result is not empty, as PMD evaluates a rule's
// violationSuppressXPath on the node of a violation.
func Matches[N comparable](q *Query, d *Document[N], n N) (bool, error) {
	d.indexOnce.Do(func() {
		d.index = make(map[N]int, len(d.nodes))
		for p, node := range d.nodes {
			if _, ok := d.index[node]; !ok {
				d.index[node] = p
			}
		}
	})
	p, ok := d.index[n]
	if !ok {
		return false, fmt.Errorf("the node is not in the tree")
	}
	item := d.tree.NodeAt(int(d.xdmIndex[p]))
	if n == d.root {
		item = d.rootElement
	}
	seq, err := q.eval(d.funcs, item)
	runtime.KeepAlive(d)
	if err != nil {
		return false, err
	}
	return len(seq) > 0, nil
}

// Strings evaluates the query like Select and returns the string value of
// each result item.
func Strings[N comparable](q *Query, d *Document[N]) ([]string, error) {
	seq, err := q.eval(d.funcs, d.rootElement)
	runtime.KeepAlive(d)
	if err != nil {
		return nil, err
	}
	out := make([]string, len(seq))
	for i, it := range seq {
		switch v := it.(type) {
		case *xdm.Node:
			out[i] = v.StringValue()
		case *xdm.Atomic:
			out[i] = v.String()
		default:
			return nil, fmt.Errorf("result item %d is %s", i, describe(it))
		}
	}
	return out, nil
}

func describe(it xdm.Item) string {
	switch v := it.(type) {
	case *xdm.Node:
		switch v.Kind() {
		case xdm.KindAttribute:
			return "attribute @" + v.Name().Local
		case xdm.KindElement:
			return "element " + v.Name().Local + " of another tree"
		}
		return "node of kind " + strconv.Itoa(int(v.Kind()))
	case *xdm.Atomic:
		return fmt.Sprintf("%v %q", v.Type, v.String())
	}
	return fmt.Sprintf("%T", it)
}
