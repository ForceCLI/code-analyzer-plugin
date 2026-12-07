// Package js builds the tree PMD 7.29.0 builds for JavaScript files
// (pmd-javascript, net.sourceforge.pmd.lang.ecmascript.ast): one node per
// node of the tree of Mozilla Rhino 1.7.15.1, named by Rhino's short node
// names (AstRoot, FunctionNode, Name, ...), with the XPath attributes of
// PMD's node classes.
//
// The port does not use Rhino. It parses the file with skyfire's ESTree
// parser (github.com/octoberswimmer/skyfire/estree) and translates the
// ESTree into the shape of Rhino's tree: the nodes, their order, their text
// regions and the comment nodes that Rhino's parser adds to statement lists.
// Syntax that Rhino 1.7.15 does not parse (classes, modules, async functions,
// spread, optional chaining and so on) is mapped to the nearest Rhino node,
// as documented in engines/pmd/PORT_NOTES.md.
package js

import (
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/xpath"
)

// Node is a node of PMD's JavaScript tree.
type Node struct {
	// Kind is the XPath name of the node, Rhino's AstNode.shortName.
	Kind     string
	Parent   *Node
	Children []*Node

	// Pos and End are the text region of the node, offsets in UTF-16
	// code units of the normalized text.
	Pos, End int

	// The coordinates PMD reports for the node.
	BeginLine, BeginColumn, EndLine, EndColumn int
	// BadLocation is set when PMD cannot compute the coordinates of the
	// region (the region is outside the text).
	BadLocation bool

	// Identifier is the identifier of a Name.
	Identifier string
	// Value is the Value attribute of literals, comments and template
	// characters, and the Name of a Label.
	Value string
	// NullValue is set when Value is null (TemplateCharacters with an
	// invalid escape sequence in a tagged template).
	NullValue bool
	// Operator is the Operator attribute; NullOperator is set when it is
	// null.
	Operator     string
	NullOperator bool
	// Literal is the Literal attribute of a KeywordLiteral: true, false,
	// null, this, debugger or super.
	Literal string
	// Flags is the Flags attribute of a RegExpLiteral.
	Flags string
	// Quote is the quote character of a StringLiteral.
	Quote rune
	// Number is the value of a NumberLiteral.
	Number float64
	// JsDoc is the JSDoc comment Rhino's parser gives the node, when
	// hasJsDoc is set.
	JsDoc    string
	hasJsDoc bool
	// Count holds NumParams, NumComments, NumLabels, NumArguments,
	// NumStatements, NumCases or NumCatchClause.
	Count int

	flags nodeFlags

	// lineno is Rhino's line number of the node, used to decide which
	// comments become statements (Parser.statement).
	lineno int
	// local is the result of Name.isLocalName.
	local bool
	// sideEffects is AstNode.hasSideEffects.
	sideEffects bool
}

type nodeFlags uint32

const (
	flagGetter nodeFlags = 1 << iota
	flagSetter
	flagClosure
	flagForEach
	flagForOf
	flagPostfix
	flagVar
	flagLet
	flagConst
	flagDestructuring
	flagTrailingComma
	flagDefault
	flagIf
	flagResult
	flagElse
	flagLabel
	flagInitializer
	flagCatch
	flagFinally
	flagXMLAttribute
	flagBody
	flagFilter
)

func (n *Node) has(f nodeFlags) bool { return n.flags&f != 0 }

// IsGetter, IsSetter and the other methods below give the attributes the
// rules use.

// HasResult reports the Result attribute of a ReturnStatement or an
// ExpressionStatement.
func (n *Node) HasResult() bool { return n.has(flagResult) }

// Local reports the LocalName attribute of a Name.
func (n *Node) Local() bool { return n.local }

// XPathAttributes returns the attributes PMD gives the node in XPath:
// the getters of its node class that AttributeAxisIterator finds, with
// their DomainConversion types.
func (n *Node) XPathAttributes() []xpath.Attribute {
	return n.AppendXPathAttributes(nil)
}

// AppendXPathAttributes appends the attributes XPathAttributes returns to
// attrs and returns the result.
func (n *Node) AppendXPathAttributes(attrs []xpath.Attribute) []xpath.Attribute {
	if n.BadLocation {
		for _, name := range []string{"BeginColumn", "BeginLine", "EndColumn", "EndLine"} {
			attrs = append(attrs, xpath.Attribute{Name: name, Type: xpath.Untyped})
		}
	} else {
		attrs = append(attrs, intAttr("BeginColumn", n.BeginColumn), intAttr("BeginLine", n.BeginLine),
			intAttr("EndColumn", n.EndColumn), intAttr("EndLine", n.EndLine))
	}
	attrs = append(attrs,
		xpath.Attribute{Name: "Image", Type: xpath.Untyped},
		n.jsDocAttr(),
		boolAttr("SideEffects", n.sideEffects))
	add := func(a ...xpath.Attribute) { attrs = append(attrs, a...) }
	switch n.Kind {
	case "ArrayLiteral", "ObjectLiteral":
		add(boolAttr("Destructuring", n.has(flagDestructuring)), boolAttr("TrailingComma", n.has(flagTrailingComma)))
	case "Assignment", "InfixExpression", "PropertyGet", "XmlMemberGet", "XmlDotQuery":
		add(n.operatorAttr())
	case "AstRoot":
		add(intAttr("NumComments", n.Count))
	case "BreakStatement", "ContinueStatement":
		add(boolAttr("Label", n.has(flagLabel)))
	case "CatchClause":
		add(boolAttr("If", n.has(flagIf)))
	case "Comment", "TemplateCharacters", "RegExpLiteral", "BigIntLiteral":
		if n.NullValue {
			add(xpath.Attribute{Name: "Value", Type: xpath.Untyped})
		} else {
			add(strAttr("Value", n.Value))
		}
		if n.Kind == "RegExpLiteral" {
			add(strAttr("Flags", n.Flags))
		}
	case "ExpressionStatement", "ReturnStatement":
		add(boolAttr("Result", n.has(flagResult)))
	case "ForInLoop":
		add(boolAttr("ForEach", n.has(flagForEach)), boolAttr("ForOf", n.has(flagForOf)))
	case "FunctionCall", "NewExpression":
		add(boolAttr("Arguments", n.Count != 0), intAttr("NumArguments", n.Count))
		if n.Kind == "NewExpression" {
			add(boolAttr("Initializer", n.has(flagInitializer)))
		}
	case "FunctionNode":
		getter, setter := n.has(flagGetter), n.has(flagSetter)
		add(boolAttr("Closure", n.has(flagClosure)), boolAttr("Getter", getter), boolAttr("GetterOrSetter", getter || setter),
			intAttr("NumParams", n.Count), boolAttr("Setter", setter))
	case "IfStatement":
		add(boolAttr("Else", n.has(flagElse)))
	case "KeywordLiteral":
		add(boolAttr("Boolean", n.Literal == "true" || n.Literal == "false"), boolAttr("Debugger", n.Literal == "debugger"),
			strAttr("Literal", n.Literal), boolAttr("Null", n.Literal == "null"), boolAttr("This", n.Literal == "this"))
	case "Label":
		add(strAttr("Name", n.Value))
	case "LabeledStatement":
		add(intAttr("NumLabels", n.Count))
	case "Name":
		add(boolAttr("FunctionCallName", n.IsFunctionCallName()), boolAttr("FunctionNodeName", n.IsFunctionNodeName()),
			boolAttr("FunctionNodeParameter", n.IsFunctionNodeParameter()), boolAttr("GlobalName", !n.local),
			strAttr("Identifier", n.Identifier), boolAttr("LocalName", n.local), boolAttr("VariableDeclaration", n.IsVariableDeclaration()))
	case "NumberLiteral":
		norm, inaccurate := n.numberInfo()
		add(boolAttr("Inaccurate", inaccurate), strAttr("NormalizedImage", norm))
		add(xpath.Attribute{Name: "Number", Type: xpath.Double, Value: javaDouble(n.Number)}, strAttr("Value", n.Value))
	case "ObjectProperty":
		add(boolAttr("Getter", n.has(flagGetter)), n.operatorAttr(), boolAttr("Setter", n.has(flagSetter)))
	case "StringLiteral":
		add(boolAttr("DoubleQuoted", n.Quote == '"'), strAttr("QuoteCharacter", string(n.Quote)), boolAttr("SingleQuoted", n.Quote == '\''),
			strAttr("Value", n.Value))
	case "SwitchCase":
		add(boolAttr("Default", n.has(flagDefault)), intAttr("NumStatements", n.Count))
	case "SwitchStatement":
		add(intAttr("NumCases", n.Count))
	case "TryStatement":
		add(boolAttr("Catch", n.has(flagCatch)), boolAttr("Finally", n.has(flagFinally)), intAttr("NumCatchClause", n.Count))
	case "UnaryExpression", "UpdateExpression":
		postfix := n.has(flagPostfix)
		add(n.operatorAttr(), boolAttr("Postfix", postfix), boolAttr("Prefix", !postfix))
	case "VariableDeclaration":
		add(boolAttr("Const", n.has(flagConst)), boolAttr("Let", n.has(flagLet)), boolAttr("Var", n.has(flagVar)))
	case "VariableInitializer":
		add(boolAttr("Destructuring", n.has(flagDestructuring)))
	case "XmlExpression":
		add(boolAttr("XmlAttribute", n.has(flagXMLAttribute)))
	case "XmlString":
		add(strAttr("Xml", n.Value))
	case "ErrorNode":
		add(strAttr("Message", n.Value))
	case "LetNode":
		add(boolAttr("Body", n.has(flagBody)))
	}
	return attrs
}

func (n *Node) jsDocAttr() xpath.Attribute {
	if !n.hasJsDoc {
		return xpath.Attribute{Name: "JsDoc", Type: xpath.Untyped}
	}
	return strAttr("JsDoc", n.JsDoc)
}

func (n *Node) operatorAttr() xpath.Attribute {
	if n.NullOperator {
		return xpath.Attribute{Name: "Operator", Type: xpath.Untyped}
	}
	return strAttr("Operator", n.Operator)
}

func intAttr(name string, v int) xpath.Attribute {
	return xpath.Attribute{Name: name, Type: xpath.Integer, Value: strconv.Itoa(v)}
}

func boolAttr(name string, v bool) xpath.Attribute {
	return xpath.Attribute{Name: name, Type: xpath.Boolean, Value: strconv.FormatBool(v)}
}

func strAttr(name, v string) xpath.Attribute {
	return xpath.Attribute{Name: name, Type: xpath.String, Value: v}
}

// IsFunctionNodeName is ASTName.isFunctionNodeName: the name of a
// function.
func (n *Node) IsFunctionNodeName() bool {
	p := n.Parent
	return p != nil && p.Kind == "FunctionNode" && p.functionName() == n
}

// IsFunctionNodeParameter is ASTName.isFunctionNodeParameter.
func (n *Node) IsFunctionNodeParameter() bool {
	p := n.Parent
	if p == nil || p.Kind != "FunctionNode" {
		return false
	}
	first := 0
	if p.functionName() != nil {
		first = 1
	}
	for i := 0; i < p.Count && first+i < len(p.Children); i++ {
		if p.Children[first+i] == n {
			return true
		}
	}
	return false
}

// IsFunctionCallName is ASTName.isFunctionCallName: the target of a call.
func (n *Node) IsFunctionCallName() bool {
	p := n.Parent
	return p != nil && p.Kind == "FunctionCall" && len(p.Children) > 0 && p.Children[0] == n
}

// IsVariableDeclaration is ASTName.isVariableDeclaration: the target of a
// variable initializer.
func (n *Node) IsVariableDeclaration() bool {
	p := n.Parent
	return p != nil && p.Kind == "VariableInitializer" && len(p.Children) > 0 && p.Children[0] == n
}

// functionName returns the Name child that is the name of a FunctionNode.
func (n *Node) functionName() *Node {
	if n.has(flagNamed) && len(n.Children) > 0 {
		return n.Children[0]
	}
	return nil
}

// flagNamed marks a FunctionNode with a name.
const flagNamed nodeFlags = 1 << 31

// Descendants calls f for each node under n in document order.
func (n *Node) Descendants(f func(*Node)) {
	for _, c := range n.Children {
		f(c)
		c.Descendants(f)
	}
}

func (n *Node) add(c *Node) {
	if c == nil {
		return
	}
	c.Parent = n
	n.Children = append(n.Children, c)
}
