// Package summit is a Go port of the AST and the parse-tree translation of
// Google's Summit AST library (github.com/google/summit-ast, release 2.4.0,
// Apache-2.0), which PMD 7 uses to build its Apex syntax tree. The node types
// mirror the Kotlin classes in com.google.summit.ast; the translation in
// translate.go mirrors com.google.summit.translation.Translate, adapted to
// the parse tree of apexfmt's ANTLR grammar.
package summit

import (
	"fmt"
	"strings"
)

// SourceLocation is a source range. Lines are numbered from 1, columns from
// 0, and the range excludes the character at EndLine/EndColumn. A location
// whose StartLine is 0 is unknown.
type SourceLocation struct {
	StartLine   int
	StartColumn int
	EndLine     int
	EndColumn   int
}

// Unknown is the location of synthetic nodes.
var Unknown = SourceLocation{}

func (l SourceLocation) IsUnknown() bool {
	return l.StartLine == 0
}

func (l SourceLocation) String() string {
	if l.IsUnknown() {
		return "<unknown>"
	}
	return fmt.Sprintf("[%d:%d,%d:%d]", l.StartLine, l.StartColumn, l.EndLine, l.EndColumn)
}

// Node is the base of all AST types.
type Node interface {
	SourceLocation() SourceLocation
	// Children returns the children in the order of Summit's getChildren().
	// PMD's tree builder visits children in this order.
	Children() []Node
	Parent() Node
	setParent(Node)
}

type base struct {
	parent Node
}

func (b *base) Parent() Node                   { return b.parent }
func (b *base) setParent(p Node)               { b.parent = p }
func (b *base) SourceLocation() SourceLocation { return Unknown }

type located struct {
	base
	Loc SourceLocation
}

func (l *located) SourceLocation() SourceLocation { return l.Loc }

// SetNodeParents sets the parent of every node reachable from n.
func SetNodeParents(n Node) {
	for _, c := range n.Children() {
		c.setParent(n)
		SetNodeParents(c)
	}
}

// HasModifiers is implemented by nodes that carry modifiers.
type HasModifiers interface {
	Node
	GetModifiers() []Modifier
	SetModifiers([]Modifier)
}

func modifierNodes(m []Modifier) []Node {
	out := make([]Node, 0, len(m))
	for _, x := range m {
		out = append(out, x)
	}
	return out
}

// HasKeyword reports whether a keyword modifier is present.
func HasKeyword(n HasModifiers, k Keyword) bool {
	for _, m := range n.GetModifiers() {
		if km, ok := m.(*KeywordModifier); ok && km.Keyword == k {
			return true
		}
	}
	return false
}

// CompilationUnit is the root of a translated file.
// CompilationUnit holds either a type declaration or, for anonymous Apex, an
// anonymous unit.
type CompilationUnit struct {
	located
	TypeDeclaration TypeDeclaration
	AnonymousUnit   *AnonymousUnit
	File            string
}

func (n *CompilationUnit) Children() []Node {
	switch {
	case n.TypeDeclaration != nil:
		return []Node{n.TypeDeclaration}
	case n.AnonymousUnit != nil:
		return []Node{n.AnonymousUnit}
	}
	return nil
}

// AnonymousUnit holds the statements and member declarations of anonymous
// Apex.
type AnonymousUnit struct {
	located
	Body []Node
}

func (n *AnonymousUnit) Children() []Node { return n.Body }

// Identifier is a name with a location.
type Identifier struct {
	located
	String string
}

func NewIdentifier(s string, loc SourceLocation) *Identifier {
	id := &Identifier{String: s}
	id.Loc = loc
	return id
}

func (n *Identifier) Children() []Node     { return nil }
func (n *Identifier) AsCodeString() string { return n.String }

// TypeRef is a type reference. It has no location of its own.
type TypeRef struct {
	base
	Components   []TypeRefComponent
	ArrayNesting int
}

// TypeRefComponent is one dot-separated part of a type reference.
type TypeRefComponent struct {
	ID   *Identifier
	Args []*TypeRef
}

func (c TypeRefComponent) AsCodeString() string {
	s := c.ID.AsCodeString()
	if len(c.Args) > 0 {
		parts := make([]string, len(c.Args))
		for i, a := range c.Args {
			parts[i] = a.AsCodeString()
		}
		s += "<" + strings.Join(parts, ", ") + ">"
	}
	return s
}

func NewVoidTypeRef() *TypeRef { return &TypeRef{} }

// TypeRefFromQualifiedName splits a name on dots; the identifiers have unknown
// locations.
func TypeRefFromQualifiedName(name string) *TypeRef {
	t := &TypeRef{}
	for _, p := range strings.Split(name, ".") {
		t.Components = append(t.Components, TypeRefComponent{ID: NewIdentifier(p, Unknown)})
	}
	return t
}

func (n *TypeRef) IsVoid() bool { return len(n.Components) == 0 }

func (n *TypeRef) AsCodeString() string {
	if n.IsVoid() {
		return "void"
	}
	parts := make([]string, len(n.Components))
	for i, c := range n.Components {
		parts[i] = c.AsCodeString()
	}
	return strings.Join(parts, ".") + strings.Repeat("[]", n.ArrayNesting)
}

func (n *TypeRef) AsTypeErasedString() string {
	if n.IsVoid() {
		return "void"
	}
	parts := make([]string, len(n.Components))
	for i, c := range n.Components {
		parts[i] = c.ID.AsCodeString()
	}
	return strings.Join(parts, ".") + strings.Repeat("[]", n.ArrayNesting)
}

func (n *TypeRef) Children() []Node {
	var out []Node
	for _, c := range n.Components {
		out = append(out, c.ID)
		for _, a := range c.Args {
			out = append(out, a)
		}
	}
	return out
}

// Declarations

// TypeDeclaration is a class, interface, enum or trigger declaration.
type TypeDeclaration interface {
	HasModifiers
	GetID() *Identifier
	isTypeDeclaration()
}

type declWithModifiers struct {
	located
	ID        *Identifier
	Modifiers []Modifier
}

func (d *declWithModifiers) GetID() *Identifier        { return d.ID }
func (d *declWithModifiers) GetModifiers() []Modifier  { return d.Modifiers }
func (d *declWithModifiers) SetModifiers(m []Modifier) { d.Modifiers = m }

type ClassDeclaration struct {
	declWithModifiers
	ExtendsType     *TypeRef
	ImplementsTypes []*TypeRef
	// BodyDeclarations keeps the source order; Children() groups them by kind
	// as Summit does.
	BodyDeclarations []Node
}

func (*ClassDeclaration) isTypeDeclaration() {}

func (n *ClassDeclaration) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.ID)
	if n.ExtendsType != nil {
		out = append(out, n.ExtendsType)
	}
	for _, t := range n.ImplementsTypes {
		out = append(out, t)
	}
	for _, b := range n.BodyDeclarations {
		if _, ok := b.(TypeDeclaration); ok {
			out = append(out, b)
		}
	}
	for _, b := range n.BodyDeclarations {
		if _, ok := b.(*FieldDeclarationGroup); ok {
			out = append(out, b)
		}
	}
	for _, b := range n.BodyDeclarations {
		if _, ok := b.(*PropertyDeclaration); ok {
			out = append(out, b)
		}
	}
	for _, b := range n.BodyDeclarations {
		if _, ok := b.(*MethodDeclaration); ok {
			out = append(out, b)
		}
	}
	return out
}

type InterfaceDeclaration struct {
	declWithModifiers
	ExtendsTypes       []*TypeRef
	MethodDeclarations []*MethodDeclaration
}

func (*InterfaceDeclaration) isTypeDeclaration() {}

func (n *InterfaceDeclaration) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.ID)
	for _, t := range n.ExtendsTypes {
		out = append(out, t)
	}
	for _, m := range n.MethodDeclarations {
		out = append(out, m)
	}
	return out
}

type EnumDeclaration struct {
	declWithModifiers
	Values []*EnumValue
}

func (*EnumDeclaration) isTypeDeclaration() {}

func (n *EnumDeclaration) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.ID)
	for _, v := range n.Values {
		out = append(out, v)
	}
	return out
}

type EnumValue struct {
	base
	ID *Identifier
}

func (n *EnumValue) Children() []Node               { return []Node{n.ID} }
func (n *EnumValue) SourceLocation() SourceLocation { return n.ID.SourceLocation() }

// TriggerCase is the event a trigger handles.
type TriggerCase int

const (
	TriggerBeforeInsert TriggerCase = iota
	TriggerBeforeUpdate
	TriggerBeforeDelete
	TriggerBeforeUndelete
	TriggerAfterInsert
	TriggerAfterUpdate
	TriggerAfterDelete
	TriggerAfterUndelete
)

type TriggerDeclaration struct {
	declWithModifiers
	Target *Identifier
	Cases  []TriggerCase
	Body   []Node
}

func (*TriggerDeclaration) isTypeDeclaration() {}

func (n *TriggerDeclaration) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.ID, n.Target)
	out = append(out, n.Body...)
	return out
}

type FieldDeclarationGroup struct {
	located
	Type         *TypeRef
	Declarations []*FieldDeclaration
	Modifiers    []Modifier
}

func (n *FieldDeclarationGroup) GetModifiers() []Modifier  { return n.Modifiers }
func (n *FieldDeclarationGroup) SetModifiers(m []Modifier) { n.Modifiers = m }

func (n *FieldDeclarationGroup) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.Type)
	for _, d := range n.Declarations {
		out = append(out, d)
	}
	return out
}

type FieldDeclaration struct {
	located
	ID          *Identifier
	Initializer Expression
}

func (n *FieldDeclaration) group() *FieldDeclarationGroup {
	return n.parent.(*FieldDeclarationGroup)
}

func (n *FieldDeclaration) GetModifiers() []Modifier  { return n.group().Modifiers }
func (n *FieldDeclaration) SetModifiers(m []Modifier) { n.group().Modifiers = m }
func (n *FieldDeclaration) Type() *TypeRef            { return n.group().Type }

func (n *FieldDeclaration) Children() []Node {
	out := []Node{n.ID}
	if n.Initializer != nil {
		out = append(out, n.Initializer)
	}
	return out
}

// AnonymousInitializerName is the method name Summit gives to initializer
// blocks.
const AnonymousInitializerName = "_init"

type MethodDeclaration struct {
	declWithModifiers
	ReturnType            *TypeRef
	ParameterDeclarations []*ParameterDeclaration
	Body                  *CompoundStatement
	IsConstructor         bool
}

func (n *MethodDeclaration) IsAnonymousInitializationCode() bool {
	return n.ID.String == AnonymousInitializerName
}

func (n *MethodDeclaration) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.ID, n.ReturnType)
	for _, p := range n.ParameterDeclarations {
		out = append(out, p)
	}
	if n.Body != nil {
		out = append(out, n.Body)
	}
	return out
}

type ParameterDeclaration struct {
	declWithModifiers
	Type *TypeRef
}

func (n *ParameterDeclaration) Children() []Node {
	out := modifierNodes(n.Modifiers)
	return append(out, n.Type, n.ID)
}

type PropertyDeclaration struct {
	declWithModifiers
	Type   *TypeRef
	Getter *MethodDeclaration
	Setter *MethodDeclaration
}

func (n *PropertyDeclaration) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.ID, n.Type)
	if n.Getter != nil {
		out = append(out, n.Getter)
	}
	if n.Setter != nil {
		out = append(out, n.Setter)
	}
	return out
}

type VariableDeclarationGroup struct {
	located
	Type         *TypeRef
	Declarations []*VariableDeclaration
	Modifiers    []Modifier
}

// NewVariableDeclarationGroupOf mirrors VariableDeclarationGroup.of: a group
// with one declaration that shares the group's location.
func NewVariableDeclarationGroupOf(id *Identifier, t *TypeRef, modifiers []Modifier, init Expression, loc SourceLocation) *VariableDeclarationGroup {
	d := &VariableDeclaration{ID: id, Initializer: init}
	d.Loc = loc
	g := &VariableDeclarationGroup{Type: t, Declarations: []*VariableDeclaration{d}, Modifiers: modifiers}
	g.Loc = loc
	return g
}

func (n *VariableDeclarationGroup) GetModifiers() []Modifier  { return n.Modifiers }
func (n *VariableDeclarationGroup) SetModifiers(m []Modifier) { n.Modifiers = m }

func (n *VariableDeclarationGroup) Children() []Node {
	out := modifierNodes(n.Modifiers)
	out = append(out, n.Type)
	for _, d := range n.Declarations {
		out = append(out, d)
	}
	return out
}

type VariableDeclaration struct {
	located
	ID          *Identifier
	Initializer Expression
}

func (n *VariableDeclaration) Type() *TypeRef { return n.parent.(*VariableDeclarationGroup).Type }

func (n *VariableDeclaration) Children() []Node {
	out := []Node{n.ID}
	if n.Initializer != nil {
		out = append(out, n.Initializer)
	}
	return out
}

// Expressions

// Expression is implemented by all expression nodes.
type Expression interface {
	Node
	isExpression()
}

type expr struct{ located }

func (*expr) isExpression() {}

type ArrayExpression struct {
	expr
	Array Expression
	Index Expression
}

func (n *ArrayExpression) Children() []Node { return []Node{n.Array, n.Index} }

// BinaryOperator mirrors BinaryExpression.Operator.
type BinaryOperator int

const (
	OpNone BinaryOperator = iota
	OpAddition
	OpSubtraction
	OpMultiplication
	OpDivision
	OpGreaterThanOrEqual
	OpGreaterThan
	OpLessThan
	OpLessThanOrEqual
	OpEqual
	OpNotEqual
	OpAlternativeNotEqual
	OpExactlyEqual
	OpExactlyNotEqual
	OpInstanceOf
	OpLeftShift
	OpRightShiftSigned
	OpRightShiftUnsigned
	OpBitwiseAnd
	OpBitwiseOr
	OpBitwiseXor
	OpLogicalAnd
	OpLogicalOr
	OpNullCoalescing
)

// ToOperator mirrors BinaryExpression.toOperator.
func ToOperator(s string) (BinaryOperator, error) {
	switch strings.ToLower(s) {
	case "+":
		return OpAddition, nil
	case "-":
		return OpSubtraction, nil
	case "*":
		return OpMultiplication, nil
	case "/":
		return OpDivision, nil
	case ">":
		return OpGreaterThan, nil
	case ">=":
		return OpGreaterThanOrEqual, nil
	case "<":
		return OpLessThan, nil
	case "<=":
		return OpLessThanOrEqual, nil
	case "==":
		return OpEqual, nil
	case "!=":
		return OpNotEqual, nil
	case "<>":
		return OpAlternativeNotEqual, nil
	case "===":
		return OpExactlyEqual, nil
	case "!==":
		return OpExactlyNotEqual, nil
	case "instanceof":
		return OpInstanceOf, nil
	case "<<":
		return OpLeftShift, nil
	case ">>":
		return OpRightShiftSigned, nil
	case ">>>":
		return OpRightShiftUnsigned, nil
	case "&":
		return OpBitwiseAnd, nil
	case "|":
		return OpBitwiseOr, nil
	case "^":
		return OpBitwiseXor, nil
	case "&&":
		return OpLogicalAnd, nil
	case "||":
		return OpLogicalOr, nil
	case "??":
		return OpNullCoalescing, nil
	}
	return OpNone, fmt.Errorf("Unknown operator '%s'", s)
}

type AssignExpression struct {
	expr
	Target Expression
	Source Expression
	// PreOperation is OpNone for a plain assignment.
	PreOperation BinaryOperator
}

func (n *AssignExpression) Children() []Node { return []Node{n.Target, n.Source} }

type BinaryExpression struct {
	expr
	Left  Expression
	Op    BinaryOperator
	Right Expression
}

func (n *BinaryExpression) Children() []Node { return []Node{n.Left, n.Right} }

type CallExpression struct {
	expr
	Receiver Expression
	ID       *Identifier
	Args     []Expression
	IsSafe   bool
}

func (n *CallExpression) Children() []Node {
	var out []Node
	if n.Receiver != nil {
		out = append(out, n.Receiver)
	}
	out = append(out, n.ID)
	for _, a := range n.Args {
		out = append(out, a)
	}
	return out
}

type CastExpression struct {
	expr
	Value Expression
	Type  *TypeRef
}

func (n *CastExpression) Children() []Node { return []Node{n.Value, n.Type} }

type SuperExpression struct{ expr }

func (n *SuperExpression) Children() []Node { return nil }

type ThisExpression struct{ expr }

func (n *ThisExpression) Children() []Node { return nil }

type FieldExpression struct {
	expr
	Obj    Expression
	Field  *Identifier
	IsSafe bool
}

func (n *FieldExpression) Children() []Node { return []Node{n.Obj, n.Field} }

// LiteralKind distinguishes the LiteralExpression subclasses.
type LiteralKind int

const (
	LiteralString LiteralKind = iota
	LiteralInteger
	LiteralLong
	LiteralBoolean
	LiteralNull
	LiteralDouble
	LiteralDecimal
)

// LiteralExpression covers Summit's StringVal, IntegerVal, LongVal,
// BooleanVal, NullVal, DoubleVal and DecimalVal.
type LiteralExpression struct {
	expr
	Kind LiteralKind
	// StringValue holds the string value (without the quotes).
	StringValue string
	// Multiline is set for a multiline string literal ('''...''').
	Multiline bool
	// CodeString is what asCodeString() returns for the numeric and boolean
	// kinds, formatted as the JVM formats the value.
	CodeString string
	BoolValue  bool
}

func (n *LiteralExpression) Children() []Node { return nil }

func (n *LiteralExpression) AsCodeString() string {
	switch n.Kind {
	case LiteralString:
		return "'" + n.StringValue + "'"
	case LiteralNull:
		return "null"
	}
	return n.CodeString
}

type NewExpression struct {
	expr
	Initializer Initializer
}

func (n *NewExpression) Children() []Node { return []Node{n.Initializer} }

type SoqlExpression struct {
	expr
	Query    string
	Bindings []*SoqlOrSoslBinding
}

func (n *SoqlExpression) Children() []Node {
	out := make([]Node, len(n.Bindings))
	for i, b := range n.Bindings {
		out[i] = b
	}
	return out
}

type SoslExpression struct {
	expr
	Query    string
	Bindings []*SoqlOrSoslBinding
}

func (n *SoslExpression) Children() []Node {
	out := make([]Node, len(n.Bindings))
	for i, b := range n.Bindings {
		out[i] = b
	}
	return out
}

type SoqlOrSoslBinding struct {
	base
	Expr Expression
}

func (n *SoqlOrSoslBinding) Children() []Node               { return []Node{n.Expr} }
func (n *SoqlOrSoslBinding) SourceLocation() SourceLocation { return n.Expr.SourceLocation() }

type TernaryExpression struct {
	expr
	Condition Expression
	ThenValue Expression
	ElseValue Expression
}

func (n *TernaryExpression) Children() []Node {
	return []Node{n.Condition, n.ThenValue, n.ElseValue}
}

type TypeRefExpression struct {
	expr
	TypeRef *TypeRef
}

func (n *TypeRefExpression) Children() []Node { return []Node{n.TypeRef} }

// UnaryOperator mirrors UnaryExpression.Operator.
type UnaryOperator int

const (
	UnaryPlus UnaryOperator = iota
	UnaryNegation
	UnaryPreIncrement
	UnaryPostIncrement
	UnaryPreDecrement
	UnaryPostDecrement
	UnaryLogicalComplement
	UnaryBitwiseNot
)

type UnaryExpression struct {
	expr
	Value Expression
	Op    UnaryOperator
}

func (n *UnaryExpression) Children() []Node { return []Node{n.Value} }

type VariableExpression struct {
	expr
	ID *Identifier
}

func (n *VariableExpression) Children() []Node { return []Node{n.ID} }

// Initializers

// Initializer is implemented by the initializers of a new expression.
type Initializer interface {
	Node
	GetType() *TypeRef
}

type initializer struct {
	located
	Type *TypeRef
}

func (i *initializer) GetType() *TypeRef { return i.Type }

type ConstructorInitializer struct {
	initializer
	Args []Expression
}

func (n *ConstructorInitializer) Children() []Node {
	var out []Node
	for _, a := range n.Args {
		out = append(out, a)
	}
	return append(out, n.Type)
}

type MapInitializer struct {
	initializer
	Pairs [][2]Expression
}

func (n *MapInitializer) Children() []Node {
	var out []Node
	for _, p := range n.Pairs {
		out = append(out, p[0], p[1])
	}
	return append(out, n.Type)
}

type SizedArrayInitializer struct {
	initializer
	Size Expression
}

func (n *SizedArrayInitializer) Children() []Node { return []Node{n.Size, n.Type} }

type ValuesInitializer struct {
	initializer
	Values []Expression
}

func (n *ValuesInitializer) Children() []Node {
	var out []Node
	for _, v := range n.Values {
		out = append(out, v)
	}
	return append(out, n.Type)
}

// Modifiers

// Modifier is a keyword modifier or an annotation.
type Modifier interface {
	Node
	isModifier()
}

type AnnotationModifier struct {
	located
	Name *Identifier
	Args []*ElementArgument
}

func (*AnnotationModifier) isModifier() {}

func (n *AnnotationModifier) Children() []Node {
	out := []Node{n.Name}
	for _, a := range n.Args {
		out = append(out, a)
	}
	return out
}

type ElementArgument struct {
	located
	Name           *Identifier
	Value          ElementValue
	IsNameImplicit bool
}

func (n *ElementArgument) Children() []Node { return []Node{n.Name, n.Value} }

// ElementValue is the value of an annotation element.
type ElementValue interface {
	Node
	isElementValue()
}

type ExpressionValue struct {
	located
	Value Expression
}

func (*ExpressionValue) isElementValue()    {}
func (n *ExpressionValue) Children() []Node { return []Node{n.Value} }

// Keyword mirrors KeywordModifier.Keyword.
type Keyword int

const (
	KeywordAbstract Keyword = iota
	KeywordFinal
	KeywordGlobal
	KeywordInheritedSharing
	KeywordOverride
	KeywordPrivate
	KeywordProtected
	KeywordPublic
	KeywordStatic
	KeywordTestMethod
	KeywordTransient
	KeywordVirtual
	KeywordWebService
	KeywordWithSharing
	KeywordWithoutSharing
)

var keywordNames = map[string]Keyword{
	"ABSTRACT":         KeywordAbstract,
	"FINAL":            KeywordFinal,
	"GLOBAL":           KeywordGlobal,
	"INHERITEDSHARING": KeywordInheritedSharing,
	"OVERRIDE":         KeywordOverride,
	"PRIVATE":          KeywordPrivate,
	"PROTECTED":        KeywordProtected,
	"PUBLIC":           KeywordPublic,
	"STATIC":           KeywordStatic,
	"TESTMETHOD":       KeywordTestMethod,
	"TRANSIENT":        KeywordTransient,
	"VIRTUAL":          KeywordVirtual,
	"WEBSERVICE":       KeywordWebService,
	"WITHSHARING":      KeywordWithSharing,
	"WITHOUTSHARING":   KeywordWithoutSharing,
}

// KeywordFromString mirrors KeywordModifier.keywordFromString: whitespace is
// removed and the comparison ignores case.
func KeywordFromString(s string) (Keyword, bool) {
	s = strings.Join(strings.Fields(strings.ToUpper(s)), "")
	k, ok := keywordNames[s]
	return k, ok
}

type KeywordModifier struct {
	located
	Keyword Keyword
}

func (*KeywordModifier) isModifier()        {}
func (n *KeywordModifier) Children() []Node { return nil }

// Statements

// Statement is implemented by all statement nodes.
type Statement interface {
	Node
	isStatement()
}

type stmt struct{ located }

func (*stmt) isStatement() {}

type CompoundStatement struct {
	stmt
	Statements []Statement
}

func (n *CompoundStatement) Children() []Node {
	out := make([]Node, len(n.Statements))
	for i, s := range n.Statements {
		out[i] = s
	}
	return out
}

// DmlKind distinguishes the DmlStatement subclasses.
type DmlKind int

const (
	DmlInsert DmlKind = iota
	DmlUpdate
	DmlDelete
	DmlUndelete
	DmlUpsert
	DmlMerge
)

// AccessLevel mirrors DmlStatement.AccessLevel; AccessNone means absent.
type AccessLevel int

const (
	AccessNone AccessLevel = iota
	AccessUserMode
	AccessSystemMode
)

type DmlStatement struct {
	stmt
	Kind   DmlKind
	Value  Expression
	Access AccessLevel
	// Name is the optional field of an upsert.
	Name *Identifier
	// From is the second operand of a merge.
	From Expression
}

func (n *DmlStatement) Children() []Node {
	out := []Node{n.Value}
	switch n.Kind {
	case DmlUpsert:
		if n.Name != nil {
			out = append(out, n.Name)
		}
	case DmlMerge:
		out = append(out, n.From)
	}
	return out
}

type ExpressionStatement struct {
	stmt
	Expression Expression
}

func (n *ExpressionStatement) Children() []Node { return []Node{n.Expression} }

type IfStatement struct {
	stmt
	Condition     Expression
	ThenStatement Statement
	ElseStatement Statement
}

func (n *IfStatement) Children() []Node {
	out := []Node{n.Condition, n.ThenStatement}
	if n.ElseStatement != nil {
		out = append(out, n.ElseStatement)
	}
	return out
}

type ForLoopStatement struct {
	stmt
	DeclarationGroup *VariableDeclarationGroup
	Initializations  []Expression
	Updates          []Expression
	Condition        Expression
	Body             Statement
}

func (n *ForLoopStatement) Children() []Node {
	var out []Node
	for _, e := range n.Initializations {
		out = append(out, e)
	}
	if n.DeclarationGroup != nil {
		out = append(out, n.DeclarationGroup)
	}
	if n.Condition != nil {
		out = append(out, n.Condition)
	}
	out = append(out, n.Body)
	for _, e := range n.Updates {
		out = append(out, e)
	}
	return out
}

type EnhancedForLoopStatement struct {
	stmt
	Element    *VariableDeclarationGroup
	Collection Expression
	Body       Statement
}

func (n *EnhancedForLoopStatement) Children() []Node {
	return []Node{n.Element, n.Collection, n.Body}
}

type WhileLoopStatement struct {
	stmt
	Condition Expression
	Body      Statement
}

func (n *WhileLoopStatement) Children() []Node { return []Node{n.Condition, n.Body} }

type DoWhileLoopStatement struct {
	stmt
	Condition Expression
	Body      Statement
}

func (n *DoWhileLoopStatement) Children() []Node { return []Node{n.Condition, n.Body} }

type ReturnStatement struct {
	stmt
	Value Expression
}

func (n *ReturnStatement) Children() []Node {
	if n.Value == nil {
		return nil
	}
	return []Node{n.Value}
}

type ContinueStatement struct{ stmt }

func (n *ContinueStatement) Children() []Node { return nil }

type BreakStatement struct{ stmt }

func (n *BreakStatement) Children() []Node { return nil }

type RunAsStatement struct {
	stmt
	Contexts []Expression
	Body     Statement
}

func (n *RunAsStatement) Children() []Node {
	var out []Node
	for _, c := range n.Contexts {
		out = append(out, c)
	}
	return append(out, n.Body)
}

type SwitchStatement struct {
	stmt
	Condition   Expression
	WhenClauses []When
}

func (n *SwitchStatement) Children() []Node {
	out := []Node{n.Condition}
	for _, w := range n.WhenClauses {
		out = append(out, w)
	}
	return out
}

// When is a when clause of a switch statement; its location is unknown.
type When interface {
	Node
	GetStatement() Statement
}

type whenBase struct {
	base
	Statement Statement
}

func (w *whenBase) GetStatement() Statement { return w.Statement }

type WhenValue struct {
	whenBase
	Values []Expression
}

func (n *WhenValue) Children() []Node {
	var out []Node
	for _, v := range n.Values {
		out = append(out, v)
	}
	return append(out, n.Statement)
}

type WhenType struct {
	whenBase
	Type     *TypeRef
	Downcast *VariableDeclarationGroup
}

func (n *WhenType) Children() []Node { return []Node{n.Type, n.Downcast, n.Statement} }

type WhenElse struct{ whenBase }

func (n *WhenElse) Children() []Node { return []Node{n.Statement} }

type ThrowStatement struct {
	stmt
	Exception Expression
}

func (n *ThrowStatement) Children() []Node { return []Node{n.Exception} }

type TryStatement struct {
	stmt
	CatchBlocks  []*CatchBlock
	Body         Statement
	FinallyBlock Statement
}

func (n *TryStatement) Children() []Node {
	var out []Node
	for _, c := range n.CatchBlocks {
		out = append(out, c)
	}
	out = append(out, n.Body)
	if n.FinallyBlock != nil {
		out = append(out, n.FinallyBlock)
	}
	return out
}

type CatchBlock struct {
	stmt
	Exception *VariableDeclarationGroup
	Body      Statement
}

func (n *CatchBlock) Children() []Node { return []Node{n.Exception, n.Body} }

type VariableDeclarationStatement struct {
	stmt
	Group *VariableDeclarationGroup
}

func (n *VariableDeclarationStatement) Children() []Node { return []Node{n.Group} }
