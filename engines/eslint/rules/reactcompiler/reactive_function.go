package reactcompiler

// This file holds the types of HIR/HIR.ts for the reactive function: the
// tree form of a function that BuildReactiveFunction makes from the HIR,
// closer to an AST, in which scopes are blocks of statements.

// ReactiveFunction is a function in tree form.
type ReactiveFunction struct {
	Loc *SourceLocation
	// Id and NameHint are nil for null.
	Id       *string
	NameHint *string
	// Params holds *Place and *SpreadPattern.
	Params     []Argument
	Generator  bool
	Async      bool
	Body       *ReactiveBlock
	Env        *Environment
	Directives []string
}

// ReactiveBlock is a list of statements. Blocks are pointers, as
// upstream's arrays are references: a pass that replaces the statements of
// a block (ReactiveFunctionTransform) changes them for every holder of the
// block.
type ReactiveBlock []ReactiveStatement

// NewReactiveBlock returns a new block holding the statements.
func NewReactiveBlock(statements ...ReactiveStatement) *ReactiveBlock {
	block := ReactiveBlock(statements)
	if block == nil {
		block = ReactiveBlock{}
	}
	return &block
}

// ReactiveStatement is *ReactiveInstructionStatement,
// *ReactiveTerminalStatement, *ReactiveScopeBlock or
// *PrunedReactiveScopeBlock.
type ReactiveStatement interface {
	ReactiveStatementKind() string
}

// ReactiveInstructionStatement is an instruction in a block.
type ReactiveInstructionStatement struct {
	Instruction *ReactiveInstruction
}

// ReactiveTerminalStatement is a terminal in a block, with the label of
// the block that follows it; Label is nil for null.
type ReactiveTerminalStatement struct {
	Terminal ReactiveTerminal
	Label    *ReactiveLabel
}

// ReactiveLabel is the label of a terminal statement.
type ReactiveLabel struct {
	Id       BlockId
	Implicit bool
}

// ReactiveScopeBlock is the statements of a reactive scope.
type ReactiveScopeBlock struct {
	Scope        *ReactiveScope
	Instructions *ReactiveBlock
}

// PrunedReactiveScopeBlock is the statements of a reactive scope that is
// not memoized.
type PrunedReactiveScopeBlock struct {
	Scope        *ReactiveScope
	Instructions *ReactiveBlock
}

func (*ReactiveInstructionStatement) ReactiveStatementKind() string { return "instruction" }
func (*ReactiveTerminalStatement) ReactiveStatementKind() string    { return "terminal" }
func (*ReactiveScopeBlock) ReactiveStatementKind() string           { return "scope" }
func (*PrunedReactiveScopeBlock) ReactiveStatementKind() string     { return "pruned-scope" }

// ReactiveInstruction is an instruction of the reactive function. Upstream
// puts the HIR's instructions into the reactive function as they are, so
// it is the same type; Lvalue is nil for null and Value may also be one of
// the reactive values below.
type ReactiveInstruction = Instruction

// ReactiveValue is an InstructionValue or one of *ReactiveLogicalValue,
// *ReactiveTernaryValue, *ReactiveSequenceValue and
// *ReactiveOptionalCallValue.
type ReactiveValue = InstructionValue

// ReactiveLogicalValue is a && b, a || b or a ?? b.
type ReactiveLogicalValue struct {
	Operator string
	Left     ReactiveValue
	Right    ReactiveValue
	Loc      *SourceLocation
}

// ReactiveTernaryValue is test ? consequent : alternate.
type ReactiveTernaryValue struct {
	Test       ReactiveValue
	Consequent ReactiveValue
	Alternate  ReactiveValue
	Loc        *SourceLocation
}

// ReactiveSequenceValue is a list of instructions followed by a value.
type ReactiveSequenceValue struct {
	Instructions []*ReactiveInstruction
	Id           InstructionId
	Value        ReactiveValue
	Loc          *SourceLocation
}

// ReactiveOptionalCallValue is an optional call or member access.
type ReactiveOptionalCallValue struct {
	Id       InstructionId
	Value    ReactiveValue
	Optional bool
	Loc      *SourceLocation
}

func (*ReactiveLogicalValue) ValueKind() string      { return "LogicalExpression" }
func (*ReactiveTernaryValue) ValueKind() string      { return "ConditionalExpression" }
func (*ReactiveSequenceValue) ValueKind() string     { return "SequenceExpression" }
func (*ReactiveOptionalCallValue) ValueKind() string { return "OptionalExpression" }

func (v *ReactiveLogicalValue) GetLoc() *SourceLocation      { return v.Loc }
func (v *ReactiveTernaryValue) GetLoc() *SourceLocation      { return v.Loc }
func (v *ReactiveSequenceValue) GetLoc() *SourceLocation     { return v.Loc }
func (v *ReactiveOptionalCallValue) GetLoc() *SourceLocation { return v.Loc }

// ReactiveTerminal is one of the *Reactive...Terminal types below.
type ReactiveTerminal interface {
	ReactiveTerminalKind() string
	GetId() InstructionId
	GetLoc() *SourceLocation
}

// ReactiveTerminalTargetKind is "implicit", "labeled" or "unlabeled".
type ReactiveTerminalTargetKind string

const (
	TargetKindImplicit  ReactiveTerminalTargetKind = "implicit"
	TargetKindLabeled   ReactiveTerminalTargetKind = "labeled"
	TargetKindUnlabeled ReactiveTerminalTargetKind = "unlabeled"
)

type ReactiveBreakTerminal struct {
	Target     BlockId
	Id         InstructionId
	TargetKind ReactiveTerminalTargetKind
	Loc        *SourceLocation
}

type ReactiveContinueTerminal struct {
	Target     BlockId
	Id         InstructionId
	TargetKind ReactiveTerminalTargetKind
	Loc        *SourceLocation
}

type ReactiveReturnTerminal struct {
	Value *Place
	Id    InstructionId
	Loc   *SourceLocation
}

type ReactiveThrowTerminal struct {
	Value *Place
	Id    InstructionId
	Loc   *SourceLocation
}

// ReactiveSwitchCase is a case of a switch; Test is nil for the default
// case and Block nil for undefined.
type ReactiveSwitchCase struct {
	Test  *Place
	Block *ReactiveBlock
}

type ReactiveSwitchTerminal struct {
	Test  *Place
	Cases []*ReactiveSwitchCase
	Id    InstructionId
	Loc   *SourceLocation
}

type ReactiveDoWhileTerminal struct {
	Loop *ReactiveBlock
	Test ReactiveValue
	Id   InstructionId
	Loc  *SourceLocation
}

type ReactiveWhileTerminal struct {
	Test ReactiveValue
	Loop *ReactiveBlock
	Id   InstructionId
	Loc  *SourceLocation
}

type ReactiveForTerminal struct {
	Init ReactiveValue
	Test ReactiveValue
	// Update is nil for null.
	Update ReactiveValue
	Loop   *ReactiveBlock
	Id     InstructionId
	Loc    *SourceLocation
}

type ReactiveForOfTerminal struct {
	Init ReactiveValue
	Test ReactiveValue
	Loop *ReactiveBlock
	Id   InstructionId
	Loc  *SourceLocation
}

type ReactiveForInTerminal struct {
	Init ReactiveValue
	Loop *ReactiveBlock
	Id   InstructionId
	Loc  *SourceLocation
}

type ReactiveIfTerminal struct {
	Test       *Place
	Consequent *ReactiveBlock
	// Alternate is nil for null.
	Alternate *ReactiveBlock
	Id        InstructionId
	Loc       *SourceLocation
}

type ReactiveLabelTerminal struct {
	Block *ReactiveBlock
	Id    InstructionId
	Loc   *SourceLocation
}

type ReactiveTryTerminal struct {
	Block *ReactiveBlock
	// HandlerBinding is nil for null.
	HandlerBinding *Place
	Handler        *ReactiveBlock
	Id             InstructionId
	Loc            *SourceLocation
}

func (*ReactiveBreakTerminal) ReactiveTerminalKind() string    { return "break" }
func (*ReactiveContinueTerminal) ReactiveTerminalKind() string { return "continue" }
func (*ReactiveReturnTerminal) ReactiveTerminalKind() string   { return "return" }
func (*ReactiveThrowTerminal) ReactiveTerminalKind() string    { return "throw" }
func (*ReactiveSwitchTerminal) ReactiveTerminalKind() string   { return "switch" }
func (*ReactiveDoWhileTerminal) ReactiveTerminalKind() string  { return "do-while" }
func (*ReactiveWhileTerminal) ReactiveTerminalKind() string    { return "while" }
func (*ReactiveForTerminal) ReactiveTerminalKind() string      { return "for" }
func (*ReactiveForOfTerminal) ReactiveTerminalKind() string    { return "for-of" }
func (*ReactiveForInTerminal) ReactiveTerminalKind() string    { return "for-in" }
func (*ReactiveIfTerminal) ReactiveTerminalKind() string       { return "if" }
func (*ReactiveLabelTerminal) ReactiveTerminalKind() string    { return "label" }
func (*ReactiveTryTerminal) ReactiveTerminalKind() string      { return "try" }

func (t *ReactiveBreakTerminal) GetId() InstructionId    { return t.Id }
func (t *ReactiveContinueTerminal) GetId() InstructionId { return t.Id }
func (t *ReactiveReturnTerminal) GetId() InstructionId   { return t.Id }
func (t *ReactiveThrowTerminal) GetId() InstructionId    { return t.Id }
func (t *ReactiveSwitchTerminal) GetId() InstructionId   { return t.Id }
func (t *ReactiveDoWhileTerminal) GetId() InstructionId  { return t.Id }
func (t *ReactiveWhileTerminal) GetId() InstructionId    { return t.Id }
func (t *ReactiveForTerminal) GetId() InstructionId      { return t.Id }
func (t *ReactiveForOfTerminal) GetId() InstructionId    { return t.Id }
func (t *ReactiveForInTerminal) GetId() InstructionId    { return t.Id }
func (t *ReactiveIfTerminal) GetId() InstructionId       { return t.Id }
func (t *ReactiveLabelTerminal) GetId() InstructionId    { return t.Id }
func (t *ReactiveTryTerminal) GetId() InstructionId      { return t.Id }

func (t *ReactiveBreakTerminal) GetLoc() *SourceLocation    { return t.Loc }
func (t *ReactiveContinueTerminal) GetLoc() *SourceLocation { return t.Loc }
func (t *ReactiveReturnTerminal) GetLoc() *SourceLocation   { return t.Loc }
func (t *ReactiveThrowTerminal) GetLoc() *SourceLocation    { return t.Loc }
func (t *ReactiveSwitchTerminal) GetLoc() *SourceLocation   { return t.Loc }
func (t *ReactiveDoWhileTerminal) GetLoc() *SourceLocation  { return t.Loc }
func (t *ReactiveWhileTerminal) GetLoc() *SourceLocation    { return t.Loc }
func (t *ReactiveForTerminal) GetLoc() *SourceLocation      { return t.Loc }
func (t *ReactiveForOfTerminal) GetLoc() *SourceLocation    { return t.Loc }
func (t *ReactiveForInTerminal) GetLoc() *SourceLocation    { return t.Loc }
func (t *ReactiveIfTerminal) GetLoc() *SourceLocation       { return t.Loc }
func (t *ReactiveLabelTerminal) GetLoc() *SourceLocation    { return t.Loc }
func (t *ReactiveTryTerminal) GetLoc() *SourceLocation      { return t.Loc }
