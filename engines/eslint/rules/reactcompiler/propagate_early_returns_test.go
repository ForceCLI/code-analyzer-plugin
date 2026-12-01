package reactcompiler

import (
	"regexp"
	"strings"
	"testing"
)

func TestPropagateEarlyReturns_replaces_a_return_in_a_scope_with_an_assignment_and_a_labeled_break(t *testing.T) {
	d, reasons := compileFunctionDumps(t, "function Component(props) {\n  const x = [];\n  if (props.cond) {\n    x.push(props.a);\n    return <div>{x}</div>;\n  }\n  x.push(props.b);\n  return x;\n}\n")
	got := d["PropagateEarlyReturns"]
	m := regexp.MustCompile(`declarations=\[[^\]]*(#t\d+\$\d+)_@\d+\] reassignments=\[\] earlyReturn=\{id: #t\d+\$\d+, label: (\d+)\}\}`).FindStringSubmatch(got)
	if m == nil {
		t.Fatalf("no scope with an early return:\n%s", got)
	}
	temporary, label := m[1], m[2]
	for _, want := range []string{
		`= LoadGlobal(global) Symbol`,
		`= "react.early_return_sentinel"`,
		`[0] StoreLocal Let mutate? ` + temporary + `{reactive} = `,
		"bb" + label + ": {",
		`[0] StoreLocal Reassign capture ` + temporary + `{reactive} = freeze `,
		`[0] break bb` + label + ` (labeled)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the dump lacks %q:\n%s", want, got)
		}
	}
	// The return outside the scope is kept.
	if !regexp.MustCompile(`\n  \[\d+\] return freeze `).MatchString(got) {
		t.Errorf("the return after the scope was changed:\n%s", got)
	}
	if len(reasons) != 0 {
		t.Errorf("errors %q", reasons)
	}
}

func TestPropagateEarlyReturns_gives_the_early_return_of_nested_scopes_to_the_outermost_scope(t *testing.T) {
	env := NewEnvironment(ReactFunctionComponent, OutputModeLint, DefaultEnvironmentConfig(), nil, nil, nil)
	x := mergeScopesTestIdentifier(1, MakeType())
	ret := &ReactiveTerminalStatement{Terminal: &ReactiveReturnTerminal{Value: mergeScopesTestPlace(x), Id: 3, Loc: GeneratedSource}}
	inner := &ReactiveScopeBlock{Scope: mergeScopesTestScope(1, 2, 3, nil), Instructions: NewReactiveBlock(ret)}
	outer := &ReactiveScopeBlock{Scope: mergeScopesTestScope(0, 1, 4, nil), Instructions: NewReactiveBlock(inner)}
	fn := &ReactiveFunction{Body: NewReactiveBlock(outer), Env: env}
	PropagateEarlyReturns(fn)
	if inner.Scope.EarlyReturnValue != nil {
		t.Errorf("the inner scope has an early return")
	}
	early := outer.Scope.EarlyReturnValue
	if early == nil {
		t.Fatal("the outer scope has no early return")
	}
	if early.Value.Name == nil || !IsPromotedTemporary(early.Value.Name.Value) {
		t.Errorf("the early return value is not a promoted temporary: %s", PrintIdentifier(early.Value))
	}
	if decl, ok := outer.Scope.Declarations.Get(early.Value.Id); !ok || decl.Scope != outer.Scope {
		t.Errorf("the outer scope does not declare the early return value")
	}
	body := *outer.Instructions
	if len(body) != 6 {
		t.Fatalf("got %d statements in the outer scope, want 6", len(body))
	}
	label, ok := body[5].(*ReactiveTerminalStatement)
	if !ok || label.Label == nil || label.Label.Id != early.Label {
		t.Fatalf("the last statement is not the labeled block of the early return")
	}
	if labelBlock := label.Terminal.(*ReactiveLabelTerminal).Block; (*labelBlock)[0] != inner {
		t.Errorf("the labeled block does not hold the statements of the scope")
	}
	replaced := *inner.Instructions
	if len(replaced) != 2 {
		t.Fatalf("got %d statements in the inner scope, want the assignment and the break", len(replaced))
	}
	if br, ok := replaced[1].(*ReactiveTerminalStatement).Terminal.(*ReactiveBreakTerminal); !ok || br.Target != early.Label || br.TargetKind != TargetKindLabeled {
		t.Errorf("the return was not replaced with a labeled break to the early return's label")
	}
}
