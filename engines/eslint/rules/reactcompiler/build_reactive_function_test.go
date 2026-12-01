package reactcompiler

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestBuildReactiveFunction_turns_scope_terminals_into_scope_blocks_and_labels_an_if_with_its_fallthrough(t *testing.T) {
	d, reasons := compileFunctionDumps(t, "function Component(props) {\n  let x = 0;\n  if (props.cond) {\n    x = props.a;\n  }\n  const y = [x];\n  return <div>{y}</div>;\n}\n")
	got := d["BuildReactiveFunction"]
	if !regexp.MustCompile(`(?m)^  bb\d+: \[\d+\] if \(`).MatchString(got) {
		t.Errorf("the if is not labeled with its fallthrough:\n%s", got)
	}
	if !regexp.MustCompile(`(?m)^  scope @\d+ \[\d+:\d+\] dependencies=\[`).MatchString(got) {
		t.Errorf("no scope block:\n%s", got)
	}
	if strings.Contains(got, "Goto") || strings.Contains(got, "(block):") {
		t.Errorf("the reactive function still has HIR blocks:\n%s", got)
	}
	if len(reasons) != 0 {
		t.Errorf("errors %q", reasons)
	}
}

func TestBuildReactiveFunction_turns_logical_ternary_and_optional_value_blocks_into_compound_values(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const a = props.a && props.b;\n  const b = props.c ? props.d : props.e;\n  const c = props.f?.g;\n  return <div>{a}{b}{c}</div>;\n}\n")
	got := d["BuildReactiveFunction"]
	for _, want := range []string{"Logical", "&& ", "Ternary", "OptionalExpression optional=true", "Sequence"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestBuildReactiveFunction_emits_an_unlabeled_break_and_an_implicit_continue_in_a_loop(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  let n = 0;\n  for (const item of props.items) {\n    if (item.skip) {\n      continue;\n    }\n    if (item.stop) {\n      break;\n    }\n    n++;\n  }\n  return <div>{n}</div>;\n}\n")
	got := d["BuildReactiveFunction"]
	for _, want := range []string{"] for-of (", "] break bb", "(unlabeled)", "] continue bb", "(implicit)"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q in:\n%s", want, got)
		}
	}
}

func TestBuildReactiveFunction_throws_an_invariant_for_an_empty_value_block_that_ends_in_a_goto(t *testing.T) {
	code := "function Component(props) {\n  let i = 0;\n  for (let x = 0; useHook(x) < 10; useHook(i), x++) {\n    i += useHook(x);\n  }\n  return i;\n}\n"
	d, reasons := compileFunctionDumps(t, code)
	if _, ok := d["BuildReactiveFunction"]; ok {
		t.Errorf("BuildReactiveFunction logged a dump")
	}
	if !slices.Equal(reasons, []string{"Unexpected empty block with `goto` terminal"}) {
		t.Errorf("reasons %q, want only the invariant, which replaces the errors of ValidateHooksUsage", reasons)
	}
}

func TestAssertWellFormedBreakTargets_rejects_a_break_to_a_label_not_seen_before(t *testing.T) {
	loc := GeneratedSource
	fn := &ReactiveFunction{Body: NewReactiveBlock(
		&ReactiveTerminalStatement{Terminal: &ReactiveBreakTerminal{Target: 3, Id: 1, TargetKind: TargetKindLabeled, Loc: loc}},
	)}
	err := recoverCompilerErrorForTest(func() { AssertWellFormedBreakTargets(fn) })
	if err == nil || err.Details[0].Reason() != "Unexpected break to invalid label" {
		t.Fatalf("got %v, want the invariant", err)
	}
	labeled := &ReactiveFunction{Body: NewReactiveBlock(
		&ReactiveTerminalStatement{Terminal: &ReactiveLabelTerminal{Block: NewReactiveBlock(), Id: 1, Loc: loc}, Label: &ReactiveLabel{Id: 3}},
		&ReactiveTerminalStatement{Terminal: &ReactiveBreakTerminal{Target: 3, Id: 2, TargetKind: TargetKindLabeled, Loc: loc}},
	)}
	if err := recoverCompilerErrorForTest(func() { AssertWellFormedBreakTargets(labeled) }); err != nil {
		t.Errorf("a break to a label seen before: %v", err)
	}
}

func TestAssertScopeInstructionsWithinScopes_rejects_a_place_of_a_scope_after_its_block(t *testing.T) {
	scope := &ReactiveScope{Id: 4, Range: &MutableRange{Start: 1, End: 5}}
	identifier := &Identifier{Id: 7, Scope: scope, MutableRange: &MutableRange{Start: 1, End: 5}}
	place := &Place{Identifier: identifier, Effect: EffectRead, Loc: GeneratedSource}
	instr := func(id InstructionId) ReactiveStatement {
		return &ReactiveInstructionStatement{Instruction: &ReactiveInstruction{Id: id, Value: &LoadLocal{Place: place, Loc: GeneratedSource}, Loc: GeneratedSource}}
	}
	inside := &ReactiveFunction{Body: NewReactiveBlock(&ReactiveScopeBlock{Scope: scope, Instructions: NewReactiveBlock(instr(2))})}
	if err := recoverCompilerErrorForTest(func() { AssertScopeInstructionsWithinScopes(inside) }); err != nil {
		t.Errorf("a place inside its scope's block: %v", err)
	}
	after := &ReactiveFunction{Body: NewReactiveBlock(&ReactiveScopeBlock{Scope: scope, Instructions: NewReactiveBlock(instr(2))}, instr(3))}
	err := recoverCompilerErrorForTest(func() { AssertScopeInstructionsWithinScopes(after) })
	if err == nil || err.Details[0].Reason() != "Encountered an instruction that should be part of a scope, but where that scope has already completed" {
		t.Fatalf("got %v, want the invariant", err)
	}
	pruned := &ReactiveFunction{Body: NewReactiveBlock(&PrunedReactiveScopeBlock{Scope: scope, Instructions: NewReactiveBlock(instr(2))}, instr(3))}
	if err := recoverCompilerErrorForTest(func() { AssertScopeInstructionsWithinScopes(pruned) }); err != nil {
		t.Errorf("a place of a scope that has no scope block: %v", err)
	}
}

// recoverCompilerErrorForTest runs fn and returns the CompilerError it
// panics with, or nil.
func recoverCompilerErrorForTest(fn func()) (err *CompilerError) {
	defer func() {
		if r := recover(); r != nil {
			ce, ok := r.(*CompilerError)
			if !ok {
				panic(r)
			}
			err = ce
		}
	}()
	fn()
	return nil
}

// removeLoadsTransform removes LoadLocal instructions and replaces each
// Primitive instruction with two copies of itself.
type removeLoadsTransform struct {
	ReactiveTransformBase[*[]InstructionId]
}

func (v *removeLoadsTransform) TransformInstruction(instr *ReactiveInstruction, visited *[]InstructionId) Transformed {
	*visited = append(*visited, instr.Id)
	switch instr.Value.(type) {
	case *LoadLocal:
		return Transformed{Kind: TransformRemove}
	case *Primitive:
		stmt := &ReactiveInstructionStatement{Instruction: instr}
		return Transformed{Kind: TransformReplaceMany, Values: []ReactiveStatement{stmt, stmt}}
	}
	return Transformed{Kind: TransformKeep}
}

func TestReactiveTransform_rewrites_a_block_in_place_for_every_holder_of_the_block(t *testing.T) {
	place := &Place{Identifier: &Identifier{Id: 1, MutableRange: &MutableRange{}}, Effect: EffectRead, Loc: GeneratedSource}
	stmt := func(id InstructionId, value InstructionValue) ReactiveStatement {
		return &ReactiveInstructionStatement{Instruction: &ReactiveInstruction{Id: id, Value: value, Loc: GeneratedSource}}
	}
	inner := NewReactiveBlock(stmt(2, &LoadLocal{Place: place, Loc: GeneratedSource}), stmt(3, &Primitive{Value: 1.0, Loc: GeneratedSource}))
	label := &ReactiveLabelTerminal{Block: inner, Id: 4, Loc: GeneratedSource}
	fn := &ReactiveFunction{Body: NewReactiveBlock(stmt(1, &LoadLocal{Place: place, Loc: GeneratedSource}), &ReactiveTerminalStatement{Terminal: label})}
	v := &removeLoadsTransform{}
	v.SetSelf(v)
	var visited []InstructionId
	VisitReactiveFunction[*[]InstructionId](fn, v, &visited)
	if !slices.Equal(visited, []InstructionId{1, 2, 3}) {
		t.Errorf("visited %v", visited)
	}
	if len(*fn.Body) != 1 {
		t.Errorf("the body has %d statements, want the label only", len(*fn.Body))
	}
	if label.Block != inner || len(*inner) != 2 {
		t.Errorf("the label's block was not rewritten in place: %d statements", len(*inner))
	}
}

func TestWriter_indents_by_two_spaces_and_drops_trailing_spaces_and_empty_lines(t *testing.T) {
	w := NewWriter(0)
	w.WriteLine("a ")
	w.Indented(func() {
		w.Write("b")
		w.Write(" c ")
		w.Newline()
		w.Newline()
		w.WriteLine("  ")
	})
	w.Write("d")
	if got, want := w.Complete(), "a\n  b c\nd"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
