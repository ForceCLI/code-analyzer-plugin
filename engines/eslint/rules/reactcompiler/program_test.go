package reactcompiler

import (
	"reflect"
	"regexp"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler/babel"
)

// programReasons are the reasons of the errors that the entry point
// raises (Program.ts, Suppression.ts, Imports.ts, the module types of
// Environment.ts and OptimizeForSSR.ts).
var programReasons = regexp.MustCompile(`^(?:Bailing out due to blocklisted import|Dynamic gating directive is not a valid JavaScript identifier|Multiple dynamic gating directives found|React Compiler has skipped optimizing this component because one or more React (?:ESLint rules were disabled|rule violations were reported by Flow)|Expected a filename but found none\.|Unexpected compiled functions when module scope opt-out is present|Unexpected nested outlined functions|Expected a function for ` + "`moduleTypeProvider`" + `|Invalid type configuration for module|Expected a valid destructuring pattern for inlined state)$`)

// functionsToCompile parses code and returns the functions that
// findFunctionsToCompile queues, as "<line>:<type>".
func functionsToCompile(t *testing.T, code, filename string, compilationMode any) []string {
	t.Helper()
	ast, err := babel.Parse(code, filename)
	if err != nil {
		t.Fatal(err)
	}
	file, err := babel.NewFile(ast, code)
	if err != nil {
		t.Fatal(err)
	}
	options, perr := ParsePluginOptions(MergeRuleOptions(nil))
	if perr != nil {
		t.Fatal(perr)
	}
	if compilationMode != nil {
		options.CompilationMode = compilationMode
	}
	pass := &CompilerPass{Opts: options}
	programContext := NewProgramContext(ProgramContextOptions{Program: file.Path, Opts: options})
	var got []string
	for _, s := range findFunctionsToCompile(file.Path, pass, programContext) {
		got = append(got, itoa(s.fn.Node.Loc.Start.Line)+":"+string(s.fnType))
	}
	return got
}

func TestFindFunctionsToCompile_queues_components_and_hooks_inferred_from_names_and_bodies(t *testing.T) {
	code := strings.Join([]string{
		"function Component() { return <div />; }",
		"function NotAComponent() { return 1; }",
		"const useThing = () => { useState(); };",
		"function useNothing() { return 1; }",
		"function helper() { return <div />; }",
		"const Wrapped = React.forwardRef((props, ref) => <div ref={ref} />);",
		"const Memo = memo(function () { return useFoo(); });",
		"class C { render() { function Inner() { return <div />; } } }",
		"function Outer() { function Inner() { return <div />; } return <Inner />; }",
		"function ReturnsObject() { useFoo(); return {}; }",
		"function TooMany(a, b, c) { return <div />; }",
		"function WithRef(props, ref) { return <div />; }",
		"function WithOther(props, other) { return <div />; }",
	}, "\n")
	got := functionsToCompile(t, code, "/project/file.js", nil)
	want := []string{"1:Component", "3:Hook", "6:Component", "7:Component", "9:Component", "12:Component"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindFunctionsToCompile_names_a_function_by_declarator_plain_assignment_property_or_default_value(t *testing.T) {
	// Upstream compares parent.get('operator') with '=' and negates
	// parent.get('computed'), both NodePaths, so only declarations and
	// declarators name a function there (testdata/differences.json, bug
	// getFunctionName).
	code := strings.Join([]string{
		"let Assigned;",
		"Assigned = function () { return <div />; };",
		"Assigned ||= function () { return <div />; };",
		"const obj = { Prop: function () { return <div />; } };",
		"const computed = { [Prop]: function () { return <div />; } };",
		"function f(Default = () => <div />) {}",
		"Obj.useMember = function () { useState(); };",
		"const Declared = function () { return <div />; };",
	}, "\n")
	got := functionsToCompile(t, code, "/project/file.js", nil)
	want := []string{"2:Component", "4:Component", "6:Component", "7:Hook", "8:Component"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindFunctionsToCompile_in_mode_all_takes_only_top_level_functions(t *testing.T) {
	code := "function a() { function b() {} }\nconst c = () => 1;"
	got := functionsToCompile(t, code, "/project/file.js", "all")
	want := []string{"1:Other", "2:Other"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

func TestFindFunctionsToCompile_compiles_an_opted_in_function_as_other(t *testing.T) {
	code := "function helper() { 'use memo'; return 1; }"
	got := functionsToCompile(t, code, "/project/file.js", nil)
	if want := []string{"1:Other"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
}

// recordedCacheStep is a step of the LRUCache difference of
// testdata/differences.json: an operation and the cache after it.
type recordedCacheStep struct {
	Op     string    `json:"op"`
	Key    string    `json:"key"`
	Result *string   `json:"result"`
	Head   int       `json:"head"`
	Slots  []*string `json:"slots"`
}

func TestLRUCache_get_moves_the_found_entry_to_the_head_and_keeps_the_order_of_the_others(t *testing.T) {
	var differences []struct {
		Bug           string              `json:"bug"`
		Difference    string              `json:"difference"`
		Size          int                 `json:"size"`
		UpstreamCache []recordedCacheStep `json:"upstreamCache"`
		PortCache     []recordedCacheStep `json:"portCache"`
	}
	loadJSON(t, "differences.json", &differences)
	found := false
	for _, d := range differences {
		if d.Bug != "LRUCache" {
			continue
		}
		found = true
		t.Logf("documented difference from upstream: %s", d.Difference)
		if reflect.DeepEqual(d.UpstreamCache, d.PortCache) {
			t.Errorf("the recorded upstream cache equals the port's; the difference does not apply")
		}
		c := newLRUCache(d.Size)
		for i, step := range d.PortCache {
			var result *RunCacheEntry
			if step.Op == "push" {
				c.push(step.Key, &RunCacheEntry{Filename: strings.ToUpper(step.Key)})
			} else {
				result = c.get(step.Key)
			}
			var got recordedCacheStep
			got.Op, got.Key, got.Head = step.Op, step.Key, c.headIdx
			if result != nil {
				got.Result = &result.Filename
			}
			for _, e := range c.values {
				if e.sentinel {
					got.Slots = append(got.Slots, nil)
				} else {
					key := e.key
					got.Slots = append(got.Slots, &key)
				}
			}
			if toJSON(got) != toJSON(step) {
				t.Errorf("step %d (%s %s): got %s, want %s", i, step.Op, step.Key, toJSON(got), toJSON(step))
			}
		}
	}
	if !found {
		t.Fatal("testdata/differences.json has no LRUCache difference")
	}
}

func TestFindProgramSuppressions_finds_eslint_and_flow_suppressions(t *testing.T) {
	code := strings.Join([]string{
		"// eslint-disable-next-line react-hooks/rules-of-hooks",
		"const a = 1;",
		"/* eslint-disable react-hooks/exhaustive-deps */",
		"const b = 2;",
		"/* eslint-enable react-hooks/exhaustive-deps */",
		"// $FlowFixMe[react-rule-hook]",
	}, "\n")
	ast, err := babel.Parse(code, "/project/file.js")
	if err != nil {
		t.Fatal(err)
	}
	comments := ast.Children("comments")
	ranges := findProgramSuppressions(comments, defaultESLintSuppressions, true)
	var got []string
	for _, r := range ranges {
		enable := -1
		if r.EnableComment != nil {
			enable = r.EnableComment.Loc.Start.Line
		}
		got = append(got, r.Source+":"+itoa(r.DisableComment.Loc.Start.Line)+"-"+itoa(enable))
	}
	// The disable comment ends a range at once (with the enable comment
	// of the range still null), so the eslint-enable comment starts no
	// range.
	if want := []string{"Eslint:1-1", "Eslint:3--1", "Flow:6-6"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %v, want %v", got, want)
	}
	if ranges := findProgramSuppressions(comments, nil, false); len(ranges) != 0 {
		t.Errorf("without rule names or flow suppressions: %d ranges", len(ranges))
	}
}

func TestRules_has_a_rule_per_error_category(t *testing.T) {
	if len(Rules) != 26 {
		t.Errorf("%d rules, want 26", len(Rules))
	}
	for _, name := range []string{"react-hooks/syntax", "react-hooks/todo", "react-hooks/unsupported-syntax", "react-hooks/immutability"} {
		if Rules[name] == nil {
			t.Errorf("missing %s", name)
		}
	}
}
