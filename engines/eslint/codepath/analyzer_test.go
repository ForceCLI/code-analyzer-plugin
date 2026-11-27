package codepath

import (
	"testing"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// listeners maps a node selector (a node type, or a node type followed by
// ":exit") or a code path event name to a function, as a rule's listener
// object does.
type listeners map[string]func(args ...any)

// run parses source and calls the listeners for its steps in order, as
// ESLint's linter does.
func run(t *testing.T, source string, l listeners) {
	t.Helper()
	for _, s := range mustSteps(t, parseJS(t, source, "")) {
		var name string
		switch s.Kind {
		case EnterNode:
			name = s.Node.Type()
		case ExitNode:
			name = s.Node.Type() + ":exit"
		case CallMethod:
			name = s.Method
		}
		if f := l[name]; f != nil {
			f(s.Args()...)
		}
	}
}

func nodeType(arg any) string {
	return arg.(ast.Node).Type()
}

func codePathsStarted(t *testing.T, source string) []*CodePath {
	t.Helper()
	var out []*CodePath
	for _, s := range mustSteps(t, parseJS(t, source, "")) {
		if s.Kind == CallMethod && s.Method == OnCodePathStart {
			out = append(out, s.CodePath)
		}
	}
	return out
}

func TestInterfaceOfCodePaths(t *testing.T) {
	actual := codePathsStarted(t, "function foo(a) { if (a) return 0; else throw new Error(); }")
	if len(actual) != 2 {
		t.Fatalf("got %d code paths", len(actual))
	}
	p, f := actual[0], actual[1]

	t.Run("id_is_unique", func(t *testing.T) {
		if p.ID == f.ID || p.ID != "s1" || f.ID != "s2" {
			t.Errorf("ids %q %q", p.ID, f.ID)
		}
	})
	t.Run("upper", func(t *testing.T) {
		if p.Upper != nil || f.Upper != p {
			t.Error("wrong upper")
		}
	})
	t.Run("child_code_paths", func(t *testing.T) {
		if len(p.ChildCodePaths) != 1 || len(f.ChildCodePaths) != 0 || p.ChildCodePaths[0] != f {
			t.Error("wrong childCodePaths")
		}
	})
	t.Run("initial_segment", func(t *testing.T) {
		if len(p.InitialSegment().PrevSegments) != 0 || len(f.InitialSegment().PrevSegments) != 0 {
			t.Error("initial segment has previous segments")
		}
	})
	t.Run("final_segments", func(t *testing.T) {
		if len(p.FinalSegments()) != 1 || len(f.FinalSegments()) != 2 {
			t.Fatalf("got %d and %d final segments", len(p.FinalSegments()), len(f.FinalSegments()))
		}
		if len(p.FinalSegments()[0].NextSegments) != 0 || len(f.FinalSegments()[0].NextSegments) != 0 || len(f.FinalSegments()[1].NextSegments) != 0 {
			t.Error("final segment has next segments")
		}
		if p.FinalSegments()[0] != p.ReturnedSegments()[0] || f.FinalSegments()[0] != f.ReturnedSegments()[0] || f.FinalSegments()[1] != f.ThrownSegments()[0] {
			t.Error("final segments are not the returned and thrown segments")
		}
	})
	t.Run("returned_segments", func(t *testing.T) {
		if len(p.ReturnedSegments()) != 1 || len(f.ReturnedSegments()) != 1 {
			t.Error("wrong returned segments")
		}
	})
	t.Run("thrown_segments", func(t *testing.T) {
		if len(p.ThrownSegments()) != 0 || len(f.ThrownSegments()) != 1 {
			t.Error("wrong thrown segments")
		}
	})
}

func TestInterfaceOfCodePathSegments(t *testing.T) {
	var actual []*CodePathSegment
	run(t, "function foo(a) { if (a) return 0; else throw new Error(); }", listeners{
		OnCodePathSegmentStart: func(args ...any) { actual = append(actual, args[0].(*CodePathSegment)) },
	})
	if len(actual) != 4 {
		t.Fatalf("got %d segments", len(actual))
	}
	t.Run("id_is_unique", func(t *testing.T) {
		seen := map[string]bool{}
		for _, s := range actual {
			if seen[s.ID] {
				t.Errorf("duplicate id %s", s.ID)
			}
			seen[s.ID] = true
		}
	})
	t.Run("next_segments", func(t *testing.T) {
		lens := []int{0, 2, 0, 0}
		for i, s := range actual {
			if len(s.NextSegments) != lens[i] {
				t.Errorf("segment %d has %d next segments", i, len(s.NextSegments))
			}
		}
		if actual[1].NextSegments[0] != actual[2] || actual[1].NextSegments[1] != actual[3] {
			t.Error("wrong next segments")
		}
	})
	t.Run("all_next_segments", func(t *testing.T) {
		lens := []int{0, 2, 1, 1}
		for i, s := range actual {
			if len(s.AllNextSegments) != lens[i] {
				t.Errorf("segment %d has %d next segments", i, len(s.AllNextSegments))
			}
		}
		if actual[2].AllNextSegments[0].Reachable || actual[3].AllNextSegments[0].Reachable {
			t.Error("segments after return and throw are reachable")
		}
	})
	t.Run("prev_segments", func(t *testing.T) {
		lens := []int{0, 0, 1, 1}
		for i, s := range actual {
			if len(s.PrevSegments) != lens[i] {
				t.Errorf("segment %d has %d previous segments", i, len(s.PrevSegments))
			}
		}
		if actual[2].PrevSegments[0] != actual[1] || actual[3].PrevSegments[0] != actual[1] {
			t.Error("wrong previous segments")
		}
	})
	t.Run("all_prev_segments", func(t *testing.T) {
		lens := []int{0, 0, 1, 1}
		for i, s := range actual {
			if len(s.AllPrevSegments) != lens[i] {
				t.Errorf("segment %d has %d previous segments", i, len(s.AllPrevSegments))
			}
		}
	})
	t.Run("reachable", func(t *testing.T) {
		for i, s := range actual {
			if !s.Reachable {
				t.Errorf("segment %d is unreachable", i)
			}
		}
	})
}

// fourCodePaths has a code path for the program, a function declaration,
// a function expression and an arrow function.
const fourCodePaths = "foo(); function bar() {} var baz = function() {}; var qux = () => {};"

var codePathNodeTypes = []string{"Program", "FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression"}

// checkStartEvent checks that event fires once for each code path, before
// the enter step of the node it passes.
func checkStartEvent(t *testing.T, event string) {
	count := 0
	last := ""
	l := listeners{
		event: func(args ...any) {
			typ := nodeType(args[len(args)-1])
			if typ != codePathNodeTypes[count] {
				t.Errorf("event %d has node %s", count, typ)
			}
			count++
			last = typ
		},
	}
	for _, typ := range codePathNodeTypes {
		l[typ] = func(...any) {
			if last != typ {
				t.Errorf("%s entered after the event for %s", typ, last)
			}
		}
	}
	run(t, fourCodePaths, l)
	if count != 4 {
		t.Errorf("event fired %d times", count)
	}
}

// checkEndEvent checks that event fires once for each code path, after
// the exit step of the node it passes.
func checkEndEvent(t *testing.T, source, event string, want []string) {
	count := 0
	last := ""
	l := listeners{
		event: func(args ...any) {
			typ := nodeType(args[len(args)-1])
			if count >= len(want) || typ != want[count] {
				t.Errorf("event %d has node %s", count, typ)
			}
			if typ != last {
				t.Errorf("event for %s after the exit of %s", typ, last)
			}
			count++
		},
	}
	for _, typ := range codePathNodeTypes {
		l[typ+":exit"] = func(...any) { last = typ }
	}
	run(t, source, l)
	if count != len(want) {
		t.Errorf("event fired %d times", count)
	}
}

func TestOnCodePathStart_fires_at_the_head_of_programs_and_functions(t *testing.T) {
	checkStartEvent(t, OnCodePathStart)
}

func TestOnCodePathEnd_fires_at_the_end_of_programs_and_functions(t *testing.T) {
	checkEndEvent(t, fourCodePaths, OnCodePathEnd, []string{"FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression", "Program"})
}

func TestOnCodePathSegmentStart_fires_for_the_initial_segment(t *testing.T) {
	checkStartEvent(t, OnCodePathSegmentStart)
}

func TestOnCodePathSegmentEnd_fires_for_the_final_segment(t *testing.T) {
	checkEndEvent(t, fourCodePaths, OnCodePathSegmentEnd, []string{"FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression", "Program"})
}

func TestOnUnreachableCodePathSegmentStart_fires_after_a_throw_or_return(t *testing.T) {
	for _, source := range []string{"throw 'boom'; foo();", "function foo() { return; foo(); }"} {
		t.Run(source, func(t *testing.T) {
			last := ""
			count := 0
			run(t, source, listeners{
				OnUnreachableCodePathSegmentStart: func(args ...any) {
					count++
					last = nodeType(args[1])
					if last != "ExpressionStatement" {
						t.Errorf("node is %s", last)
					}
				},
				"ExpressionStatement": func(...any) {
					if last != "ExpressionStatement" {
						t.Errorf("last event node is %q", last)
					}
				},
			})
			if count != 1 {
				t.Errorf("event fired %d times", count)
			}
		})
	}
}

func TestOnUnreachableCodePathSegmentEnd(t *testing.T) {
	cases := []struct {
		name, source, want string
	}{
		{"fires_after_a_throw", "throw 'boom'; foo();", "Program"},
		{"fires_after_a_return", "function foo() { return; foo(); }", "FunctionDeclaration"},
		{"fires_after_a_return_inside_of_function_and_if_statement", "function foo() { if (bar) { return; foo(); } else {} }", "BlockStatement"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			last := ""
			run(t, c.source, listeners{
				OnUnreachableCodePathSegmentEnd: func(args ...any) {
					last = nodeType(args[1])
					if last != c.want {
						t.Errorf("node is %s", last)
					}
				},
			})
			if last != c.want {
				t.Errorf("last node is %q", last)
			}
		})
	}
	t.Run("fires_at_the_end_of_programs_and_functions_for_the_final_segment", func(t *testing.T) {
		checkEndEvent(t, "foo(); function bar() { return; } var baz = function() { return; }; var qux = () => { return; }; throw 'boom';",
			OnUnreachableCodePathSegmentEnd, []string{"FunctionDeclaration", "FunctionExpression", "ArrowFunctionExpression", "Program"})
	})
}

func TestOnCodePathSegmentLoop(t *testing.T) {
	cases := []struct {
		name, source string
		// want is the type of the node of each event; a type that ends
		// with "<" is the type of the parent of the node.
		want []string
	}{
		{"while", "while (a) { foo(); }", []string{"WhileStatement"}},
		{"do_while", "do { foo(); } while (a);", []string{"DoWhileStatement"}},
		{"for", "for (var i = 0; i < 10; ++i) { foo(); }", []string{"ForStatement<", "ForStatement"}},
		{"for_in", "for (var k in obj) { foo(); }", []string{"ForInStatement<", "ForInStatement"}},
		{"for_of", "for (var x of xs) { foo(); }", []string{"ForOfStatement<", "ForOfStatement"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			count := 0
			run(t, c.source, listeners{
				OnCodePathSegmentLoop: func(args ...any) {
					if _, ok := args[0].(*CodePathSegment); !ok {
						t.Error("from is not a segment")
					}
					if _, ok := args[1].(*CodePathSegment); !ok {
						t.Error("to is not a segment")
					}
					node := args[2].(ast.Node)
					if count < len(c.want) {
						want := c.want[count]
						got := node.Type()
						if want[len(want)-1] == '<' {
							want = want[:len(want)-1]
							got = node.GetParent().Type()
						}
						if got != want {
							t.Errorf("event %d: got %s, want %s", count, got, want)
						}
					}
					count++
				},
			})
			if count != len(c.want) {
				t.Errorf("event fired %d times", count)
			}
		})
	}
}

func TestCodePathOrigin(t *testing.T) {
	cases := []struct {
		name, source string
		index        int
		want         string
	}{
		{"program_when_code_path_starts_at_root_node", "foo(); bar(); baz();", 0, OriginProgram},
		{"function_when_code_path_starts_inside_a_function", "function foo() {}", 1, OriginFunction},
		{"function_when_code_path_starts_inside_an_arrow_function", "let foo = () => {}", 1, OriginFunction},
		{"class_field_initializer_when_code_path_starts_inside_a_class_field_initializer", "class Foo { a=1; }", 1, OriginClassFieldInitializer},
		{"class_static_block_when_code_path_starts_inside_a_class_static_block", "class Foo { static { this.a=1; } }", 1, OriginClassStaticBlock},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := codePathsStarted(t, c.source)[c.index].Origin; got != c.want {
				t.Errorf("got %q, want %q", got, c.want)
			}
		})
	}
}

func orderOfTraversing(cp *CodePath, opts *TraverseOptions, callback func(*CodePathSegment, *TraverseController)) []string {
	var out []string
	cp.TraverseSegments(opts, func(s *CodePathSegment, c *TraverseController) {
		out = append(out, s.ID)
		if callback != nil {
			callback(s, c)
		}
	})
	return out
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestTraverseSegments_from_the_first_to_the_end(t *testing.T) {
	cases := []struct {
		name, source string
		want         []string
	}{
		{"simple", "foo(); bar(); baz();", []string{"s1_1"}},
		{"if", "if (a) foo(); else bar(); baz();", []string{"s1_1", "s1_2", "s1_3", "s1_4"}},
		{"switch", "switch (a) { case 0: foo(); break; case 1: bar(); } baz();", []string{"s1_1", "s1_2", "s1_4", "s1_5", "s1_6"}},
		{"while", "while (a) foo(); bar();", []string{"s1_1", "s1_2", "s1_3", "s1_4"}},
		{"for", "for (var i = 0; i < 10; ++i) foo(i); bar();", []string{"s1_1", "s1_2", "s1_3", "s1_4", "s1_5"}},
		{"for_in", "for (var key in obj) foo(key); bar();", []string{"s1_1", "s1_3", "s1_2", "s1_4", "s1_5"}},
		{"try_catch", "try { foo(); } catch (e) { bar(); } baz();", []string{"s1_1", "s1_2", "s1_3", "s1_4"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cp := codePathsStarted(t, c.source)[0]
			if got := orderOfTraversing(cp, nil, nil); !equalStrings(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

const nestedIf = "if (a) { if (b) { foo(); } bar(); } else { out1(); } out2();"

func TestTraverseSegments_from_options_first_to_options_last(t *testing.T) {
	cp := codePathsStarted(t, nestedIf)[0]
	first := cp.InitialSegment().NextSegments[0]
	got := orderOfTraversing(cp, &TraverseOptions{First: first, Last: first.NextSegments[1]}, nil)
	if want := []string{"s1_2", "s1_3", "s1_4"}; !equalStrings(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTraverseSegments_stops_immediately_when_break_is_called(t *testing.T) {
	cp := codePathsStarted(t, nestedIf)[0]
	got := orderOfTraversing(cp, nil, func(s *CodePathSegment, c *TraverseController) {
		if s.ID == "s1_2" {
			c.Break()
		}
	})
	if want := []string{"s1_1", "s1_2"}; !equalStrings(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestTraverseSegments_skip(t *testing.T) {
	cases := []struct {
		name, source, skipAt string
		want                 []string
	}{
		{"skips_the_current_branch", nestedIf, "s1_2", []string{"s1_1", "s1_2", "s1_5", "s1_6"}},
		{"does_not_skip_the_next_branch", "if (a) { if (b) { foo(); } bar(); } out1();", "s1_4", []string{"s1_1", "s1_2", "s1_3", "s1_4", "s1_5"}},
		{"skips_the_next_branch_at_top_segment", "a; while (b) { c; }", "s1_1", []string{"s1_1"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cp := codePathsStarted(t, c.source)[0]
			got := orderOfTraversing(cp, nil, func(s *CodePathSegment, ctl *TraverseController) {
				if s.ID == c.skipAt {
					ctl.Skip()
				}
			})
			if !equalStrings(got, c.want) {
				t.Errorf("got %v, want %v", got, c.want)
			}
		})
	}
}

func TestSteps_without_a_program_has_only_visit_steps(t *testing.T) {
	program := parseJS(t, "if (a) { b(); }", "")
	steps := mustSteps(t, program.Body[0])
	for _, s := range steps {
		if s.Kind == CallMethod {
			t.Fatalf("unexpected call step %s", s.Method)
		}
	}
	if len(steps) != 2*6 { // IfStatement, Identifier, BlockStatement, ExpressionStatement, CallExpression, Identifier
		t.Errorf("got %d steps", len(steps))
	}
}

func TestSteps_reports_an_error_instead_of_panicking(t *testing.T) {
	// A SwitchCase whose parent is not a SwitchStatement cannot come from
	// a parser; ESLint throws for it.
	program := parseJS(t, "a;", "")
	stmt := program.Body[0].(*ast.ExpressionStatement)
	stmt.Expression = &ast.SwitchCase{}
	if _, err := Steps(program); err == nil {
		t.Error("expected an error")
	}
}

func TestWithVisitorKeys_traverses_the_named_properties(t *testing.T) {
	program := parseJS(t, "if (a) { b(); } else c();", "")
	// Visit the alternate before the consequent and leave out the test.
	steps := mustSteps(t, program, WithVisitorKeys(map[string][]string{
		"IfStatement": {"alternate", "consequent"},
	}))
	var got []string
	for _, s := range steps {
		if s.Kind == EnterNode {
			got = append(got, s.Node.Type())
		}
	}
	want := []string{"Program", "IfStatement", "ExpressionStatement", "CallExpression", "Identifier", "BlockStatement", "ExpressionStatement", "CallExpression", "Identifier"}
	if !equalStrings(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}
