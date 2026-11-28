package ruletest

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// TSFile is a file written by generate/extract-tseslint-rule-cases.js.
type TSFile struct {
	Rule           string         `json:"rule"`
	Skipped        int            `json:"skipped"`
	SkippedReasons map[string]int `json:"skippedReasons"`
	Cases          []TSCase       `json:"cases"`
}

// TSCase is a case of a typescript-eslint rule test, parsed with
// @typescript-eslint/parser and ParserOptions.
type TSCase struct {
	Case
	// ParserOptions are languageOptions.parserOptions of the case: code
	// analyzer's TypeScript parser options, without projectService,
	// overridden by those of the test.
	ParserOptions map[string]any `json:"parserOptions"`
}

// LoadTS reads a file of TypeScript cases.
func LoadTS(t *testing.T, path string) TSFile {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f TSFile
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// TSLanguageOptions returns the language options with which ESLint lints a
// case with @typescript-eslint/parser: typescript-estree's flavor, JSX by
// the file's extension (never for .ts, .mts and .cts, always for .tsx, and
// by ecmaFeatures.jsx for others), and the case's parser options.
func TSLanguageOptions(c TSCase) linter.LanguageOptions {
	sourceType, _ := c.ParserOptions["sourceType"].(string)
	if sourceType == "" {
		sourceType = "module"
	}
	ecmaFeatures, _ := c.ParserOptions["ecmaFeatures"].(map[string]any)
	jsx, _ := ecmaFeatures["jsx"].(bool)
	globalReturn, _ := ecmaFeatures["globalReturn"].(bool)
	switch strings.ToLower(filepath.Ext(c.Filename)) {
	case ".ts", ".mts", ".cts":
		jsx = false
	case ".tsx":
		jsx = true
	}
	options := linter.LanguageOptions{
		EcmaVersion:   linter.LatestEcmaVersion,
		SourceType:    "module",
		Parser:        estree.Options{TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: sourceType, JSX: jsx, GlobalReturn: globalReturn && sourceType != "module"},
		ParserName:    "typescript-eslint/parser",
		ParserOptions: c.ParserOptions,
	}
	for _, g := range c.Globals {
		options.Globals = append(options.Globals, scope.Global{Name: g.Name, Value: g.Value})
	}
	return options
}

// analyzeTSScope runs @typescript-eslint/scope-manager with the case's
// parser options, including `lib`, which linter.AnalyzeScope does not read.
func analyzeTSScope(program *ast.Program, options *linter.LanguageOptions) (*scope.ScopeManager, error) {
	libs, ok := options.ParserOptions["lib"].([]any)
	if !ok {
		return linter.AnalyzeScope(program, options)
	}
	ecmaFeatures, _ := options.ParserOptions["ecmaFeatures"].(map[string]any)
	globalReturn, _ := ecmaFeatures["globalReturn"].(bool)
	impliedStrict, _ := ecmaFeatures["impliedStrict"].(bool)
	tsOptions := scope.TSOptions{GlobalReturn: globalReturn, ImpliedStrict: impliedStrict, SourceType: options.Parser.SourceType}
	if pragma, ok := options.ParserOptions["jsxPragma"]; ok {
		name, _ := pragma.(string)
		tsOptions.JSXPragma = &name
	}
	if fragment, ok := options.ParserOptions["jsxFragmentName"].(string); ok {
		tsOptions.JSXFragmentName = fragment
	}
	tsOptions.Lib = []string{}
	for _, l := range libs {
		if s, ok := l.(string); ok {
			tsOptions.Lib = append(tsOptions.Lib, strings.ToLower(s))
		}
	}
	return scope.AnalyzeTS(program, tsOptions)
}

// CreateFunc creates the listeners of a rule for a file.
type CreateFunc = func(*linter.RuleContext) linter.Listeners

// VerifyTS runs a TypeScript case through the linter with the rule and
// returns its messages in the form of the recorded ones. A non-nil create
// replaces the registered implementation of the rule; the metadata comes
// from the catalog.
func VerifyTS(t *testing.T, ruleName string, create CreateFunc, c TSCase) ([]Message, error) {
	rule, ok := eslint.LinterRule(ruleName)
	if ok && create != nil {
		withCreate := *rule
		withCreate.Create = create
		rule = &withCreate
	}
	if !ok || rule.Create == nil {
		t.Fatalf("rule %s is not ported", ruleName)
	}
	// ESLint validates the options against the rule's schema, which
	// assigns the schema's defaults.
	options, err := linter.NormalizeRuleOptions(ruleName, rule, c.Options)
	if err != nil {
		return nil, err
	}
	config := &linter.Config{
		Rules:                         []linter.ConfiguredRule{{ID: ruleName, Severity: 2, Options: options}},
		LanguageOptions:               TSLanguageOptions(c),
		ReportUnusedDisableDirectives: "off",
		Settings:                      c.Settings,
		RuleDefinition: func(id string) *linter.Rule {
			if id == ruleName {
				return rule
			}
			if !strings.Contains(id, "/") {
				if core, ok := eslint.LinterRule(id); ok && core.Create != nil {
					return core
				}
			}
			return nil
		},
	}
	filename := c.Filename
	if filename == "" {
		filename = "file.ts"
	}
	l := &linter.Linter{AnalyzeScope: analyzeTSScope}
	result, err := l.Verify(c.Code, config, linter.VerifyOptions{Filename: filename})
	if err != nil {
		return nil, err
	}
	return messagesOf(result.Messages), nil
}

func messagesOf(messages []linter.Message) []Message {
	var out []Message
	for _, m := range messages {
		var ruleID *string
		if m.RuleID != "" {
			id := m.RuleID
			ruleID = &id
		}
		msg := Message{RuleID: ruleID, Fatal: m.Fatal, Message: m.Message, Line: m.Line, Column: m.Column, Suggestions: []Suggestion{}}
		if m.EndLine > 0 {
			msg.EndLine, msg.EndColumn = &m.EndLine, &m.EndColumn
		}
		if m.Fix != nil {
			msg.Fix = &Fix{Range: m.Fix.Range, Text: m.Fix.Text}
		}
		for _, s := range m.Suggestions {
			msg.Suggestions = append(msg.Suggestions, Suggestion{Desc: s.Desc, Fix: &Fix{Range: s.Fix.Range, Text: s.Fix.Text}})
		}
		out = append(out, msg)
	}
	return out
}

// TSSkip is a recorded case that a test does not check, with the reason.
type TSSkip struct {
	// File is the path of the file of recorded cases, as RunTS gets it.
	File string `json:"file"`
	Code string `json:"code"`
	// Options, when set, selects the case with these options.
	Options []any  `json:"options,omitempty"`
	Reason  string `json:"reason"`
}

func findTSSkip(skips []TSSkip, file string, c Case) *TSSkip {
	for i, s := range skips {
		if s.Code != c.Code || !strings.HasSuffix(file, s.File) {
			continue
		}
		if s.Options != nil && jsonOf(s.Options) != jsonOf(c.Options) {
			continue
		}
		return &skips[i]
	}
	return nil
}

// RunTS checks every case of a file of TypeScript cases, as Run does,
// except the skipped ones. A non-nil create replaces the registered
// implementation of the rule.
func RunTS(t *testing.T, path string, create CreateFunc, skips []TSSkip, differences ...Difference) {
	f := LoadTS(t, path)
	for i, c := range f.Cases {
		name := fmt.Sprintf("%d %s", i, c.Name)
		if c.Name == "" {
			name = fmt.Sprintf("%d %q", i, truncate(c.Code, 60))
		}
		t.Run(name, func(t *testing.T) {
			if s := findTSSkip(skips, path, c.Case); s != nil {
				t.Skip(s.Reason)
			}
			got, err := VerifyTS(t, f.Rule, create, c)
			if d := FindDifference(differences, path, c.Case); d != nil {
				CheckDifference(t, c.Case, d, got, err)
				return
			}
			if c.Error != "" {
				if err == nil || strings.SplitN(err.Error(), "\n", 2)[0] != c.Error {
					t.Errorf("code %q: ESLint throws %q, got %v", c.Code, c.Error, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("Verify: %v", err)
			}
			want := c.Messages
			if want == nil {
				want = []Message{}
			}
			if got == nil {
				got = []Message{}
			}
			if len(want) == 1 && want[0].Fatal {
				if len(got) != 1 || !got[0].Fatal {
					t.Errorf("code %q: ESLint reports %q, got %s", c.Code, want[0].Message, jsonOf(got))
				}
				return
			}
			if !reflect.DeepEqual(jsonOf(got), jsonOf(want)) {
				t.Errorf("code %q options %s:\n got %s\nwant %s", c.Code, jsonOf(c.Options), jsonOf(got), jsonOf(want))
			}
		})
	}
}
