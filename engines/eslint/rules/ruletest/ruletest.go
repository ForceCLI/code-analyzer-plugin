// Package ruletest runs the cases of a rule's tests, extracted from the
// upstream tests with the messages upstream reports for each
// (generate/extract-rule-cases.js), through the Go linter and compares the
// messages.
package ruletest

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree"
)

// File is a file written by generate/extract-rule-cases.js.
type File struct {
	Rule    string `json:"rule"`
	Skipped int    `json:"skipped"`
	Cases   []Case `json:"cases"`
}

// Case is a valid or invalid case of a rule test.
type Case struct {
	Valid        bool   `json:"valid"`
	Name         string `json:"name"`
	Code         string `json:"code"`
	Options      []any  `json:"options"`
	EcmaVersion  any    `json:"ecmaVersion"`
	SourceType   string `json:"sourceType"`
	JSX          bool   `json:"jsx"`
	GlobalReturn bool   `json:"globalReturn"`
	// ImpliedStrict is parserOptions.ecmaFeatures.impliedStrict.
	ImpliedStrict bool      `json:"impliedStrict"`
	Globals       []Global  `json:"globals"`
	Messages      []Message `json:"messages"`
	// Parser "babel" parses the case as code analyzer's LWC configuration
	// parses JavaScript (generate/extract-plugin-rule-cases.js).
	Parser   string         `json:"parser"`
	Filename string         `json:"filename"`
	Settings map[string]any `json:"settings"`
	// Error is the first line of the error ESLint throws for the case.
	Error string `json:"error"`
}

// Global is a configured global of a case, with its value as a string.
type Global struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Message is a message ESLint reported for a case.
type Message struct {
	RuleID      *string      `json:"ruleId"`
	Fatal       bool         `json:"fatal"`
	Message     string       `json:"message"`
	Line        int          `json:"line"`
	Column      int          `json:"column"`
	EndLine     *int         `json:"endLine"`
	EndColumn   *int         `json:"endColumn"`
	Fix         *Fix         `json:"fix"`
	Suggestions []Suggestion `json:"suggestions"`
}

// Fix is a fix of a message or suggestion.
type Fix struct {
	Range [2]int `json:"range"`
	Text  string `json:"text"`
}

// Suggestion is a suggestion of a message.
type Suggestion struct {
	Desc string `json:"desc"`
	Fix  *Fix   `json:"fix"`
}

// Load reads a file of cases.
func Load(t *testing.T, path string) File {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// unusedDisableDirectives is the reportUnusedDisableDirectives setting the
// cases of a rule were recorded with: ESLint's default, "warn", for the
// core rules (generate/extract-rule-cases.js), and "off" for the rules of
// plugins, whose extractors set it.
func unusedDisableDirectives(ruleName string) string {
	if strings.Contains(ruleName, "/") {
		return "off"
	}
	return "warn"
}

// Verify runs a case through the linter with the rule and returns its
// messages in the form of the recorded ones.
func Verify(t *testing.T, ruleName string, c Case) ([]Message, error) {
	rule, ok := eslint.LinterRule(ruleName)
	if !ok || rule.Create == nil {
		t.Fatalf("rule %s is not ported", ruleName)
	}
	sourceType := c.SourceType
	ecmaVersion := linter.LatestEcmaVersion
	if v, ok := c.EcmaVersion.(float64); ok {
		ecmaVersion = int(v)
		if ecmaVersion < 2015 && ecmaVersion > 5 {
			ecmaVersion += 2009
		}
	}
	// ESLint validates the options against the rule's schema, which
	// assigns the schema's defaults.
	options, err := linter.NormalizeRuleOptions(ruleName, rule, c.Options)
	if err != nil {
		return nil, err
	}
	config := &linter.Config{
		Rules: []linter.ConfiguredRule{{ID: ruleName, Severity: 2, Options: options}},
		LanguageOptions: linter.LanguageOptions{
			EcmaVersion:   ecmaVersion,
			SourceType:    sourceType,
			Parser:        estree.Options{JSX: c.JSX, SourceType: sourceType, GlobalReturn: c.GlobalReturn && sourceType != "module", Flavor: estree.FlavorESTree},
			ParserOptions: map[string]any{"ecmaFeatures": map[string]any{"jsx": c.JSX, "globalReturn": c.GlobalReturn, "impliedStrict": c.ImpliedStrict}},
		},
		ReportUnusedDisableDirectives: unusedDisableDirectives(ruleName),
		RuleDefinition: func(id string) *linter.Rule {
			if id == ruleName {
				return rule
			}
			// ESLint's Linter has every core rule, which directive
			// comments in a case can turn on; a rule the port has not
			// ported is defined and does not run.
			if !strings.Contains(id, "/") {
				if core, ok := eslint.LinterRule(id); ok {
					return core
				}
			}
			return nil
		},
	}
	switch c.Parser {
	case "css":
		// code analyzer's SLDS CSS element: @eslint/css with tolerant
		// parsing (generate/extract-slds-rule-cases.js).
		config.LanguageOptions = linter.LanguageOptions{Language: linter.LanguageCSS}
	case "html":
		// code analyzer's SLDS HTML element: @html-eslint/parser.
		config.LanguageOptions = linter.LanguageOptions{Language: linter.LanguageHTML, EcmaVersion: 2021, SourceType: "module", ParserName: "@html-eslint/parser"}
	}
	if c.Parser == "babel" {
		config.LanguageOptions.SourceType = "module"
		config.LanguageOptions.Parser = estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"}
		config.LanguageOptions.ParserName = "@babel/eslint-parser"
	}
	config.Settings = c.Settings
	for _, g := range c.Globals {
		config.LanguageOptions.Globals = append(config.LanguageOptions.Globals, scope.Global{Name: g.Name, Value: g.Value})
	}
	filename := "test.js"
	switch c.Parser {
	case "css":
		filename = "test.css"
	case "html":
		filename = "test.html"
	}
	if c.Filename != "" {
		filename = c.Filename
	}
	l := &linter.Linter{}
	result, err := l.Verify(c.Code, config, linter.VerifyOptions{Filename: filename})
	if err != nil {
		return nil, err
	}
	var messages []Message
	for _, m := range result.Messages {
		var ruleID *string
		if m.RuleID != "" {
			id := m.RuleID
			ruleID = &id
		}
		msg := Message{RuleID: ruleID, Fatal: m.Fatal, Message: m.Message, Line: m.Line, Column: m.Column, Suggestions: []Suggestion{}}
		if m.HasEnd {
			msg.EndLine, msg.EndColumn = &m.EndLine, &m.EndColumn
		}
		if m.Fix != nil {
			msg.Fix = &Fix{Range: m.Fix.Range, Text: m.Fix.Text}
		}
		for _, s := range m.Suggestions {
			msg.Suggestions = append(msg.Suggestions, Suggestion{Desc: s.Desc, Fix: &Fix{Range: s.Fix.Range, Text: s.Fix.Text}})
		}
		messages = append(messages, msg)
	}
	return messages, nil
}

// Run checks every case of a file. Cases that ESLint could not parse are
// checked only for a parsing error, since the parsers' messages differ.
// Cases with a documented difference from upstream are checked against
// the difference (CheckDifference).
func Run(t *testing.T, path string, differences ...Difference) {
	f := Load(t, path)
	for i, c := range f.Cases {
		name := fmt.Sprintf("%d %s", i, c.Name)
		if c.Name == "" {
			name = fmt.Sprintf("%d %q", i, truncate(c.Code, 60))
		}
		t.Run(name, func(t *testing.T) {
			got, err := Verify(t, f.Rule, c)
			if d := FindDifference(differences, path, c); d != nil {
				CheckDifference(t, c, d, got, err)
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

func jsonOf(v any) string {
	data, _ := json.Marshal(v)
	return string(data)
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) > n {
		return string(r[:n]) + "..."
	}
	return s
}
