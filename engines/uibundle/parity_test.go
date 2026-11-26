package uibundle

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type parityViolation struct {
	Rule    string `json:"rule"`
	Message string `json:"message"`
	File    string `json:"file"`
	Line    int    `json:"line"`
	Column  int    `json:"column"`
}

// TestRunRules_matches_the_upstream_engine compares the violations for
// bundles with those of the upstream engine, recorded in
// testdata/parity/<name>.expected.json.  "bundle" has tampered output, a
// forged source map, an orphan file and a broken map.
func TestRunRules_matches_the_upstream_engine(t *testing.T) {
	checkParity(t, "bundle")
}

func checkParity(t *testing.T, name string) {
	t.Helper()
	root, err := filepath.Abs(filepath.Join("testdata", "parity", name))
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("testdata", "parity", name+".expected.json"))
	if err != nil {
		t.Fatal(err)
	}
	var expected struct {
		Violations []parityViolation `json:"violations"`
	}
	if err := json.Unmarshal(data, &expected); err != nil {
		t.Fatal(err)
	}
	results, events := runEngine(t, allRules, root)
	if len(events) != 0 {
		t.Errorf("events %+v", events)
	}
	var got []parityViolation
	for _, v := range results.Violations {
		rel, _ := filepath.Rel(root, v.CodeLocations[0].File)
		got = append(got, parityViolation{
			Rule:    v.RuleName,
			Message: strings.ReplaceAll(v.Message, root, "<root>"),
			File:    filepath.ToSlash(rel),
			Line:    v.CodeLocations[0].StartLine,
			Column:  v.CodeLocations[0].StartColumn,
		})
	}
	for i := 0; i < max(len(got), len(expected.Violations)); i++ {
		var g, e parityViolation
		if i < len(got) {
			g = got[i]
		}
		if i < len(expected.Violations) {
			e = expected.Violations[i]
		}
		if g != e {
			t.Errorf("violation %d:\n got  %+v\n want %+v", i, g, e)
		}
	}
}

// "react" maps a React bundle to TypeScript and TSX sources with mappings
// that point at the wrong statements, which the type-mismatch check
// reports.
func TestRunRules_type_mismatches_match_the_upstream_engine(t *testing.T) {
	checkParity(t, "react")
}
