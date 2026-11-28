package eslint

// Tests transcribed from test/react-a11y.test.ts of the upstream engine.

import (
	"slices"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func TestDescribeRules_exposes_core_jsx_a11y_rules_with_React_tagging(t *testing.T) {
	descriptions := describe(t, createEngineFromPlugin(t, defaultConfigForTesting(t)), nil)
	for _, name := range []string{"jsx-a11y/alt-text", "jsx-a11y/anchor-has-content", "jsx-a11y/anchor-is-valid", "jsx-a11y/tabindex-no-positive"} {
		i := slices.IndexFunc(descriptions, func(d engineapi.RuleDescription) bool { return d.Name == name })
		if i < 0 {
			t.Errorf("%s is not described", name)
			continue
		}
		if !slices.Contains(descriptions[i].Tags, "React") {
			t.Errorf("%s tags = %v, want React among them", name, descriptions[i].Tags)
		}
	}
}

func TestDescribeRules_includes_all_A11y_tagged_rules_of_the_rule_mappings(t *testing.T) {
	descriptions := describe(t, createEngineFromPlugin(t, defaultConfigForTesting(t)), nil)
	var got []string
	for _, d := range descriptions {
		if slices.Contains(d.Tags, "A11y") {
			got = append(got, d.Name)
		}
	}
	var want []string
	for _, info := range loadCatalog().Rules {
		if info.RuleSet != "" && slices.Contains(info.Tags, "A11y") {
			want = append(want, info.Name)
		}
	}
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) || len(want) != 31 {
		t.Errorf("A11y rules = %v, want %v", got, want)
	}
}
