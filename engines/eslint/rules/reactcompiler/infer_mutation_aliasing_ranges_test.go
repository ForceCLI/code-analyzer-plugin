package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

var phiRange = regexp.MustCompile(`store x\$\d+(\[\d+:\d+\])?:TPhi`)

// The edge from a loop's back-edge operand to its phi is added after the
// operand's later edges; upstream's break skips it when the variable is
// read after the mutation (testdata/differences.json, bug edgeOrder).
func TestInferMutationAliasingRanges_extends_a_loop_phi_to_a_mutation_of_its_operand_whatever_follows_it(t *testing.T) {
	const loop = "function Component(props) {\n  let x = [];\n  for (const item of props.items) {\n    const y = [];\n    x = y;\n    y.push(item);\n%s  }\n  return <div>{x}</div>;\n}\n"
	ranges := map[string]string{}
	for name, extra := range map[string]string{"without a read": "", "with a read": "    const z = [x];\n    use(z);\n"} {
		d, _ := compileFunctionDumps(t, strings.Replace(loop, "%s", extra, 1))
		m := phiRange.FindStringSubmatch(d["InferMutationAliasingRanges"])
		if m == nil || m[1] == "" {
			t.Fatalf("%s: the phi has no mutable range:\n%s", name, d["InferMutationAliasingRanges"])
		}
		ranges[name] = m[1]
	}
	for name, r := range ranges {
		if r != "[5:19]" {
			t.Errorf("range %s %s, want [5:19]", name, r)
		}
	}
}

func TestInferMutationAliasingRanges_gives_an_inner_function_the_mutations_of_its_context(t *testing.T) {
	d, _ := compileFunctionDumps(t, "function Component(props) {\n  const items = [];\n  const add = () => {\n    items.push(props.a);\n  };\n  add();\n  return <List items={items} />;\n}\n")
	if !regexp.MustCompile(`@aliasingEffects=\[Mutate items\$\d+, `).MatchString(d["AnalyseFunctions"]) {
		t.Errorf("the function's effects lack the mutation of items:\n%s", d["AnalyseFunctions"])
	}
	if !regexp.MustCompile(`@context\[capture items\$\d+`).MatchString(d["AnalyseFunctions"]) {
		t.Errorf("items is not captured:\n%s", d["AnalyseFunctions"])
	}
}
