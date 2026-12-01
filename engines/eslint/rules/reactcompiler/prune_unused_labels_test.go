package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

var pruneUnusedLabelsLabelBlock = regexp.MustCompile(`(?m)^ *bb\d+: \{$`)

func TestPruneUnusedLabels_flattens_the_label_of_a_hook_call_that_no_break_targets(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function useFoo(props) {\n  const r = useRef(0);\n  return r;\n}\n")
	if before := d["BuildReactiveFunction"]; !pruneUnusedLabelsLabelBlock.MatchString(before) {
		t.Fatalf("no label block before the pass:\n%s", before)
	}
	got := d["PruneUnusedLabels"]
	if pruneUnusedLabelsLabelBlock.MatchString(got) || !strings.Contains(got, "= Call read") {
		t.Errorf("the label block was not replaced by its statements:\n%s", got)
	}
}

func TestPruneUnusedLabels_keeps_a_label_that_a_labeled_break_targets(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  label: {\n    if (props.a) {\n      break label;\n    }\n    props.f();\n  }\n  return <div />;\n}\n")
	got := d["PruneUnusedLabels"]
	m := regexp.MustCompile(`break bb(\d+) \(labeled\)`).FindStringSubmatch(got)
	if m == nil || !strings.Contains(got, "bb"+m[1]+": {") {
		t.Errorf("the label targeted by the break was removed:\n%s", got)
	}
}
