package linter

import "testing"

func TestVerify_does_not_run_a_defined_rule_without_an_implementation_that_a_directive_turns_on(t *testing.T) {
	unported := &Rule{Meta: RuleMeta{Type: "layout"}}
	config := &Config{
		LanguageOptions: LanguageOptions{EcmaVersion: 2026, SourceType: "module"},
		RuleDefinition: func(id string) *Rule {
			if id == "unported" {
				return unported
			}
			return nil
		},
	}
	result, err := (&Linter{}).Verify("/* eslint unported: \"error\" */\nexport const a = 1;\n", config, VerifyOptions{Filename: "a.js"})
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Messages) != 0 {
		t.Errorf("messages %+v", result.Messages)
	}
}
