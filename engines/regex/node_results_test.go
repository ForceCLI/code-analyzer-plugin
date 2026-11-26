package regex

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// testdata/node_results.json holds the described rules and the violations,
// in order, that the upstream engine produced under Node.js for several
// workspaces, including one with non-ASCII, CRLF and invalid UTF-8 files.
type nodeResult struct {
	Name       string   `json:"name"`
	Files      []string `json:"files"`
	Targets    []string `json:"targets"`
	Rules      []string `json:"rules"`
	Described  []string `json:"described"`
	Violations []struct {
		Rule        string `json:"rule"`
		Message     string `json:"message"`
		File        string `json:"file"`
		StartLine   int    `json:"startLine"`
		StartColumn int    `json:"startColumn"`
		EndLine     int    `json:"endLine"`
		EndColumn   int    `json:"endColumn"`
	} `json:"violations"`
}

func TestResultsAgreeWithNode(t *testing.T) {
	data, err := os.ReadFile("testdata/node_results.json")
	if err != nil {
		t.Fatal(err)
	}
	var results []nodeResult
	if err := json.Unmarshal(data, &results); err != nil {
		t.Fatal(err)
	}
	for _, r := range results {
		t.Run(r.Name, func(t *testing.T) {
			engine := newTestEngine(t)
			engine.rules.Set("Emoji", &Rule{Regex: `/\p{So}|caf.|\u{1F600}/gu`, Description: "emoji", ViolationMessage: "emoji", Severity: 3, Tags: []string{"Recommended"}})
			engine.rules.Set("TargetRepeat", &Rule{Regex: `/(?<target>a)a|b(?<target>l)/g`, Description: "target", ViolationMessage: "target", Severity: 3, Tags: []string{"Recommended"}})
			abs := func(paths []string) []string {
				if paths == nil {
					return nil
				}
				out := []string{}
				for _, p := range paths {
					out = append(out, testDataPath(t, p))
				}
				return out
			}
			ws := workspace("id", abs(r.Files), abs(r.Targets))
			descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, ws))
			if err != nil {
				t.Fatal(err)
			}
			described := []string{}
			for _, d := range descriptions {
				described = append(described, d.Name)
			}
			if !reflect.DeepEqual(described, r.Described) {
				t.Errorf("described %v, expected %v", described, r.Described)
			}
			got := runRules(t, engine, r.Rules, ws)
			var expected []engineapi.Violation
			for _, v := range r.Violations {
				expected = append(expected, violation(v.Rule, v.Message,
					location(testDataPath(t, filepath.FromSlash(v.File)), v.StartLine, v.StartColumn, v.EndLine, v.EndColumn)))
			}
			if !reflect.DeepEqual(got, expected) {
				t.Errorf("violations differ\ngot:%s\nexpected:%s", describeViolations(got), describeViolations(expected))
			}
		})
	}
}
