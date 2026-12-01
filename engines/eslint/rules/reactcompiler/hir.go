package reactcompiler

import (
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// This file is HIR/HIR.ts without the types of the reactive function
// (ReactiveFunction, ReactiveBlock, ReactiveValue and the reactive
// terminals), which phase 9 adds.
//
// Conventions of the port:
//   - A union of object types is a Go interface with one pointer type per
//     member (Terminal, InstructionValue, Pattern, Argument, ...).
//   - A slice that upstream allows to be null is nil for null; an empty
//     array is a non-nil empty slice (Instruction.Effects,
//     JsxExpression.Children, StartMemoize.Deps, HIRFunction.AliasingEffects).
//   - Babel nodes that the HIR keeps (type annotations, unsupported nodes)
//     are *babel.Node.

// ValueReason is the reason for the kind of a value.
type ValueReason string

const (
	ValueReasonGlobal                   ValueReason = "global"
	ValueReasonJsxCaptured              ValueReason = "jsx-captured"
	ValueReasonHookCaptured             ValueReason = "hook-captured"
	ValueReasonHookReturn               ValueReason = "hook-return"
	ValueReasonEffect                   ValueReason = "effect"
	ValueReasonKnownReturnSignature     ValueReason = "known-return-signature"
	ValueReasonContext                  ValueReason = "context"
	ValueReasonState                    ValueReason = "state"
	ValueReasonReducerState             ValueReason = "reducer-state"
	ValueReasonReactiveFunctionArgument ValueReason = "reactive-function-argument"
	ValueReasonOther                    ValueReason = "other"
)

// ValueKind is the kind of a value for inference.
type ValueKind string

const (
	ValueKindMaybeFrozen ValueKind = "maybefrozen"
	ValueKindFrozen      ValueKind = "frozen"
	ValueKindPrimitive   ValueKind = "primitive"
	ValueKindGlobal      ValueKind = "global"
	ValueKindMutable     ValueKind = "mutable"
	ValueKindContext     ValueKind = "context"
)

// AbstractValue is the abstract value of inference.
type AbstractValue struct {
	Kind    ValueKind
	Reason  *JSSet[ValueReason]
	Context *JSSet[*Place]
}

// Effect is the effect with which a reference uses a value.
type Effect string

const (
	EffectUnknown                     Effect = "<unknown>"
	EffectFreeze                      Effect = "freeze"
	EffectRead                        Effect = "read"
	EffectCapture                     Effect = "capture"
	EffectConditionallyMutateIterator Effect = "mutate-iterator?"
	EffectConditionallyMutate         Effect = "mutate?"
	EffectMutate                      Effect = "mutate"
	EffectStore                       Effect = "store"
)

// IsMutableEffect reports whether an effect may mutate the value. It
// raises an invariant for EffectUnknown.
func IsMutableEffect(effect Effect, location *SourceLocation) bool {
	switch effect {
	case EffectCapture, EffectStore, EffectConditionallyMutate, EffectConditionallyMutateIterator, EffectMutate:
		return true
	case EffectUnknown:
		Invariant(false, InvariantOptions{Reason: "Unexpected unknown effect", Loc: location})
	}
	return false
}

// The opaque numeric ids of HIR.ts. Each make function checks, as
// upstream does, that the id is a non-negative integer.
type (
	BlockId       int
	ScopeId       int
	IdentifierId  int
	DeclarationId int
	InstructionId int
)

func checkId(id int, reason string) {
	Invariant(id >= 0, InvariantOptions{Reason: reason, Loc: GeneratedSource})
}

func MakeBlockId(id int) BlockId {
	checkId(id, "Expected block id to be a non-negative integer")
	return BlockId(id)
}

// MakeScopeId keeps upstream's reason, which says "block id".
func MakeScopeId(id int) ScopeId {
	checkId(id, "Expected block id to be a non-negative integer")
	return ScopeId(id)
}

func MakeIdentifierId(id int) IdentifierId {
	checkId(id, "Expected identifier id to be a non-negative integer")
	return IdentifierId(id)
}

func MakeDeclarationId(id int) DeclarationId {
	checkId(id, "Expected declaration id to be a non-negative integer")
	return DeclarationId(id)
}

func MakeInstructionId(id int) InstructionId {
	checkId(id, "Expected instruction id to be a non-negative integer")
	return InstructionId(id)
}

// HIRFunction is a function lowered to the HIR.
type HIRFunction struct {
	Loc *SourceLocation
	// Id and NameHint are nil for null.
	Id       *string
	NameHint *string
	FnType   ReactFunctionType
	Env      *Environment
	// Params holds *Place and *SpreadPattern.
	Params               []Argument
	ReturnTypeAnnotation *babel.Node
	Returns              *Place
	Context              []*Place
	Body                 *HIR
	Generator            bool
	Async                bool
	Directives           []string
	AliasingEffects      []AliasingEffect
}

// HIR is the control-flow graph of a function: its blocks in order (after
// lowering, reverse postorder) and the entry block.
type HIR struct {
	Entry  BlockId
	Blocks *JSMap[BlockId, *BasicBlock]
}

// BlockKind is the kind of a block.
type BlockKind string

const (
	BlockKindBlock    BlockKind = "block"
	BlockKindValue    BlockKind = "value"
	BlockKindLoop     BlockKind = "loop"
	BlockKindSequence BlockKind = "sequence"
	BlockKindCatch    BlockKind = "catch"
)

func IsStatementBlockKind(kind BlockKind) bool {
	return kind == BlockKindBlock || kind == BlockKindCatch
}

func IsExpressionBlockKind(kind BlockKind) bool {
	return !IsStatementBlockKind(kind)
}

// BasicBlock is a sequence of instructions ending in a terminal.
type BasicBlock struct {
	Kind         BlockKind
	Id           BlockId
	Instructions []*Instruction
	Terminal     Terminal
	Preds        *JSSet[BlockId]
	Phis         *JSSet[*Phi]
}

// Terminal is the last instruction of a block: one of the *...Terminal
// types below.
type Terminal interface {
	TerminalKind() string
	GetId() InstructionId
	SetId(InstructionId)
	GetLoc() *SourceLocation
}

type UnsupportedTerminal struct {
	Id  InstructionId
	Loc *SourceLocation
}

type UnreachableTerminal struct {
	Id  InstructionId
	Loc *SourceLocation
}

type ThrowTerminal struct {
	Value *Place
	Id    InstructionId
	Loc   *SourceLocation
}

// Case is a case of a switch terminal; Test is nil for the default case.
type Case struct {
	Test  *Place
	Block BlockId
}

// ReturnVariant is "Void", "Implicit" or "Explicit".
type ReturnVariant string

const (
	ReturnVariantVoid     ReturnVariant = "Void"
	ReturnVariantImplicit ReturnVariant = "Implicit"
	ReturnVariantExplicit ReturnVariant = "Explicit"
)

type ReturnTerminal struct {
	ReturnVariant ReturnVariant
	Loc           *SourceLocation
	Value         *Place
	Id            InstructionId
	Effects       []AliasingEffect
}

// GotoVariant is "Break", "Continue" or "Try".
type GotoVariant string

const (
	GotoVariantBreak    GotoVariant = "Break"
	GotoVariantContinue GotoVariant = "Continue"
	GotoVariantTry      GotoVariant = "Try"
)

type GotoTerminal struct {
	Block   BlockId
	Variant GotoVariant
	Id      InstructionId
	Loc     *SourceLocation
}

type IfTerminal struct {
	Test        *Place
	Consequent  BlockId
	Alternate   BlockId
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type BranchTerminal struct {
	Test        *Place
	Consequent  BlockId
	Alternate   BlockId
	Id          InstructionId
	Loc         *SourceLocation
	Fallthrough BlockId
}

type SwitchTerminal struct {
	Test        *Place
	Cases       []*Case
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type DoWhileTerminal struct {
	Loop        BlockId
	Test        BlockId
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type WhileTerminal struct {
	Loc         *SourceLocation
	Test        BlockId
	Loop        BlockId
	Fallthrough BlockId
	Id          InstructionId
}

type ForTerminal struct {
	Loc  *SourceLocation
	Init BlockId
	Test BlockId
	// Update is nil for null.
	Update      *BlockId
	Loop        BlockId
	Fallthrough BlockId
	Id          InstructionId
}

type ForOfTerminal struct {
	Loc         *SourceLocation
	Init        BlockId
	Test        BlockId
	Loop        BlockId
	Fallthrough BlockId
	Id          InstructionId
}

type ForInTerminal struct {
	Loc         *SourceLocation
	Init        BlockId
	Loop        BlockId
	Fallthrough BlockId
	Id          InstructionId
}

// LogicalTerminal is a && b, a || b or a ?? b; Operator is "&&", "||" or
// "??".
type LogicalTerminal struct {
	Operator    string
	Test        BlockId
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type TernaryTerminal struct {
	Test        BlockId
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type LabelTerminal struct {
	Block       BlockId
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type OptionalTerminal struct {
	Optional    bool
	Test        BlockId
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type SequenceTerminal struct {
	Block       BlockId
	Fallthrough BlockId
	Id          InstructionId
	Loc         *SourceLocation
}

type TryTerminal struct {
	Block BlockId
	// HandlerBinding is nil for null.
	HandlerBinding *Place
	Handler        BlockId
	Fallthrough    BlockId
	Id             InstructionId
	Loc            *SourceLocation
}

type MaybeThrowTerminal struct {
	Continuation BlockId
	// Handler is nil for null.
	Handler *BlockId
	Id      InstructionId
	Loc     *SourceLocation
	Effects []AliasingEffect
}

type ReactiveScopeTerminal struct {
	Fallthrough BlockId
	Block       BlockId
	Scope       *ReactiveScope
	Id          InstructionId
	Loc         *SourceLocation
}

type PrunedScopeTerminal struct {
	Fallthrough BlockId
	Block       BlockId
	Scope       *ReactiveScope
	Id          InstructionId
	Loc         *SourceLocation
}

func (*UnsupportedTerminal) TerminalKind() string   { return "unsupported" }
func (*UnreachableTerminal) TerminalKind() string   { return "unreachable" }
func (*ThrowTerminal) TerminalKind() string         { return "throw" }
func (*ReturnTerminal) TerminalKind() string        { return "return" }
func (*GotoTerminal) TerminalKind() string          { return "goto" }
func (*IfTerminal) TerminalKind() string            { return "if" }
func (*BranchTerminal) TerminalKind() string        { return "branch" }
func (*SwitchTerminal) TerminalKind() string        { return "switch" }
func (*DoWhileTerminal) TerminalKind() string       { return "do-while" }
func (*WhileTerminal) TerminalKind() string         { return "while" }
func (*ForTerminal) TerminalKind() string           { return "for" }
func (*ForOfTerminal) TerminalKind() string         { return "for-of" }
func (*ForInTerminal) TerminalKind() string         { return "for-in" }
func (*LogicalTerminal) TerminalKind() string       { return "logical" }
func (*TernaryTerminal) TerminalKind() string       { return "ternary" }
func (*LabelTerminal) TerminalKind() string         { return "label" }
func (*OptionalTerminal) TerminalKind() string      { return "optional" }
func (*SequenceTerminal) TerminalKind() string      { return "sequence" }
func (*TryTerminal) TerminalKind() string           { return "try" }
func (*MaybeThrowTerminal) TerminalKind() string    { return "maybe-throw" }
func (*ReactiveScopeTerminal) TerminalKind() string { return "scope" }
func (*PrunedScopeTerminal) TerminalKind() string   { return "pruned-scope" }

func (t *UnsupportedTerminal) GetId() InstructionId   { return t.Id }
func (t *UnreachableTerminal) GetId() InstructionId   { return t.Id }
func (t *ThrowTerminal) GetId() InstructionId         { return t.Id }
func (t *ReturnTerminal) GetId() InstructionId        { return t.Id }
func (t *GotoTerminal) GetId() InstructionId          { return t.Id }
func (t *IfTerminal) GetId() InstructionId            { return t.Id }
func (t *BranchTerminal) GetId() InstructionId        { return t.Id }
func (t *SwitchTerminal) GetId() InstructionId        { return t.Id }
func (t *DoWhileTerminal) GetId() InstructionId       { return t.Id }
func (t *WhileTerminal) GetId() InstructionId         { return t.Id }
func (t *ForTerminal) GetId() InstructionId           { return t.Id }
func (t *ForOfTerminal) GetId() InstructionId         { return t.Id }
func (t *ForInTerminal) GetId() InstructionId         { return t.Id }
func (t *LogicalTerminal) GetId() InstructionId       { return t.Id }
func (t *TernaryTerminal) GetId() InstructionId       { return t.Id }
func (t *LabelTerminal) GetId() InstructionId         { return t.Id }
func (t *OptionalTerminal) GetId() InstructionId      { return t.Id }
func (t *SequenceTerminal) GetId() InstructionId      { return t.Id }
func (t *TryTerminal) GetId() InstructionId           { return t.Id }
func (t *MaybeThrowTerminal) GetId() InstructionId    { return t.Id }
func (t *ReactiveScopeTerminal) GetId() InstructionId { return t.Id }
func (t *PrunedScopeTerminal) GetId() InstructionId   { return t.Id }

func (t *UnsupportedTerminal) SetId(id InstructionId)   { t.Id = id }
func (t *UnreachableTerminal) SetId(id InstructionId)   { t.Id = id }
func (t *ThrowTerminal) SetId(id InstructionId)         { t.Id = id }
func (t *ReturnTerminal) SetId(id InstructionId)        { t.Id = id }
func (t *GotoTerminal) SetId(id InstructionId)          { t.Id = id }
func (t *IfTerminal) SetId(id InstructionId)            { t.Id = id }
func (t *BranchTerminal) SetId(id InstructionId)        { t.Id = id }
func (t *SwitchTerminal) SetId(id InstructionId)        { t.Id = id }
func (t *DoWhileTerminal) SetId(id InstructionId)       { t.Id = id }
func (t *WhileTerminal) SetId(id InstructionId)         { t.Id = id }
func (t *ForTerminal) SetId(id InstructionId)           { t.Id = id }
func (t *ForOfTerminal) SetId(id InstructionId)         { t.Id = id }
func (t *ForInTerminal) SetId(id InstructionId)         { t.Id = id }
func (t *LogicalTerminal) SetId(id InstructionId)       { t.Id = id }
func (t *TernaryTerminal) SetId(id InstructionId)       { t.Id = id }
func (t *LabelTerminal) SetId(id InstructionId)         { t.Id = id }
func (t *OptionalTerminal) SetId(id InstructionId)      { t.Id = id }
func (t *SequenceTerminal) SetId(id InstructionId)      { t.Id = id }
func (t *TryTerminal) SetId(id InstructionId)           { t.Id = id }
func (t *MaybeThrowTerminal) SetId(id InstructionId)    { t.Id = id }
func (t *ReactiveScopeTerminal) SetId(id InstructionId) { t.Id = id }
func (t *PrunedScopeTerminal) SetId(id InstructionId)   { t.Id = id }

func (t *UnsupportedTerminal) GetLoc() *SourceLocation   { return t.Loc }
func (t *UnreachableTerminal) GetLoc() *SourceLocation   { return t.Loc }
func (t *ThrowTerminal) GetLoc() *SourceLocation         { return t.Loc }
func (t *ReturnTerminal) GetLoc() *SourceLocation        { return t.Loc }
func (t *GotoTerminal) GetLoc() *SourceLocation          { return t.Loc }
func (t *IfTerminal) GetLoc() *SourceLocation            { return t.Loc }
func (t *BranchTerminal) GetLoc() *SourceLocation        { return t.Loc }
func (t *SwitchTerminal) GetLoc() *SourceLocation        { return t.Loc }
func (t *DoWhileTerminal) GetLoc() *SourceLocation       { return t.Loc }
func (t *WhileTerminal) GetLoc() *SourceLocation         { return t.Loc }
func (t *ForTerminal) GetLoc() *SourceLocation           { return t.Loc }
func (t *ForOfTerminal) GetLoc() *SourceLocation         { return t.Loc }
func (t *ForInTerminal) GetLoc() *SourceLocation         { return t.Loc }
func (t *LogicalTerminal) GetLoc() *SourceLocation       { return t.Loc }
func (t *TernaryTerminal) GetLoc() *SourceLocation       { return t.Loc }
func (t *LabelTerminal) GetLoc() *SourceLocation         { return t.Loc }
func (t *OptionalTerminal) GetLoc() *SourceLocation      { return t.Loc }
func (t *SequenceTerminal) GetLoc() *SourceLocation      { return t.Loc }
func (t *TryTerminal) GetLoc() *SourceLocation           { return t.Loc }
func (t *MaybeThrowTerminal) GetLoc() *SourceLocation    { return t.Loc }
func (t *ReactiveScopeTerminal) GetLoc() *SourceLocation { return t.Loc }
func (t *PrunedScopeTerminal) GetLoc() *SourceLocation   { return t.Loc }

// Instruction is an instruction of a block: Lvalue = Value.
type Instruction struct {
	Id      InstructionId
	Lvalue  *Place
	Value   InstructionValue
	Loc     *SourceLocation
	Effects []AliasingEffect
}

// LValue is a place that an instruction writes with a kind of declaration.
type LValue struct {
	Place *Place
	Kind  InstructionKind
}

// LValuePattern is a pattern that an instruction writes.
type LValuePattern struct {
	Pattern Pattern
	Kind    InstructionKind
}

// Pattern is *ArrayPattern or *ObjectPattern.
type Pattern interface {
	PatternKind() string
}

// ArrayPattern is a destructuring array pattern. Items holds *Place,
// *SpreadPattern and *Hole.
type ArrayPattern struct {
	Items []Argument
	Loc   *SourceLocation
}

// ObjectPattern is a destructuring object pattern.
type ObjectPattern struct {
	Properties []ObjectPropertyOrSpread
	Loc        *SourceLocation
}

func (*ArrayPattern) PatternKind() string  { return "ArrayPattern" }
func (*ObjectPattern) PatternKind() string { return "ObjectPattern" }

// ObjectPropertyOrSpread is an element of an object expression or an
// object pattern: *ObjectProperty or *SpreadPattern.
type ObjectPropertyOrSpread interface {
	objectPropertyOrSpread()
}

func (*ObjectProperty) objectPropertyOrSpread() {}
func (*SpreadPattern) objectPropertyOrSpread()  {}

// ObjectPropertyKey is the key of an object property: Kind "string" or
// "identifier" with Name, "computed" with Computed, or "number" with
// Number.
type ObjectPropertyKey struct {
	Kind     string
	Name     string
	Computed *Place
	Number   float64
}

// ObjectProperty is a property of an object expression or pattern; Type is
// "property" or "method".
type ObjectProperty struct {
	Key   ObjectPropertyKey
	Type  string
	Place *Place
}

// LoweredFunction is the lowered body of a function expression or object
// method.
type LoweredFunction struct {
	Func *HIRFunction
}

// InstructionKind is the kind of declaration or assignment of an lvalue.
type InstructionKind string

const (
	InstructionKindConst           InstructionKind = "Const"
	InstructionKindLet             InstructionKind = "Let"
	InstructionKindReassign        InstructionKind = "Reassign"
	InstructionKindCatch           InstructionKind = "Catch"
	InstructionKindHoistedConst    InstructionKind = "HoistedConst"
	InstructionKindHoistedLet      InstructionKind = "HoistedLet"
	InstructionKindHoistedFunction InstructionKind = "HoistedFunction"
	InstructionKindFunction        InstructionKind = "Function"
)

// ConvertHoistedLValueKind is the kind that a hoisted declaration becomes,
// or "" (null) for kinds that are not hoisted.
func ConvertHoistedLValueKind(kind InstructionKind) InstructionKind {
	switch kind {
	case InstructionKindHoistedLet:
		return InstructionKindLet
	case InstructionKindHoistedConst:
		return InstructionKindConst
	case InstructionKindHoistedFunction:
		return InstructionKindFunction
	}
	return ""
}

// Phi is a phi node: the value of Place is that of the operand of the
// predecessor block from which control arrived.
type Phi struct {
	Place    *Place
	Operands *JSMap[BlockId, *Place]
}

// ManualMemoDependencyRoot is the root of a dependency of useMemo or
// useCallback: Kind "NamedLocal" with Value and Constant, or "Global" with
// IdentifierName.
type ManualMemoDependencyRoot struct {
	Kind           string
	Value          *Place
	Constant       bool
	IdentifierName string
}

// ManualMemoDependency is a dependency of useMemo or useCallback.
type ManualMemoDependency struct {
	Root ManualMemoDependencyRoot
	Path DependencyPath
	Loc  *SourceLocation
}

// InstructionValue is the value of an instruction: one of the types below
// (LoadLocal through UnsupportedNode). Phase 9 adds the values of the
// reactive function, which implement the same interface.
type InstructionValue interface {
	ValueKind() string
	GetLoc() *SourceLocation
}

type LoadLocal struct {
	Place *Place
	Loc   *SourceLocation
}

type LoadContext struct {
	Place *Place
	Loc   *SourceLocation
}

type DeclareLocal struct {
	Lvalue LValue
	Type   *babel.Node
	Loc    *SourceLocation
}

// DeclareContext's lvalue kind is Let, HoistedConst, HoistedLet or
// HoistedFunction.
type DeclareContext struct {
	Lvalue LValue
	Loc    *SourceLocation
}

type StoreLocal struct {
	Lvalue LValue
	Value  *Place
	Type   *babel.Node
	Loc    *SourceLocation
}

// StoreContext's lvalue kind is Reassign, Const, Let or Function.
type StoreContext struct {
	Lvalue LValue
	Value  *Place
	Loc    *SourceLocation
}

type Destructure struct {
	Lvalue LValuePattern
	Value  *Place
	Loc    *SourceLocation
}

// Primitive is a primitive value: a float64, bool, string, nil (null) or
// babel.Undefined.
type Primitive struct {
	Value any
	Loc   *SourceLocation
}

type JSXText struct {
	Value string
	Loc   *SourceLocation
}

type BinaryExpression struct {
	Operator string
	Left     *Place
	Right    *Place
	Loc      *SourceLocation
}

// NewExpression's Args hold *Place and *SpreadPattern.
type NewExpression struct {
	Callee *Place
	Args   []Argument
	Loc    *SourceLocation
}

// CallExpression's Args hold *Place and *SpreadPattern. TypeArguments is
// nil when absent.
type CallExpression struct {
	Callee        *Place
	Args          []Argument
	Loc           *SourceLocation
	TypeArguments []*babel.Node
}

// MethodCall's Args hold *Place and *SpreadPattern.
type MethodCall struct {
	Receiver *Place
	Property *Place
	Args     []Argument
	Loc      *SourceLocation
}

type UnaryExpression struct {
	Operator string
	Value    *Place
	Loc      *SourceLocation
}

// TypeCastExpression is a Flow cast (TypeAnnotationKind "cast") or a
// TypeScript as or satisfies expression ("as", "satisfies").
type TypeCastExpression struct {
	Value              *Place
	Type               Type
	TypeAnnotation     *babel.Node
	TypeAnnotationKind string
	Loc                *SourceLocation
}

// JsxTag is the tag of a JSX element: *Place or *BuiltinTag.
type JsxTag interface {
	jsxTag()
}

func (*Place) jsxTag()      {}
func (*BuiltinTag) jsxTag() {}

// JsxExpression is a JSX element. Children is nil when the element has no
// children (null).
type JsxExpression struct {
	Tag        JsxTag
	Props      []*JsxAttribute
	Children   []*Place
	Loc        *SourceLocation
	OpeningLoc *SourceLocation
	ClosingLoc *SourceLocation
}

// JsxAttribute is a JSX attribute: Kind "JsxSpreadAttribute" with Argument,
// or "JsxAttribute" with Name and Place.
type JsxAttribute struct {
	Kind     string
	Argument *Place
	Name     string
	Place    *Place
}

type ObjectExpression struct {
	Properties []ObjectPropertyOrSpread
	Loc        *SourceLocation
}

type ObjectMethod struct {
	Loc         *SourceLocation
	LoweredFunc *LoweredFunction
}

// ArrayExpression's Elements hold *Place, *SpreadPattern and *Hole.
type ArrayExpression struct {
	Elements []Argument
	Loc      *SourceLocation
}

type JsxFragment struct {
	Children []*Place
	Loc      *SourceLocation
}

type RegExpLiteral struct {
	Pattern string
	Flags   string
	Loc     *SourceLocation
}

type MetaProperty struct {
	Meta     string
	Property string
	Loc      *SourceLocation
}

type PropertyStore struct {
	Object   *Place
	Property PropertyLiteral
	Value    *Place
	Loc      *SourceLocation
}

type PropertyLoad struct {
	Object   *Place
	Property PropertyLiteral
	Loc      *SourceLocation
}

type PropertyDelete struct {
	Object   *Place
	Property PropertyLiteral
	Loc      *SourceLocation
}

type ComputedStore struct {
	Object   *Place
	Property *Place
	Value    *Place
	Loc      *SourceLocation
}

type ComputedLoad struct {
	Object   *Place
	Property *Place
	Loc      *SourceLocation
}

type ComputedDelete struct {
	Object   *Place
	Property *Place
	Loc      *SourceLocation
}

type LoadGlobal struct {
	Binding NonLocalBinding
	Loc     *SourceLocation
}

type StoreGlobal struct {
	Name  string
	Value *Place
	Loc   *SourceLocation
}

// FunctionExpression is a function expression, arrow function or function
// declaration (Type is the Babel node type).
type FunctionExpression struct {
	// Name and NameHint are nil for null.
	Name        *string
	NameHint    *string
	LoweredFunc *LoweredFunction
	Type        string
	Loc         *SourceLocation
}

// TemplateQuasi is the value of a template element; Cooked is nil when it
// is null or undefined.
type TemplateQuasi struct {
	Raw    string
	Cooked *string
}

type TaggedTemplateExpression struct {
	Tag   *Place
	Value TemplateQuasi
	Loc   *SourceLocation
}

type TemplateLiteral struct {
	Subexprs []*Place
	Quasis   []TemplateQuasi
	Loc      *SourceLocation
}

type Await struct {
	Value *Place
	Loc   *SourceLocation
}

type GetIterator struct {
	Collection *Place
	Loc        *SourceLocation
}

type IteratorNext struct {
	Iterator   *Place
	Collection *Place
	Loc        *SourceLocation
}

type NextPropertyOf struct {
	Value *Place
	Loc   *SourceLocation
}

// PrefixUpdate's Operation is "++" or "--".
type PrefixUpdate struct {
	Lvalue    *Place
	Operation string
	Value     *Place
	Loc       *SourceLocation
}

type PostfixUpdate struct {
	Lvalue    *Place
	Operation string
	Value     *Place
	Loc       *SourceLocation
}

type Debugger struct {
	Loc *SourceLocation
}

// StartMemoize marks the start of a useMemo or useCallback. Deps and
// DepsLoc are nil for null.
type StartMemoize struct {
	ManualMemoId   int
	Deps           []*ManualMemoDependency
	DepsLoc        *SourceLocation
	HasInvalidDeps bool
	Loc            *SourceLocation
}

type FinishMemoize struct {
	ManualMemoId int
	Decl         *Place
	Pruned       bool
	Loc          *SourceLocation
}

type UnsupportedNode struct {
	Node *babel.Node
	Loc  *SourceLocation
}

func (*LoadLocal) ValueKind() string                { return "LoadLocal" }
func (*LoadContext) ValueKind() string              { return "LoadContext" }
func (*DeclareLocal) ValueKind() string             { return "DeclareLocal" }
func (*DeclareContext) ValueKind() string           { return "DeclareContext" }
func (*StoreLocal) ValueKind() string               { return "StoreLocal" }
func (*StoreContext) ValueKind() string             { return "StoreContext" }
func (*Destructure) ValueKind() string              { return "Destructure" }
func (*Primitive) ValueKind() string                { return "Primitive" }
func (*JSXText) ValueKind() string                  { return "JSXText" }
func (*BinaryExpression) ValueKind() string         { return "BinaryExpression" }
func (*NewExpression) ValueKind() string            { return "NewExpression" }
func (*CallExpression) ValueKind() string           { return "CallExpression" }
func (*MethodCall) ValueKind() string               { return "MethodCall" }
func (*UnaryExpression) ValueKind() string          { return "UnaryExpression" }
func (*TypeCastExpression) ValueKind() string       { return "TypeCastExpression" }
func (*JsxExpression) ValueKind() string            { return "JsxExpression" }
func (*ObjectExpression) ValueKind() string         { return "ObjectExpression" }
func (*ObjectMethod) ValueKind() string             { return "ObjectMethod" }
func (*ArrayExpression) ValueKind() string          { return "ArrayExpression" }
func (*JsxFragment) ValueKind() string              { return "JsxFragment" }
func (*RegExpLiteral) ValueKind() string            { return "RegExpLiteral" }
func (*MetaProperty) ValueKind() string             { return "MetaProperty" }
func (*PropertyStore) ValueKind() string            { return "PropertyStore" }
func (*PropertyLoad) ValueKind() string             { return "PropertyLoad" }
func (*PropertyDelete) ValueKind() string           { return "PropertyDelete" }
func (*ComputedStore) ValueKind() string            { return "ComputedStore" }
func (*ComputedLoad) ValueKind() string             { return "ComputedLoad" }
func (*ComputedDelete) ValueKind() string           { return "ComputedDelete" }
func (*LoadGlobal) ValueKind() string               { return "LoadGlobal" }
func (*StoreGlobal) ValueKind() string              { return "StoreGlobal" }
func (*FunctionExpression) ValueKind() string       { return "FunctionExpression" }
func (*TaggedTemplateExpression) ValueKind() string { return "TaggedTemplateExpression" }
func (*TemplateLiteral) ValueKind() string          { return "TemplateLiteral" }
func (*Await) ValueKind() string                    { return "Await" }
func (*GetIterator) ValueKind() string              { return "GetIterator" }
func (*IteratorNext) ValueKind() string             { return "IteratorNext" }
func (*NextPropertyOf) ValueKind() string           { return "NextPropertyOf" }
func (*PrefixUpdate) ValueKind() string             { return "PrefixUpdate" }
func (*PostfixUpdate) ValueKind() string            { return "PostfixUpdate" }
func (*Debugger) ValueKind() string                 { return "Debugger" }
func (*StartMemoize) ValueKind() string             { return "StartMemoize" }
func (*FinishMemoize) ValueKind() string            { return "FinishMemoize" }
func (*UnsupportedNode) ValueKind() string          { return "UnsupportedNode" }

func (v *LoadLocal) GetLoc() *SourceLocation                { return v.Loc }
func (v *LoadContext) GetLoc() *SourceLocation              { return v.Loc }
func (v *DeclareLocal) GetLoc() *SourceLocation             { return v.Loc }
func (v *DeclareContext) GetLoc() *SourceLocation           { return v.Loc }
func (v *StoreLocal) GetLoc() *SourceLocation               { return v.Loc }
func (v *StoreContext) GetLoc() *SourceLocation             { return v.Loc }
func (v *Destructure) GetLoc() *SourceLocation              { return v.Loc }
func (v *Primitive) GetLoc() *SourceLocation                { return v.Loc }
func (v *JSXText) GetLoc() *SourceLocation                  { return v.Loc }
func (v *BinaryExpression) GetLoc() *SourceLocation         { return v.Loc }
func (v *NewExpression) GetLoc() *SourceLocation            { return v.Loc }
func (v *CallExpression) GetLoc() *SourceLocation           { return v.Loc }
func (v *MethodCall) GetLoc() *SourceLocation               { return v.Loc }
func (v *UnaryExpression) GetLoc() *SourceLocation          { return v.Loc }
func (v *TypeCastExpression) GetLoc() *SourceLocation       { return v.Loc }
func (v *JsxExpression) GetLoc() *SourceLocation            { return v.Loc }
func (v *ObjectExpression) GetLoc() *SourceLocation         { return v.Loc }
func (v *ObjectMethod) GetLoc() *SourceLocation             { return v.Loc }
func (v *ArrayExpression) GetLoc() *SourceLocation          { return v.Loc }
func (v *JsxFragment) GetLoc() *SourceLocation              { return v.Loc }
func (v *RegExpLiteral) GetLoc() *SourceLocation            { return v.Loc }
func (v *MetaProperty) GetLoc() *SourceLocation             { return v.Loc }
func (v *PropertyStore) GetLoc() *SourceLocation            { return v.Loc }
func (v *PropertyLoad) GetLoc() *SourceLocation             { return v.Loc }
func (v *PropertyDelete) GetLoc() *SourceLocation           { return v.Loc }
func (v *ComputedStore) GetLoc() *SourceLocation            { return v.Loc }
func (v *ComputedLoad) GetLoc() *SourceLocation             { return v.Loc }
func (v *ComputedDelete) GetLoc() *SourceLocation           { return v.Loc }
func (v *LoadGlobal) GetLoc() *SourceLocation               { return v.Loc }
func (v *StoreGlobal) GetLoc() *SourceLocation              { return v.Loc }
func (v *FunctionExpression) GetLoc() *SourceLocation       { return v.Loc }
func (v *TaggedTemplateExpression) GetLoc() *SourceLocation { return v.Loc }
func (v *TemplateLiteral) GetLoc() *SourceLocation          { return v.Loc }
func (v *Await) GetLoc() *SourceLocation                    { return v.Loc }
func (v *GetIterator) GetLoc() *SourceLocation              { return v.Loc }
func (v *IteratorNext) GetLoc() *SourceLocation             { return v.Loc }
func (v *NextPropertyOf) GetLoc() *SourceLocation           { return v.Loc }
func (v *PrefixUpdate) GetLoc() *SourceLocation             { return v.Loc }
func (v *PostfixUpdate) GetLoc() *SourceLocation            { return v.Loc }
func (v *Debugger) GetLoc() *SourceLocation                 { return v.Loc }
func (v *StartMemoize) GetLoc() *SourceLocation             { return v.Loc }
func (v *FinishMemoize) GetLoc() *SourceLocation            { return v.Loc }
func (v *UnsupportedNode) GetLoc() *SourceLocation          { return v.Loc }

// BuiltinTag is the tag of a JSX element for a built-in (lower-case) HTML
// element.
type BuiltinTag struct {
	Name string
	Loc  *SourceLocation
}

// MutableRange is the range of instructions in which an identifier is
// mutable: Start is inclusive, End exclusive. Identifiers hold a pointer,
// because later passes make identifiers share the range of their reactive
// scope (identifier.mutableRange = scope.range).
type MutableRange struct {
	Start InstructionId
	End   InstructionId
}

// IdentifierName is the name of an identifier: Kind "named" with a valid
// identifier, or "promoted" for a promoted temporary.
type IdentifierName struct {
	Kind  string
	Value string
}

// Identifier is a variable of the program or a temporary.
type Identifier struct {
	Id            IdentifierId
	DeclarationId DeclarationId
	// Name is nil for temporaries.
	Name         *IdentifierName
	MutableRange *MutableRange
	// Scope is nil for null.
	Scope *ReactiveScope
	Type  Type
	Loc   *SourceLocation
}

// Argument is an argument of a call or of an Apply effect, an element of an
// array expression or an item of an array pattern: a *Place, a
// *SpreadPattern or a *Hole.
type Argument interface {
	ArgumentKind() string
}

// Place is a place from which data is read or to which it is written.
type Place struct {
	Identifier *Identifier
	Effect     Effect
	Reactive   bool
	Loc        *SourceLocation
}

func (*Place) ArgumentKind() string { return "Identifier" }

// SpreadPattern is a spread argument.
type SpreadPattern struct {
	Place *Place
}

func (*SpreadPattern) ArgumentKind() string { return "Spread" }

// Hole is an empty element of an array or of an argument list.
type Hole struct{}

func (*Hole) ArgumentKind() string { return "Hole" }

// VariableBinding is what an identifier of the source resolves to: Kind
// "Identifier" for a variable of the compiled function (Identifier and
// BindingKind, Babel's binding kind), or the kind of NonLocal.
type VariableBinding struct {
	Kind        string
	Identifier  *Identifier
	BindingKind string
	NonLocal    NonLocalBinding
}

// NonLocalBindingKind is the kind of a NonLocalBinding.
type NonLocalBindingKind string

const (
	NonLocalImportDefault   NonLocalBindingKind = "ImportDefault"
	NonLocalImportNamespace NonLocalBindingKind = "ImportNamespace"
	NonLocalImportSpecifier NonLocalBindingKind = "ImportSpecifier"
	NonLocalModuleLocal     NonLocalBindingKind = "ModuleLocal"
	NonLocalGlobal          NonLocalBindingKind = "Global"
)

// NonLocalBinding is a binding declared outside the compiled function:
// an import (Module and, for ImportSpecifier, Imported are set), a
// declaration of the module, or an unresolved global.
type NonLocalBinding struct {
	Kind     NonLocalBindingKind
	Name     string
	Module   string
	Imported string
}

// MakeTemporaryIdentifier returns an unnamed identifier with a new type.
func MakeTemporaryIdentifier(id IdentifierId, loc *SourceLocation) *Identifier {
	return &Identifier{
		Id:            id,
		Name:          nil,
		DeclarationId: MakeDeclarationId(int(id)),
		MutableRange:  &MutableRange{Start: MakeInstructionId(0), End: MakeInstructionId(0)},
		Scope:         nil,
		Type:          MakeType(),
		Loc:           loc,
	}
}

// ForkTemporaryIdentifier copies source with a new id and an empty mutable
// range.
func ForkTemporaryIdentifier(id IdentifierId, source *Identifier) *Identifier {
	c := *source
	c.MutableRange = &MutableRange{Start: MakeInstructionId(0), End: MakeInstructionId(0)}
	c.Id = id
	return &c
}

// ValidateIdentifierName returns the validated name, or a CompilerError
// with a Syntax diagnostic for a reserved word or a name that
// t.isValidIdentifier rejects (such as yield and await).
//
// Upstream builds the error for an invalid name but does not return it, so
// it accepts the name. The port returns the error, as the reserved-word
// branch does and as the code intends (testdata/differences.json, bug
// validateIdentifierName).
func ValidateIdentifierName(name string) (*IdentifierName, *CompilerError) {
	if IsReservedWord(name) {
		err := NewCompilerError()
		err.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategorySyntax,
			Reason:      "Expected a non-reserved identifier name",
			Description: Str("`" + name + "` is a reserved word in JavaScript and cannot be used as an identifier name"),
		}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: GeneratedSource, Message: Str("reserved word")}))
		return nil, err
	} else if !babel.IsValidIdentifier(name) {
		err := NewCompilerError()
		err.PushDiagnostic(NewCompilerDiagnostic(CompilerDiagnosticOptions{
			Category:    ErrorCategorySyntax,
			Reason:      "Expected a valid identifier name",
			Description: Str("`" + name + "` is not a valid JavaScript identifier"),
		}).WithDetails(CompilerDiagnosticDetail{Kind: DiagnosticDetailError, Loc: GeneratedSource, Message: Str("reserved word")}))
		return nil, err
	}
	return &IdentifierName{Kind: "named", Value: name}, nil
}

// MakeIdentifierName is validateIdentifierName(name).unwrap(): it panics
// with the CompilerError for a reserved word, as unwrap throws it.
func MakeIdentifierName(name string) *IdentifierName {
	n, err := ValidateIdentifierName(name)
	if err != nil {
		panic(err)
	}
	return n
}

// PromoteTemporary names a temporary #t<declaration id>.
func PromoteTemporary(identifier *Identifier) {
	Invariant(identifier.Name == nil, InvariantOptions{
		Reason:      "Expected a temporary (unnamed) identifier",
		Description: Str("Identifier already has a name, `" + jsObjectString(identifier.Name) + "`"),
		Loc:         GeneratedSource,
	})
	identifier.Name = &IdentifierName{Kind: "promoted", Value: "#t" + strconv.Itoa(int(identifier.DeclarationId))}
}

func IsPromotedTemporary(name string) bool {
	return strings.HasPrefix(name, "#t")
}

// PromoteTemporaryJsxTag names a temporary used as a JSX tag #T<declaration
// id>.
func PromoteTemporaryJsxTag(identifier *Identifier) {
	Invariant(identifier.Name == nil, InvariantOptions{
		Reason:      "Expected a temporary (unnamed) identifier",
		Description: Str("Identifier already has a name, `" + jsObjectString(identifier.Name) + "`"),
		Loc:         GeneratedSource,
	})
	identifier.Name = &IdentifierName{Kind: "promoted", Value: "#T" + strconv.Itoa(int(identifier.DeclarationId))}
}

func IsPromotedJsxTemporary(name string) bool {
	return strings.HasPrefix(name, "#T")
}

// jsObjectString is String(name) of an IdentifierName as a template literal
// prints it: "[object Object]", or "null".
func jsObjectString(name *IdentifierName) string {
	if name == nil {
		return "null"
	}
	return "[object Object]"
}

// ReactiveScope is a reactive scope: a range of instructions whose outputs
// are memoized together.
type ReactiveScope struct {
	Id            ScopeId
	Range         *MutableRange
	Dependencies  *JSSet[*ReactiveScopeDependency]
	Declarations  *JSMap[IdentifierId, *ReactiveScopeDeclaration]
	Reassignments *JSSet[*Identifier]
	// EarlyReturnValue is nil for null.
	EarlyReturnValue *EarlyReturnValue
	Merged           *JSSet[ScopeId]
	Loc              *SourceLocation
}

// EarlyReturnValue is the early return of a reactive scope.
type EarlyReturnValue struct {
	Value *Identifier
	Loc   *SourceLocation
	Label BlockId
}

// ReactiveScopeDeclaration is a value that a reactive scope declares, with
// the scope in which it was first declared.
type ReactiveScopeDeclaration struct {
	Identifier *Identifier
	Scope      *ReactiveScope
}

// PropertyLiteral is a property name: a string, or a number when IsNumber
// is set.
type PropertyLiteral struct {
	String   string
	Number   float64
	IsNumber bool
}

// MakeStringPropertyLiteral and MakeNumberPropertyLiteral are
// makePropertyLiteral.
func MakeStringPropertyLiteral(s string) PropertyLiteral {
	return PropertyLiteral{String: s}
}

func MakeNumberPropertyLiteral(n float64) PropertyLiteral {
	return PropertyLiteral{Number: n, IsNumber: true}
}

// Text is String(property): the string, or the number as JavaScript prints
// it.
func (p PropertyLiteral) Text() string {
	if p.IsNumber {
		return babel.NumberToString(p.Number)
	}
	return p.String
}

// DependencyPathEntry is a property access of a dependency path.
type DependencyPathEntry struct {
	Property PropertyLiteral
	Optional bool
	Loc      *SourceLocation
}

// DependencyPath is a path of property accesses.
type DependencyPath = []DependencyPathEntry

// ReactiveScopeDependency is a dependency of a reactive scope.
type ReactiveScopeDependency struct {
	Identifier *Identifier
	Reactive   bool
	Path       DependencyPath
	Loc        *SourceLocation
}

// AreEqualPaths compares the properties (as === does) and optionality of
// two paths.
func AreEqualPaths(a, b DependencyPath) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !PropertyLiteralEquals(a[i].Property, b[i].Property) || a[i].Optional != b[i].Optional {
			return false
		}
	}
	return true
}

func IsSubPath(subpath, path DependencyPath) bool {
	if len(subpath) > len(path) {
		return false
	}
	for i := range subpath {
		if !PropertyLiteralEquals(subpath[i].Property, path[i].Property) || subpath[i].Optional != path[i].Optional {
			return false
		}
	}
	return true
}

func IsSubPathIgnoringOptionals(subpath, path DependencyPath) bool {
	if len(subpath) > len(path) {
		return false
	}
	for i := range subpath {
		if !PropertyLiteralEquals(subpath[i].Property, path[i].Property) {
			return false
		}
	}
	return true
}

// PropertyLiteralEquals is === on two property literals: a string never
// equals a number, and NaN equals nothing.
func PropertyLiteralEquals(a, b PropertyLiteral) bool {
	if a.IsNumber != b.IsNumber {
		return false
	}
	if a.IsNumber {
		return a.Number == b.Number
	}
	return a.String == b.String
}

// GetPlaceScope is the scope of the place's identifier if it is active at
// instruction id.
func GetPlaceScope(id InstructionId, place *Place) *ReactiveScope {
	scope := place.Identifier.Scope
	if scope != nil && isScopeActive(scope, id) {
		return scope
	}
	return nil
}

func isScopeActive(scope *ReactiveScope, id InstructionId) bool {
	return id >= scope.Range.Start && id < scope.Range.End
}

func isObjectOfShape(t Type, shapeId string) bool {
	o, ok := t.(*ObjectType)
	return ok && o.ShapeId == shapeId
}

func isFunctionOfShape(t Type, shapeId string) bool {
	f, ok := t.(*FunctionType)
	return ok && f.ShapeId == shapeId
}

func IsObjectMethodType(id *Identifier) bool {
	_, ok := id.Type.(*ObjectMethodType)
	return ok
}

func IsObjectType(id *Identifier) bool {
	_, ok := id.Type.(*ObjectType)
	return ok
}

func IsPrimitiveType(id *Identifier) bool {
	_, ok := id.Type.(*PrimitiveType)
	return ok
}

func IsPlainObjectType(id *Identifier) bool { return isObjectOfShape(id.Type, "BuiltInObject") }
func IsArrayType(id *Identifier) bool       { return isObjectOfShape(id.Type, "BuiltInArray") }
func IsMapType(id *Identifier) bool         { return isObjectOfShape(id.Type, "BuiltInMap") }
func IsSetType(id *Identifier) bool         { return isObjectOfShape(id.Type, "BuiltInSet") }
func IsPropsType(id *Identifier) bool       { return isObjectOfShape(id.Type, "BuiltInProps") }
func IsRefValueType(id *Identifier) bool    { return isObjectOfShape(id.Type, "BuiltInRefValue") }
func IsUseRefType(id *Identifier) bool      { return isObjectOfShape(id.Type, "BuiltInUseRefId") }
func IsUseStateType(id *Identifier) bool    { return isObjectOfShape(id.Type, "BuiltInUseState") }
func IsJsxType(t Type) bool                 { return isObjectOfShape(t, "BuiltInJsx") }

func IsRefOrRefValue(id *Identifier) bool {
	return IsUseRefType(id) || IsRefValueType(id)
}

func IsRefOrRefLikeMutableType(t Type) bool {
	return isObjectOfShape(t, "BuiltInUseRefId") || isObjectOfShape(t, "ReanimatedSharedValueId")
}

func IsSetStateType(id *Identifier) bool { return isFunctionOfShape(id.Type, "BuiltInSetState") }
func IsUseActionStateType(id *Identifier) bool {
	return isObjectOfShape(id.Type, "BuiltInUseActionState")
}
func IsStartTransitionType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInStartTransition")
}
func IsUseOptimisticType(id *Identifier) bool {
	return isObjectOfShape(id.Type, "BuiltInUseOptimistic")
}
func IsSetOptimisticType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInSetOptimistic")
}
func IsSetActionStateType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInSetActionState")
}
func IsUseReducerType(id *Identifier) bool { return isFunctionOfShape(id.Type, "BuiltInUseReducer") }
func IsDispatcherType(id *Identifier) bool { return isFunctionOfShape(id.Type, "BuiltInDispatch") }
func IsEffectEventFunctionType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInEffectEventFunction")
}

func IsStableType(id *Identifier) bool {
	return IsSetStateType(id) || IsSetActionStateType(id) || IsDispatcherType(id) ||
		IsUseRefType(id) || IsStartTransitionType(id) || IsSetOptimisticType(id)
}

func IsStableTypeContainer(id *Identifier) bool {
	o, ok := id.Type.(*ObjectType)
	if !ok {
		return false
	}
	return IsUseStateType(id) || IsUseActionStateType(id) || IsUseReducerType(id) ||
		IsUseOptimisticType(id) || o.ShapeId == "BuiltInUseTransition"
}

func EvaluatesToStableTypeOrContainer(env *Environment, instr *Instruction) bool {
	var callee *Place
	switch v := instr.Value.(type) {
	case *CallExpression:
		callee = v.Callee
	case *MethodCall:
		callee = v.Property
	default:
		return false
	}
	switch GetHookKind(env, callee.Identifier) {
	case "useState", "useReducer", "useActionState", "useRef", "useTransition", "useOptimistic":
		return true
	}
	return false
}

func IsUseEffectHookType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInUseEffectHook")
}
func IsUseLayoutEffectHookType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInUseLayoutEffectHook")
}
func IsUseInsertionEffectHookType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInUseInsertionEffectHook")
}
func IsUseEffectEventType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInUseEffectEvent")
}
func IsUseContextHookType(id *Identifier) bool {
	return isFunctionOfShape(id.Type, "BuiltInUseContextHook")
}
func IsUseOperator(id *Identifier) bool { return isFunctionOfShape(id.Type, "BuiltInUseOperator") }

// GetHookKind is the hook kind of the identifier's type, or "" (null).
func GetHookKind(env *Environment, id *Identifier) HookKind {
	return GetHookKindForType(env, id.Type)
}

// GetHookKindForType is the hook kind of a function type's signature, or
// "" (null) for other types and functions that are not hooks.
func GetHookKindForType(env *Environment, t Type) HookKind {
	if f, ok := t.(*FunctionType); ok {
		if signature := env.GetFunctionSignature(f); signature != nil {
			return signature.HookKind
		}
	}
	return ""
}

var reservedWords = map[string]bool{
	"break": true, "case": true, "catch": true, "class": true, "const": true, "continue": true,
	"debugger": true, "default": true, "delete": true, "do": true, "else": true, "enum": true,
	"export": true, "extends": true, "false": true, "finally": true, "for": true, "function": true,
	"if": true, "import": true, "in": true, "instanceof": true, "new": true, "null": true,
	"return": true, "super": true, "switch": true, "this": true, "throw": true, "true": true,
	"try": true, "typeof": true, "var": true, "void": true, "while": true, "with": true,
	// Strict mode reserved words.
	"let": true, "static": true, "implements": true, "interface": true, "package": true,
	"private": true, "protected": true, "public": true,
	// Strict mode restricted words.
	"eval": true, "arguments": true,
}

// IsReservedWord is Utils/Keyword.ts's isReservedWord.
func IsReservedWord(name string) bool {
	return reservedWords[name]
}
