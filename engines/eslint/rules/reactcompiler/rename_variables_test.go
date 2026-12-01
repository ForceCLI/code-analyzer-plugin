package reactcompiler

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

const renameVariablesShadowingCode = `function Component(props) {
  const x = 1;
  let y;
  {
    const x = props.a;
    y = [x];
  }
  const {a, ...rest} = props;
  return <div>{y}{x}{rest}</div>;
}
`

const renameVariablesLabelsCode = `function Component(props) {
  let x = null;
  outer: for (const a of props.items) {
    for (const b of a) {
      if (b) { x = b; break outer; }
    }
  }
  return <div>{t0}{x}</div>;
}
`

func TestPruneUnusedLValues_removes_the_lvalue_of_a_temporary_that_nothing_reads(t *testing.T) {
	d, _ := compileFunctionDumps(t, renameVariablesShadowingCode)
	before := regexp.MustCompile(`\[4\] mutate\? \$\d+\{reactive\} = StoreLocal Const`)
	if !before.MatchString(d["PropagateEarlyReturns"]) {
		t.Fatalf("the StoreLocal [4] has no lvalue before the pass:\n%s", d["PropagateEarlyReturns"])
	}
	if !strings.Contains(d["PruneUnusedLValues"], "[4] StoreLocal Const") {
		t.Errorf("the lvalue of [4] is kept:\n%s", d["PruneUnusedLValues"])
	}
}

func TestPromoteUsedTemporaries_names_the_declaration_of_a_scope_after_its_declaration_id(t *testing.T) {
	d, _ := compileFunctionDumps(t, renameVariablesShadowingCode)
	if !regexp.MustCompile(`declarations=\[#t\d+\$\d+_@0\]`).MatchString(d["PromoteUsedTemporaries"]) {
		t.Errorf("the declaration of scope @0 is not promoted:\n%s", d["PromoteUsedTemporaries"])
	}
}

func TestExtractScopeDeclarationsFromDestructuring_destructures_a_scope_declaration_into_a_temporary_and_reassigns_it(t *testing.T) {
	d, _ := compileFunctionDumps(t, renameVariablesShadowingCode)
	got := d["ExtractScopeDeclarationsFromDestructuring"]
	m := regexp.MustCompile(`\[(\d+)\] Destructure Const \{ a: mutate\? a\$\d+\{reactive\}, \.\.\.mutate\? (#t\d+\$\d+)\{reactive\} \}`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("rest is not destructured into a temporary:\n%s", got)
	}
	if !strings.Contains(got, "["+m[1]+"] StoreLocal Reassign mutate? rest$") || !strings.Contains(got, "= mutate? "+m[2]+"{reactive}\n") {
		t.Errorf("no reassignment of rest from %s:\n%s", m[2], got)
	}
}

func TestRenameVariables_gives_promoted_temporaries_the_first_free_name_in_their_block_scope(t *testing.T) {
	d, _ := compileFunctionDumps(t, renameVariablesShadowingCode)
	got := d["RenameVariables"]
	for _, want := range []string{"declarations=[t0$", "...mutate? t1$", "declarations=[t1$"} {
		if !strings.Contains(got, want) {
			t.Errorf("no %q:\n%s", want, got)
		}
	}
}

func TestRenameVariables_skips_the_names_of_referenced_globals(t *testing.T) {
	d, _ := compileFunctionDumps(t, renameVariablesLabelsCode)
	got := d["RenameVariables"]
	if !strings.Contains(got, "declarations=[t1$") || strings.Contains(got, "declarations=[t0$") {
		t.Errorf("the declaration is not named t1 after the global t0:\n%s", got)
	}
}

func TestStabilizeBlockIds_numbers_the_referenced_labels_from_zero_in_order(t *testing.T) {
	d, _ := compileFunctionDumps(t, renameVariablesLabelsCode)
	got := d["StabilizeBlockIds"]
	var labels []string
	for _, m := range regexp.MustCompile(`(?m)^ *bb(\d+): `).FindAllStringSubmatch(got, -1) {
		labels = append(labels, m[1])
	}
	if !slices.Equal(labels, []string{"0", "1", "2"}) {
		t.Errorf("labels %v, want [0 1 2]:\n%s", labels, got)
	}
	if !strings.Contains(got, "break bb0 (labeled)") {
		t.Errorf("the labeled break does not target bb0:\n%s", got)
	}
}

func TestPruneHoistedContexts_reports_a_call_of_a_function_declaration_before_its_definition(t *testing.T) {
	d, reasons := compileFunctionDumps(t, `function Foo({value}) {
  const result = bar();
  function bar() {
    return {value};
  }
  return <Stringify result={result} fn={bar} />;
}
`)
	if !slices.Contains(reasons, "[PruneHoistedContexts] Rewrite hoisted function references") {
		t.Errorf("reasons %q", reasons)
	}
	if _, ok := d["PruneHoistedContexts"]; ok {
		t.Errorf("the pass logged a dump after throwing")
	}
}

func TestPruneHoistedContexts_removes_hoisted_declarations_and_turns_scope_declared_context_stores_into_reassignments(t *testing.T) {
	d, reasons := compileFunctionDumps(t, `function Component(props) {
  const f = () => x;
  let x = props.a;
  return <div onClick={f}>{x}</div>;
}
`)
	if len(reasons) != 0 {
		t.Fatalf("reasons %q", reasons)
	}
	before, got := d["RenameVariables"], d["PruneHoistedContexts"]
	if !strings.Contains(before, "DeclareContext HoistedLet") {
		t.Fatalf("no hoisted declaration before the pass:\n%s", before)
	}
	if strings.Contains(got, "DeclareContext Hoisted") {
		t.Errorf("the hoisted declaration is kept:\n%s", got)
	}
	if !strings.Contains(got, "StoreContext Reassign") {
		t.Errorf("the store of x is not a reassignment:\n%s", got)
	}
}
