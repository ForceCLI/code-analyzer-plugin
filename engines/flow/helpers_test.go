package flow

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// testDataFolder is the folder of the upstream test data.  The space in
// "example workspaces" is deliberate, as upstream notes.
func testDataFolder(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs("testdata")
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func exampleWorkspace(t *testing.T, name string) string {
	return filepath.Join(testDataFolder(t), "example workspaces", name)
}

func createDescribeOptions(t *testing.T, w *engineapi.Workspace) engineapi.DescribeOptions {
	return engineapi.DescribeOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: w}
}

func createRunOptions(t *testing.T, w *engineapi.Workspace) engineapi.RunOptions {
	return engineapi.RunOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: w}
}

func fixedClock() engineapi.Clock {
	return engineapi.FixedClock{Time: time.Date(2025, 2, 20, 14, 30, 18, 14*int(time.Millisecond), time.Local)}
}

// normalizedViolation is the form the parity tests compare: the violation
// with file paths relative to a base folder.
type normalizedViolation struct {
	Rule      string  `json:"rule"`
	Message   string  `json:"message"`
	Primary   int     `json:"primary"`
	Locations [][]any `json:"locations"`
}

func normalizeViolations(t *testing.T, violations []engineapi.Violation, base string) []normalizedViolation {
	t.Helper()
	out := []normalizedViolation{}
	for _, v := range violations {
		n := normalizedViolation{Rule: v.RuleName, Message: v.Message, Primary: v.PrimaryLocationIndex, Locations: [][]any{}}
		for _, l := range v.CodeLocations {
			rel, err := filepath.Rel(base, l.File)
			if err != nil {
				t.Fatal(err)
			}
			var comment any
			if l.Comment != "" {
				comment = l.Comment
			}
			n.Locations = append(n.Locations, []any{rel, float64(l.StartLine), comment})
		}
		out = append(out, n)
	}
	sortNormalized(out)
	return out
}

func canonicalJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	var generic any
	_ = json.Unmarshal(b, &generic)
	b, _ = json.Marshal(generic)
	return string(b)
}

func sortNormalized(vs []normalizedViolation) {
	sort.SliceStable(vs, func(i, j int) bool { return canonicalJSON(vs[i]) < canonicalJSON(vs[j]) })
}

func runEngine(t *testing.T, rules []string, w *engineapi.Workspace) engineapi.EngineRunResults {
	t.Helper()
	e := NewEngine(fixedClock())
	res, err := e.RunRules(context.Background(), rules, createRunOptions(t, w))
	if err != nil {
		t.Fatalf("RunRules: %v", err)
	}
	return res
}

func readJSONFile(t *testing.T, path string, v any) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, v); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
}
