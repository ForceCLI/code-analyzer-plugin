package eslint

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree"
)

type inlineOptionMessage struct {
	RuleID    *string `json:"ruleId"`
	Severity  int     `json:"severity"`
	Message   string  `json:"message"`
	Fatal     bool    `json:"fatal"`
	Line      int     `json:"line"`
	Column    int     `json:"column"`
	EndLine   int     `json:"endLine"`
	EndColumn int     `json:"endColumn"`
}

type inlineOptionCase struct {
	Rule     string                `json:"rule"`
	Code     string                `json:"code"`
	Messages []inlineOptionMessage `json:"messages"`
	Error    string                `json:"error"`
	Received *string               `json:"received"`
}

// verifyWithRecordingRule lints code with the catalog's definition of a
// rule whose create function records the options it receives.
func verifyWithRecordingRule(t *testing.T, ruleName, code string) ([]inlineOptionMessage, []any, bool, error) {
	t.Helper()
	rule, ok := LinterRule(ruleName)
	if !ok {
		t.Fatalf("no rule %s", ruleName)
	}
	recording := *rule
	// The recording has context.options, before the defaultOptions of
	// rules made with typescript-eslint's RuleCreator are merged.
	recording.DefaultOptions = nil
	var received []any
	ran := false
	recording.Create = func(ctx *linter.RuleContext) linter.Listeners {
		received, ran = ctx.Options, true
		return linter.Listeners{}
	}
	config := &linter.Config{
		LanguageOptions: linter.LanguageOptions{
			EcmaVersion: linter.LatestEcmaVersion,
			SourceType:  "module",
			Parser:      estree.Options{SourceType: "module", Flavor: estree.FlavorESTree},
		},
		ReportUnusedDisableDirectives: "off",
		RuleDefinition: func(id string) *linter.Rule {
			if id == ruleName {
				return &recording
			}
			return nil
		},
	}
	result, err := (&linter.Linter{}).Verify(code, config, linter.VerifyOptions{})
	if err != nil {
		return nil, nil, false, err
	}
	var messages []inlineOptionMessage
	for _, m := range result.Messages {
		var ruleID *string
		if m.RuleID != "" {
			id := m.RuleID
			ruleID = &id
		}
		messages = append(messages, inlineOptionMessage{RuleID: ruleID, Severity: m.Severity, Message: m.Message, Fatal: m.Fatal,
			Line: m.Line, Column: m.Column, EndLine: m.EndLine, EndColumn: m.EndColumn})
	}
	return messages, received, ran, nil
}

func jsonRoundTrip(t *testing.T, v any) any {
	t.Helper()
	data, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var result any
	if err := json.Unmarshal(data, &result); err != nil {
		t.Fatal(err)
	}
	return result
}

// TestInlineConfig_validates_rule_options_as_ESLint compares the messages
// of /* eslint <rule>: [2, ...options] */ comments and the options the
// rule receives with those of the installed ESLint 9.39.5
// (testdata/inline_rule_option_cases.json, recorded by
// linter/generate/record-rule-option-validation.js) for a sample of
// accepted and rejected option lists of every rule of the catalog.
func TestInlineConfig_validates_rule_options_as_ESLint(t *testing.T) {
	data, err := os.ReadFile(testDataPath(t, "inline_rule_option_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []inlineOptionCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	invalid := 0
	for _, c := range cases {
		messages, received, ran, err := verifyWithRecordingRule(t, c.Rule, c.Code)
		if c.Error != "" {
			if err == nil || strings.SplitN(err.Error(), "\n", 2)[0] != c.Error {
				t.Errorf("%s: ESLint throws %q, got %v", c.Code, c.Error, err)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", c.Code, err)
			continue
		}
		if len(c.Messages) > 0 {
			invalid++
		}
		if (len(messages) > 0 || len(c.Messages) > 0) && !reflect.DeepEqual(messages, c.Messages) {
			got, _ := json.Marshal(messages)
			want, _ := json.Marshal(c.Messages)
			t.Errorf("%s:\n got %s\nwant %s", c.Code, got, want)
		}
		if ran != (c.Received != nil) {
			t.Errorf("%s: the rule ran: %v, want %v", c.Code, ran, c.Received != nil)
			continue
		}
		if c.Received != nil {
			var want any
			if err := json.Unmarshal([]byte(*c.Received), &want); err != nil {
				t.Fatal(err)
			}
			if got := jsonRoundTrip(t, received); !reflect.DeepEqual(got, want) {
				gotJSON, _ := json.Marshal(got)
				t.Errorf("%s: options %s, want %s", c.Code, gotJSON, *c.Received)
			}
		}
	}
	if len(cases) < 1500 || invalid < 500 {
		t.Errorf("%d cases, %d with an invalid configuration", len(cases), invalid)
	}
}

// ESLint validates the options of every rule that is on in a file's
// configuration and throws for invalid ones. The engine validates only
// the options of the rules that run, which is the same as long as the
// base configuration's options are valid for every file.
func TestBaseConfig_rule_options_match_the_rule_schemas(t *testing.T) {
	files := []string{"a.js", "a.jsx", "a.cjs", "a.mjs", "a.ts", "a.tsx"}
	checked := 0
	for mask := 0; mask < 32; mask++ {
		config := defaultConfigForTesting(t)
		config.DisableJavaScriptBaseConfig = mask&1 != 0
		config.DisableLWCBaseConfig = mask&2 != 0
		config.DisableSLDSBaseConfig = mask&4 != 0
		config.DisableTypeScriptBaseConfig = mask&8 != 0
		config.DisableReactBaseConfig = mask&16 != 0
		elements := createBaseConfigArray(config)
		for _, file := range files {
			entries, _ := calculateRulesForFile(elements, file)
			for name, entry := range entries {
				rule := ruleDefinition(name)
				if rule == nil || entry.Severity == 0 {
					continue
				}
				var options []any
				for _, raw := range entry.Options {
					var v any
					if err := json.Unmarshal(raw, &v); err != nil {
						t.Fatal(err)
					}
					options = append(options, v)
				}
				checked++
				if _, err := linter.NormalizeRuleOptions(name, rule, options); err != nil {
					t.Errorf("%s in %s with flags %05b: %v", name, file, mask, err)
				}
			}
		}
	}
	if checked < 1000 {
		t.Errorf("%d rule entries checked", checked)
	}
}

// The inline configuration with invalid options of a selected rule is a
// violation of that rule, at the comment, with ESLint's message (recorded
// in testdata/inline_rule_option_cases.json).
func TestRunRules_reports_an_inline_configuration_with_invalid_options(t *testing.T) {
	folder := t.TempDir()
	file := filepath.Join(folder, "a.js")
	code := "/* eslint camelcase: [2,{\"properties\":12345}] */\nfoo;\n" +
		"/* eslint no-unused-vars: [2,{\"vars\":12345}] */\n"
	if err := os.WriteFile(file, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results := runEngine(t, engine, []string{"camelcase", "no-unused-vars"}, runOptions(t, newWorkspace(folder)))
	want := []engineapi.Violation{
		violationAt(file, "camelcase", "Inline configuration for rule \"camelcase\" is invalid:\n\tValue 12345 should be equal to one of the allowed values.\n", 1, 1, 1, 49),
		violationAt(file, "no-unused-vars", "Inline configuration for rule \"no-unused-vars\" is invalid:\n"+
			"\tValue {\"vars\":12345} should be equal to one of the allowed values.\n"+
			"\tValue 12345 should be equal to one of the allowed values.\n"+
			"\tValue {\"vars\":12345} should match exactly one schema in oneOf.\n", 3, 1, 3, 48),
	}
	if !reflect.DeepEqual(results.Violations, want) {
		t.Errorf("violations %s", violationsJSON(results.Violations))
	}
}

func TestCatalog_rule_option_schemas_compile(t *testing.T) {
	for _, info := range Catalog() {
		rule, _ := LinterRule(info.Name)
		if err := linter.ValidateRuleSchema(info.Name, rule); err != nil {
			t.Errorf("%s: %v", info.Name, err)
		}
	}
}
