package ajv

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

func mustParse(t *testing.T, text string) any {
	t.Helper()
	v, err := ParseJSON([]byte(text))
	if err != nil {
		t.Fatalf("%s: %v", text, err)
	}
	return v
}

func mustStringify(v any) string {
	s, ok := Stringify(v)
	if !ok {
		return "<undefined>"
	}
	return s
}

func field(v any, key string) any {
	x, _ := v.(jsvalue.Object).Get(key)
	return x
}

// describeErrors gives the errors in the form of the recorded ones.
func describeErrors(errors []*Error) string {
	var lines []string
	for _, e := range errors {
		lines = append(lines, fmt.Sprintf("%s|%s|%s|%s", e.Keyword, e.Message, mustStringify(e.Params), mustStringify(e.Data)))
	}
	return strings.Join(lines, "\n")
}

// TestValidate_matches_ajv_on_the_rule_option_schemas compares the
// validation of option lists with the results of ajv 6.15.0 as ESLint
// 9.39.5 configures it, recorded by
// ../generate/record-rule-option-validation.js for the option schemas
// of every rule of the catalog: whether the list is valid, the errors
// (keyword, message, params, data) and the list after the validation,
// with the defaults ajv assigns.
func TestValidate_matches_ajv_on_the_rule_option_schemas(t *testing.T) {
	data, err := os.ReadFile("testdata/rule_option_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	rules := mustParse(t, string(data)).([]any)
	total, invalid := 0, 0
	for _, r := range rules {
		name := field(r, "rule").(string)
		schema := field(r, "schema")
		var validator *Validator
		if schema != nil {
			validator, err = Compile(schema)
			if err != nil {
				t.Errorf("%s: %v", name, err)
				continue
			}
		}
		for _, c := range field(r, "cases").([]any) {
			total++
			options := field(c, "options")
			wantValid := field(c, "valid").(bool)
			if !wantValid {
				invalid++
			}
			var wantErrors []string
			for _, e := range field(c, "errors").([]any) {
				wantErrors = append(wantErrors, fmt.Sprintf("%s|%s|%s|%s", field(e, "keyword"), field(e, "message"), mustStringify(field(e, "params")), field(e, "data")))
			}
			result, errors := options, []*Error(nil)
			if validator != nil {
				result, errors = validator.Validate(options)
			}
			got := describeErrors(errors)
			if (len(errors) == 0) != wantValid || got != strings.Join(wantErrors, "\n") {
				t.Errorf("%s %s:\n got valid=%v\n%s\nwant valid=%v\n%s", name, mustStringify(options), len(errors) == 0, got, wantValid, strings.Join(wantErrors, "\n"))
			}
			if s := mustStringify(result); s != field(c, "result").(string) {
				t.Errorf("%s %s: result %s, want %s", name, mustStringify(options), s, field(c, "result"))
			}
		}
	}
	t.Logf("%d cases, %d invalid", total, invalid)
	if total < 3000 || invalid < 1000 || total-invalid < 1000 {
		t.Errorf("%d cases, %d invalid", total, invalid)
	}
}

// TestValidate_schema_constructs checks each schema construct the port
// implements against ajv's results for it
// (testdata/construct_cases.json, written by
// ../generate/record-rule-option-validation.js).
func TestValidate_schema_constructs(t *testing.T) {
	data, err := os.ReadFile("testdata/construct_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range mustParse(t, string(data)).([]any) {
		name := field(c, "name").(string)
		value := field(c, "data")
		t.Run(name+" "+mustStringify(value), func(t *testing.T) {
			validator, err := Compile(field(c, "schema"))
			if err != nil {
				t.Fatal(err)
			}
			result, errors := validator.Validate(value)
			var want []string
			for _, e := range field(c, "errors").([]any) {
				want = append(want, fmt.Sprintf("%s|%s|%s|%s", field(e, "keyword"), field(e, "message"), mustStringify(field(e, "params")), field(e, "data")))
			}
			if got := describeErrors(errors); (len(errors) == 0) != field(c, "valid").(bool) || got != strings.Join(want, "\n") {
				t.Errorf("errors\n%s\nwant\n%s", got, strings.Join(want, "\n"))
			}
			if s := mustStringify(result); s != field(c, "result").(string) {
				t.Errorf("result %s, want %s", s, field(c, "result"))
			}
		})
	}
}

func TestCompile_rejects_keywords_it_does_not_implement(t *testing.T) {
	for _, schema := range []string{
		`{"type": "string", "format": "email"}`,
		`{"dependencies": {"a": ["b"]}}`,
		`{"type": "array", "contains": {"type": "string"}}`,
		`{"anyOf": [{"multipleOf": 2}]}`,
		`{"minimum": {"$data": "1/a"}}`,
	} {
		if _, err := Compile(mustParse(t, schema)); err == nil {
			t.Errorf("%s compiles", schema)
		}
	}
}

func TestCompile_reports_ajvs_compile_errors(t *testing.T) {
	for schema, want := range map[string]string{
		`{"minItems": "1"}`:                       "minItems must be number",
		`{"minimum": 0, "exclusiveMinimum": "x"}`: "exclusiveMinimum must be number or boolean",
		`{"pattern": "["}`:                        "Invalid regular expression: /[/: Unterminated character class",
	} {
		_, err := Compile(mustParse(t, schema))
		if err == nil || err.Error() != want {
			t.Errorf("%s: %v, want %s", schema, err, want)
		}
	}
}

func TestStringify_is_JSON_stringify(t *testing.T) {
	for _, c := range []struct {
		value any
		want  string
	}{
		{mustParse(t, `{"b": 1, "10": 2, "2": 3, "a": [1.5, null, "x\u0001\n"]}`), `{"2":3,"10":2,"b":1,"a":[1.5,null,"x\u0001\n"]}`},
		{[]any{jsvalue.Undefined, 1e21, -0.0}, `[null,1e+21,0]`},
		{jsvalue.Object{{Key: "u", Value: jsvalue.Undefined}, {Key: "r", Value: jsvalue.RegExp{Pattern: "a"}}}, `{"r":{}}`},
	} {
		if got, _ := Stringify(c.value); got != c.want {
			t.Errorf("%v: %s, want %s", c.value, got, c.want)
		}
	}
	if _, ok := Stringify(jsvalue.Undefined); ok {
		t.Error("undefined has a JSON text")
	}
}
