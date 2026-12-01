package reactcompiler

import (
	"fmt"
	"regexp"
	"testing"
)

// errorBoundariesAndStaticComponentsReasons match the reasons of the errors
// of ValidateNoJSXInTryStatement and ValidateStaticComponents.
var errorBoundariesAndStaticComponentsReasons = regexp.MustCompile(`^(?:` +
	regexp.QuoteMeta("Avoid constructing JSX within try/catch") + `|` +
	regexp.QuoteMeta("Cannot create components during render") + `)$`)

// compileLoggedErrors compiles code with the lint options and returns the
// reasons and primary locations of the errors logged without a function
// location.
func compileLoggedErrors(t *testing.T, code string, options any) []string {
	t.Helper()
	c := compileForTest(code, "/project/test.js", options)
	if c.parseError != nil || c.thrown != nil {
		t.Fatalf("parse error %v, thrown %v", c.parseError, c.thrown)
	}
	var got []string
	collect := func(events []LoggerEvent) {
		for _, e := range events {
			if ce, ok := e.(*CompileErrorEvent); ok && ce.FnLoc == nil {
				loc := ce.Detail.PrimaryLocation()
				got = append(got, fmt.Sprintf("%s %d:%d", ce.Detail.Reason(), loc.Start.Line, loc.Start.Column))
			}
		}
	}
	collect(c.fileEvents)
	for _, fn := range c.functions {
		collect(fn.events)
	}
	return got
}

func TestValidateNoJSXInTryStatement_reports_jsx_in_a_try_block_and_in_a_catch_inside_an_outer_try(t *testing.T) {
	got := compileLoggedErrors(t, `function Component(props) {
	let el;
	try {
		el = <div />;
		try {
			foo();
		} catch {
			el = <span />;
		}
	} catch {
		el = null;
	}
	return el;
}`, nil)
	want := []string{
		"Avoid constructing JSX within try/catch 4:7",
		"Avoid constructing JSX within try/catch 8:8",
	}
	if len(got) != len(want) {
		t.Fatalf("got %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("error %d: got %q, want %q", i, got[i], want[i])
		}
	}
}

func TestValidateNoJSXInTryStatement_allows_jsx_in_a_catch_block_and_after_the_try(t *testing.T) {
	got := compileLoggedErrors(t, `function Component(props) {
	let el;
	try {
		foo();
	} catch {
		el = <div />;
	}
	return <>{el}</>;
}`, nil)
	if len(got) != 0 {
		t.Errorf("got %q, want no errors", got)
	}
}
