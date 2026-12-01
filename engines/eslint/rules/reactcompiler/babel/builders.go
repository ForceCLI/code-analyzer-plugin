package babel

import "fmt"

//go:generate node generate/extract-babel-builders.js $HOME/.local/share/sf/node_modules/@salesforce/plugin-code-analyzer/node_modules builders_gen.go
//go:generate gofmt -w builders_gen.go

// builderDef describes a generated lowercase builder of @babel/types.
type builderDef struct {
	// exportName is the builder's name in @babel/types, such as
	// "memberExpression" or "tsAsExpression".
	exportName string
	params     []builderParam
	// keys are the properties of the built node after type, in order.
	keys []builderKey
	// validations are the validate calls, in order.
	validations []builderValidation
}

type builderParam struct {
	name       string
	hasDefault bool
	def        any
}

// builderKey is a property of a built node: the value of parameter param,
// or value when param is -1.
type builderKey struct {
	key   string
	param int
	value any
}

type builderValidation struct {
	key       string
	param     int
	maybeNode bool
}

// emptyArrayDefault marks a parameter whose default is a new empty array.
var emptyArrayDefault = &struct{ emptyArray bool }{true}

func (t *Types) builders() map[string]*builderDef {
	if t == Installed {
		return installedBuilders
	}
	return bundledBuilders
}

// HasBuilder reports whether a node type has a builder.
func (t *Types) HasBuilder(typ string) bool {
	_, ok := t.builders()[typ]
	return ok
}

// Build calls the lowercase builder of a node type, as t.memberExpression(
// object, property) does for "MemberExpression". The arguments are values
// of the AST (*Node, []*Node, string, bool, float64 or int, nil for null,
// *Object) or Undefined; missing trailing arguments are undefined. A
// parameter that is undefined takes the default of the builder's
// signature. The node gets the builder's properties in the builder's order,
// except those whose value is undefined, which JSON leaves out.
//
// The arguments are then validated as the builder does, and an invalid
// argument gives the *TypeError that the builder throws. A node built from
// valid arguments shares the nodes, arrays and objects it was given, as in
// JavaScript; the TemplateElement builder sets value.cooked of the object
// it is given.
func (t *Types) Build(typ string, args ...any) (*Node, error) {
	def, ok := t.builders()[typ]
	if !ok {
		return nil, fmt.Errorf("babel: no builder for %s", typ)
	}
	if len(args) > len(def.params) {
		args = args[:len(def.params)]
	}
	values := make([]any, len(def.params))
	for i, p := range def.params {
		var v any = Undefined
		if i < len(args) {
			v = normalizeValue(args[i])
		}
		if isUndefined(v) && p.hasDefault {
			v = p.def
			if v == emptyArrayDefault {
				v = []*Node{}
			}
		}
		values[i] = v
	}
	node := &Node{Type: typ}
	for _, k := range def.keys {
		v := k.value
		if k.param >= 0 {
			v = values[k.param]
		}
		if isUndefined(v) {
			continue
		}
		node.Props = append(node.Props, Prop{Key: k.key, Value: v})
	}
	for _, v := range def.validations {
		if err := t.validateInternal(t.field(typ, v.key), node, v.key, values[v.param], v.maybeNode); err != nil {
			return nil, err
		}
	}
	return node, nil
}

// IsNode is isNode of @babel/types.
func (t *Types) IsNode(node *Node) bool {
	return node != nil && t.IsNodeType(node.Type)
}

func build(typ string, args []any) (*Node, error) {
	return Bundled.Build(typ, args...)
}

// IsNode is t.isNode(node) of the copy of @babel/types that the compiler
// calls.
func IsNode(node *Node) bool {
	return Bundled.IsNode(node)
}

// The builders below are those that the compiler calls (codegen, and the
// imports and gating code of Program.ts), with the copy of @babel/types in
// its bundle. Each takes the arguments of the JavaScript builder of the
// same name, as Build does.

func Directive(args ...any) (*Node, error)        { return build("Directive", args) }
func DirectiveLiteral(args ...any) (*Node, error) { return build("DirectiveLiteral", args) }
func ExportDefaultDeclaration(args ...any) (*Node, error) {
	return build("ExportDefaultDeclaration", args)
}
func FunctionDeclaration(args ...any) (*Node, error) { return build("FunctionDeclaration", args) }
func ImportDeclaration(args ...any) (*Node, error)   { return build("ImportDeclaration", args) }
func ImportSpecifier(args ...any) (*Node, error)     { return build("ImportSpecifier", args) }

func ArrayExpression(args ...any) (*Node, error) { return build("ArrayExpression", args) }
func ArrayPattern(args ...any) (*Node, error)    { return build("ArrayPattern", args) }
func ArrowFunctionExpression(args ...any) (*Node, error) {
	return build("ArrowFunctionExpression", args)
}
func AssignmentExpression(args ...any) (*Node, error)   { return build("AssignmentExpression", args) }
func AwaitExpression(args ...any) (*Node, error)        { return build("AwaitExpression", args) }
func BinaryExpression(args ...any) (*Node, error)       { return build("BinaryExpression", args) }
func BlockStatement(args ...any) (*Node, error)         { return build("BlockStatement", args) }
func BooleanLiteral(args ...any) (*Node, error)         { return build("BooleanLiteral", args) }
func BreakStatement(args ...any) (*Node, error)         { return build("BreakStatement", args) }
func CallExpression(args ...any) (*Node, error)         { return build("CallExpression", args) }
func CatchClause(args ...any) (*Node, error)            { return build("CatchClause", args) }
func ConditionalExpression(args ...any) (*Node, error)  { return build("ConditionalExpression", args) }
func ContinueStatement(args ...any) (*Node, error)      { return build("ContinueStatement", args) }
func DebuggerStatement(args ...any) (*Node, error)      { return build("DebuggerStatement", args) }
func DoWhileStatement(args ...any) (*Node, error)       { return build("DoWhileStatement", args) }
func EmptyStatement(args ...any) (*Node, error)         { return build("EmptyStatement", args) }
func ExpressionStatement(args ...any) (*Node, error)    { return build("ExpressionStatement", args) }
func ForInStatement(args ...any) (*Node, error)         { return build("ForInStatement", args) }
func ForOfStatement(args ...any) (*Node, error)         { return build("ForOfStatement", args) }
func ForStatement(args ...any) (*Node, error)           { return build("ForStatement", args) }
func FunctionExpression(args ...any) (*Node, error)     { return build("FunctionExpression", args) }
func Identifier(args ...any) (*Node, error)             { return build("Identifier", args) }
func IfStatement(args ...any) (*Node, error)            { return build("IfStatement", args) }
func JSXAttribute(args ...any) (*Node, error)           { return build("JSXAttribute", args) }
func JSXClosingElement(args ...any) (*Node, error)      { return build("JSXClosingElement", args) }
func JSXClosingFragment(args ...any) (*Node, error)     { return build("JSXClosingFragment", args) }
func JSXElement(args ...any) (*Node, error)             { return build("JSXElement", args) }
func JSXExpressionContainer(args ...any) (*Node, error) { return build("JSXExpressionContainer", args) }
func JSXFragment(args ...any) (*Node, error)            { return build("JSXFragment", args) }
func JSXIdentifier(args ...any) (*Node, error)          { return build("JSXIdentifier", args) }
func JSXMemberExpression(args ...any) (*Node, error)    { return build("JSXMemberExpression", args) }
func JSXNamespacedName(args ...any) (*Node, error)      { return build("JSXNamespacedName", args) }
func JSXOpeningElement(args ...any) (*Node, error)      { return build("JSXOpeningElement", args) }
func JSXOpeningFragment(args ...any) (*Node, error)     { return build("JSXOpeningFragment", args) }
func JSXSpreadAttribute(args ...any) (*Node, error)     { return build("JSXSpreadAttribute", args) }
func JSXText(args ...any) (*Node, error)                { return build("JSXText", args) }
func LabeledStatement(args ...any) (*Node, error)       { return build("LabeledStatement", args) }
func LogicalExpression(args ...any) (*Node, error)      { return build("LogicalExpression", args) }
func MemberExpression(args ...any) (*Node, error)       { return build("MemberExpression", args) }
func MetaProperty(args ...any) (*Node, error)           { return build("MetaProperty", args) }
func NewExpression(args ...any) (*Node, error)          { return build("NewExpression", args) }
func NullLiteral(args ...any) (*Node, error)            { return build("NullLiteral", args) }
func NumericLiteral(args ...any) (*Node, error)         { return build("NumericLiteral", args) }
func ObjectExpression(args ...any) (*Node, error)       { return build("ObjectExpression", args) }
func ObjectMethod(args ...any) (*Node, error)           { return build("ObjectMethod", args) }
func ObjectPattern(args ...any) (*Node, error)          { return build("ObjectPattern", args) }
func ObjectProperty(args ...any) (*Node, error)         { return build("ObjectProperty", args) }
func OptionalCallExpression(args ...any) (*Node, error) { return build("OptionalCallExpression", args) }
func OptionalMemberExpression(args ...any) (*Node, error) {
	return build("OptionalMemberExpression", args)
}
func RegExpLiteral(args ...any) (*Node, error)      { return build("RegExpLiteral", args) }
func RestElement(args ...any) (*Node, error)        { return build("RestElement", args) }
func ReturnStatement(args ...any) (*Node, error)    { return build("ReturnStatement", args) }
func SequenceExpression(args ...any) (*Node, error) { return build("SequenceExpression", args) }
func SpreadElement(args ...any) (*Node, error)      { return build("SpreadElement", args) }
func StringLiteral(args ...any) (*Node, error)      { return build("StringLiteral", args) }
func SwitchCase(args ...any) (*Node, error)         { return build("SwitchCase", args) }
func SwitchStatement(args ...any) (*Node, error)    { return build("SwitchStatement", args) }
func TaggedTemplateExpression(args ...any) (*Node, error) {
	return build("TaggedTemplateExpression", args)
}
func TemplateElement(args ...any) (*Node, error)       { return build("TemplateElement", args) }
func TemplateLiteral(args ...any) (*Node, error)       { return build("TemplateLiteral", args) }
func ThrowStatement(args ...any) (*Node, error)        { return build("ThrowStatement", args) }
func TryStatement(args ...any) (*Node, error)          { return build("TryStatement", args) }
func TSAsExpression(args ...any) (*Node, error)        { return build("TSAsExpression", args) }
func TSSatisfiesExpression(args ...any) (*Node, error) { return build("TSSatisfiesExpression", args) }
func TypeAnnotation(args ...any) (*Node, error)        { return build("TypeAnnotation", args) }
func TypeCastExpression(args ...any) (*Node, error)    { return build("TypeCastExpression", args) }
func TypeParameterInstantiation(args ...any) (*Node, error) {
	return build("TypeParameterInstantiation", args)
}
func UnaryExpression(args ...any) (*Node, error)     { return build("UnaryExpression", args) }
func UpdateExpression(args ...any) (*Node, error)    { return build("UpdateExpression", args) }
func VariableDeclaration(args ...any) (*Node, error) { return build("VariableDeclaration", args) }
func VariableDeclarator(args ...any) (*Node, error)  { return build("VariableDeclarator", args) }
func WhileStatement(args ...any) (*Node, error)      { return build("WhileStatement", args) }

// codegenBuilders lists the node types of the builders above.
var codegenBuilders = []string{
	"Directive", "DirectiveLiteral", "ExportDefaultDeclaration", "FunctionDeclaration", "ImportDeclaration", "ImportSpecifier",
	"ArrayExpression", "ArrayPattern", "ArrowFunctionExpression", "AssignmentExpression", "AwaitExpression",
	"BinaryExpression", "BlockStatement", "BooleanLiteral", "BreakStatement", "CallExpression", "CatchClause",
	"ConditionalExpression", "ContinueStatement", "DebuggerStatement", "DoWhileStatement", "EmptyStatement", "ExpressionStatement",
	"ForInStatement", "ForOfStatement", "ForStatement", "FunctionExpression", "Identifier", "IfStatement",
	"JSXAttribute", "JSXClosingElement", "JSXClosingFragment", "JSXElement", "JSXExpressionContainer",
	"JSXFragment", "JSXIdentifier", "JSXMemberExpression", "JSXNamespacedName", "JSXOpeningElement",
	"JSXOpeningFragment", "JSXSpreadAttribute", "JSXText", "LabeledStatement", "LogicalExpression",
	"MemberExpression", "MetaProperty", "NewExpression", "NullLiteral", "NumericLiteral", "ObjectExpression",
	"ObjectMethod", "ObjectPattern", "ObjectProperty", "OptionalCallExpression", "OptionalMemberExpression",
	"RegExpLiteral", "RestElement", "ReturnStatement", "SequenceExpression", "SpreadElement", "StringLiteral",
	"SwitchCase", "SwitchStatement", "TaggedTemplateExpression", "TemplateElement", "TemplateLiteral",
	"ThrowStatement", "TryStatement", "TSAsExpression", "TSSatisfiesExpression", "TypeAnnotation",
	"TypeCastExpression", "TypeParameterInstantiation", "UnaryExpression", "UpdateExpression",
	"VariableDeclaration", "VariableDeclarator", "WhileStatement",
}
