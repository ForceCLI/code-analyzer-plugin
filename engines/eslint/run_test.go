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
// analyzer 5.16.0 (testdata/upstream_run_ported_rules.json). The fixtures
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

func TestRunRules_without_fixes_and_suggestions_leaves_them_out(t *testing.T) {
	// From upstream's "When includeFixes is false, violations do not
	// include fixes even for fixable rules" and the suggestions case.
	workspace := testDataPath(t, "workspaceWithPortedRuleViolations")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	results, err := engine.RunRules(context.Background(), []string{"no-lonely-if", "no-empty"}, runOptions(t, newWorkspace(workspace)))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) == 0 {
		t.Fatal("no violations")
	}
	for _, v := range results.Violations {
		if v.Fixes != nil || v.Suggestions != nil {
			t.Errorf("violation %s has fixes or suggestions", v.RuleName)
		}
	}
}

func TestRunRules_logs_a_debug_message_for_a_directive_about_an_unknown_rule(t *testing.T) {
	// From upstream's "When scanning a file that has a directive for a
	// unknown rule, we should not error but issue debug log for it", with
	// no-undef, which is ported, in place of no-unused-vars.
	folder := testDataPath(t, "workspaceWithDirectiveAboutUnknownRule")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	results, err := engine.RunRules(context.Background(), []string{"no-undef"}, runOptions(t, newWorkspace(folder)))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 0 {
		t.Errorf("violations %v", results.Violations)
	}
	filtered := `{
  "ruleName": "oops-rule",
  "message": "Definition for rule 'oops-rule' was not found.",
  "codeLocations": [
    {
      "file": "` + filepath.Join(folder, "containsDirectiveForUnknownRule.js") + `",
      "startLine": 4,
      "startColumn": 1,
      "endLine": 4,
      "endColumn": 31
    }
  ],
  "primaryLocationIndex": 0
}`
	if !events.hasLog(engineapi.LogLevelDebug, getMessage("ViolationFoundFromUnregisteredRule", "oops-rule", filtered)) {
		t.Errorf("debug messages: %s", events.logMessages(engineapi.LogLevelDebug))
	}
}

func TestRunRules_logs_an_error_for_an_unparsable_file_and_continues(t *testing.T) {
	// From upstream's "When workspace contains an unparsable javascript
	// file, then we emit an error log event and continue to next file".
	// The message of the parsing error comes from skyfire, not Babel.
	folder := testDataPath(t, "workspaceWithUnparsableCode")
	engine := createEngineFromPlugin(t, defaultConfigForTesting(t))
	events := collectEvents(engine)
	if _, err := engine.RunRules(context.Background(), []string{"no-undef"}, runOptions(t, newWorkspace(folder))); err != nil {
		t.Fatal(err)
	}
	errors := events.logEvents(engineapi.LogLevelError)
	if len(errors) != 1 {
		t.Fatalf("errors %v", errors)
	}
	prefix := getMessage("ESLintErroredWhenScanningFile", filepath.Join(folder, "unparsableFile.js"), "    Parsing error: ")
	if !strings.HasPrefix(errors[0].Message, prefix) {
		t.Errorf("error %q", errors[0].Message)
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
