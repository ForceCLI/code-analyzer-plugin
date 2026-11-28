package ruletest

import (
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
)

// VerifyPluginCase runs a case recorded by
// generate/extract-react-rule-cases.js through the linter with the rule
// and returns its messages in the form of the recorded ones. It differs
// from Verify in two ways:
//
//   - Parser "typescript" parses the case as code analyzer parses
//     TypeScript files: typescript-estree's flavor, with JSX for every
//     extension other than .ts, .mts and .cts, and the parser options of
//     .tsx files (jsxPragma null).
//   - Directive comments in a case can turn on every ported rule of the
//     catalog, since the recording defines the plugin's rules.
func VerifyPluginCase(t *testing.T, ruleName string, c Case) ([]Message, error) {
	rule, ok := eslint.LinterRule(ruleName)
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
		ReportUnusedDisableDirectives: "off",
		RuleDefinition: func(id string) *linter.Rule {
			if id == ruleName {
				return rule
			}
			if other, ok := eslint.LinterRule(id); ok && other.Create != nil {
				return other
			}
			return nil
		},
		Settings: c.Settings,
	}
	filename := c.Filename
	switch c.Parser {
	case "babel":
		if filename == "" {
			filename = "test.js"
		}
		config.LanguageOptions = linter.LanguageOptions{
			EcmaVersion:   linter.LatestEcmaVersion,
			SourceType:    "module",
			Parser:        estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"},
			ParserName:    "@babel/eslint-parser",
			ParserOptions: map[string]any{"ecmaFeatures": map[string]any{"jsx": true}, "jsxPragma": nil},
		}
	case "typescript":
		if filename == "" {
			filename = "test.tsx"
		}
		options := estree.Options{TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: "module"}
		switch strings.ToLower(filepath.Ext(filename)) {
		case ".ts", ".mts", ".cts":
		default:
			options.JSX = true
		}
		config.LanguageOptions = linter.LanguageOptions{
			EcmaVersion:   linter.LatestEcmaVersion,
			SourceType:    "module",
			Parser:        options,
			ParserName:    "typescript-eslint/parser",
			ParserOptions: map[string]any{"ecmaFeatures": map[string]any{"jsx": true}, "jsxPragma": nil},
		}
	default:
		t.Fatalf("case %q: unknown parser %q", c.Code, c.Parser)
	}
	for _, g := range c.Globals {
		config.LanguageOptions.Globals = append(config.LanguageOptions.Globals, scope.Global{Name: g.Name, Value: g.Value})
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
		if m.EndLine > 0 {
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

// Skip is a recorded case that a test leaves out, with the reason.
type Skip struct {
	// File is the path of the file of recorded cases, as RunPluginCases
	// gets it, or a suffix of it.
	File string
	Code string
	// Parser, when set, selects the case of this parser.
	Parser string
	// Filename, when set, selects the case with this filename.
	Filename string
	Reason   string
}

// RunPluginCases checks every case of a file recorded by
// generate/extract-react-rule-cases.js with VerifyPluginCase. Cases that
// the parser could not parse are checked only for a parsing error, since
// the parsers' messages differ. Cases with a documented difference from
// upstream are checked against the difference (CheckDifference), and
// skipped cases are reported as skipped with their reason.
func RunPluginCases(t *testing.T, path string, skips []Skip, differences ...Difference) {
	f := Load(t, path)
	for i, c := range f.Cases {
		name := fmt.Sprintf("%d %s %s", i, c.Parser, c.Name)
		if c.Name == "" {
			name = fmt.Sprintf("%d %s %q", i, c.Parser, truncate(c.Code, 60))
		}
		t.Run(name, func(t *testing.T) {
			for _, s := range skips {
				if s.Code == c.Code && strings.HasSuffix(path, s.File) && (s.Parser == "" || s.Parser == c.Parser) && (s.Filename == "" || s.Filename == c.Filename) {
					t.Skip(s.Reason)
				}
			}
			got, err := VerifyPluginCase(t, f.Rule, c)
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
					t.Errorf("code %q (%s): ESLint reports %q, got %s", c.Code, c.Parser, want[0].Message, jsonOf(got))
				}
				return
			}
			if !reflect.DeepEqual(jsonOf(got), jsonOf(want)) {
				t.Errorf("code %q options %s settings %s parser %s:\n got %s\nwant %s", c.Code, jsonOf(c.Options), jsonOf(c.Settings), c.Parser, jsonOf(got), jsonOf(want))
			}
		})
	}
}

// RunPluginRuleFiles runs the cases of each file testdata/<rule>.json of a
// plugin's package with RunPluginCases, in a subtest named after the rule.
// A file testdata/<rule>--<other rule>.json holds the cases of another
// rule that the rule's tests check with the rule turned on by directive
// comments (jsx-uses-vars). Files of rules that ported does not hold are
// skipped. testdata/differences.json, when it exists, lists the
// documented differences.
func RunPluginRuleFiles(t *testing.T, prefix string, ported map[string]func(*linter.RuleContext) linter.Listeners, skips []Skip) {
	files, err := filepath.Glob("testdata/*.json")
	if err != nil {
		t.Fatal(err)
	}
	var differences []Difference
	if _, err := os.Stat("testdata/differences.json"); err == nil {
		differences = LoadDifferences(t, "testdata/differences.json")
	}
	for _, file := range files {
		base := strings.TrimSuffix(filepath.Base(file), ".json")
		if base == "differences" {
			continue
		}
		rule := strings.SplitN(base, "--", 2)[0]
		t.Run(base, func(t *testing.T) {
			if _, ok := ported[prefix+"/"+rule]; !ok {
				t.Skip("not ported")
			}
			RunPluginCases(t, file, skips, differences...)
		})
	}
}
