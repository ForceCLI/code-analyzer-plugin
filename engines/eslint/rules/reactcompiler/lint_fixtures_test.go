package reactcompiler

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree"
)

// recordedLintMessage is a message of the recorded ESLint runs
// (generate/extract-react-compiler-cases.js).
type recordedLintMessage struct {
	RuleID      *string `json:"ruleId"`
	Fatal       bool    `json:"fatal"`
	Message     string  `json:"message"`
	Line        int     `json:"line"`
	Column      int     `json:"column"`
	EndLine     *int    `json:"endLine"`
	EndColumn   *int    `json:"endColumn"`
	Suggestions []struct {
		Desc string `json:"desc"`
		Fix  struct {
			Range [2]int `json:"range"`
			Text  string `json:"text"`
		} `json:"fix"`
	} `json:"suggestions"`
}

// pluginRuleOrder is the order of the compiler rules in the rules object
// of eslint-plugin-react-hooks 7.1.1.
var pluginRuleOrder = []string{
	"react-hooks/hooks", "react-hooks/capitalized-calls", "react-hooks/static-components", "react-hooks/use-memo",
	"react-hooks/void-use-memo", "react-hooks/preserve-manual-memoization", "react-hooks/memo-dependencies",
	"react-hooks/incompatible-library", "react-hooks/immutability", "react-hooks/globals", "react-hooks/refs",
	"react-hooks/memoized-effect-dependencies", "react-hooks/exhaustive-effect-dependencies",
	"react-hooks/set-state-in-effect", "react-hooks/no-deriving-state-in-effects", "react-hooks/error-boundaries",
	"react-hooks/purity", "react-hooks/set-state-in-render", "react-hooks/invariant", "react-hooks/todo",
	"react-hooks/syntax", "react-hooks/unsupported-syntax", "react-hooks/config", "react-hooks/gating",
	"react-hooks/rule-suppression", "react-hooks/fbt",
}

// isCompilerRuleMessage reports whether a message is one of the 26
// compiler rules; the recorded runs also have messages of rules that
// ESLint does not know, named in disable comments.
func isCompilerRuleMessage(ruleID string) bool {
	_, ok := Rules[ruleID]
	return ok
}

// compilerRuleDefinition is the definition of a compiler rule as
// makeRule gives it to ESLint.
func compilerRuleDefinition(id string) *linter.Rule {
	create, ok := Rules[id]
	if !ok {
		return nil
	}
	return &linter.Rule{
		Meta: linter.RuleMeta{
			Type:           "problem",
			Fixable:        "code",
			HasSuggestions: true,
			Schema:         json.RawMessage(`[{"type":"object","additionalProperties":true}]`),
		},
		Create: create,
	}
}

// lintForTest lints a fixture with the given rules as
// extract-react-compiler-cases.js does: code analyzer's parser for the
// file's extension, unused disable directives not reported.
func lintForTest(t *testing.T, code, filename, parser string, rules []string, options []any) []linter.Message {
	t.Helper()
	messages, err := lintForTestWithError(t, code, filename, parser, rules, options)
	if err != nil {
		t.Fatalf("%s: %v", filename, err)
	}
	return messages
}

// lintForTestWithError is lintForTest that returns the error ESLint throws,
// for example when a rule's create function throws for invalid options.
func lintForTestWithError(t *testing.T, code, filename, parser string, rules []string, options []any) ([]linter.Message, error) {
	t.Helper()
	config := &linter.Config{
		ReportUnusedDisableDirectives: "off",
		RuleDefinition:                compilerRuleDefinition,
	}
	// ESLint gives the messages of one location in the order in which the
	// rules run, the order of the configuration, and the recorder
	// configures the rules in the order of the plugin's rules object.
	rules = slices.Clone(rules)
	slices.SortStableFunc(rules, func(a, b string) int {
		return slices.Index(pluginRuleOrder, a) - slices.Index(pluginRuleOrder, b)
	})
	for _, id := range rules {
		config.Rules = append(config.Rules, linter.ConfiguredRule{ID: id, Severity: 2, Options: options})
	}
	switch parser {
	case "babel":
		config.LanguageOptions = linter.LanguageOptions{
			EcmaVersion:   linter.LatestEcmaVersion,
			SourceType:    "module",
			Parser:        estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"},
			ParserName:    "@babel/eslint-parser",
			ParserOptions: map[string]any{"ecmaFeatures": map[string]any{"jsx": true}, "jsxPragma": nil},
		}
	case "typescript":
		options := estree.Options{TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: "module"}
		if ext := strings.ToLower(filepath.Ext(filename)); ext != ".ts" && ext != ".mts" && ext != ".cts" {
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
		t.Fatalf("%s: unknown parser %q", filename, parser)
	}
	result, err := (&linter.Linter{}).Verify(code, config, linter.VerifyOptions{Filename: filename})
	if err != nil {
		return nil, err
	}
	return result.Messages, nil
}

type comparedMessage struct {
	RuleID, Message                  string
	Line, Column, EndLine, EndColumn int
	Suggestions                      []string
}

func (m comparedMessage) String() string {
	return fmt.Sprintf("%s %d:%d-%d:%d %q %v", m.RuleID, m.Line, m.Column, m.EndLine, m.EndColumn, firstLine(m.Message), m.Suggestions)
}

func TestRules_report_the_recorded_messages_of_every_case_with_and_without_options(t *testing.T) {
	data := loadRecordedCases(t, filepath.Join("testdata", recordedCaseFiles[0]+".json"))
	for _, base := range recordedCaseFiles[1:] {
		data.Cases = append(data.Cases, loadRecordedCases(t, filepath.Join("testdata", base+".json")).Cases...)
	}
	compareLintCases(t, data)
}

// compareLintCases lints the cases with the 26 compiler rules and compares
// their messages with the recorded ones.
func compareLintCases(t *testing.T, data *recordedCases) {
	t.Helper()
	compared, matched, frameDifferences, errorsMatched := 0, 0, 0, 0
	var mismatches []string
	for _, c := range data.Cases {
		for _, run := range c.Runs {
			var options []any
			if !isDefaultOptions(run.Options) {
				options, _ = decodeOrdered(t, string(run.Options)).([]any)
			}
			fatal := false
			var want []comparedMessage
			for _, m := range run.Messages {
				if m.Fatal {
					fatal = true
				}
				if m.RuleID == nil || !isCompilerRuleMessage(*m.RuleID) {
					continue
				}
				lm := comparedMessage{RuleID: *m.RuleID, Message: m.Message, Line: m.Line, Column: m.Column}
				if m.EndLine != nil {
					lm.EndLine, lm.EndColumn = *m.EndLine, *m.EndColumn
				}
				for _, s := range m.Suggestions {
					lm.Suggestions = append(lm.Suggestions, fmt.Sprintf("%s %v %q", s.Desc, s.Fix.Range, s.Fix.Text))
				}
				want = append(want, lm)
			}
			if fatal {
				continue
			}
			compared++
			messages, err := lintForTestWithError(t, c.Code, c.Filename, c.Parser, pluginRuleOrder, options)
			if run.Error != nil || err != nil {
				// ESLint throws the error of the first rule whose create
				// function throws; the recorder gives its first line.
				got := ""
				if err != nil {
					got, _, _ = strings.Cut(err.Error(), "\n")
				}
				if run.Error == nil || got != *run.Error {
					mismatches = append(mismatches, fmt.Sprintf("%s: error %q, want %v", c.Name, got, run.Error))
				} else {
					errorsMatched++
				}
				continue
			}
			var have []comparedMessage
			for _, m := range messages {
				if !isCompilerRuleMessage(m.RuleID) {
					continue
				}
				lm := comparedMessage{RuleID: m.RuleID, Message: m.Message, Line: m.Line, Column: m.Column}
				if m.HasEnd {
					lm.EndLine, lm.EndColumn = m.EndLine, m.EndColumn
				}
				for _, s := range m.Suggestions {
					lm.Suggestions = append(lm.Suggestions, fmt.Sprintf("%s %v %q", s.Desc, s.Fix.Range, s.Fix.Text))
				}
				have = append(have, lm)
			}
			if len(have) != len(want) {
				mismatches = append(mismatches, fmt.Sprintf("%s: got %d messages %v, want %d %v", c.Name, len(have), have, len(want), want))
				continue
			}
			ok := true
			for j := range have {
				h, w := have[j], want[j]
				if h.Message != w.Message && w.EndLine-w.Line >= 2 && withoutMarkerLines(h.Message) == withoutMarkerLines(w.Message) {
					// Decision 8 of CHECKLIST.md: the marker lines of a
					// code frame of three or more lines differ.
					h.Message = w.Message
					frameDifferences++
				}
				if h.String() != w.String() || h.Message != w.Message {
					mismatches = append(mismatches, fmt.Sprintf("%s: message %d:\n got %v\nwant %v\n%s", c.Name, j, h, w, firstDifferentLine(h.Message, w.Message)))
					ok = false
				}
			}
			if ok {
				matched += len(have)
			}
		}
	}
	t.Logf("%d runs compared, %d messages equal (%d with a code-frame difference of decision 8), %d errors equal", compared, matched, frameDifferences, errorsMatched)
	if len(mismatches) > 0 {
		shown := mismatches
		if len(shown) > 30 {
			shown = shown[:30]
		}
		t.Errorf("%d fixtures differ; the first ones:\n%s", len(mismatches), strings.Join(shown, "\n"))
	}
}
