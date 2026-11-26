package scanner

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func multipleFlowsWorkspace(t *testing.T) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("..", "testdata", "example workspaces", "contains-multiple-flows"))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// decodeResults returns the results of a report as generic JSON values
// without the counter field, which upstream's test removes too.
func decodeResults(t *testing.T, data []byte) map[string][]any {
	t.Helper()
	var parsed struct {
		Results map[string][]any `json:"results"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		t.Fatal(err)
	}
	for _, list := range parsed.Results {
		for _, r := range list {
			delete(r.(map[string]any), "counter")
		}
	}
	return parsed.Results
}

// Transcribed from FlowScannerCommandWrapper.test.ts.
func TestScanMatchesWrapperGoldfile(t *testing.T) {
	ws := multipleFlowsWorkspace(t)
	example1 := filepath.Join(ws, "example1_containsWithoutSharingViolations.flow-meta.xml")
	example2 := filepath.Join(ws, "example2_containsWithSharingViolations.flow")
	logFile := filepath.Join(t.TempDir(), "flow_scanner_logfile.log")
	var progress []float64
	job, err := Scan(context.Background(), Options{
		WorkspaceFiles: []string{example1, example2},
		TargetFiles:    []string{example1, example2},
		Queries:        []string{"PreventPassingUserDataIntoElementWithoutSharing", "PreventPassingUserDataIntoElementWithSharing", "MissingFaultHandler"},
		LogFile:        logFile,
		Debug:          true,
		Progress:       func(p float64) { progress = append(progress, p) },
	})
	if err != nil {
		t.Fatal(err)
	}
	encoded, err := job.MarshalJSON()
	if err != nil {
		t.Fatal(err)
	}
	got := decodeResults(t, encoded)

	gold, err := os.ReadFile(filepath.Join("..", "testdata", "goldfiles", "FlowScannerCommandWrapper.results.goldfile.json"))
	if err != nil {
		t.Fatal(err)
	}
	quote := func(s string) string { b, _ := json.Marshal(s); return string(b) }
	goldText := strings.ReplaceAll(string(gold), `"__PATH_TO_EXAMPLE1__"`, quote(example1))
	goldText = strings.ReplaceAll(goldText, `"__PATH_TO_EXAMPLE2__"`, quote(example2))
	expected := decodeResults(t, []byte(goldText))

	if len(got) != len(expected) {
		t.Fatalf("got %d queries, expected %d", len(got), len(expected))
	}
	for key, list := range expected {
		if len(got[key]) != len(list) {
			t.Errorf("%s: got %d results, expected %d", key, len(got[key]), len(list))
			continue
		}
		for _, e := range list {
			found := false
			for _, g := range got[key] {
				if reflect.DeepEqual(g, e) {
					found = true
					break
				}
			}
			if !found {
				t.Errorf("%s: missing %v", key, e)
			}
		}
	}
	if !reflect.DeepEqual(progress, []float64{0, 50}) {
		t.Errorf("progress %v", progress)
	}
	contents, err := os.ReadFile(logFile)
	if err != nil {
		t.Fatal(err)
	}
	if len(contents) == 0 {
		t.Error("empty log file")
	}
}

func TestScanRefusesExistingLogFile(t *testing.T) {
	logFile := filepath.Join(t.TempDir(), "exists.log")
	if err := os.WriteFile(logFile, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, err := Scan(context.Background(), Options{TargetFiles: []string{"x.flow"}, LogFile: logFile})
	if err == nil || !strings.Contains(err.Error(), "already exists") {
		t.Fatalf("got %v", err)
	}
}

func TestScanWithoutValidFlowsWritesNoResults(t *testing.T) {
	dir := t.TempDir()
	flow := filepath.Join(dir, "Empty.flow-meta.xml")
	if err := os.WriteFile(flow, []byte("<Flow/>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := Scan(context.Background(), Options{TargetFiles: []string{flow}, Queries: []string{}}); err != ErrNoResultsFile {
		t.Fatalf("got %v", err)
	}
}

func TestScanRejectsUnknownQueries(t *testing.T) {
	_, err := Scan(context.Background(), Options{Queries: []string{"NoSuchQuery", "Other"}})
	if err == nil || err.Error() != "Unrecognized queries requested: NoSuchQuery,Other" {
		t.Fatalf("got %v", err)
	}
}

func TestValidateQueriesIgnoresCaseAndConvertsSnakeCase(t *testing.T) {
	got, err := ValidateQueries([]string{"dbinloop", " ", "missing_description"})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, []string{"DbInLoop", "MissingDescription"}) {
		t.Fatalf("got %v", got)
	}
	if _, err := ValidateQueries([]string{"DbInLoop", "dbinloop"}); err == nil || err.Error() != "Duplicate query requested: DbInLoop" {
		t.Fatalf("got %v", err)
	}
}

func TestPyRound1(t *testing.T) {
	cases := map[float64]float64{0: 0, 100.0 / 3: 33.3, 200.0 / 3: 66.7, 12.5: 12.5, 0.25: 0.2, 0.35: 0.3, 2.675: 2.7}
	for in, want := range cases {
		if got := pyRound1(in); got != want {
			t.Errorf("pyRound1(%v) = %v, want %v", in, got, want)
		}
	}
}
