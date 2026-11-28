package linter

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// optionRules are the rules of ESLint's tests of inline configurations
// with options (tests/lib/linter/linter.js, "when evaluating code with
// comments to enable rules" and "when evaluating code with invalid
// comments to enable rules").
var optionRules = map[string]*Rule{
	"no-alert": {
		Meta:   RuleMeta{Schema: json.RawMessage(`[]`)},
		Create: func(*RuleContext) Listeners { return Listeners{} },
	},
	"my-rule": {
		Meta: RuleMeta{Schema: json.RawMessage(`[{"type": "string"}]`)},
		Create: func(ctx *RuleContext) Listeners {
			message := "option not provided"
			if s, ok := ctx.Option(0).(string); ok {
				message = s
			}
			return Listeners{"Program": func(n ast.Node) { ctx.Report(ReportDescriptor{Node: n, Message: message}) }}
		},
	},
	"requires-option": {
		Meta: RuleMeta{Schema: json.RawMessage(`{"type": "array", "items": [{"type": "string"}], "minItems": 1}`)},
		Create: func(ctx *RuleContext) Listeners {
			message, _ := ctx.Option(0).(string)
			return Listeners{"Identifier": func(n ast.Node) { ctx.Report(ReportDescriptor{Node: n, Message: message}) }}
		},
	},
	"rule-with-invalid-schema": {
		Meta:   RuleMeta{Schema: json.RawMessage(`true`)},
		Create: func(*RuleContext) Listeners { return Listeners{} },
	},
	"with-defaults": {
		Meta: RuleMeta{
			Schema:             json.RawMessage(`[{"type": "object", "properties": {"b": {"type": "string"}, "a": {"type": "number"}, "c": {"default": "schema"}}, "additionalProperties": false}]`),
			DefaultOptions:     []any{map[string]any{"b": "x", "a": 1.0}},
			DefaultOptionsJSON: json.RawMessage(`[{"b": "x", "a": 1}]`),
		},
		Create: func(ctx *RuleContext) Listeners {
			data, _ := json.Marshal(ctx.Options)
			return Listeners{"Program": func(n ast.Node) { ctx.Report(ReportDescriptor{Node: n, Message: string(data)}) }}
		},
	},
}

func optionConfig(rules ...ConfiguredRule) *Config {
	return &Config{
		LanguageOptions: LanguageOptions{EcmaVersion: LatestEcmaVersion, SourceType: "module"},
		RuleDefinition:  func(id string) *Rule { return optionRules[id] },
		Rules:           rules,
	}
}

type severityMsg struct {
	RuleID   string
	Severity int
	Message  string
	Line     int
	Column   int
	EndLine  int
	EndCol   int
}

func severityMessages(r *Result) []severityMsg {
	var out []severityMsg
	for _, m := range r.Messages {
		out = append(out, severityMsg{m.RuleID, m.Severity, m.Message, m.Line, m.Column, m.EndLine, m.EndColumn})
	}
	return out
}

func TestVerify_reports_inline_options_that_violate_the_rule_schema(t *testing.T) {
	// "should report a violation when the config violates a rule's schema"
	result := verify(t, "/* eslint no-alert: [error, {nonExistentPropertyName: true}]*/", optionConfig())
	want := []severityMsg{{"no-alert", 2, "Inline configuration for rule \"no-alert\" is invalid:\n\tValue [{\"nonExistentPropertyName\":true}] should NOT have more than 0 items.\n", 1, 1, 1, 63}}
	if got := severityMessages(result); !reflect.DeepEqual(got, want) {
		t.Errorf("messages %+v\nwant %+v", got, want)
	}
}

func TestVerify_validates_the_configured_options_of_a_rule_that_was_off(t *testing.T) {
	// "should validate and use originally configured options when
	// /*eslint*/ comment enables rule that was set to 'off' in the
	// configuration"
	config := optionConfig(
		ConfiguredRule{ID: "my-rule", Severity: 0, Options: []any{true}},
		ConfiguredRule{ID: "requires-option", Severity: 0, Options: []any{"Don't use identifier"}},
	)
	result := verify(t, "/*eslint my-rule: ['warn'], requires-option: 'warn' */ foo;", config)
	got := severityMessages(result)
	if len(got) != 2 || got[0].RuleID != "my-rule" || got[0].Severity != 2 ||
		got[0].Message != "Inline configuration for rule \"my-rule\" is invalid:\n\tValue true should be string.\n" ||
		got[1].RuleID != "requires-option" || got[1].Severity != 1 || got[1].Message != "Don't use identifier" {
		t.Errorf("messages %+v", got)
	}
}

func TestVerify_does_not_validate_again_the_options_of_a_rule_that_is_on(t *testing.T) {
	// A comment with only a severity keeps the configured options; ESLint
	// validated them with the configuration.
	config := optionConfig(ConfiguredRule{ID: "my-rule", Severity: 2, Options: []any{true}})
	result := verify(t, "/*eslint my-rule: 'warn' */", config)
	if got := severityMessages(result); len(got) != 1 || got[0].RuleID != "my-rule" || got[0].Severity != 1 || got[0].Message != "option not provided" {
		t.Errorf("messages %+v", got)
	}
}

func TestVerify_throws_for_a_rule_with_an_invalid_schema_in_a_comment(t *testing.T) {
	// "should throw an error if a rule with invalid `meta.schema` is
	// enabled in a configuration comment"
	_, err := (&Linter{}).Verify("/* eslint rule-with-invalid-schema: 2 */", optionConfig(), VerifyOptions{})
	want := "Error while processing options validation schema of rule 'rule-with-invalid-schema': Rule's `meta.schema` must be an array or object"
	if err == nil || err.Error() != want {
		t.Errorf("err %v", err)
	}
}

func TestNormalizeRuleOptions_reports_ESLints_configuration_error(t *testing.T) {
	// "should throw an error if a rule with invalid `meta.schema` is
	// enabled in the configuration" and the message of an invalid
	// configuration (lib/config/config.js validateRulesConfig), as the
	// installed ESLint gives it for this rule: ajv assigns the default of
	// "c" before it checks the properties, and the message shows the
	// object as it is after the validation.
	if _, err := NormalizeRuleOptions("rule-with-invalid-schema", optionRules["rule-with-invalid-schema"], nil); err == nil ||
		err.Error() != "Error while processing options validation schema of rule 'rule-with-invalid-schema': Rule's `meta.schema` must be an array or object" {
		t.Errorf("err %v", err)
	}
	_, err := NormalizeRuleOptions("with-defaults", optionRules["with-defaults"], []any{map[string]any{"d": 1.0}})
	want := "Key \"rules\": Key \"with-defaults\":\n" +
		"\tValue {\"b\":\"x\",\"a\":1,\"d\":1,\"c\":\"schema\"} should NOT have additional properties.\n" +
		"\t\tUnexpected property \"d\". Expected properties: \"b\", \"a\", \"c\".\n"
	if err == nil || err.Error() != want {
		t.Errorf("err %v\nwant %s", err, want)
	}
	if got := InlineConfigProblem("with-defaults", err); got != "Inline configuration for rule \"with-defaults\" is invalid:\n"+
		"\tValue {\"b\":\"x\",\"a\":1,\"d\":1,\"c\":\"schema\"} should NOT have additional properties.\n"+
		"\t\tUnexpected property \"d\". Expected properties: \"b\", \"a\", \"c\".\n" {
		t.Errorf("inline problem %q", got)
	}
}

func TestNormalizeRuleOptions_merges_default_options_and_assigns_schema_defaults(t *testing.T) {
	rule := optionRules["with-defaults"]
	options := []any{map[string]any{"a": 2.0}}
	got, err := NormalizeRuleOptions("with-defaults", rule, options)
	if err != nil {
		t.Fatal(err)
	}
	want := []any{map[string]any{"a": 2.0, "b": "x", "c": "schema"}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("options %v, want %v", got, want)
	}
	if !reflect.DeepEqual(options, []any{map[string]any{"a": 2.0}}) || !reflect.DeepEqual(rule.Meta.DefaultOptions, []any{map[string]any{"b": "x", "a": 1.0}}) {
		t.Errorf("the options or the defaults changed: %v %v", options, rule.Meta.DefaultOptions)
	}
	// ESLint's rule gets [{"b":"y","a":1,"c":"schema"}]; the rule here
	// encodes the options with Go's key order.
	result := verify(t, "/* eslint with-defaults: [2, {b: 'y'}] */", optionConfig())
	if got := severityMessages(result); len(got) != 1 || got[0].Message != `[{"a":1,"b":"y","c":"schema"}]` {
		t.Errorf("messages %+v", got)
	}
}

func TestNormalizeRuleOptions_without_a_schema_allows_no_options(t *testing.T) {
	rule := &Rule{Create: func(*RuleContext) Listeners { return Listeners{} }}
	if _, err := NormalizeRuleOptions("r", rule, nil); err != nil {
		t.Error(err)
	}
	_, err := NormalizeRuleOptions("r", rule, []any{1.0})
	if err == nil || !strings.Contains(err.Error(), "Value [1] should NOT have more than 0 items.") {
		t.Errorf("err %v", err)
	}
	unchecked := &Rule{Meta: RuleMeta{Schema: json.RawMessage(`false`)}}
	if got, err := NormalizeRuleOptions("r", unchecked, []any{"any", 2.0}); err != nil || !reflect.DeepEqual(got, []any{"any", 2.0}) {
		t.Errorf("schema false: %v %v", got, err)
	}
}
