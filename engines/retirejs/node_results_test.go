package retirejs

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// testdata/node_results.json holds the described rules and the violations
// that the upstream engine 0.40.0, with retire 5.7.0, produced under Node.js for
// each scenario, or its error.  Upstream walks its temporary folder
// asynchronously, so the order of violations between files in the same
// folder and between zip archives varies from run to run; those scenarios
// are marked unordered.
type nodeResult struct {
	Name       string   `json:"name"`
	Files      []string `json:"files"`
	Unordered  bool     `json:"unordered"`
	Described  []string `json:"described"`
	Error      string   `json:"error"`
	Violations []struct {
		RuleName      string `json:"ruleName"`
		Message       string `json:"message"`
		CodeLocations []struct {
			File        string `json:"file"`
			StartLine   int    `json:"startLine"`
			StartColumn int    `json:"startColumn"`
		} `json:"codeLocations"`
		PrimaryLocationIndex int      `json:"primaryLocationIndex"`
		ResourceURLs         []string `json:"resourceUrls"`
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
			var files []string
			for _, f := range r.Files {
				files = append(files, testDataPath(t, filepath.FromSlash(f)))
			}
			ws := workspace("id", files, nil)
			engine := NewEngine(nil)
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
			results, err := engine.RunRules(context.Background(), described, runOptions(t, ws))
			if r.Error != "" {
				expected := strings.ReplaceAll(r.Error, "<testdata>", testDataPath(t))
				if err == nil || err.Error() != expected {
					t.Errorf("error = %v\nexpected %s", err, expected)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			expected := []engineapi.Violation{}
			for _, v := range r.Violations {
				var locations []engineapi.CodeLocation
				for _, l := range v.CodeLocations {
					locations = append(locations, engineapi.CodeLocation{File: testDataPath(t, filepath.FromSlash(l.File)), StartLine: l.StartLine, StartColumn: l.StartColumn})
				}
				expected = append(expected, engineapi.Violation{RuleName: v.RuleName, Message: v.Message, CodeLocations: locations,
					PrimaryLocationIndex: v.PrimaryLocationIndex, ResourceURLs: v.ResourceURLs})
			}
			got := results.Violations
			if r.Unordered {
				if len(got) != len(expected) {
					t.Fatalf("got %d violations, expected %d", len(got), len(expected))
				}
				used := make([]bool, len(got))
				for _, e := range expected {
					found := false
					for i, g := range got {
						if !used[i] && reflect.DeepEqual(g, e) {
							used[i], found = true, true
							break
						}
					}
					if !found {
						t.Errorf("missing violation %#v", e)
					}
				}
				return
			}
			if !reflect.DeepEqual(got, expected) {
				for i := range max(len(got), len(expected)) {
					if i >= len(got) || i >= len(expected) || !reflect.DeepEqual(got[i], expected[i]) {
						t.Fatalf("violation %d differs (got %d, expected %d)\ngot      %#v\nexpected %#v", i, len(got), len(expected), at(got, i), at(expected, i))
					}
				}
			}
		})
	}
}

// at returns the i-th violation, or nil when there is none.
func at(violations []engineapi.Violation, i int) any {
	if i < len(violations) {
		return violations[i]
	}
	return nil
}
