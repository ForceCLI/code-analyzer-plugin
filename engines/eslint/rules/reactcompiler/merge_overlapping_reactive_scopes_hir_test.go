package reactcompiler

import (
	"regexp"
	"testing"
)

func TestMergeOverlappingReactiveScopesHIR_merges_scopes_whose_ranges_overlap_without_nesting(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const x = [];\n  const y = [];\n  x.push(props.a);\n  y.push(props.b);\n  return <div>{x}{y}</div>;\n}\n")
	scopesOf := func(dump string) map[string]bool {
		scopes := map[string]bool{}
		for _, m := range regexp.MustCompile(`\b[xy]\$\d+(_@\d+)`).FindAllStringSubmatch(dump, -1) {
			scopes[m[1]] = true
		}
		return scopes
	}
	if before := d["AlignReactiveScopesToBlockScopesHIR"]; len(scopesOf(before)) != 2 {
		t.Fatalf("x and y are in scopes %v before the pass, want two:\n%s", scopesOf(before), before)
	}
	if got := d["MergeOverlappingReactiveScopesHIR"]; len(scopesOf(got)) != 1 {
		t.Errorf("x and y are in scopes %v, want one:\n%s", scopesOf(got), got)
	}
}
