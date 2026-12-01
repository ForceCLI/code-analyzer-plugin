package reactcompiler

import (
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// The expected texts below are copied from the HIR dumps of the recorded
// fixtures (record-compiler-ir.js).

func printTestPlace(id int, name string) *Place {
	identifier := &Identifier{
		Id:            IdentifierId(id),
		DeclarationId: DeclarationId(id),
		MutableRange:  &MutableRange{},
		Type:          &TypeVar{},
		Loc:           GeneratedSource,
	}
	if name != "" {
		kind := "named"
		if strings.HasPrefix(name, "#t") {
			kind = "promoted"
		}
		identifier.Name = &IdentifierName{Kind: kind, Value: name}
	}
	return &Place{Identifier: identifier, Effect: EffectUnknown, Loc: GeneratedSource}
}

func printTestBlocks(blocks ...*BasicBlock) *HIR {
	ir := &HIR{Blocks: NewJSMap[BlockId, *BasicBlock]()}
	for i, b := range blocks {
		if i == 0 {
			ir.Entry = b.Id
		}
		if b.Preds == nil {
			b.Preds = NewJSSet[BlockId]()
		}
		if b.Phis == nil {
			b.Phis = NewJSSet[*Phi]()
		}
		ir.Blocks.Set(b.Id, b)
	}
	return ir
}

func TestPrintInstruction_prints_instruction_values_as_the_dumps_do(t *testing.T) {
	str := "id"
	cases := []struct {
		instr *Instruction
		want  string
	}{
		{
			&Instruction{Id: 1, Lvalue: printTestPlace(2, ""), Value: &Destructure{
				Lvalue: LValuePattern{Kind: InstructionKindLet, Pattern: &ObjectPattern{Properties: []ObjectPropertyOrSpread{
					&ObjectProperty{Key: ObjectPropertyKey{Kind: "identifier", Name: "prop"}, Type: "property", Place: printTestPlace(1, "prop")},
				}}},
				Value: printTestPlace(0, "#t0"),
			}},
			"[1] <unknown> $2 = Destructure Let { prop: <unknown> prop$1 } = <unknown> #t0$0",
		},
		{
			&Instruction{Id: 2, Lvalue: printTestPlace(3, ""), Value: &LoadGlobal{Binding: NonLocalBinding{Kind: NonLocalImportSpecifier, Name: "shallowCopy", Imported: "shallowCopy", Module: "shared-runtime"}}},
			"[2] <unknown> $3 = LoadGlobal import { shallowCopy } from 'shared-runtime'",
		},
		{
			&Instruction{Id: 4, Lvalue: printTestPlace(5, ""), Value: &CallExpression{Callee: printTestPlace(3, ""), Args: []Argument{printTestPlace(4, "")}}},
			"[4] <unknown> $5 = Call <unknown> $3(<unknown> $4)",
		},
		{
			&Instruction{Id: 9, Lvalue: printTestPlace(12, ""), Value: &StoreLocal{Lvalue: LValue{Kind: InstructionKindConst, Place: printTestPlace(11, "aliasedObj")}, Value: printTestPlace(10, "")}},
			"[9] <unknown> $12 = StoreLocal Const <unknown> aliasedObj$11 = <unknown> $10",
		},
		{
			&Instruction{Id: 19, Lvalue: printTestPlace(27, ""), Value: &PropertyLoad{Object: printTestPlace(26, ""), Property: MakeStringPropertyLiteral(str)}},
			"[19] <unknown> $27 = PropertyLoad <unknown> $26.id",
		},
		{
			&Instruction{Id: 17, Lvalue: printTestPlace(25, ""), Value: &Primitive{Value: "id"}},
			`[17] <unknown> $25 = "id"`,
		},
		{
			&Instruction{Id: 5, Lvalue: printTestPlace(4, ""), Value: &Primitive{Value: "A\tE"}},
			`[5] <unknown> $4 = "A\tE"`,
		},
		{
			&Instruction{Id: 20, Lvalue: printTestPlace(28, ""), Value: &Primitive{Value: 1.0}},
			"[20] <unknown> $28 = 1",
		},
		{
			&Instruction{Id: 1, Lvalue: printTestPlace(0, ""), Value: &Primitive{Value: babel.Undefined}},
			"[1] <unknown> $0 = <undefined>",
		},
		{
			&Instruction{Id: 21, Lvalue: printTestPlace(29, ""), Value: &BinaryExpression{Operator: "+", Left: printTestPlace(27, ""), Right: printTestPlace(28, "")}},
			"[21] <unknown> $29 = Binary <unknown> $27 + <unknown> $28",
		},
		{
			&Instruction{Id: 26, Lvalue: printTestPlace(34, ""), Value: &JsxExpression{
				Tag: printTestPlace(31, ""),
				Props: []*JsxAttribute{
					{Kind: "JsxAttribute", Name: "getId", Place: printTestPlace(32, "")},
					{Kind: "JsxAttribute", Name: "shouldInvokeFns", Place: printTestPlace(33, "")},
				},
			}},
			"[26] <unknown> $34 = JSX <<unknown> $31 getId={<unknown> $32} shouldInvokeFns={<unknown> $33} />",
		},
		{
			&Instruction{Id: 6, Lvalue: printTestPlace(2, ""), Value: &JsxExpression{
				Tag:      &BuiltinTag{Name: "fbt"},
				Props:    []*JsxAttribute{{Kind: "JsxAttribute", Name: "desc", Place: printTestPlace(0, "")}},
				Children: []*Place{printTestPlace(1, "")},
			}},
			"[6] <unknown> $2 = JSX <fbt desc={<unknown> $0} >{<unknown> $1}</fbt>",
		},
		{
			&Instruction{Id: 10, Lvalue: printTestPlace(11, ""), Value: &TemplateLiteral{
				Subexprs: []*Place{printTestPlace(10, "")},
				Quasis:   []TemplateQuasi{{Raw: "Hello, "}, {Raw: "!"}},
			}},
			"[10] <unknown> $11 = `Hello, ${<unknown> $10}!`",
		},
		{
			&Instruction{Id: 29, Lvalue: printTestPlace(29, ""), Value: &PostfixUpdate{Lvalue: printTestPlace(27, "i"), Operation: "++", Value: printTestPlace(27, "i")}},
			"[29] <unknown> $29 = PostfixUpdate <unknown> i$27 = <unknown> i$27 ++",
		},
		{
			&Instruction{Id: 26, Lvalue: printTestPlace(9, ""), Value: &PrefixUpdate{Lvalue: printTestPlace(7, "i"), Operation: "++", Value: printTestPlace(7, "i")}},
			"[26] <unknown> $9 = PrefixUpdate <unknown> i$7 = ++ <unknown> i$7",
		},
		{
			&Instruction{Id: 1, Lvalue: printTestPlace(1, ""), Value: &UnsupportedNode{Node: &babel.Node{Type: "TSEnumDeclaration"}}},
			"[1] <unknown> $1 = UnsupportedNode TSEnumDeclaration",
		},
		{
			&Instruction{Id: 7, Lvalue: printTestPlace(5, ""), Value: &TypeCastExpression{Value: printTestPlace(4, ""), Type: &TypeVar{}}},
			"[7] <unknown> $5 = TypeCast <unknown> $4: ",
		},
		{
			&Instruction{Id: 10, Lvalue: printTestPlace(35, ""), Value: &ArrayExpression{Elements: []Argument{}}},
			"[10] <unknown> $35 = Array []",
		},
		{
			&Instruction{Id: 3, Lvalue: printTestPlace(26, ""), Value: &MethodCall{Receiver: printTestPlace(24, ""), Property: printTestPlace(25, ""), Args: []Argument{}}},
			"[3] <unknown> $26 = MethodCall <unknown> $24.<unknown> $25()",
		},
		{
			&Instruction{Id: 1, Lvalue: printTestPlace(1, ""), Value: &RegExpLiteral{Pattern: "foo", Flags: "g"}},
			"[1] <unknown> $1 = RegExp /foo/g",
		},
		{
			&Instruction{Id: 5, Lvalue: printTestPlace(13, ""), Value: &GetIterator{Collection: printTestPlace(12, "")}},
			"[5] <unknown> $13 = GetIterator collection=<unknown> $12",
		},
	}
	for _, c := range cases {
		if got := PrintInstruction(c.instr); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
	}
}

func TestPrintFunction_indents_nested_functions_and_prints_their_context(t *testing.T) {
	inner := &HIRFunction{
		Returns: printTestPlace(16, ""),
		Context: []*Place{},
		Body: printTestBlocks(&BasicBlock{Id: 1, Kind: BlockKindBlock,
			Instructions: []*Instruction{
				{Id: 1, Lvalue: printTestPlace(13, ""), Value: &LoadLocal{Place: printTestPlace(6, "obj")}},
				{Id: 2, Lvalue: printTestPlace(14, ""), Value: &PropertyLoad{Object: printTestPlace(13, ""), Property: MakeStringPropertyLiteral("id")}},
			},
			Terminal: &ReturnTerminal{Id: 3, ReturnVariant: ReturnVariantImplicit, Value: printTestPlace(14, "")}}),
	}
	inner.Context = append(inner.Context, printTestPlace(6, "obj"))
	id := "Component"
	outer := &HIRFunction{
		Id:      &id,
		Params:  []Argument{printTestPlace(0, "#t0")},
		Returns: printTestPlace(36, ""),
		Body: printTestBlocks(&BasicBlock{Id: 0, Kind: BlockKindBlock,
			Instructions: []*Instruction{
				{Id: 10, Lvalue: printTestPlace(17, ""), Value: &FunctionExpression{Type: "ArrowFunctionExpression", LoweredFunc: &LoweredFunction{Func: inner}}},
			},
			Terminal: &ReturnTerminal{Id: 27, ReturnVariant: ReturnVariantExplicit, Value: printTestPlace(34, "")}}),
	}
	want := strings.Join([]string{
		"Component(<unknown> #t0$0): <unknown> $36",
		"bb0 (block):",
		"  [10] <unknown> $17 = Function  @context[<unknown> obj$6] @aliasingEffects=[]",
		"      <<anonymous>>(): <unknown> $16",
		"      bb1 (block):",
		"        [1] <unknown> $13 = LoadLocal <unknown> obj$6",
		"        [2] <unknown> $14 = PropertyLoad <unknown> $13.id",
		"        [3] Return Implicit <unknown> $14",
		"  [27] Return Explicit <unknown> $34",
	}, "\n")
	if got := PrintFunction(outer); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
}

func TestPrintTerminal_prints_terminals_as_the_dumps_do(t *testing.T) {
	update := BlockId(4)
	handler := BlockId(2)
	cases := []struct {
		terminal Terminal
		want     string
	}{
		{&IfTerminal{Id: 3, Test: printTestPlace(63, ""), Consequent: 3, Alternate: 5, Fallthrough: 2}, "[3] If (<unknown> $63) then:bb3 else:bb5 fallthrough=bb2"},
		{&IfTerminal{Id: 3, Test: printTestPlace(63, ""), Consequent: 3, Alternate: 5, Fallthrough: 0}, "[3] If (<unknown> $63) then:bb3 else:bb5"},
		{&BranchTerminal{Id: 8, Test: printTestPlace(19, ""), Consequent: 6, Alternate: 7, Fallthrough: 4}, "[8] Branch (<unknown> $19) then:bb6 else:bb7 fallthrough:bb4"},
		{&ForTerminal{Id: 4, Init: 3, Test: 1, Loop: 5, Update: &update, Fallthrough: 2}, "[4] For init=bb3 test=bb1 loop=bb5 update=bb4 fallthrough=bb2"},
		{&ForTerminal{Id: 4, Init: 3, Test: 1, Loop: 5, Fallthrough: 2}, "[4] For init=bb3 test=bb1 loop=bb5 update=bbnull fallthrough=bb2"},
		{&ForOfTerminal{Id: 4, Init: 3, Test: 4, Loop: 5, Fallthrough: 2}, "[4] ForOf init=bb3 test=bb4 loop=bb5 fallthrough=bb2"},
		{&ForInTerminal{Id: 8, Init: 6, Loop: 7, Fallthrough: 5}, "[8] ForIn init=bb6 loop=bb7 fallthrough=bb5"},
		{&WhileTerminal{Id: 7, Test: 1, Loop: 3, Fallthrough: 2}, "[7] While test=bb1 loop=bb3 fallthrough=bb2"},
		{&GotoTerminal{Id: 17, Block: 4, Variant: GotoVariantContinue}, "[17] Goto(Continue) bb4"},
		{&GotoTerminal{Id: 13, Block: 4, Variant: GotoVariantBreak}, "[13] Goto bb4"},
		{&LogicalTerminal{Id: 8, Operator: "&&", Test: 28, Fallthrough: 27}, "[8] Logical && test:bb28 fallthrough=bb27"},
		{&OptionalTerminal{Id: 23, Optional: true, Test: 34, Fallthrough: 31}, "[23] Optional (optional=true) test:bb34 fallthrough=bb31"},
		{&TernaryTerminal{Id: 4, Test: 5, Fallthrough: 4}, "[4] Ternary test:bb5 fallthrough=bb4"},
		{&LabelTerminal{Id: 1, Block: 2, Fallthrough: 1}, "[1] Label block=bb2 fallthrough=bb1"},
		{&SequenceTerminal{Id: 8, Block: 4, Fallthrough: 3}, "[8] Sequence block=bb4 fallthrough=bb3"},
		{&MaybeThrowTerminal{Id: 4, Continuation: 7, Handler: &handler}, "[4] MaybeThrow continuation=bb7 handler=bb2"},
		{&MaybeThrowTerminal{Id: 4, Continuation: 7}, "[4] MaybeThrow continuation=bb7 handler=(none)"},
		{&TryTerminal{Id: 1, Block: 3, Handler: 2, Fallthrough: 1}, "[1] Try block=bb3 handler=bb2 fallthrough=bb1"},
		{&TryTerminal{Id: 5, Block: 4, Handler: 2, HandlerBinding: printTestPlace(6, "#t6"), Fallthrough: 1}, "[5] Try block=bb4 handler=bb2 handlerBinding=(<unknown> #t6$6) fallthrough=bb1"},
		{&ThrowTerminal{Id: 46, Value: printTestPlace(27, "")}, "[46] Throw <unknown> $27"},
		{&ReturnTerminal{Id: 22, ReturnVariant: ReturnVariantVoid, Value: printTestPlace(25, "")}, "[22] Return Void <unknown> $25"},
		{&UnreachableTerminal{Id: 3}, "[3] Unreachable"},
	}
	for _, c := range cases {
		if got := strings.Join(PrintTerminal(c.terminal), "\n"); got != c.want {
			t.Errorf("got  %q\nwant %q", got, c.want)
		}
	}
	sw := &SwitchTerminal{Id: 9, Test: printTestPlace(19, ""), Fallthrough: 1, Cases: []*Case{
		{Test: printTestPlace(17, ""), Block: 7},
		{Block: 4},
	}}
	want := []string{"[9] Switch (<unknown> $19)", "  Case <unknown> $17: bb7", "  Default: bb4", "  Fallthrough: bb1"}
	if got := PrintTerminal(sw); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPrintPlace_prints_types_ranges_scopes_and_reactivity(t *testing.T) {
	place := printTestPlace(42, "")
	place.Identifier.Type = &ObjectType{ShapeId: "BuiltInArray"}
	place.Identifier.MutableRange = &MutableRange{Start: 25, End: 28}
	place.Effect = EffectStore
	place.Identifier.Scope = &ReactiveScope{Id: 7, Range: &MutableRange{Start: 25, End: 28}}
	if got, want := PrintPlace(place), "store $42_@7[25:28]:TObject<BuiltInArray>"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	fn := printTestPlace(50, "")
	fn.Identifier.Type = &FunctionType{ShapeId: "BuiltInFunction", Return: &TypeVar{}}
	fn.Reactive = true
	if got, want := PrintPlace(fn), "<unknown> $50:TFunction<BuiltInFunction>(){reactive}"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	withReturn := printTestPlace(29, "")
	withReturn.Identifier.Type = &FunctionType{ShapeId: "BuiltInFunction", Return: &PrimitiveType{}}
	if got, want := PrintPlace(withReturn), "<unknown> $29:TFunction<BuiltInFunction>():  :TPrimitive"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	for _, c := range []struct {
		t    Type
		want string
	}{
		{&FunctionType{}, ":TFunction"},
		{&ObjectType{}, ":TObject"},
		{&PolyType{}, ":TPoly"},
		{&PhiType{}, ":TPhi"},
		{&PropType{}, ":TProperty"},
		{&ObjectMethodType{}, ":TObjectMethod"},
		{&TypeVar{Id: 3}, ""},
	} {
		if got := PrintType(c.t); got != c.want {
			t.Errorf("PrintType(%T) = %q, want %q", c.t, got, c.want)
		}
	}
}

func TestPrintReactiveScopeSummary_prints_the_scope_as_scope_terminals_do(t *testing.T) {
	scope := &ReactiveScope{
		Id:            0,
		Range:         &MutableRange{Start: 2, End: 25},
		Dependencies:  NewJSSet[*ReactiveScopeDependency](),
		Declarations:  NewJSMap[IdentifierId, *ReactiveScopeDeclaration](),
		Reassignments: NewJSSet[*Identifier](),
	}
	got := strings.Join(PrintTerminal(&ReactiveScopeTerminal{Id: 2, Scope: scope, Block: 7, Fallthrough: 8}), "\n")
	if want := "[2] Scope scope @0 [2:25] dependencies=[] declarations=[] reassignments=[] block=bb7 fallthrough=bb8"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

func TestPrintAliasingEffect_prints_effects_with_identifiers_only(t *testing.T) {
	into, from := printTestPlace(42, ""), printTestPlace(40, "")
	into.Effect = EffectStore
	cases := []struct {
		effect AliasingEffect
		want   string
	}{
		{&CreateEffect{Into: into, Value: ValueKindMutable}, "Create $42 = mutable"},
		{&MaybeAliasEffect{Into: into, From: from}, "MaybeAlias $42 <- $40"},
		{&ImmutableCaptureEffect{Into: into, From: from}, "ImmutableCapture $42 <- $40"},
		{&CreateFromEffect{Into: into, From: from}, "Create $42 = kindOf($40)"},
		{&MutateTransitiveConditionallyEffect{Value: from}, "MutateTransitiveConditionally $40"},
		{&MutateEffect{Value: from, Reason: &MutationReason{Kind: "AssignCurrentProperty"}}, "Mutate $40 (assign `.current`)"},
	}
	for _, c := range cases {
		if got := PrintAliasingEffect(c.effect); got != c.want {
			t.Errorf("got %q, want %q", got, c.want)
		}
	}
}
