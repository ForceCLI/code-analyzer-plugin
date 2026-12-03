package eslint

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules"
)

// The rules of the parity fixtures, which are ported.
var portedFixtureRules = []string{
	"no-debugger", "no-dupe-keys", "no-empty", "no-dupe-else-if", "use-isnan", "no-compare-neg-zero",
	"no-lonely-if", "no-undef", "@lwc/lwc/no-api-reassignments", "@lwc/lwc/no-document-query", "@lwc/lwc/no-inner-html",
}

type goldenLocation struct {
	File        string `json:"file"`
	StartLine   int    `json:"startLine"`
	StartColumn int    `json:"startColumn"`
	EndLine     *int   `json:"endLine,omitempty"`
	EndColumn   *int   `json:"endColumn,omitempty"`
}

type goldenViolation struct {
	Rule      string           `json:"rule"`
	Locations []goldenLocation `json:"locations"`
	Message   string           `json:"message"`
	Fixes     []struct {
		Location  goldenLocation `json:"location"`
		FixedCode string         `json:"fixedCode"`
	} `json:"fixes,omitempty"`
	Suggestions []struct {
		Location goldenLocation `json:"location"`
		Message  string         `json:"message"`
	} `json:"suggestions,omitempty"`
}

func goldenLocationOf(workspace string, l engineapi.CodeLocation) goldenLocation {
	file, _ := filepath.Rel(workspace, l.File)
	return goldenLocation{File: filepath.ToSlash(file), StartLine: l.StartLine, StartColumn: l.StartColumn, EndLine: l.EndLine, EndColumn: l.EndColumn}
}

// TestRunRules_matches_code_analyzer_on_the_ported_rule_fixtures compares
// the violations, fixes and suggestions of the ported rules on
// testdata/workspaceWithPortedRuleViolations with those of
// "sf code-analyzer run --include-fixes --include-suggestions" of code
// analyzer 5.17.0 (testdata/upstream_run_ported_rules.json). The fixtures
// cover a byte order mark, CRLF line ends, characters outside the BMP, a
// TypeScript file in a tsconfig.json project, LWC decorators and directive
// comments.
func TestRunRules_matches_code_analyzer_on_the_ported_rule_fixtures(t *testing.T) {
	workspace := testDataPath(t, "workspaceWithPortedRuleViolations")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	options := runOptions(t, newWorkspace(workspace))
	options.IncludeFixes, options.IncludeSuggestions = true, true
	results, err := engine.RunRules(context.Background(), portedFixtureRules, options)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, v := range results.Violations {
		g := goldenViolation{Rule: v.RuleName, Message: v.Message}
		for _, l := range v.CodeLocations {
			g.Locations = append(g.Locations, goldenLocationOf(workspace, l))
		}
		for _, f := range v.Fixes {
			g.Fixes = append(g.Fixes, struct {
				Location  goldenLocation `json:"location"`
				FixedCode string         `json:"fixedCode"`
			}{goldenLocationOf(workspace, f.Location), f.FixedCode})
		}
		for _, s := range v.Suggestions {
			g.Suggestions = append(g.Suggestions, struct {
				Location goldenLocation `json:"location"`
				Message  string         `json:"message"`
			}{goldenLocationOf(workspace, s.Location), s.Message})
		}
		data, _ := json.Marshal(g)
		got = append(got, string(data))
	}
	data, err := os.ReadFile(testDataPath(t, "upstream_run_ported_rules.json"))
	if err != nil {
		t.Fatal(err)
	}
	var golden []goldenViolation
	if err := json.Unmarshal(data, &golden); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, g := range golden {
		data, _ := json.Marshal(g)
		want = append(want, string(data))
	}
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("violations differ\n got %s\nwant %s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestRunRules_reports_a_typescript_file_outside_a_project_as_unparsable(t *testing.T) {
	// typescript-eslint's project service, which upstream's TypeScript base
	// configuration turns on, does not parse a file that no tsconfig.json
	// includes.
	folder := t.TempDir()
	file := filepath.Join(folder, "a.ts")
	if err := os.WriteFile(file, []byte("debugger;\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results, err := engine.RunRules(context.Background(), []string{"no-debugger"}, runOptions(t, newWorkspace(folder)))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 0 {
		t.Errorf("violations %v", results.Violations)
	}
	want := getMessage("ESLintErroredWhenScanningFile", file, "    Parsing error: "+file+" was not found by the project service. Consider either including it in the tsconfig.json or including it in allowDefaultProject.")
	if !events.hasLog(engineapi.LogLevelError, want) {
		t.Errorf("errors: %s", events.logMessages(engineapi.LogLevelError))
	}
	if err := os.WriteFile(filepath.Join(folder, "tsconfig.json"), []byte(`{"include": ["*.ts"], /* comment */}`), 0o644); err != nil {
		t.Fatal(err)
	}
	engine = createEngineFromPlugin(t, defaultConfigForTesting(t))
	results, err = engine.RunRules(context.Background(), []string{"no-debugger"}, runOptions(t, newWorkspace(folder)))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 1 {
		t.Errorf("violations %v", results.Violations)
	}
}

func TestLinterRules_have_the_catalog_metadata(t *testing.T) {
	for _, name := range rules.Names() {
		info, ok := LookupRule(name)
		if !ok {
			t.Errorf("ported rule %s is not in the catalog", name)
			continue
		}
		rule, _ := LinterRule(name)
		if rule.Create == nil || rule.Meta.Fixable != info.Fixable || rule.Meta.HasSuggestions != info.HasSuggestions {
			t.Errorf("rule %s: %+v", name, rule.Meta)
		}
	}
}

func TestComputeLineStartOffsets_and_indexToLineColumn(t *testing.T) {
	// From upstream's fix location tests: offsets are UTF-16 code units
	// and only "\n" starts a line.
	offsets := computeLineStartOffsets("ab\r\n😀c\nd")
	if got := offsets; len(got) != 3 || got[1] != 4 || got[2] != 8 {
		t.Fatalf("offsets %v", got)
	}
	for _, tt := range []struct{ index, line, column int }{{0, 1, 1}, {3, 1, 4}, {4, 2, 1}, {7, 2, 4}, {8, 3, 1}, {9, 3, 2}} {
		line, column := indexToLineColumn(tt.index, offsets)
		if line != tt.line || column != tt.column {
			t.Errorf("index %d: %d:%d, want %d:%d", tt.index, line, column, tt.line, tt.column)
		}
	}
}
