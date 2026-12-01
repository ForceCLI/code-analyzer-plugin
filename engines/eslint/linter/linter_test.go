package linter

import (
	"reflect"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// testRules are small rules for the linter's tests.
var testRules = map[string]*Rule{
	"no-debugger": {
		Meta: RuleMeta{Type: "problem", Messages: map[string]string{"unexpected": "Unexpected 'debugger' statement."}},
		Create: func(ctx *RuleContext) Listeners {
			return Listeners{"DebuggerStatement": func(n ast.Node) {
				ctx.Report(ReportDescriptor{Node: n, MessageID: "unexpected"})
			}}
		},
	},
	"no-alert-like": {
		Meta: RuleMeta{Type: "suggestion", Fixable: "code", HasSuggestions: true, Messages: map[string]string{
			"found":  "Found {{ name }}.",
			"remove": "Remove {{name}}.",
		}},
		Create: func(ctx *RuleContext) Listeners {
			return Listeners{"CallExpression > Identifier.callee[name=/^(alert|confirm)$/]": func(n ast.Node) {
				name := n.(*ast.Identifier).Name
				ctx.Report(ReportDescriptor{
					Node: n, MessageID: "found", Data: map[string]any{"name": name},
					Fix: func(f *RuleFixer) []Fix {
						return Fixes(f.InsertTextBefore(n, "window."), f.ReplaceText(n, strings.ToUpper(name)))
					},
					Suggest: []SuggestionDescriptor{{MessageID: "remove", Data: map[string]any{"name": name}, Fix: func(f *RuleFixer) []Fix {
						return Fixes(f.Remove(n.GetParent()))
					}}},
				})
			}}
		},
	},
	"order": {
		Meta: RuleMeta{Messages: map[string]string{"m": "{{sel}} {{type}}"}},
		Create: func(ctx *RuleContext) Listeners {
			l := Listeners{}
			for _, sel := range []string{"Identifier", "*", "Program > :statement", "Identifier:exit", "[name]", ":function"} {
				sel := sel
				l[sel] = func(n ast.Node) {
					ctx.Report(ReportDescriptor{Loc: LocAt(ast.Position{Line: 1, Column: 0}), MessageID: "m", Data: map[string]any{"sel": sel, "type": n.Type()}})
				}
			}
			return l
		},
	},
}

func testConfig(rules ...string) *Config {
	c := &Config{
		LanguageOptions: LanguageOptions{EcmaVersion: LatestEcmaVersion, SourceType: "module"},
		RuleDefinition:  func(id string) *Rule { return testRules[id] },
	}
	c.LanguageOptions.Parser.JSX = true
	for _, r := range rules {
		c.Rules = append(c.Rules, ConfiguredRule{ID: r, Severity: 2})
	}
	return c
}

func verify(t *testing.T, text string, config *Config) *Result {
	t.Helper()
	l := &Linter{}
	result, err := l.Verify(text, config, VerifyOptions{Filename: "test.js"})
	if err != nil {
		t.Fatalf("Verify: %v", err)
	}
	return result
}

type msg struct {
	RuleID    string
	Message   string
	Line, Col int
	EndLine   int
	EndCol    int
}

func messages(r *Result) []msg {
	var out []msg
	for _, m := range r.Messages {
		out = append(out, msg{m.RuleID, m.Message, m.Line, m.Column, m.EndLine, m.EndColumn})
	}
	return out
}

func TestVerify_reports_rule_problems(t *testing.T) {
	result := verify(t, "function f() {\n  debugger;\n}\n", testConfig("no-debugger"))
	want := []msg{{"no-debugger", "Unexpected 'debugger' statement.", 2, 3, 2, 12}}
	if got := messages(result); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestVerify_reports_parse_errors_as_fatal_messages(t *testing.T) {
	result := verify(t, "var a = 'oops", testConfig("no-debugger"))
	if len(result.Messages) != 1 || !result.Messages[0].Fatal || result.Messages[0].RuleID != "" ||
		!strings.HasPrefix(result.Messages[0].Message, "Parsing error: ") {
		t.Errorf("got %+v", result.Messages)
	}
}

// espree and Babel read the first UTF-16 unit of U+1D49C as part of the JSX
// name and report the second unit, at UTF-16 offset 7, which lies inside
// the character's UTF-8 encoding.
func TestVerify_reports_parse_error_column_in_utf16_units_inside_an_astral_character(t *testing.T) {
	for _, flavor := range []estree.Flavor{estree.FlavorESTree, estree.FlavorBabel} {
		config := testConfig("no-debugger")
		config.LanguageOptions.Parser.Flavor = flavor
		result := verify(t, "x = <a\U0001D49C />;\n", config)
		if len(result.Messages) != 1 || !result.Messages[0].Fatal {
			t.Fatalf("flavor %v: got %+v", flavor, result.Messages)
		}
		if m := result.Messages[0]; m.Line != 1 || m.Column != 7 {
			t.Errorf("flavor %v: line %d column %d, want line 1 column 7", flavor, m.Line, m.Column)
		}
	}
}

func TestVerify_merges_fixes_and_interpolates_suggestions(t *testing.T) {
	result := verify(t, "alert('x');", testConfig("no-alert-like"))
	if len(result.Messages) != 1 {
		t.Fatalf("got %+v", result.Messages)
	}
	m := result.Messages[0]
	if m.Message != "Found alert." {
		t.Errorf("message %q", m.Message)
	}
	if m.Fix == nil || m.Fix.Range != (ast.Range{0, 5}) || m.Fix.Text != "window.ALERT" {
		t.Errorf("fix %+v", m.Fix)
	}
	if len(m.Suggestions) != 1 || m.Suggestions[0].Desc != "Remove alert." || m.Suggestions[0].Fix.Range != (ast.Range{0, 10}) {
		t.Errorf("suggestions %+v", m.Suggestions)
	}
}

func TestVerify_calls_listeners_in_order_of_specificity(t *testing.T) {
	result := verify(t, "x;", testConfig("order"))
	var got []string
	for _, m := range result.Messages {
		got = append(got, m.Message)
	}
	want := []string{
		"* Program",
		"* ExpressionStatement",
		"Program > :statement ExpressionStatement",
		"* Identifier",
		"Identifier Identifier",
		"[name] Identifier",
		"Identifier:exit Identifier",
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %q\nwant %q", got, want)
	}
}

func TestVerify_applies_disable_directives(t *testing.T) {
	tests := []struct {
		name string
		code string
		want []int
	}{
		{"block", "/* eslint-disable */\ndebugger;\n/* eslint-enable */\ndebugger;", []int{4}},
		{"named rule", "/* eslint-disable no-debugger */\ndebugger;", nil},
		{"other rule", "/* eslint-disable no-alert-like */\ndebugger;", []int{2}},
		{"line", "debugger; // eslint-disable-line\ndebugger;", []int{2}},
		{"next line", "// eslint-disable-next-line no-debugger -- because\ndebugger;\ndebugger;", []int{3}},
		{"line comment eslint-disable is not a directive", "// eslint-disable\ndebugger;", []int{2}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := verify(t, tt.code, testConfig("no-debugger", "no-alert-like"))
			var lines []int
			for _, m := range result.Messages {
				lines = append(lines, m.Line)
			}
			if !reflect.DeepEqual(lines, tt.want) {
				t.Errorf("lines %v, want %v (%+v)", lines, tt.want, result.Messages)
			}
		})
	}
}

func TestVerify_reports_directives_for_unknown_rules(t *testing.T) {
	result := verify(t, "\n/* eslint-disable oops-rule */\nfunction f() {}", testConfig("no-debugger"))
	want := []msg{{"oops-rule", "Definition for rule 'oops-rule' was not found.", 2, 1, 2, 31}}
	if got := messages(result); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestVerify_inline_rule_configuration(t *testing.T) {
	result := verify(t, "/* eslint no-debugger: off */\ndebugger;", testConfig("no-debugger"))
	if len(result.Messages) != 0 {
		t.Errorf("got %+v", result.Messages)
	}
	result = verify(t, "/* eslint no-debugger: 1 */\ndebugger;", testConfig())
	if len(result.Messages) != 1 || result.Messages[0].Severity != 1 {
		t.Errorf("got %+v", result.Messages)
	}
	result = verify(t, "/* eslint no-debugger: [5] */\ndebugger;", testConfig("no-debugger"))
	want := []msg{{"no-debugger", "Inline configuration for rule \"no-debugger\" is invalid:\n\tExpected severity of \"off\", 0, \"warn\", 1, \"error\", or 2. You passed \"5\".\n", 1, 1, 1, 30},
		{"no-debugger", "Unexpected 'debugger' statement.", 2, 1, 2, 10}}
	if got := messages(result); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestVerify_returns_the_error_of_a_rule_as_eslint_throws_it(t *testing.T) {
	config := testConfig("throws")
	config.RuleDefinition = func(id string) *Rule {
		return &Rule{Create: func(ctx *RuleContext) Listeners {
			return Listeners{"Identifier": func(ast.Node) { panic(TypeError("Cannot read properties of undefined (reading 'type')")) }}
		}}
	}
	l := &Linter{}
	_, err := l.Verify("\nfoo;", config, VerifyOptions{Filename: "test.js"})
	want := "Cannot read properties of undefined (reading 'type')\nOccurred while linting test.js:2\nRule: \"throws\""
	if err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
	config.RuleDefinition = func(id string) *Rule {
		return &Rule{Create: func(ctx *RuleContext) Listeners { panic("bad option") }}
	}
	_, err = l.Verify("foo;", config, VerifyOptions{Filename: "test.js"})
	want = "Error while loading rule 'throws': bad option\nOccurred while linting test.js"
	if err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
}

// fixedMessageError is an error whose message assignments do not change, as
// the React Compiler's CompilerError.
type fixedMessageError struct{ message string }

func (e fixedMessageError) Error() string             { return e.message }
func (e fixedMessageError) MessageIgnoresAssignment() {}

func TestVerify_keeps_the_message_of_an_error_whose_message_setter_ignores_assignments(t *testing.T) {
	config := testConfig("throws")
	config.RuleDefinition = func(id string) *Rule {
		return &Rule{Create: func(ctx *RuleContext) Listeners { panic(fixedMessageError{"Error: Not a valid target."}) }}
	}
	l := &Linter{}
	_, err := l.Verify("foo;", config, VerifyOptions{Filename: "test.js"})
	if want := "Error: Not a valid target."; err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
	config.RuleDefinition = func(id string) *Rule {
		return &Rule{Create: func(ctx *RuleContext) Listeners {
			return Listeners{"Identifier": func(ast.Node) { panic(fixedMessageError{"Invariant: unexpected"}) }}
		}}
	}
	_, err = l.Verify("\nfoo;", config, VerifyOptions{Filename: "test.js"})
	if want := "Invariant: unexpected"; err == nil || err.Error() != want {
		t.Errorf("error %v, want %q", err, want)
	}
}

func TestVerify_reports_unused_disable_directives_when_configured(t *testing.T) {
	config := testConfig("no-debugger")
	config.ReportUnusedDisableDirectives = "warn"
	result := verify(t, "/* eslint-disable no-debugger */\nfoo();", config)
	want := []msg{{"", "Unused eslint-disable directive (no problems were reported from 'no-debugger').", 1, 1, 0, 0}}
	if got := messages(result); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestSourceCode_index_errors(t *testing.T) {
	// From ESLint's getLocFromIndex and getIndexFromLoc tests.
	program, _ := Parse("foo\nbar", estree.Options{})
	sc := NewSourceCode("foo\nbar", program, SourceCodeOptions{})
	for _, tt := range []struct {
		f    func()
		want string
	}{
		{func() { sc.GetLocFromIndex(-1) }, "Index out of range (requested index -1, but source text has length 7)."},
		{func() { sc.GetLocFromIndex(8) }, "Index out of range (requested index 8, but source text has length 7)."},
		{func() { sc.GetIndexFromLoc(ast.Position{Line: 0, Column: 0}) }, "Line number out of range (line 0 requested). Line numbers should be 1-based."},
		{func() { sc.GetIndexFromLoc(ast.Position{Line: 3, Column: 0}) }, "Line number out of range (line 3 requested, but only 2 lines present)."},
		{func() { sc.GetIndexFromLoc(ast.Position{Line: 1, Column: -1}) }, "Invalid column number (column -1 requested)."},
		{func() { sc.GetIndexFromLoc(ast.Position{Line: 1, Column: 4}) }, "Column number out of range (column 4 requested, but the length of line 1 is 4)."},
		{func() { sc.GetIndexFromLoc(ast.Position{Line: 2, Column: 4}) }, "Column number out of range (column 4 requested, but the length of line 2 is 3)."},
	} {
		func() {
			defer func() {
				r := recover()
				if r == nil || r.(error).Error() != tt.want {
					t.Errorf("panic %v, want %q", r, tt.want)
				}
			}()
			tt.f()
		}()
	}
}

func TestSourceCode_comments_around_nodes(t *testing.T) {
	text := "/* a */ foo(/* b */) /* c */ // d\n/** doc */\nfunction f() { /* e */ }"
	program, perr := Parse(text, estree.Options{})
	if perr != nil {
		t.Fatal(perr)
	}
	sc := NewSourceCode(text, program, SourceCodeOptions{})
	values := func(tokens []*Token) []string {
		var v []string
		for _, tok := range tokens {
			v = append(v, tok.Value)
		}
		return v
	}
	statement := program.Body[0]
	function := program.Body[1]
	if got := values(sc.GetCommentsBefore(statement)); !reflect.DeepEqual(got, []string{" a "}) {
		t.Errorf("before %q", got)
	}
	if got := values(sc.GetCommentsAfter(statement)); !reflect.DeepEqual(got, []string{" c ", " d", "* doc "}) {
		t.Errorf("after %q", got)
	}
	if got := values(sc.GetCommentsInside(function)); !reflect.DeepEqual(got, []string{" e "}) {
		t.Errorf("inside %q", got)
	}
	if doc := sc.GetJSDocComment(function); doc == nil || doc.Value != "* doc " {
		t.Errorf("JSDoc %v", doc)
	}
}

func TestRuleContext_WithReport_gives_the_reports_of_another_rule_to_its_function(t *testing.T) {
	config := testConfig("alert-without-fix")
	config.RuleDefinition = func(id string) *Rule {
		inner := testRules["no-alert-like"]
		return &Rule{Meta: inner.Meta, Create: func(ctx *RuleContext) Listeners {
			return inner.Create(ctx.WithReport(func(d ReportDescriptor) {
				d.Fix = nil
				ctx.Report(d)
			}))
		}}
	}
	result := verify(t, "alert('x');", config)
	if len(result.Messages) != 1 {
		t.Fatalf("got %+v", result.Messages)
	}
	if m := result.Messages[0]; m.Message != "Found alert." || m.Fix != nil || len(m.Suggestions) != 1 || m.RuleID != "alert-without-fix" {
		t.Errorf("got %+v", m)
	}
}
