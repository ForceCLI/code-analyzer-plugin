// Package reactutil ports the utilities of eslint-plugin-react 7.37.5
// (lib/util) that its rules share, other than component detection and
// prop types: ast.js, jsx.js, variable.js, pragma.js, version.js,
// componentUtil.js, isCreateElement.js, isDestructuredFromPragmaImport.js,
// isCreateContext.js, isFirstLetterCapitalized.js, linkComponents.js,
// lifecycleMethods.js, props.js, propWrapper.js, annotations.js,
// getTokenBeforeClosingBracket.js and makeNoMethodSetStateRule.js.
package reactutil

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// Child returns the child node of n with the ESTree property name, or nil
// when n is nil, has no such property or the property is not a node.
func Child(n ast.Node, name string) ast.Node {
	if n == nil {
		return nil
	}
	v, ok := n.Prop(name)
	if !ok {
		return nil
	}
	child, _ := v.(ast.Node)
	return child
}

// Children returns the child nodes of the list property name of n.
func Children(n ast.Node, name string) []ast.Node {
	if n == nil {
		return nil
	}
	v, ok := n.Prop(name)
	if !ok {
		return nil
	}
	list, _ := v.([]ast.Node)
	return list
}

// Name returns the string name property of an Identifier, JSXIdentifier
// or PrivateIdentifier, and false for other nodes, whose name property is
// not a string.
func Name(n ast.Node) (string, bool) {
	switch x := n.(type) {
	case *ast.Identifier:
		return x.Name, true
	case *ast.JSXIdentifier:
		return x.Name, true
	case *ast.PrivateIdentifier:
		return x.Name, true
	}
	return "", false
}

// NameIs reports whether n has the string name property name.
func NameIs(n ast.Node, name string) bool {
	s, ok := Name(n)
	return ok && s == name
}

// Is reports whether n is a node of the type.
func Is(n ast.Node, typ string) bool {
	return n != nil && n.Type() == typ
}

// VisitAction is what a Traverse visitor tells the traversal to do next.
type VisitAction int

const (
	// Continue visits the node's children.
	Continue VisitAction = iota
	// Skip leaves out the node's children.
	Skip
	// Break ends the traversal.
	Break
)

// estraverseKeys are the VisitorKeys of estraverse 5.3.0, with the
// children of JSXElement and JSXFragment as ast.js sets them.
var estraverseKeys = map[string][]string{
	"AssignmentExpression": {"left", "right"}, "AssignmentPattern": {"left", "right"}, "ArrayExpression": {"elements"},
	"ArrayPattern": {"elements"}, "ArrowFunctionExpression": {"params", "body"}, "AwaitExpression": {"argument"},
	"BlockStatement": {"body"}, "BinaryExpression": {"left", "right"}, "BreakStatement": {"label"},
	"CallExpression": {"callee", "arguments"}, "CatchClause": {"param", "body"}, "ChainExpression": {"expression"},
	"ClassBody": {"body"}, "ClassDeclaration": {"id", "superClass", "body"}, "ClassExpression": {"id", "superClass", "body"},
	"ConditionalExpression": {"test", "consequent", "alternate"}, "ContinueStatement": {"label"}, "DebuggerStatement": {},
	"DoWhileStatement": {"body", "test"}, "EmptyStatement": {}, "ExportAllDeclaration": {"source"},
	"ExportDefaultDeclaration": {"declaration"}, "ExportNamedDeclaration": {"declaration", "specifiers", "source"},
	"ExportSpecifier": {"exported", "local"}, "ExpressionStatement": {"expression"}, "ForStatement": {"init", "test", "update", "body"},
	"ForInStatement": {"left", "right", "body"}, "ForOfStatement": {"left", "right", "body"},
	"FunctionDeclaration": {"id", "params", "body"}, "FunctionExpression": {"id", "params", "body"}, "Identifier": {},
	"IfStatement": {"test", "consequent", "alternate"}, "ImportExpression": {"source"}, "ImportDeclaration": {"specifiers", "source"},
	"ImportDefaultSpecifier": {"local"}, "ImportNamespaceSpecifier": {"local"}, "ImportSpecifier": {"imported", "local"},
	"Literal": {}, "LabeledStatement": {"label", "body"}, "LogicalExpression": {"left", "right"}, "MemberExpression": {"object", "property"},
	"MetaProperty": {"meta", "property"}, "MethodDefinition": {"key", "value"}, "NewExpression": {"callee", "arguments"},
	"ObjectExpression": {"properties"}, "ObjectPattern": {"properties"}, "PrivateIdentifier": {}, "Program": {"body"},
	"Property": {"key", "value"}, "PropertyDefinition": {"key", "value"}, "RestElement": {"argument"}, "ReturnStatement": {"argument"},
	"SequenceExpression": {"expressions"}, "SpreadElement": {"argument"}, "Super": {}, "SwitchStatement": {"discriminant", "cases"},
	"SwitchCase": {"test", "consequent"}, "TaggedTemplateExpression": {"tag", "quasi"}, "TemplateElement": {},
	"TemplateLiteral": {"quasis", "expressions"}, "ThisExpression": {}, "ThrowStatement": {"argument"},
	"TryStatement": {"block", "handler", "finalizer"}, "UnaryExpression": {"argument"}, "UpdateExpression": {"argument"},
	"VariableDeclaration": {"declarations"}, "VariableDeclarator": {"id", "init"}, "WhileStatement": {"test", "body"},
	"WithStatement": {"object", "body"}, "YieldExpression": {"argument"},
	"JSXElement": {"children"}, "JSXFragment": {"children"},
}

// traverseKeys returns the keys Traverse follows for a node: estraverse's
// keys, or for other node types the properties "children" and "argument"
// that the node has (ast.js's fallback).
func traverseKeys(n ast.Node) []string {
	if keys, ok := estraverseKeys[n.Type()]; ok {
		return keys
	}
	var keys []string
	for _, k := range []string{"children", "argument"} {
		if _, ok := n.Prop(k); ok {
			keys = append(keys, k)
		}
	}
	return keys
}

// Traverse ports ast.js traverse: an estraverse traversal of node that
// calls enter for each node.
func Traverse(node ast.Node, enter func(ast.Node) VisitAction) {
	var walk func(n ast.Node) bool
	walk = func(n ast.Node) bool {
		switch enter(n) {
		case Break:
			return false
		case Skip:
			return true
		}
		for _, key := range traverseKeys(n) {
			v, _ := n.Prop(key)
			switch c := v.(type) {
			case ast.Node:
				if c != nil && !walk(c) {
					return false
				}
			case []ast.Node:
				for _, e := range c {
					if e != nil && !walk(e) {
						return false
					}
				}
			}
		}
		return true
	}
	if node != nil {
		walk(node)
	}
}

func loopNodes(nodes []ast.Node) ast.Node {
	for i := len(nodes) - 1; i >= 0; i-- {
		switch n := nodes[i].(type) {
		case *ast.ReturnStatement:
			return n
		case *ast.SwitchStatement:
			if j := len(n.Cases) - 1; j >= 0 {
				return loopNodes(n.Cases[j].(*ast.SwitchCase).Consequent)
			}
		}
	}
	return nil
}

// FindReturnStatement returns the last return statement of a function or
// method body (looking into the last case of a trailing switch), or nil.
func FindReturnStatement(node ast.Node) ast.Node {
	value := Child(node, "value")
	var body ast.Node
	if value != nil {
		body = Child(value, "body")
	} else {
		body = Child(node, "body")
	}
	block, ok := body.(*ast.BlockStatement)
	if !ok {
		return nil
	}
	return loopNodes(block.Body)
}

// TraverseReturns calls onReturn with the argument of each return
// statement of a function (or with an arrow function's expression body).
// The traversal enters blocks, if, for, while and switch statements only.
// onReturn returns true to stop the traversal.
func TraverseReturns(node ast.Node, onReturn func(argument ast.Node) bool) {
	switch n := node.(type) {
	case *ast.ReturnStatement:
		onReturn(n.Argument)
		return
	case *ast.ArrowFunctionExpression:
		if n.Expression {
			onReturn(n.Body)
			return
		}
	}
	switch node.Type() {
	case "FunctionExpression", "FunctionDeclaration", "ArrowFunctionExpression", "MethodDefinition":
	default:
		return
	}
	body := Child(node, "body")
	if body == nil {
		return
	}
	Traverse(body, func(n ast.Node) VisitAction {
		switch n.Type() {
		case "ReturnStatement":
			if onReturn(n.(*ast.ReturnStatement).Argument) {
				return Break
			}
			return Skip
		case "BlockStatement", "IfStatement", "ForStatement", "WhileStatement", "SwitchStatement", "SwitchCase":
			return Continue
		}
		return Skip
	})
}

// GetPropertyNameNode returns the key of a property, method or class
// member, the property of a member expression, or nil.
func GetPropertyNameNode(node ast.Node) ast.Node {
	if key := Child(node, "key"); key != nil {
		return key
	}
	switch n := node.(type) {
	case *ast.MethodDefinition:
		return n.Key
	case *ast.Property:
		return n.Key
	case *ast.MemberExpression:
		return n.Property
	}
	return nil
}

// GetPropertyName returns the name of GetPropertyNameNode, or "" when it
// has none.
func GetPropertyName(node ast.Node) string {
	name, _ := Name(GetPropertyNameNode(node))
	return name
}

// GetComponentProperties returns the members of a class or the properties
// of an object expression.
func GetComponentProperties(node ast.Node) []ast.Node {
	switch n := node.(type) {
	case *ast.ClassDeclaration:
		return n.Body.(*ast.ClassBody).Body
	case *ast.ClassExpression:
		return n.Body.(*ast.ClassBody).Body
	case *ast.ObjectExpression:
		return n.Properties
	}
	return nil
}

var whitespaceOnly = regexp.MustCompile(`^[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]*$`)

// GetFirstNodeInLine returns the first token before node that is not a
// JSXText token whose last line is whitespace.
func GetFirstNodeInLine(sc *linter.SourceCode, node linter.Ranged) *linter.Token {
	var token *linter.Token
	var current linter.Ranged = node
	for {
		token = sc.GetTokenBefore(current)
		if token == nil {
			return nil
		}
		current = token
		if token.Type != "JSXText" {
			return token
		}
		lines := strings.Split(token.Value, "\n")
		if !whitespaceOnly.MatchString(lines[len(lines)-1]) {
			return token
		}
	}
}

// IsNodeFirstInLine reports whether node starts on a line after the end
// of GetFirstNodeInLine.
func IsNodeFirstInLine(sc *linter.SourceCode, node ast.Node) bool {
	token := GetFirstNodeInLine(sc, node)
	endLine := -1
	if token != nil {
		endLine = token.Loc.End.Line
	}
	return node.GetLoc().Start.Line != endLine
}

// IsFunctionLikeExpression reports whether node is a function or arrow
// function expression.
func IsFunctionLikeExpression(node ast.Node) bool {
	return Is(node, "FunctionExpression") || Is(node, "ArrowFunctionExpression")
}

// IsFunction reports whether node is a function expression or
// declaration.
func IsFunction(node ast.Node) bool {
	return Is(node, "FunctionExpression") || Is(node, "FunctionDeclaration")
}

// IsFunctionLike reports whether node is a function declaration or
// expression or an arrow function.
func IsFunctionLike(node ast.Node) bool {
	return Is(node, "FunctionDeclaration") || IsFunctionLikeExpression(node)
}

// IsClass reports whether node is a class declaration or expression.
func IsClass(node ast.Node) bool {
	return Is(node, "ClassDeclaration") || Is(node, "ClassExpression")
}

// InConstructor reports whether node is in a class constructor.
func InConstructor(sc *linter.SourceCode, node ast.Node) bool {
	for scope := sc.GetScope(node); scope != nil; scope = scope.Upper {
		if scope.Block != nil {
			if m, ok := scope.Block.GetParent().(*ast.MethodDefinition); ok && m.Kind == "constructor" {
				return true
			}
		}
	}
	return false
}

var quotePattern = regexp.MustCompile(`^'|'$`)

// StripQuotes removes a single quote at the start and at the end.
func StripQuotes(s string) string {
	return quotePattern.ReplaceAllString(s, "")
}

// GetKeyValue returns the name of a property's key (or of a spread's
// argument): an identifier's name or a literal's value, and false when
// there is none.
func GetKeyValue(sc *linter.SourceCode, node ast.Node) (any, bool) {
	switch node.Type() {
	case "ObjectTypeProperty":
		tokens := sc.GetFirstTokens(node, linter.Count(2))
		if tokens[0].Value == "+" || tokens[0].Value == "-" {
			return tokens[1].Value, true
		}
		return StripQuotes(tokens[0].Value), true
	case "GenericTypeAnnotation":
		name, _ := Name(Child(node, "id"))
		return name, true
	case "ObjectTypeAnnotation":
		return nil, false
	}
	key := Child(node, "key")
	if key == nil {
		key = Child(node, "argument")
	}
	if key == nil {
		return nil, false
	}
	if id, ok := key.(*ast.Identifier); ok {
		return id.Name, true
	}
	if lit, ok := key.(*ast.Literal); ok {
		return lit.Value, true
	}
	v, _ := key.Prop("value")
	return v, v != nil
}

// IsParenthesized reports whether node is directly in parentheses.
func IsParenthesized(sc *linter.SourceCode, node ast.Node) bool {
	prev := sc.GetTokenBefore(node)
	next := sc.GetTokenAfter(node)
	return prev != nil && next != nil &&
		prev.Value == "(" && prev.Range[1] <= node.GetRange()[0] &&
		next.Value == ")" && next.Range[0] >= node.GetRange()[1]
}

// IsAssignmentLHS reports whether node is the left side of an assignment.
func IsAssignmentLHS(node ast.Node) bool {
	a, ok := node.GetParent().(*ast.AssignmentExpression)
	return ok && a.Left == node
}

// IsTSAsExpression reports whether node is a TSAsExpression.
func IsTSAsExpression(node ast.Node) bool { return Is(node, "TSAsExpression") }

// IsCallExpression reports whether node is a CallExpression.
func IsCallExpression(node ast.Node) bool { return Is(node, "CallExpression") }

// UnwrapTSAsExpression returns the expression of a TSAsExpression, or
// node.
func UnwrapTSAsExpression(node ast.Node) ast.Node {
	if as, ok := node.(*ast.TSAsExpression); ok {
		return as.Expression
	}
	return node
}

// IsTSTypeReference reports whether node is a TSTypeReference.
func IsTSTypeReference(node ast.Node) bool { return Is(node, "TSTypeReference") }

// IsTSTypeAnnotation reports whether node is a TSTypeAnnotation.
func IsTSTypeAnnotation(node ast.Node) bool { return Is(node, "TSTypeAnnotation") }

// IsTSTypeLiteral reports whether node is a TSTypeLiteral.
func IsTSTypeLiteral(node ast.Node) bool { return Is(node, "TSTypeLiteral") }

// IsTSIntersectionType reports whether node is a TSIntersectionType.
func IsTSIntersectionType(node ast.Node) bool { return Is(node, "TSIntersectionType") }

// IsTSInterfaceHeritage reports whether node is a TSInterfaceHeritage.
func IsTSInterfaceHeritage(node ast.Node) bool { return Is(node, "TSInterfaceHeritage") }

// IsTSInterfaceDeclaration reports whether node, or the declaration of an
// exported declaration, is a TSInterfaceDeclaration.
func IsTSInterfaceDeclaration(node ast.Node) bool {
	if node == nil {
		return false
	}
	if e, ok := node.(*ast.ExportNamedDeclaration); ok && e.Declaration != nil {
		return Is(e.Declaration, "TSInterfaceDeclaration")
	}
	return Is(node, "TSInterfaceDeclaration")
}

// IsTSTypeDeclaration reports whether node, or the declaration of an
// exported declaration, is a variable declaration of kind "type".
func IsTSTypeDeclaration(node ast.Node) bool {
	if node == nil {
		return false
	}
	toCheck := node
	if e, ok := node.(*ast.ExportNamedDeclaration); ok && e.Declaration != nil {
		toCheck = e.Declaration
	}
	v, ok := toCheck.(*ast.VariableDeclaration)
	return ok && v.Kind == "type"
}

// IsTSTypeAliasDeclaration reports whether node is a type alias
// declaration or an "export type" of one.
func IsTSTypeAliasDeclaration(node ast.Node) bool {
	if node == nil {
		return false
	}
	if e, ok := node.(*ast.ExportNamedDeclaration); ok && e.Declaration != nil {
		return Is(e.Declaration, "TSTypeAliasDeclaration") && e.ExportKind == "type"
	}
	return Is(node, "TSTypeAliasDeclaration")
}

// IsTSParenthesizedType ports isTSParenthesizedType, which tests for a
// TSTypeAliasDeclaration.
func IsTSParenthesizedType(node ast.Node) bool { return Is(node, "TSTypeAliasDeclaration") }

// IsTSFunctionType reports whether node is a TSFunctionType.
func IsTSFunctionType(node ast.Node) bool { return Is(node, "TSFunctionType") }

// IsTSTypeQuery reports whether node is a TSTypeQuery.
func IsTSTypeQuery(node ast.Node) bool { return Is(node, "TSTypeQuery") }

// IsTSTypeParameterInstantiation reports whether node is a
// TSTypeParameterInstantiation.
func IsTSTypeParameterInstantiation(node ast.Node) bool {
	return Is(node, "TSTypeParameterInstantiation")
}

// GetTokenBeforeClosingBracket returns the last attribute of a JSX
// opening element, or its name when it has no attributes.
func GetTokenBeforeClosingBracket(node *ast.JSXOpeningElement) ast.Node {
	if len(node.Attributes) == 0 {
		return node.Name
	}
	return node.Attributes[len(node.Attributes)-1]
}
