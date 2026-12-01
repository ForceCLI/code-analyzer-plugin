package sfge

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

var allRuleNames = []string{"ApexFlsViolation", "ApexNullPointerException", "AvoidDatabaseOperationInLoop", "AvoidMultipleMassSchemaLookups",
	"DatabaseOperationsMustUseWithSharing", "MissingNullCheckOnSoqlVariable", "UnimplementedType"}

// upstreamCases are the runs of upstream's engine tests with the goldfile
// each one's violations must match.
func upstreamCases() []struct {
	name, goldfile, runDir string
	files, targets, rules  []string
} {
	ws := func(parts ...string) string { return filepath.Join(append([]string{upstreamDataFolder}, parts...)...) }
	return []struct {
		name, goldfile, runDir string
		files, targets, rules  []string
	}{
		{
			name:     "folder_with_a_violating_file",
			files:    []string{ws("sampleRelevantWorkspace")},
			rules:    []string{"ApexFlsViolation", "DatabaseOperationsMustUseWithSharing", "UnimplementedType", "RemoveUnusedMethod"},
			goldfile: filepath.Join("sampleRelevantWorkspace", "all_violations.goldfile.json"),
			runDir:   ws("sampleRelevantWorkspace"),
		},
		{
			name:     "list_of_files_including_a_violating_one",
			files:    []string{ws("sampleRelevantWorkspace", "SomeClass.cls"), ws("sampleRelevantWorkspace", "SomeOtherClass.cls")},
			rules:    []string{"ApexFlsViolation", "DatabaseOperationsMustUseWithSharing", "UnimplementedType", "RemoveUnusedMethod"},
			goldfile: filepath.Join("sampleRelevantWorkspace", "all_violations.goldfile.json"),
			runDir:   ws("sampleRelevantWorkspace"),
		},
		{
			name:     "folder_targeting_one_file",
			files:    []string{ws("sampleRelevantWorkspace2")},
			targets:  []string{ws("sampleRelevantWorkspace2", "EntryClass1.cls")},
			rules:    []string{"ApexFlsViolation", "DatabaseOperationsMustUseWithSharing", "UnimplementedType"},
			goldfile: filepath.Join("sampleRelevantWorkspace2", "EntryClass1_violations.goldfile.json"),
			runDir:   ws("sampleRelevantWorkspace2"),
		},
		{
			name:     "workspace_with_the_visualforce_page",
			files:    []string{ws("sampleRelevantWorkspace3")},
			rules:    []string{"ApexFlsViolation", "AvoidDatabaseOperationInLoop"},
			goldfile: filepath.Join("sampleRelevantWorkspace3", "EntireWorkspace_violations.goldfile.json"),
			runDir:   ws("sampleRelevantWorkspace3"),
		},
		{
			name:     "workspace_without_the_visualforce_page",
			files:    []string{ws("sampleRelevantWorkspace3", "classes")},
			rules:    []string{"ApexFlsViolation", "AvoidDatabaseOperationInLoop"},
			goldfile: filepath.Join("sampleRelevantWorkspace3", "ApexFilesOnly_violations.goldfile.json"),
			runDir:   ws("sampleRelevantWorkspace3"),
		},
		{
			name:     "only_one_selected_rule_violated",
			files:    []string{ws("sampleRelevantWorkspace")},
			rules:    []string{"ApexFlsViolation", "AvoidDatabaseOperationInLoop"},
			goldfile: filepath.Join("sampleRelevantWorkspace", "ApexFlsViolation_violations.goldfile.json"),
			runDir:   ws("sampleRelevantWorkspace"),
		},
	}
}

func TestRunRules_recorded_upstream_workspaces_match_goldfiles(t *testing.T) {
	for _, c := range upstreamCases() {
		t.Run(c.name, func(t *testing.T) {
			results, _ := runEngine(t, recordingRunner{t: t, name: "upstream_" + c.name}, "aer", c.files, c.targets, c.rules)
			got, want := toGold(results), readGoldfile(t, c.goldfile, c.runDir)
			if asJSON(got) != asJSON(want) {
				t.Errorf("violations differ\ngot:  %s\nwant: %s", asJSON(got), asJSON(want))
			}
		})
	}
}

// TestRunRules_recorded_samples_match_expected_violations runs every rule on
// the sample workspaces under testdata/samples and compares the violations
// with testdata/expected/<sample>.json, which SFGE_RECORD=1 rewrites.
// samples are the sample workspaces under testdata/samples.
var samples = []string{"argtypes", "dbquery", "dml", "fls", "loops", "nullcheck", "overloads", "regressions", "sharing", "types", "upstream_npe", "upstream_nullcheck", "values", "properties", "receivers", "statics", "vfpages", "fieldvalues", "collections", "methodvalues", "testedboolean", "argvalues", "ternarycondition", "soqlwhere", "thisvalue", "mapgetrecords", "whileloops", "listcontains", "indexargs", "propertychains", "querystrings", "customsettings", "interfaces", "describechecks", "stringtests", "unknownrecordtypes", "describenames", "recordfields", "loopvalues", "objectfields", "deserialize", "trycatch", "exceptionargs"}

func TestRunRules_recorded_samples_match_expected_violations(t *testing.T) {
	for _, sample := range samples {
		t.Run(sample, func(t *testing.T) {
			dir := mustAbs(filepath.Join("testdata", "samples", sample))
			results, _ := runEngine(t, recordingRunner{t: t, name: "sample_" + sample}, "aer", []string{dir}, nil, allRuleNames)
			got := strings.ReplaceAll(asJSON(toGold(results)), jsonEscape(mustAbs("testdata")), "{{TESTDATA}}")
			path := filepath.Join("testdata", "expected", sample+".json")
			if os.Getenv("SFGE_RECORD") != "" {
				if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(got+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != strings.TrimSuffix(string(want), "\n") {
				t.Errorf("violations differ\ngot:  %s\nwant: %s", got, want)
			}
		})
	}
}

// TestRunRules_recorded_samples_differ_from_SFGE_only_as_documented compares
// the violations of each sample workspace with those SFGE 5.16.0 reports for
// it, recorded in testdata/sfge/<sample>.txt by running SFGE on the sample.
// Each difference ("< " lines only SFGE reports, "> " lines only the engine
// reports) must be listed either in testdata/sfge/<sample>.bugs, after the
// name of the SFGE bug that causes it, or in testdata/sfge/<sample>.diff.
// The bugs are those engines/sfge/README.md lists as SFGE bugs the engine
// does not reproduce, and the .diff lines are the other differences.
// SFGE_RECORD=1 rewrites the .diff files with the differences the .bugs
// files do not list.
func TestRunRules_recorded_samples_differ_from_SFGE_only_as_documented(t *testing.T) {
	readme, err := os.ReadFile("README.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range samples {
		t.Run(sample, func(t *testing.T) {
			dir := mustAbs(filepath.Join("testdata", "samples", sample))
			results, _ := runEngine(t, recordingRunner{t: t, name: "sample_" + sample}, "aer", []string{dir}, nil, allRuleNames)
			sfgeText, err := os.ReadFile(filepath.Join("testdata", "sfge", sample+".txt"))
			if err != nil {
				t.Fatal(err)
			}
			differences := sfgeDifferences(strings.Split(strings.TrimSpace(string(sfgeText)), "\n"), sfgeLines(results))
			bugs := map[string]bool{}
			if text, err := os.ReadFile(filepath.Join("testdata", "sfge", sample+".bugs")); err == nil {
				for _, line := range strings.Split(strings.TrimSpace(string(text)), "\n") {
					if line == "" {
						continue
					}
					name, difference, ok := strings.Cut(line, " ")
					if !ok {
						t.Fatalf("%s.bugs: no bug name in %q", sample, line)
					}
					if !strings.Contains(string(readme), "`"+name+"`") {
						t.Errorf("%s.bugs: README.md does not describe SFGE bug %s", sample, name)
					}
					bugs[difference] = true
				}
			} else if !os.IsNotExist(err) {
				t.Fatal(err)
			}
			var rest []string
			for _, line := range differences {
				if bugs[line] {
					delete(bugs, line)
					continue
				}
				rest = append(rest, line)
			}
			for line := range bugs {
				t.Errorf("%s.bugs lists a difference the engine no longer has: %s", sample, line)
			}
			got := ""
			if len(rest) > 0 {
				got = strings.Join(rest, "\n") + "\n"
			}
			path := filepath.Join("testdata", "sfge", sample+".diff")
			if os.Getenv("SFGE_RECORD") != "" {
				if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if got != string(want) {
				t.Errorf("differences from SFGE not explained by SFGE bugs\ngot:\n%s\nwant:\n%s", got, want)
			}
		})
	}
}

// sfgeLines writes violations in the form of testdata/sfge/<sample>.txt:
// "Rule Entry.cls:line -> Sink.cls:line:column message" for a violation
// with an entry point, and "Rule File.cls:line:column message" otherwise.
func sfgeLines(results engineapi.EngineRunResults) []string {
	var lines []string
	for _, v := range results.Violations {
		locs := v.CodeLocations
		if len(locs) == 2 {
			lines = append(lines, fmt.Sprintf("%s %s:%d -> %s:%d:%d %s", v.RuleName, filepath.Base(locs[0].File), locs[0].StartLine,
				filepath.Base(locs[1].File), locs[1].StartLine, locs[1].StartColumn, v.Message))
		} else if len(locs) == 1 {
			lines = append(lines, fmt.Sprintf("%s %s:%d:%d %s", v.RuleName, filepath.Base(locs[0].File), locs[0].StartLine, locs[0].StartColumn, v.Message))
		}
	}
	return lines
}

// sfgeDifferences lists, sorted, the lines only sfge has, prefixed "< ", and
// those only port has, prefixed "> ".
func sfgeDifferences(sfge, port []string) []string {
	in := func(lines []string) map[string]bool {
		set := map[string]bool{}
		for _, l := range lines {
			if l != "" {
				set[l] = true
			}
		}
		return set
	}
	sfgeSet, portSet := in(sfge), in(port)
	var diff []string
	for l := range sfgeSet {
		if !portSet[l] {
			diff = append(diff, "< "+l)
		}
	}
	for l := range portSet {
		if !sfgeSet[l] {
			diff = append(diff, "> "+l)
		}
	}
	sort.Slice(diff, func(i, j int) bool {
		if diff[i][2:] != diff[j][2:] {
			return diff[i][2:] < diff[j][2:]
		}
		return diff[i] < diff[j]
	})
	return diff
}

func TestRunRules_returns_no_violations_when_no_rules_are_selected(t *testing.T) {
	runner := &fakeRunner{}
	engine := NewEngine(Config{AerCommand: "aer"}, runner)
	workspace := engineapi.NewWorkspace("id", []string{filepath.Join(upstreamDataFolder, "sampleRelevantWorkspace")}, nil, nil)
	results, err := engine.RunRules(context.Background(), nil, engineapi.RunOptions{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 0 || len(runner.calls) != 0 {
		t.Errorf("got %d violations and %d aer runs, want none", len(results.Violations), len(runner.calls))
	}
}

func TestRunRules_does_not_run_aer_when_no_apex_file_is_targeted(t *testing.T) {
	runner := &fakeRunner{}
	engine := NewEngine(Config{AerCommand: "aer"}, runner)
	workspace := engineapi.NewWorkspace("id", []string{filepath.Join(upstreamDataFolder, "sampleIrrelevantWorkspace")}, nil, nil)
	results, err := engine.RunRules(context.Background(), allRuleNames, engineapi.RunOptions{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 0 || len(runner.calls) != 0 {
		t.Errorf("got %d violations and %d aer runs, want none", len(results.Violations), len(runner.calls))
	}
}

func TestRunRules_passes_the_workspace_and_targeted_files_to_aer_deduce(t *testing.T) {
	runner := &fakeRunner{}
	engine := NewEngine(Config{AerCommand: "/opt/aer/bin/aer"}, runner)
	dir := filepath.Join(upstreamDataFolder, "sampleRelevantWorkspace2")
	target := filepath.Join(dir, "EntryClass1.cls")
	workspace := engineapi.NewWorkspace("id", []string{dir}, []string{target}, nil)
	if _, err := engine.RunRules(context.Background(), []string{"UnimplementedType"}, engineapi.RunOptions{Workspace: workspace}); err != nil {
		t.Fatal(err)
	}
	if len(runner.calls) != 2 {
		t.Fatalf("got %d aer runs, want 2", len(runner.calls))
	}
	deduce := runner.calls[1]
	if deduce.command != "/opt/aer/bin/aer" {
		t.Errorf("command %q, want /opt/aer/bin/aer", deduce.command)
	}
	wantArgs := []string{"deduce", dir, "--quiet", "--program", "-", "--query", "out_unimplemented(T, Kind)"}
	if strings.Join(deduce.args[:len(wantArgs)], " ") != strings.Join(wantArgs, " ") {
		t.Errorf("args %q, want prefix %q", deduce.args, wantArgs)
	}
	if !strings.Contains(deduce.stdin, "sf_target_file("+mangleString(canonicalPath(target))+").") {
		t.Errorf("program does not name the targeted file:\n%s", deduce.stdin[len(deduce.stdin)-300:])
	}
	if strings.Contains(deduce.stdin, "EntryClass2.cls") {
		t.Error("program names a file that is not targeted")
	}
}

func TestRunRules_reports_a_missing_aer_command_by_name(t *testing.T) {
	runner := &fakeRunner{err: &exec.Error{Name: "aer", Err: exec.ErrNotFound}}
	engine := NewEngine(Config{AerCommand: "aer"}, runner)
	workspace := engineapi.NewWorkspace("id", []string{filepath.Join(upstreamDataFolder, "sampleRelevantWorkspace")}, nil, nil)
	_, err := engine.RunRules(context.Background(), allRuleNames, engineapi.RunOptions{Workspace: workspace})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, part := range []string{"Could not run the command 'aer' for the 'sfge' engine", "engines.sfge.aer_command", "engines.sfge.disable_engine"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err, part)
		}
	}
}

func TestRunRules_names_the_facts_the_aer_command_does_not_give(t *testing.T) {
	var given []string
	for _, name := range requiredPredicates() {
		if name != "occursIn" && name != "overloadOf" {
			given = append(given, name)
		}
	}
	runner := &fakeRunner{predicates: given}
	engine := NewEngine(Config{AerCommand: "/opt/old/aer"}, runner)
	if _, err := engine.DescribeRules(context.Background(), engineapi.DescribeOptions{}); err != nil {
		t.Fatalf("describing the rules: %v", err)
	}
	workspace := engineapi.NewWorkspace("id", []string{filepath.Join(upstreamDataFolder, "sampleRelevantWorkspace")}, nil, nil)
	_, err := engine.RunRules(context.Background(), allRuleNames, engineapi.RunOptions{Workspace: workspace})
	if err == nil {
		t.Fatal("expected an error")
	}
	if len(runner.calls) != 1 {
		t.Errorf("runs %+v, want only the check of the facts", runner.calls)
	}
	for _, part := range []string{"The command '/opt/old/aer' for the 'sfge' engine", "does not give these facts", "occursIn, overloadOf.", "engines.sfge.aer_command"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err, part)
		}
	}
}

func TestRequiredPredicates_lists_the_facts_the_rules_read_and_not_the_ones_they_derive(t *testing.T) {
	required := strings.Join(requiredPredicates(), " ")
	for _, name := range []string{"occursIn", "invokes", "overloadOf", "assignsNull", "bindsRoot", "type"} {
		if !strings.Contains(" "+required+" ", " "+name+" ") {
			t.Errorf("%s is not required: %s", name, required)
		}
	}
	for _, name := range []string{"reach", "entry", "out_location", "isa", "sf_target_file", "matches"} {
		if strings.Contains(" "+required+" ", " "+name+" ") {
			t.Errorf("%s is required: %s", name, required)
		}
	}
}

func TestDescribeRules_reports_an_aer_command_that_does_not_exist(t *testing.T) {
	engine := NewEngine(Config{AerCommand: "/nonexistent/bin/aer"}, ExecRunner{})
	_, err := engine.DescribeRules(context.Background(), engineapi.DescribeOptions{})
	if err == nil || !strings.Contains(err.Error(), "Could not run the command '/nonexistent/bin/aer'") {
		t.Errorf("error %v does not name the command", err)
	}
}

func TestRunRules_reports_the_exit_code_and_standard_error_of_a_failed_aer_run(t *testing.T) {
	cmd := exec.Command("sh", "-c", "exit 3")
	exitErr := cmd.Run()
	runner := &fakeRunner{deduceErr: exitErr, deduceStderr: "analyze program: boom"}
	engine := NewEngine(Config{AerCommand: "aer"}, runner)
	workspace := engineapi.NewWorkspace("id", []string{filepath.Join(upstreamDataFolder, "sampleRelevantWorkspace")}, nil, nil)
	_, err := engine.RunRules(context.Background(), allRuleNames, engineapi.RunOptions{Workspace: workspace})
	if err == nil {
		t.Fatal("expected an error")
	}
	for _, part := range []string{"exited with non-zero exit code", "Exit code: 3", "analyze program: boom", "Command: aer deduce"} {
		if !strings.Contains(err.Error(), part) {
			t.Errorf("error %q does not contain %q", err, part)
		}
	}
}

func TestDescribeRules_matches_the_upstream_catalog(t *testing.T) {
	engine := NewEngine(Config{AerCommand: "aer"}, &fakeRunner{})
	descriptions, err := engine.DescribeRules(context.Background(), engineapi.DescribeOptions{})
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(upstreamDataFolder, "goldfiles", "all_rules.goldfile.json"))
	if err != nil {
		t.Fatal(err)
	}
	var upstream []struct {
		Name          string   `json:"name"`
		SeverityLevel int      `json:"severityLevel"`
		Tags          []string `json:"tags"`
		Description   string   `json:"description"`
		ResourceURLs  []string `json:"resourceUrls"`
	}
	if err := json.Unmarshal(data, &upstream); err != nil {
		t.Fatal(err)
	}
	var want, got []string
	for _, r := range upstream {
		want = append(want, fmt.Sprintf("%s|%d|%s|%s|%s", r.Name, r.SeverityLevel, strings.Join(r.Tags, ","), r.Description, strings.Join(r.ResourceURLs, ",")))
	}
	for _, d := range descriptions {
		got = append(got, fmt.Sprintf("%s|%d|%s|%s|%s", d.Name, d.SeverityLevel, strings.Join(d.Tags, ","), d.Description, strings.Join(d.ResourceURLs, ",")))
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("catalog differs\ngot:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestDescribeRules_returns_no_rules_for_a_workspace_without_relevant_files(t *testing.T) {
	runner := &fakeRunner{}
	engine := NewEngine(Config{AerCommand: "aer"}, runner)
	workspace := engineapi.NewWorkspace("id", []string{filepath.Join(upstreamDataFolder, "sampleIrrelevantWorkspace")}, nil, nil)
	descriptions, err := engine.DescribeRules(context.Background(), engineapi.DescribeOptions{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	if len(descriptions) != 0 || len(runner.calls) != 0 {
		t.Errorf("got %d rules and %d aer runs, want none", len(descriptions), len(runner.calls))
	}
}

func TestRunRules_warns_when_the_workspace_leaves_out_files_of_a_folder(t *testing.T) {
	workspace := []string{filepath.Join(upstreamDataFolder, "sampleRelevantWorkspace", "SomeClass.cls")}
	_, events := runEngine(t, recordingRunner{t: t, name: "upstream_one_file_of_a_folder"}, "aer", workspace, nil, []string{"ApexFlsViolation"})
	found := false
	for _, e := range events {
		if log, ok := e.(engineapi.LogEvent); ok && log.LogLevel == engineapi.LogLevelWarn &&
			strings.Contains(log.Message, "Specified workspace is missing 1 possibly-relevant file(s) from the folder "+filepath.Join(upstreamDataFolder, "sampleRelevantWorkspace")) {
			found = true
		}
	}
	if !found {
		t.Errorf("no warning about the missing file in %v", events)
	}
}

type fakeCall struct {
	command string
	args    []string
	stdin   string
}

// fakeRunner records the commands it is asked to run.  err fails every run;
// deduceErr fails the runs other than the probe of the predicates aer
// deduce gives, which predicates answers; nil predicates answers with every
// predicate the rules read.
type fakeRunner struct {
	calls        []fakeCall
	err          error
	deduceErr    error
	deduceStderr string
	predicates   []string
}

func (f *fakeRunner) Run(ctx context.Context, command string, args []string, stdin []byte) ([]byte, []byte, error) {
	f.calls = append(f.calls, fakeCall{command: command, args: args, stdin: string(stdin)})
	if f.err != nil {
		return nil, nil, f.err
	}
	if isPredicateProbe(args) {
		if f.predicates != nil {
			return []byte(predicateListing(f.predicates)), nil, nil
		}
		return []byte(predicateListing(requiredPredicates())), nil, nil
	}
	if f.deduceErr != nil {
		return nil, []byte(f.deduceStderr), f.deduceErr
	}
	return nil, nil, nil
}
