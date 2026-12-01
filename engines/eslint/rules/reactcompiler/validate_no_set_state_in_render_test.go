package reactcompiler

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// setStateReasons match the reasons of the errors that
// ValidateNoSetStateInRender, ValidateNoSetStateInEffects and
// ValidateNoDerivedComputationsInEffects raise.
var setStateReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("Unexpected nested StartMemoize instructions"),
	regexp.QuoteMeta("Expected FinishMemoize to align with previous StartMemoize instruction"),
	regexp.QuoteMeta("Calling setState from useMemo may trigger an infinite loop"),
	regexp.QuoteMeta("Cannot call setState during render"),
	regexp.QuoteMeta("Calling setState synchronously within an effect can trigger cascading renders"),
	regexp.QuoteMeta("Unexpected unknown effect"),
	regexp.QuoteMeta("Dependency is checked as a place above"),
	regexp.QuoteMeta("Values derived from props and state should be calculated during render, not in an effect. (https://react.dev/learn/you-might-not-need-an-effect#updating-state-based-on-props-or-state)"),
}, "|") + `)$`)

func TestValidateNoSetStateInRender_reports_an_unconditional_call_and_a_call_through_a_local_function(t *testing.T) {
	_, reasons := compileFunctionDumps(t, `function Component() {
  const [state, setState] = useState(false);
  const setTrue = () => setState(true);
  setTrue();
  setState(false);
  return <div>{state}</div>;
}
`)
	want := []string{"Cannot call setState during render", "Cannot call setState during render"}
	if !slices.Equal(reasons, want) {
		t.Errorf("reasons %q, want %q", reasons, want)
	}
}

func TestValidateNoSetStateInRender_allows_a_conditional_call(t *testing.T) {
	_, reasons := compileFunctionDumps(t, `function Component(props) {
  const [state, setState] = useState(false);
  if (props.cond) {
    setState(true);
  }
  return <div>{state}</div>;
}
`)
	if slices.Contains(reasons, "Cannot call setState during render") {
		t.Errorf("reasons %q report a conditional call", reasons)
	}
}

func TestValidateNoSetStateInRender_reports_a_call_within_use_memo_even_when_conditional(t *testing.T) {
	_, reasons := compileFunctionDumps(t, `function Component(props) {
  const [state, setState] = useState(false);
  const value = useMemo(() => {
    if (props.cond) {
      setState(true);
    }
    return props.value;
  }, [props.cond, props.value]);
  return <div>{value}{state}</div>;
}
`)
	if !slices.Contains(reasons, "Calling setState from useMemo may trigger an infinite loop") {
		t.Errorf("reasons %q lack the call within useMemo", reasons)
	}
}

func TestValidateNoSetStateInEffects_reports_a_synchronous_call_but_not_one_in_a_scheduled_callback(t *testing.T) {
	_, reasons := compileFunctionDumps(t, `function Component(props) {
  const [state, setState] = useState(0);
  useEffect(() => {
    setState(props.value);
  }, [props.value]);
  useEffect(() => {
    const id = setTimeout(() => setState(1), 10);
    return () => clearTimeout(id);
  }, []);
  return <div>{state}</div>;
}
`)
	want := []string{"Calling setState synchronously within an effect can trigger cascading renders"}
	if !slices.Equal(reasons, want) {
		t.Errorf("reasons %q, want %q", reasons, want)
	}
}

func TestValidateNoSetStateInEffects_allows_setting_a_value_read_from_a_ref(t *testing.T) {
	_, reasons := compileFunctionDumps(t, `function Component() {
  const ref = useRef(null);
  const [width, setWidth] = useState(0);
  useLayoutEffect(() => {
    setWidth(ref.current.offsetWidth);
  }, []);
  return <div ref={ref}>{width}</div>;
}
`)
	if len(reasons) != 0 {
		t.Errorf("reasons %q, want none", reasons)
	}
}

func TestValidateNoDerivedComputationsInEffects_reports_state_computed_from_the_effect_dependencies(t *testing.T) {
	_, reasons := compileFunctionDumps(t, `function Component({firstName, lastName}) {
  const [fullName, setFullName] = useState('');
  useEffect(() => {
    setFullName(firstName + ' ' + lastName);
  }, [firstName, lastName]);
  return <div>{fullName}</div>;
}
`)
	if !slices.Contains(reasons, "Values derived from props and state should be calculated during render, not in an effect. (https://react.dev/learn/you-might-not-need-an-effect#updating-state-based-on-props-or-state)") {
		t.Errorf("reasons %q lack the derived computation", reasons)
	}
}

func TestValidateNoDerivedComputationsInEffects_ignores_an_effect_that_captures_other_values(t *testing.T) {
	_, reasons := compileFunctionDumps(t, `function Component({firstName, lastName, log}) {
  const [fullName, setFullName] = useState('');
  useEffect(() => {
    log(firstName);
    setFullName(firstName + ' ' + lastName);
  }, [firstName, lastName]);
  return <div>{fullName}</div>;
}
`)
	for _, r := range reasons {
		if strings.HasPrefix(r, "Values derived from props") {
			t.Errorf("reasons %q report an effect that calls a function of props", reasons)
		}
	}
}
