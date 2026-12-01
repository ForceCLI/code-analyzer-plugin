package reactcompiler

import (
	"regexp"
	"slices"
	"strings"
	"testing"
)

// localsAndFreezingReasons match the reasons of the errors that
// ValidateLocalsNotReassignedAfterRender and
// ValidateNoFreezingKnownMutableFunctions raise.
var localsAndFreezingReasons = regexp.MustCompile(`^(?:` + strings.Join([]string{
	regexp.QuoteMeta("Cannot reassign variable after render completes"),
	regexp.QuoteMeta("Cannot reassign variable in async function"),
	regexp.QuoteMeta("Expected effects to be inferred prior to ValidateLocalsNotReassignedAfterRender"),
	regexp.QuoteMeta("Cannot modify local variables after render completes"),
}, "|") + `)$`)

// compileFunctionReasons compiles code with the pipeline and returns the
// CompileError reasons of the first compiled function.
func compileFunctionReasons(t *testing.T, code string) []string {
	t.Helper()
	_, reasons := compileFunctionDumps(t, code)
	return reasons
}

func TestValidateLocalsNotReassignedAfterRender_reports_a_local_reassigned_by_a_function_passed_to_jsx(t *testing.T) {
	reasons := compileFunctionReasons(t, `function Component() {
	let local = 0;
	const onClick = () => {
		local = 1;
	};
	return <button onClick={onClick} />;
}`)
	if !slices.Contains(reasons, "Cannot reassign variable after render completes") {
		t.Errorf("reasons %q", reasons)
	}
}

func TestValidateLocalsNotReassignedAfterRender_reports_a_reassignment_in_an_async_function(t *testing.T) {
	reasons := compileFunctionReasons(t, `function Component() {
	let value = null;
	const load = async () => {
		value = await fetchValue();
	};
	useEffect(() => {
		load();
	}, []);
	return <div>{String(value)}</div>;
}`)
	if !slices.Contains(reasons, "Cannot reassign variable in async function") {
		t.Errorf("reasons %q", reasons)
	}
}

func TestValidateLocalsNotReassignedAfterRender_allows_a_reassignment_by_a_function_called_during_render(t *testing.T) {
	reasons := compileFunctionReasons(t, `function Component(props) {
	let local = 0;
	const set = () => {
		local = props.value;
	};
	set();
	return <div>{local}</div>;
}`)
	if slices.Contains(reasons, "Cannot reassign variable after render completes") {
		t.Errorf("reasons %q", reasons)
	}
}

func TestValidateNoFreezingKnownMutableFunctions_reports_a_function_that_mutates_a_local_map_passed_to_a_hook(t *testing.T) {
	reasons := compileFunctionReasons(t, `function Component() {
	const cache = new Map();
	const onClick = () => {
		cache.set("key", "value");
	};
	useHook(onClick);
	return <div />;
}`)
	if !slices.Contains(reasons, "Cannot modify local variables after render completes") {
		t.Errorf("reasons %q", reasons)
	}
}

func TestValidateNoFreezingKnownMutableFunctions_allows_a_function_that_mutates_a_ref(t *testing.T) {
	reasons := compileFunctionReasons(t, `function Component() {
	const ref = useRef(null);
	const onClick = () => {
		ref.current = 1;
	};
	return <button onClick={onClick} />;
}`)
	if slices.Contains(reasons, "Cannot modify local variables after render completes") {
		t.Errorf("reasons %q", reasons)
	}
}
