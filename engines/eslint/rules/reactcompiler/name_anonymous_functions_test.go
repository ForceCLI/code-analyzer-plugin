package reactcompiler

import (
	"strings"
	"testing"
)

func TestNameAnonymousFunctions_names_functions_by_variable_call_and_jsx_attribute_with_the_enclosing_names(t *testing.T) {
	text := outliningPassText(t, `function Component(props) {
  const handler = () => {
    const inner = () => 1;
    return inner;
  };
  useEffect(() => {}, []);
  foo.bar(() => 1, () => 2);
  const el = <Button onClick={() => {}} />;
  const div = <div onClick={() => {}} />;
  return [handler, el, div];
}
`, "NameAnonymousFunctions", map[string]any{"enableNameAnonymousFunctions": true})
	for _, want := range []string{
		"<<anonymous>> Component[handler](",
		"<<anonymous>> Component[handler > inner](",
		"<<anonymous>> Component[useEffect()](",
		"<<anonymous>> Component[foo.bar(arg0)](",
		"<<anonymous>> Component[foo.bar(arg1)](",
		"<<anonymous>> Component[<Button>.onClick](",
		"<<anonymous>> Component[<div>.onClick](",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("the dump does not contain %q:\n%s", want, text)
		}
	}
}

func TestNameAnonymousFunctions_keeps_the_name_of_a_named_function_expression(t *testing.T) {
	text := outliningPassText(t, `function Component(props) {
  const handler = function named() {
    const inner = () => 1;
    return inner;
  };
  return <div onClick={handler} />;
}
`, "NameAnonymousFunctions", map[string]any{"enableNameAnonymousFunctions": true})
	if strings.Contains(text, "Component[handler]") {
		t.Errorf("the named function was given a name hint:\n%s", text)
	}
	if !strings.Contains(text, "<<anonymous>> Component[named > inner](") {
		t.Errorf("the inner function was not named with the outer function's name:\n%s", text)
	}
}
