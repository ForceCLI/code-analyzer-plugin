package reactcompiler

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// scopeTerminals returns, for each scope terminal of a dump (pruned or
// not), its line.
func scopeTerminals(dump string) []string {
	return regexp.MustCompile(`(?m)^ *\[\d+\] (?:<pruned> )?Scope scope @\d+ .*$`).FindAllString(dump, -1)
}

// scopeRange returns the range of scope @id in a dump of
// BuildReactiveScopeTerminalsHIR or a later pass.
func scopeRange(t *testing.T, dump string, id int) (int, int) {
	t.Helper()
	m := regexp.MustCompile(`Scope scope @` + strconv.Itoa(id) + ` \[(\d+):(\d+)\]`).FindStringSubmatch(dump)
	if m == nil {
		t.Fatalf("no scope @%d:\n%s", id, dump)
	}
	start, _ := strconv.Atoi(m[1])
	end, _ := strconv.Atoi(m[2])
	return start, end
}

func TestBuildReactiveScopeTerminalsHIR_puts_each_scope_in_a_block_that_breaks_to_its_fallthrough(t *testing.T) {
	d, reasons := compileFunctionDumps(t, "function Component(props) {\n  const x = [props.a];\n  return <div>{x}</div>;\n}\n")
	got := d["BuildReactiveScopeTerminalsHIR"]
	terminals := scopeTerminals(got)
	if len(terminals) != 2 {
		t.Fatalf("got %d scope terminals, want 2:\n%s", len(terminals), got)
	}
	for _, line := range terminals {
		m := regexp.MustCompile(`block=bb(\d+) fallthrough=bb(\d+)`).FindStringSubmatch(line)
		block := regexp.MustCompile(`(?s)\nbb` + m[1] + ` \(block\):\n(.*?)\nbb`).FindStringSubmatch(got + "\nbb")
		if block == nil || !regexp.MustCompile(`\] Goto bb`+m[2]+`\n?$`).MatchString(block[1]) {
			t.Errorf("the block of %q does not end with a break to its fallthrough:\n%s", line, got)
		}
	}
	if len(reasons) != 0 {
		t.Errorf("errors %q", reasons)
	}
}

func TestAlignReactiveScopesToBlockScopesHIR_extends_a_scope_that_ends_inside_an_if_to_the_end_of_the_if(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const x = [];\n  if (props.cond) {\n    x.push(props.a);\n  }\n  return <div>{x}</div>;\n}\n")
	got := d["BuildReactiveScopeTerminalsHIR"]
	start, end := scopeRange(t, got, 0)
	m := regexp.MustCompile(`\[(\d+)\] If \(`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("no if terminal:\n%s", got)
	}
	ifId, _ := strconv.Atoi(m[1])
	if ifId < start || ifId >= end {
		t.Errorf("the if [%d] is not in the scope of x [%d:%d]:\n%s", ifId, start, end, got)
	}
}

func TestPruneUnusedLabelsHIR_merges_a_label_whose_block_only_breaks_to_its_fallthrough(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  let x;\n  label: {\n    x = [];\n    break label;\n  }\n  return <div>{x}</div>;\n}\n")
	if before := d["AlignObjectMethodScopes"]; !strings.Contains(before, "] Label block=") {
		t.Fatalf("no label before the pass:\n%s", before)
	}
	if got := d["PruneUnusedLabelsHIR"]; strings.Contains(got, "] Label block=") || strings.Count(got, " (block):") != 1 {
		t.Errorf("the label was not merged into one block:\n%s", got)
	}
}

func TestFlattenReactiveLoopsHIR_prunes_a_scope_inside_a_loop(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const items = [];\n  for (const i of props.items) {\n    items.push(<div>{i}</div>);\n  }\n  return <div>{items}</div>;\n}\n")
	before, got := d["BuildReactiveScopeTerminalsHIR"], d["FlattenReactiveLoopsHIR"]
	if strings.Contains(before, "<pruned>") {
		t.Fatalf("a scope is pruned before the pass:\n%s", before)
	}
	pruned := regexp.MustCompile(`\[(\d+)\] <pruned> Scope`).FindAllStringSubmatch(got, -1)
	if len(pruned) != 1 {
		t.Fatalf("got %d pruned scopes, want 1:\n%s", len(pruned), got)
	}
	m := regexp.MustCompile(`\[(\d+)\] ForOf .* fallthrough=bb(\d+)`).FindStringSubmatch(got)
	forId, _ := strconv.Atoi(m[1])
	prunedId, _ := strconv.Atoi(pruned[0][1])
	if prunedId <= forId {
		t.Errorf("the pruned scope [%d] is not after the loop [%d]:\n%s", prunedId, forId, got)
	}
	if len(scopeTerminals(got)) != 3 {
		t.Errorf("got scope terminals %q, want the scopes before, inside and after the loop", scopeTerminals(got))
	}
}

func TestFlattenScopesWithHooksOrUseHIR_turns_a_scope_of_only_a_hook_call_into_a_label(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function useFoo(props) {\n  const o = {};\n  const v = useBar(o);\n  return v;\n}\n")
	got := d["FlattenScopesWithHooksOrUseHIR"]
	m := regexp.MustCompile(`\] Label block=bb(\d+) fallthrough=bb\d+\nbb\d+ \(block\):\n  predecessor blocks: bb\d+\n  \[\d+\] [^\n]* = Call read \$\d+:TFunction<DefaultNonmutatingHook>`).FindString(got)
	if m == "" {
		t.Errorf("the scope of the hook call is not a label:\n%s", got)
	}
}

func TestFlattenScopesWithHooksOrUseHIR_prunes_a_scope_that_contains_a_hook_call(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function useFoo(props) {\n  const o = [];\n  const v = useBar(props.a);\n  o.push(v);\n  return o;\n}\n")
	before, got := d["FlattenReactiveLoopsHIR"], d["FlattenScopesWithHooksOrUseHIR"]
	if strings.Contains(before, "<pruned>") {
		t.Fatalf("a scope is pruned before the pass:\n%s", before)
	}
	start, end := scopeRange(t, got, 0)
	m := regexp.MustCompile(`\[(\d+)\] [^\n]* = Call read \$\d+:TFunction<DefaultNonmutatingHook>`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("no hook call:\n%s", got)
	}
	callId, _ := strconv.Atoi(m[1])
	if callId < start || callId >= end || !regexp.MustCompile(`\] <pruned> Scope scope @0 `).MatchString(got) {
		t.Errorf("the scope of o [%d:%d] around the hook call [%d] is not pruned:\n%s", start, end, callId, got)
	}
}
