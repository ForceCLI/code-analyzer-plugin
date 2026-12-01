package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

// derivedComputationsInEffectsExpReasons match the reasons of the errors of
// ValidateNoDerivedComputationsInEffectsExp.
var derivedComputationsInEffectsExpReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("[ValidateNoDerivedComputationsInEffects] Fixpoint iteration failed to converge."),
	regexp.QuoteMeta("Unexpected unknown effect"),
	regexp.QuoteMeta("Unexpected self-reference: a value should not have itself as a source"),
	regexp.QuoteMeta("You might not need an effect. Derive values in render, not effects."),
}, "|") + `)$`)

var derivedComputationsInEffectsExpOptions = map[string]any{
	"environment": map[string]any{"validateNoDerivedComputationsInEffects_exp": true},
}

func derivedExpDescriptions(t *testing.T, code string, options any) []string {
	t.Helper()
	c := compileForTest(code, "/project/test.js", options)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	var got []string
	for _, fn := range c.functions {
		for _, e := range fn.events {
			if ce, ok := e.(*CompileErrorEvent); ok && ce.FnLoc == nil && ce.Detail.Category() == ErrorCategoryEffectDerivationsOfState {
				got = append(got, *ce.Detail.Description())
			}
		}
	}
	return got
}

func TestValidateNoDerivedComputationsInEffectsExp_reports_a_set_state_of_a_value_derived_from_props_with_its_data_flow_tree(t *testing.T) {
	got := derivedExpDescriptions(t, `function Component({first, last}) {
	const [fullName, setFullName] = useState('');
	useEffect(() => {
		const name = first + ' ' + last;
		setFullName(name);
	}, [first, last]);
	return <div>{fullName}</div>;
}`, derivedComputationsInEffectsExpOptions)
	want := "Using an effect triggers an additional render which can hurt performance and user experience, potentially briefly showing stale values to the user\n\n" +
		"This setState call is setting a derived value that depends on the following reactive sources:\n\n" +
		"Props: [first, last]\n\n" +
		"Data Flow Tree:\n" +
		"└── name\n" +
		"    ├── first (Prop)\n" +
		"    └── last (Prop)\n\n" +
		"See: https://react.dev/learn/you-might-not-need-an-effect#updating-state-based-on-props-or-state"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want [%q]", got, want)
	}
}

func TestValidateNoDerivedComputationsInEffectsExp_runs_only_with_its_option(t *testing.T) {
	got := derivedExpDescriptions(t, `function Component({value}) {
	const [state, setState] = useState(null);
	useEffect(() => {
		setState(value);
	}, [value]);
	return <div>{state}</div>;
}`, nil)
	for _, d := range got {
		if strings.Contains(d, "Data Flow Tree") {
			t.Fatalf("got %q without the option", got)
		}
	}
}

func TestDerivedExpRenderTree_draws_the_last_child_with_a_corner_and_records_the_sources(t *testing.T) {
	props, state := NewJSSet[string](), NewJSSet[string]()
	tree := &derivedExpTreeNode{name: "x", children: []*derivedExpTreeNode{
		{name: "a", typeOfValue: derivedExpFromProps, isSource: true},
		{name: "b", typeOfValue: derivedExpFromPropsAndState, isSource: true},
	}}
	got := derivedExpRenderTree(tree, "", true, props, state)
	want := "└── x\n    ├── a (Prop)\n    └── b (Prop and State)"
	if got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	if strings.Join(props.Values(), ",") != "a,b" || strings.Join(state.Values(), ",") != "b" {
		t.Errorf("props %v, state %v", props.Values(), state.Values())
	}
}
