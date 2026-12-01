package reactcompiler

import "testing"

func TestCreateControlDominators_reports_the_branches_of_an_if_on_a_control_variable_and_not_the_join(t *testing.T) {
	fn := passTestDiamond(t)
	entry, _ := fn.Body.Blocks.Get(0)
	test := entry.Terminal.(*IfTerminal).Test
	controlled := CreateControlDominators(fn, func(place *Place) bool { return place == test })
	for _, c := range []struct {
		block BlockId
		want  bool
	}{{0, false}, {1, true}, {2, true}, {3, false}} {
		if got := controlled(c.block); got != c.want {
			t.Errorf("bb%d controlled = %v, want %v", c.block, got, c.want)
		}
	}
	other := CreateControlDominators(fn, func(*Place) bool { return false })
	if other(1) {
		t.Errorf("bb1 is controlled although no value is a control variable")
	}
}

func TestCreateControlDominators_reports_a_block_reached_from_a_switch_whose_case_test_is_a_control_variable(t *testing.T) {
	caseTest := passTestPlace()
	fn := passTestFunction(t,
		passTestBlock(0, &SwitchTerminal{Test: passTestPlace(), Cases: []*Case{{Test: caseTest, Block: 1}, {Test: nil, Block: 2}}, Fallthrough: 3, Loc: GeneratedSource}),
		passTestBlock(1, &GotoTerminal{Block: 3, Variant: GotoVariantBreak, Loc: GeneratedSource}),
		passTestBlock(2, &GotoTerminal{Block: 3, Variant: GotoVariantBreak, Loc: GeneratedSource}),
		passTestBlock(3, &ReturnTerminal{ReturnVariant: ReturnVariantVoid, Value: passTestPlace(), Loc: GeneratedSource}),
	)
	controlled := CreateControlDominators(fn, func(place *Place) bool { return place == caseTest })
	if !controlled(1) || !controlled(2) {
		t.Errorf("the case blocks are not controlled by the case test")
	}
	if controlled(3) {
		t.Errorf("the fallthrough is controlled by the case test")
	}
}
