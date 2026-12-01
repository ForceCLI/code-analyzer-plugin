package reactcompiler

import (
	"reflect"
	"testing"
)

// passTestDiamond is bb0: if then bb1 else bb2, both going to bb3, which
// returns.
func passTestDiamond(t *testing.T) *HIRFunction {
	return passTestFunction(t,
		passTestBlock(0, &IfTerminal{Test: passTestPlace(), Consequent: 1, Alternate: 2, Fallthrough: 3, Loc: GeneratedSource}),
		passTestBlock(1, &GotoTerminal{Block: 3, Variant: GotoVariantBreak, Loc: GeneratedSource}),
		passTestBlock(2, &GotoTerminal{Block: 3, Variant: GotoVariantBreak, Loc: GeneratedSource}),
		passTestBlock(3, &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}),
	)
}

func TestComputeDominatorTree_gives_the_branch_as_dominator_of_a_diamond(t *testing.T) {
	d := ComputeDominatorTree(passTestDiamond(t))
	if _, ok := d.Get(0); ok {
		t.Fatalf("the entry has a dominator")
	}
	for _, id := range []BlockId{1, 2, 3} {
		if dom, ok := d.Get(id); !ok || dom != 0 {
			t.Fatalf("dominator of bb%d = %v %v, want bb0", id, dom, ok)
		}
	}
}

func TestComputePostDominatorTree_gives_the_join_as_post_dominator_of_a_diamond(t *testing.T) {
	fn := passTestDiamond(t)
	d := ComputePostDominatorTree(fn, false)
	if d.Exit() != 4 {
		t.Fatalf("exit = bb%d, want the next block id bb4", d.Exit())
	}
	for _, id := range []BlockId{0, 1, 2} {
		if dom, ok := d.Get(id); !ok || dom != 3 {
			t.Fatalf("post-dominator of bb%d = %v %v, want bb3", id, dom, ok)
		}
	}
	if dom, ok := d.Get(3); !ok || dom != 4 {
		t.Fatalf("post-dominator of bb3 = %v %v, want the exit", dom, ok)
	}
}

func TestComputeUnconditionalBlocks_follows_post_dominators_from_the_entry(t *testing.T) {
	got := ComputeUnconditionalBlocks(passTestDiamond(t)).Values()
	if !reflect.DeepEqual(got, []BlockId{0, 3}) {
		t.Fatalf("unconditional blocks = %v, want [0 3]", got)
	}
}

func TestRecursivelyTraverseItems_visits_nested_ranges_in_pre_order(t *testing.T) {
	items := []MutableRange{{Start: 5, End: 8}, {Start: 1, End: 10}, {Start: 2, End: 4}}
	var log []string
	RecursivelyTraverseItems(items, func(r MutableRange) MutableRange { return r }, "",
		func(r MutableRange, _ string) { log = append(log, "enter "+itoa(int(r.Start))) },
		func(r MutableRange, _ string) { log = append(log, "exit "+itoa(int(r.Start))) })
	want := []string{"enter 1", "enter 2", "exit 2", "enter 5", "exit 5", "exit 1"}
	if !reflect.DeepEqual(log, want) {
		t.Fatalf("log = %v, want %v", log, want)
	}
}

func TestRecursivelyTraverseItems_rejects_overlapping_ranges(t *testing.T) {
	items := []MutableRange{{Start: 1, End: 5}, {Start: 3, End: 8}}
	err := RecoverCompilerError(func() {
		RecursivelyTraverseItems(items, func(r MutableRange) MutableRange { return r }, 0,
			func(MutableRange, int) {}, func(MutableRange, int) {})
	})
	if err == nil || err.Details[0].Reason() != "Invalid nesting in program blocks or scopes" ||
		*err.Details[0].Description() != "Items overlap but are not nested: 1:5(3:8)" {
		t.Fatalf("error = %v", err)
	}
}

func TestEachInstructionValueOperand_reads_fields_when_it_reaches_them(t *testing.T) {
	receiver, property, arg, replaced := passTestPlace(), passTestPlace(), passTestPlace(), passTestPlace()
	call := &MethodCall{Receiver: receiver, Property: property, Args: []Argument{&SpreadPattern{Place: arg}}, Loc: GeneratedSource}
	var got []*Place
	for p := range EachInstructionValueOperand(call) {
		got = append(got, p)
		if p == receiver {
			call.Property = replaced
		}
	}
	if !reflect.DeepEqual(got, []*Place{receiver, replaced, arg}) {
		t.Fatalf("operands = %v", got)
	}
}

func TestMapInstructionValueOperands_maps_operands_in_upstream_order(t *testing.T) {
	key, value, spread := passTestPlace(), passTestPlace(), passTestPlace()
	obj := &ObjectExpression{Properties: []ObjectPropertyOrSpread{
		&ObjectProperty{Key: ObjectPropertyKey{Kind: "computed", Computed: key}, Type: "property", Place: value},
		&SpreadPattern{Place: spread},
	}, Loc: GeneratedSource}
	var order []*Place
	MapInstructionValueOperands(obj, func(p *Place) *Place {
		order = append(order, p)
		return CopyPlace(p)
	})
	if !reflect.DeepEqual(order, []*Place{key, value, spread}) {
		t.Fatalf("order = %v", order)
	}
	if obj.Properties[0].(*ObjectProperty).Place == value {
		t.Fatalf("place was not replaced")
	}
}

func TestRetainWhere_keeps_the_matching_elements_in_order(t *testing.T) {
	a := []int{1, 2, 3, 4, 5}
	RetainWhere(&a, func(item, _ int) bool { return item%2 == 1 })
	if !reflect.DeepEqual(a, []int{1, 3, 5}) {
		t.Fatalf("a = %v", a)
	}
}

func TestSetIntersect_keeps_the_order_of_the_first_set(t *testing.T) {
	got := SetIntersect([]*JSSet[int]{NewJSSet(3, 1, 2), NewJSSet(1, 2, 3, 4), NewJSSet(2, 3)}).Values()
	if !reflect.DeepEqual(got, []int{3, 2}) {
		t.Fatalf("intersection = %v", got)
	}
}
