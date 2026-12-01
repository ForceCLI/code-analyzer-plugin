package reactcompiler

import "testing"

func TestValidateStaticComponents_reports_a_tag_that_flows_from_a_call_through_a_phi_and_a_copy(t *testing.T) {
	got := compileLoggedErrors(t, `function Component(props) {
	let Inner;
	if (props.custom) {
		Inner = createComponent(props.kind);
	} else {
		Inner = props.fallback;
	}
	const Alias = Inner;
	return <Alias />;
}`, nil)
	want := "Cannot create components during render 9:9"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("got %q, want [%q]", got, []string{want})
	}
}

func TestValidateStaticComponents_ignores_components_read_from_props_and_members_of_created_values(t *testing.T) {
	got := compileLoggedErrors(t, `function Component(props) {
	const Inner = props.component;
	const Lib = createLibrary(props.kind);
	return (
		<Inner>
			<Lib.Item />
		</Inner>
	);
}`, nil)
	if len(got) != 0 {
		t.Errorf("got %q, want no errors", got)
	}
}
