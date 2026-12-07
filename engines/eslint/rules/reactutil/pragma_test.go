package reactutil

import (
	"testing"

	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// pragmasOf lints code with a rule that calls GetFromContext twice, as rules
// do for each node they check, and returns both results.
func pragmasOf(t *testing.T, code string, settings map[string]any) [2]string {
	t.Helper()
	var got [2]string
	rule := &linter.Rule{Create: func(ctx *linter.RuleContext) linter.Listeners {
		return linter.Listeners{"Program": func(ast.Node) {
			got[0] = GetFromContext(ctx)
			got[1] = GetFromContext(ctx)
		}}
	}}
	config := &linter.Config{
		Rules: []linter.ConfiguredRule{{ID: "pragma", Severity: 2}},
		LanguageOptions: linter.LanguageOptions{
			EcmaVersion: linter.LatestEcmaVersion,
			SourceType:  "module",
			Parser:      estree.Options{JSX: true, SourceType: "module", Flavor: estree.FlavorESTree},
		},
		Settings: settings,
		RuleDefinition: func(id string) *linter.Rule {
			if id == "pragma" {
				return rule
			}
			return nil
		},
	}
	result, err := (&linter.Linter{}).Verify(code, config, linter.VerifyOptions{Filename: "test.js"})
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range result.Messages {
		if m.Fatal {
			t.Fatalf("parsing %q: %s", code, m.Message)
		}
	}
	return got
}

// The expected pragmas are what eslint-plugin-react 7.37.5's
// pragma.getFromContext returns.
func TestGetFromContext_reads_the_first_jsx_comment_then_settings(t *testing.T) {
	preact := map[string]any{"react": map[string]any{"pragma": "Preact"}}
	for _, c := range []struct {
		name     string
		code     string
		settings map[string]any
		want     string
	}{
		{"default", "var a = <div />;", nil, "React"},
		{"settings", "var a = <div />;", preact, "Preact"},
		{"comment", "/** @jsx Foo */\nvar a = <div />;", nil, "Foo"},
		{"comment before settings", "/** @jsx Foo */\nvar a = <div />;", preact, "Foo"},
		{"object of a member", "/** @jsx Foo.h */\nvar a = <div />;", nil, "Foo"},
		{"first comment", "// other\n/* @jsx First */\n/* @jsx Second */\nvar a = <div />;", nil, "First"},
		{"line comment", "// @jsx\tLine\nvar a = <div />;", nil, "Line"},
		{"@jsx without a name after it", "/** @jsxRuntime automatic */\nvar a = <div />;", preact, "Preact"},
		{"comment naming no identifier", "/** @jsx .h */\nvar a = <div />;", preact, "React"},
		{"invalid settings", "var a = <div />;", map[string]any{"react": map[string]any{"pragma": "a-b"}}, "React"},
	} {
		t.Run(c.name, func(t *testing.T) {
			got := pragmasOf(t, c.code, c.settings)
			if got[0] != c.want || got[1] != c.want {
				t.Errorf("GetFromContext = %q, %q, want %q", got[0], got[1], c.want)
			}
		})
	}
}
