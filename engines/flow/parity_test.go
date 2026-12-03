package flow

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// parityCase is a scan whose expected violations were produced by running
// the upstream Python Flow Scanner 0.9.9 (code-analyzer-core e2ac4f9) and
// converting its JSON with the TypeScript engine's toEngineRunResults.
// Paths are relative to Base, which is relative to the cases file.
type parityCase struct {
	Name      string   `json:"name"`
	Base      string   `json:"base"`
	Workspace []string `json:"workspace"`
	Targets   []string `json:"targets"`
	Rules     []string `json:"rules,omitempty"`
}

// parityExpectation is either the violations or the error class upstream
// produces: ResultsFileNotProduced, ResultsFileNotValidJson or
// CouldNotParseExecutionResults.
type parityExpectation struct {
	Error      string
	Violations []normalizedViolation
}

func readExpectation(t *testing.T, path string) parityExpectation {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var e struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(data, &e) == nil && e.Error != "" {
		return parityExpectation{Error: e.Error}
	}
	var vs []normalizedViolation
	if err := json.Unmarshal(data, &vs); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	if vs == nil {
		vs = []normalizedViolation{}
	}
	return parityExpectation{Violations: vs}
}

func errorClass(err error) string {
	msg := err.Error()
	switch {
	case strings.HasPrefix(msg, "Unexpected error: The Flow Scanner did not produce a results file"):
		return "ResultsFileNotProduced"
	case strings.HasPrefix(msg, "Unexpected error: Results file contents are not a valid JSON"):
		return "ResultsFileNotValidJson"
	case strings.HasPrefix(msg, "Unexpected error: Could not parse results from"):
		return "CouldNotParseExecutionResults"
	}
	return msg
}

func runParityCases(t *testing.T, casesFile string) {
	var cases []parityCase
	readJSONFile(t, casesFile, &cases)
	dir := filepath.Dir(casesFile)
	for _, c := range cases {
		t.Run(c.Name, func(t *testing.T) {
			base := c.Base
			if !filepath.IsAbs(base) {
				abs, err := filepath.Abs(filepath.Join(dir, base))
				if err != nil {
					t.Fatal(err)
				}
				base = abs
			}
			abs := func(paths []string) []string {
				out := make([]string, len(paths))
				for i, p := range paths {
					out[i] = filepath.Join(base, p)
				}
				return out
			}
			rules := c.Rules
			if rules == nil {
				rules = AllRuleNames()
			}
			e := NewEngine(fixedClock())
			res, err := e.runFlowScanner(context.Background(), abs(c.Workspace), abs(c.Targets),
				filepath.Join(t.TempDir(), "flow.log"), rules)
			variants := []string{filepath.Join(dir, c.Name+".json")}
			alts, _ := filepath.Glob(filepath.Join(dir, c.Name+".alt*.json"))
			variants = append(variants, alts...)
			expected := readExpectation(t, variants[0])
			if expected.Error != "" {
				if err == nil {
					t.Fatalf("expected error %s, got %d violations", expected.Error, len(res.Violations))
				}
				if got := errorClass(err); got != expected.Error {
					t.Fatalf("expected error %s, got %s", expected.Error, got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			got := normalizeViolations(t, res.Violations, base)
			// Upstream iterates Python sets in places where the order
			// changes the result, so a case may have several recorded
			// outputs, one per distinct PYTHONHASHSEED outcome.
			for _, v := range variants[1:] {
				alt := readExpectation(t, v)
				if alt.Error == "" && len(differences(got, alt.Violations)) == 0 {
					return
				}
			}
			for _, d := range differences(got, expected.Violations) {
				t.Error(d)
			}
		})
	}
}

// differences lists the violations that occur a different number of times
// in got and expected.
func differences(got, expected []normalizedViolation) []string {
	count := map[string]int{}
	for _, v := range expected {
		count[canonicalJSON(v)]++
	}
	for _, v := range got {
		count[canonicalJSON(v)]--
	}
	var out []string
	for k, n := range count {
		switch {
		case n > 0:
			out = append(out, fmt.Sprintf("missing %d of %s", n, k))
		case n < 0:
			out = append(out, fmt.Sprintf("unexpected %d of %s", -n, k))
		}
	}
	sort.Strings(out)
	return out
}

// TestParityWithPythonFlowScanner compares the engine with the upstream
// Python Flow Scanner on the flows of testdata.
func TestParityWithPythonFlowScanner(t *testing.T) {
	runParityCases(t, filepath.Join("testdata", "parity", "cases.json"))
}

// TestParityExternal runs parity cases kept outside the repository, such
// as cases built from other projects' flows: set FLOW_PARITY_CASES to the
// cases file.
func TestParityExternal(t *testing.T) {
	casesFile := os.Getenv("FLOW_PARITY_CASES")
	if casesFile == "" {
		t.Skip("FLOW_PARITY_CASES is not set")
	}
	runParityCases(t, casesFile)
}
