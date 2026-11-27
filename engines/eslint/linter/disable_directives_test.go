package linter

import (
	"encoding/json"
	"os"
	"strconv"
	"testing"

	"github.com/octoberswimmer/skyfire/estree/ast"
)

// disableDirectiveCase is a call of applyDisableDirectives in ESLint's
// tests, recorded by generate/extract-disable-directive-cases.js.
type disableDirectiveCase struct {
	Test  string `json:"test"`
	Input struct {
		Directives []struct {
			Parent        *int    `json:"parent"`
			Type          string  `json:"type"`
			Line          int     `json:"line"`
			Column        int     `json:"column"`
			RuleID        *string `json:"ruleId"`
			Justification string  `json:"justification"`
		} `json:"directives"`
		Parents []struct {
			Range   ast.Range          `json:"range"`
			Loc     ast.SourceLocation `json:"loc"`
			Value   string             `json:"value"`
			RuleIDs []string           `json:"ruleIds"`
		} `json:"parents"`
		Problems []struct {
			Line   int     `json:"line"`
			Column int     `json:"column"`
			RuleID *string `json:"ruleId"`
		} `json:"problems"`
		ReportUnusedDisableDirectives string  `json:"reportUnusedDisableDirectives"`
		DisableFixes                  bool    `json:"disableFixes"`
		SourceText                    *string `json:"sourceText"`
	} `json:"input"`
	Result json.RawMessage `json:"result"`
	Error  *string         `json:"error"`
}

func TestApplyDisableDirectives_matches_eslint_tests(t *testing.T) {
	data, err := os.ReadFile("testdata/disable_directive_cases.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []disableDirectiveCase
	if err := json.Unmarshal(data, &cases); err != nil {
		t.Fatal(err)
	}
	for i, c := range cases {
		t.Run(strconv.Itoa(i)+" "+c.Test, func(t *testing.T) {
			text := ""
			if c.Input.SourceText != nil {
				text = *c.Input.SourceText
			}
			sc := NewSourceCode(text, &ast.Program{}, SourceCodeOptions{})
			var parents []*parentDirective
			for _, p := range c.Input.Parents {
				parents = append(parents, &parentDirective{node: &Token{Type: "Block", Range: p.Range, Loc: p.Loc}, value: p.Value, ruleIDs: p.RuleIDs})
			}
			var directives []*disableDirective
			for _, d := range c.Input.Directives {
				dir := &disableDirective{typ: d.Type, line: d.Line, column: d.Column, justification: d.Justification}
				if d.RuleID != nil {
					dir.ruleID = *d.RuleID
				}
				if d.Parent != nil {
					dir.parent = parents[*d.Parent]
				}
				directives = append(directives, dir)
			}
			var problems []*Message
			inputs := map[*Message]bool{}
			for _, p := range c.Input.Problems {
				m := &Message{Line: p.Line, Column: p.Column}
				if p.RuleID != nil {
					m.RuleID = *p.RuleID
				}
				problems = append(problems, m)
				inputs[m] = true
			}
			var result []*Message
			func() {
				defer func() {
					if r := recover(); r != nil && c.Error == nil {
						t.Fatalf("panic: %v", r)
					}
				}()
				result = applyDisableDirectives(sc, directives, problems, c.Input.DisableFixes, c.Input.ReportUnusedDisableDirectives, nil, nil)
			}()
			if c.Error != nil {
				return
			}
			got := []map[string]any{}
			for _, m := range result {
				var ruleID any
				if m.RuleID != "" {
					ruleID = m.RuleID
				}
				entry := map[string]any{"line": m.Line, "column": m.Column, "ruleId": ruleID}
				if inputs[m] {
					if m.Suppressions != nil {
						var suppressions []map[string]any
						for _, s := range m.Suppressions {
							suppressions = append(suppressions, map[string]any{"kind": s.Kind, "justification": s.Justification})
						}
						entry["suppressions"] = suppressions
					}
				} else {
					entry["message"] = m.Message
					entry["severity"] = m.Severity
					entry["nodeType"] = nil
					if m.Fix != nil {
						entry["fix"] = map[string]any{"range": m.Fix.Range, "text": m.Fix.Text}
					}
				}
				got = append(got, entry)
			}
			gotJSON, _ := json.Marshal(got)
			var want any
			json.Unmarshal(c.Result, &want)
			wantJSON, _ := json.Marshal(want)
			var gotAny any
			json.Unmarshal(gotJSON, &gotAny)
			gotJSON, _ = json.Marshal(gotAny)
			if string(gotJSON) != string(wantJSON) {
				t.Errorf("\n got %s\nwant %s", gotJSON, wantJSON)
			}
		})
	}
}
