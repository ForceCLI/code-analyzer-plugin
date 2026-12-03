package flow

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/flow/scanner"
)

var preventPassingUserDataRules = []string{"PreventPassingUserDataIntoElementWithoutSharing", "PreventPassingUserDataIntoElementWithSharing"}

const (
	withoutSharingMessage = "User controlled data is sent to a DB Element (RecordLookups, RecordCreates, RecordUpdates, RecordDeletes) in System context without sharing. This can result in privilege escalation if the user does not have permission to access the underlying record."
	withSharingMessage    = "User controlled data is sent to a DB Element (RecordLookups, RecordCreates, RecordUpdates, RecordDeletes) in System context with sharing. This can result in privilege escalation if the user does not have permission to access the underlying record."
)

func loc(file string, line int, comment string) engineapi.CodeLocation {
	return engineapi.CodeLocation{File: file, StartLine: line, StartColumn: 1, Comment: comment}
}

func flowViolation(rule, message string, locations ...engineapi.CodeLocation) engineapi.Violation {
	return engineapi.Violation{RuleName: rule, Message: message, CodeLocations: locations,
		PrimaryLocationIndex: len(locations) - 1, ResourceURLs: []string{}}
}

func containsViolation(violations []engineapi.Violation, v engineapi.Violation) bool {
	for _, x := range violations {
		if reflect.DeepEqual(x, v) {
			return true
		}
	}
	return false
}

func expectViolations(t *testing.T, got []engineapi.Violation, expected ...engineapi.Violation) {
	t.Helper()
	if len(got) != len(expected) {
		t.Fatalf("got %d violations, expected %d: %+v", len(got), len(expected), got)
	}
	for _, v := range expected {
		if !containsViolation(got, v) {
			t.Errorf("missing violation %+v", v)
		}
	}
}

type examplePaths struct {
	multiple, example1, example2, example3, parent, subflow string
}

func examples(t *testing.T) examplePaths {
	m := exampleWorkspace(t, "contains-multiple-flows")
	return examplePaths{
		multiple: m,
		example1: filepath.Join(m, "example1_containsWithoutSharingViolations.flow-meta.xml"),
		example2: filepath.Join(m, "example2_containsWithSharingViolations.flow"),
		example3: filepath.Join(m, "example3_containsNoViolations.flow"),
		parent:   filepath.Join(m, "example4_parentFlow.flow-meta.xml"),
		subflow:  filepath.Join(m, "example4_subflow.flow-meta.xml"),
	}
}

func example1Violations(p examplePaths) (engineapi.Violation, engineapi.Violation) {
	return flowViolation("PreventPassingUserDataIntoElementWithoutSharing", withoutSharingMessage,
			loc(p.example1, 124, "change_subject_of_case.change_subject_of_case: Initialization"),
			loc(p.example1, 26, "change_subject_of_case.change_subject_of_case influences change_subj_assignment.another_case_holder.Subject: Variable Assignment"),
			loc(p.example1, 102, "change_subj_assignment.another_case_holder.Subject influences update_to_new_subject.update_to_new_subject: flow into recordUpdates via influence over update_to_new_subject in run mode SystemModeWithoutSharing")),
		flowViolation("PreventPassingUserDataIntoElementWithoutSharing", withoutSharingMessage,
			loc(p.example1, 124, "change_subject_of_case.change_subject_of_case: Initialization"),
			loc(p.example1, 26, "change_subject_of_case.change_subject_of_case influences change_subj_assignment.another_case_holder.Subject: Variable Assignment"),
			loc(p.example1, 69, "change_subj_assignment.another_case_holder.Subject influences delete_created_case.delete_created_case: flow into recordDeletes via influence over delete_created_case in run mode SystemModeWithoutSharing"))
}

func example2Violations(p examplePaths) (engineapi.Violation, engineapi.Violation) {
	return flowViolation("PreventPassingUserDataIntoElementWithSharing", withSharingMessage,
			loc(p.example2, 124, "change_subject_of_case.change_subject_of_case: Initialization"),
			loc(p.example2, 26, "change_subject_of_case.change_subject_of_case influences change_subj_assignment.another_case_holder.Subject: Variable Assignment"),
			loc(p.example2, 102, "change_subj_assignment.another_case_holder.Subject influences update_to_new_subject.update_to_new_subject: flow into recordUpdates via influence over update_to_new_subject in run mode SystemModeWithSharing")),
		flowViolation("PreventPassingUserDataIntoElementWithSharing", withSharingMessage,
			loc(p.example2, 124, "change_subject_of_case.change_subject_of_case: Initialization"),
			loc(p.example2, 26, "change_subject_of_case.change_subject_of_case influences change_subj_assignment.another_case_holder.Subject: Variable Assignment"),
			loc(p.example2, 69, "change_subj_assignment.another_case_holder.Subject influences delete_created_case.delete_created_case: flow into recordDeletes via influence over delete_created_case in run mode SystemModeWithSharing"))
}

func example4SharedViolation(p examplePaths, field string) engineapi.Violation {
	return flowViolation("PreventPassingUserDataIntoElementWithoutSharing", withoutSharingMessage,
		loc(p.parent, 91, "input_text.input_text: Initialization"),
		loc(p.parent, 10, "input_text.input_text influences assign_input_to_var.parent_input_var: Variable Assignment"),
		loc(p.parent, 109, "assign_input_to_var.parent_input_var influences call_subflow.input_var1: output via subflow assignment"),
		loc(p.subflow, 46, "call_subflow.input_var1 influences create_case."+field+": flow into recordCreates via influence over "+field+" in run mode SystemModeWithoutSharing"))
}

func example4Violation3(p examplePaths) engineapi.Violation {
	return flowViolation("PreventPassingUserDataIntoElementWithoutSharing", withoutSharingMessage,
		loc(p.subflow, 82, "enter_text_subflow.enter_text_subflow: Initialization"),
		loc(p.subflow, 19, "enter_text_subflow.enter_text_subflow influences combine_vars.combine_vars: Parsed from formulas"),
		loc(p.subflow, 10, "combine_vars.combine_vars influences assign_enter_to_output.output_var1: Variable Assignment"),
		loc(p.parent, 109, "assign_enter_to_output.output_var1 influences call_subflow.call_subflow.output_var1: output via subflow assignment"),
		loc(p.parent, 42, "call_subflow.call_subflow.output_var1 influences get_records.SuppliedName: flow into recordLookups via influence over SuppliedName in run mode SystemModeWithoutSharing"))
}

func TestEngineName(t *testing.T) {
	if got := NewEngine(nil).Name(); got != "flow" {
		t.Fatalf("got %q", got)
	}
}

func TestEndToEndDescribeRunAndConvert(t *testing.T) {
	p := examples(t)
	e := NewEngine(fixedClock())
	var describeProgress, runProgress []float64
	var debugLogs []string
	e.OnEvent(func(ev engineapi.Event) {
		switch x := ev.(type) {
		case engineapi.DescribeRulesProgressEvent:
			describeProgress = append(describeProgress, x.PercentComplete)
		case engineapi.RunRulesProgressEvent:
			runProgress = append(runProgress, x.PercentComplete)
		case engineapi.LogEvent:
			if x.LogLevel == engineapi.LogLevelDebug {
				debugLogs = append(debugLogs, x.Message)
			}
		}
	})
	workspace := engineapi.NewWorkspace("id", []string{p.multiple}, nil, nil)

	rules, err := e.DescribeRules(context.Background(), createDescribeOptions(t, workspace))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != 15 {
		t.Fatalf("got %d rules", len(rules))
	}
	if !reflect.DeepEqual(describeProgress, []float64{0, 75, 100}) {
		t.Errorf("describe progress %v", describeProgress)
	}

	runOptions := createRunOptions(t, workspace)
	expectedLogFile := filepath.Join(runOptions.LogFolder, "sfca-flow-2025_02_20_14_30_18_014.log")
	var names []string
	for _, r := range rules {
		names = append(names, r.Name)
	}
	results, err := e.RunRules(context.Background(), names, runOptions)
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, v := range results.Violations {
		counts[v.RuleName]++
	}
	expectedCounts := map[string]int{
		"MissingDescription":                              56,
		"MissingFaultHandler":                             8,
		"PreventPassingUserDataIntoElementWithoutSharing": 5,
		"PreventPassingUserDataIntoElementWithSharing":    2,
	}
	if !reflect.DeepEqual(counts, expectedCounts) {
		t.Errorf("counts %v", counts)
	}
	for _, v := range []engineapi.Violation{
		{RuleName: "MissingDescription",
			Message:              "An element contains a label that is missing a description. Document all elements with labels to make the flow comprehensible to future maintainers.",
			CodeLocations:        []engineapi.CodeLocation{{File: p.example2, StartLine: 225, StartColumn: 1}},
			PrimaryLocationIndex: 0, ResourceURLs: []string{}},
		{RuleName: "MissingFaultHandler",
			Message:              "An element that can fire fault events is missing fault handlers. Add fault handlers to all Create Records, Update Records, Delete Records, Action Calls, and Subflows.",
			CodeLocations:        []engineapi.CodeLocation{{File: p.subflow, StartLine: 46, StartColumn: 1}},
			PrimaryLocationIndex: 0, ResourceURLs: []string{}},
	} {
		if !containsViolation(results.Violations, v) {
			t.Errorf("missing %+v", v)
		}
	}
	if !reflect.DeepEqual(runProgress, []float64{0, 10, 10, 26, 42, 58, 74, 100}) {
		t.Errorf("run progress %v", runProgress)
	}
	if !reflect.DeepEqual(debugLogs, []string{getMessage("WritingFlowLogToFile", expectedLogFile)}) {
		t.Errorf("debug logs %v", debugLogs)
	}
	contents, err := os.ReadFile(expectedLogFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(contents), "DEBUG") {
		t.Error("the Flow Scanner log is not at debug level")
	}
}

func TestDescribeRulesMatchesGoldfile(t *testing.T) {
	var expected []struct {
		Name          string   `json:"name"`
		Description   string   `json:"description"`
		SeverityLevel int      `json:"severityLevel"`
		Tags          []string `json:"tags"`
		ResourceURLs  []string `json:"resourceUrls"`
	}
	readJSONFile(t, filepath.Join("testdata", "goldfiles", "all_rules.goldfile.json"), &expected)
	rules, err := NewEngine(nil).DescribeRules(context.Background(), createDescribeOptions(t, nil))
	if err != nil {
		t.Fatal(err)
	}
	if len(rules) != len(expected) {
		t.Fatalf("got %d rules, expected %d", len(rules), len(expected))
	}
	for i, r := range rules {
		x := expected[i]
		if r.Name != x.Name || r.Description != x.Description || int(r.SeverityLevel) != x.SeverityLevel ||
			!reflect.DeepEqual(r.Tags, x.Tags) || !reflect.DeepEqual(r.ResourceURLs, x.ResourceURLs) {
			t.Errorf("rule %d: got %+v, expected %+v", i, r, x)
		}
	}
}

func TestDescribeRulesWorkspaceProcessing(t *testing.T) {
	p := examples(t)
	withRules := map[string]*engineapi.Workspace{
		"is undefined":                              nil,
		"contains *.flow-meta.xml files only":       engineapi.NewWorkspace("id", []string{p.example1}, nil, nil),
		"contains *.flow files only":                engineapi.NewWorkspace("id", []string{p.example2}, nil, nil),
		"contains *.flow-meta.xml and *.flow files": engineapi.NewWorkspace("id", []string{p.multiple}, nil, nil),
	}
	for desc, w := range withRules {
		t.Run("When workspace "+desc+", rules are returned", func(t *testing.T) {
			rules, err := NewEngine(nil).DescribeRules(context.Background(), createDescribeOptions(t, w))
			if err != nil {
				t.Fatal(err)
			}
			if len(rules) != 15 {
				t.Fatalf("got %d rules", len(rules))
			}
		})
	}
	withoutRules := map[string]*engineapi.Workspace{
		"is folder that contains no flow files": engineapi.NewWorkspace("id", []string{exampleWorkspace(t, "contains-no-flows")}, nil, nil),
		"is file that is not a flow file but lives in a folder with flow files": engineapi.NewWorkspace("id",
			[]string{filepath.Join(p.multiple, "shouldNotGetPickedUpByFlowScanner.xml")}, nil, nil),
	}
	for desc, w := range withoutRules {
		t.Run("When workspace "+desc+", no rules are returned", func(t *testing.T) {
			rules, err := NewEngine(nil).DescribeRules(context.Background(), createDescribeOptions(t, w))
			if err != nil {
				t.Fatal(err)
			}
			if len(rules) != 0 {
				t.Fatalf("got %d rules", len(rules))
			}
		})
	}
}

func TestRunRulesWithSharingAndWithoutSharingViolations(t *testing.T) {
	p := examples(t)
	res := runEngine(t, preventPassingUserDataRules, engineapi.NewWorkspace("id", []string{p.multiple}, nil, nil))
	e1a, e1b := example1Violations(p)
	e2a, e2b := example2Violations(p)
	expectViolations(t, res.Violations, e1a, e1b, e2a, e2b,
		example4SharedViolation(p, "AccountId"), example4SharedViolation(p, "SuppliedName"), example4Violation3(p))
}

func TestRunRulesOnlySelectedRule(t *testing.T) {
	p := examples(t)
	w := engineapi.NewWorkspace("id", []string{filepath.Join(testDataFolder(t), "example workspaces")}, []string{p.multiple}, nil)
	res := runEngine(t, []string{"PreventPassingUserDataIntoElementWithSharing"}, w)
	e2a, e2b := example2Violations(p)
	expectViolations(t, res.Violations, e2a, e2b)
}

func TestRunRulesWorkspaceWithSomeFilesOfFolder(t *testing.T) {
	p := examples(t)
	res := runEngine(t, preventPassingUserDataRules, engineapi.NewWorkspace("id", []string{p.example2}, nil, nil))
	e2a, e2b := example2Violations(p)
	expectViolations(t, res.Violations, e2a, e2b)
}

func TestRunRulesWorkspaceWithoutFlows(t *testing.T) {
	res := runEngine(t, preventPassingUserDataRules, engineapi.NewWorkspace("id", []string{exampleWorkspace(t, "contains-no-flows")}, nil, nil))
	expectViolations(t, res.Violations)
}

func TestRunRulesFlowWithoutViolationsInFolderWithViolations(t *testing.T) {
	p := examples(t)
	res := runEngine(t, preventPassingUserDataRules, engineapi.NewWorkspace("id", []string{p.example3}, nil, nil))
	expectViolations(t, res.Violations)
}

func TestRunRulesTargetedFilesWithoutViolations(t *testing.T) {
	p := examples(t)
	res := runEngine(t, preventPassingUserDataRules, engineapi.NewWorkspace("id", []string{p.multiple}, []string{p.example3}, nil))
	expectViolations(t, res.Violations)
}

func TestRunRulesOnlyTargetedFilesReportViolations(t *testing.T) {
	p := examples(t)
	res := runEngine(t, preventPassingUserDataRules, engineapi.NewWorkspace("id", []string{p.multiple}, []string{p.example1}, nil))
	e1a, e1b := example1Violations(p)
	expectViolations(t, res.Violations, e1a, e1b)
}

func TestRunRulesSingleFlowWithoutViolations(t *testing.T) {
	res := runEngine(t, preventPassingUserDataRules, engineapi.NewWorkspace("id", []string{exampleWorkspace(t, "contains-one-flow-no-violations")}, nil, nil))
	expectViolations(t, res.Violations)
}

func TestRunRulesParentWithoutSubflow(t *testing.T) {
	p := examples(t)
	for _, w := range []*engineapi.Workspace{
		engineapi.NewWorkspace("id", []string{exampleWorkspace(t, "contains-parent-without-subflow")}, nil, nil),
		engineapi.NewWorkspace("id", []string{p.parent}, nil, nil),
	} {
		expectViolations(t, runEngine(t, preventPassingUserDataRules, w).Violations)
	}
}

func TestRunRulesSubflowWithoutParent(t *testing.T) {
	p := examples(t)
	for _, w := range []*engineapi.Workspace{
		engineapi.NewWorkspace("id", []string{exampleWorkspace(t, "contains-subflow-without-parent")}, nil, nil),
		engineapi.NewWorkspace("id", []string{p.subflow}, nil, nil),
	} {
		expectViolations(t, runEngine(t, preventPassingUserDataRules, w).Violations)
	}
}

func TestRunRulesParentWithSourceCallsChildWithSink(t *testing.T) {
	ws := exampleWorkspace(t, "parent-with-source-calls-sub-with-sink")
	noViolations := exampleWorkspace(t, "contains-one-flow-no-violations")
	parent := filepath.Join(ws, "parent_with_source.flow-meta.xml")
	child := filepath.Join(ws, "child_with_sink.flow-meta.xml")
	expected := flowViolation("PreventPassingUserDataIntoElementWithoutSharing", withoutSharingMessage,
		loc(parent, 54, "input_text.input_text: Initialization"),
		loc(parent, 10, "input_text.input_text influences assign_input_to_var.parent_input_var: Variable Assignment"),
		loc(parent, 72, "assign_input_to_var.parent_input_var influences call_subflow.input_var1: output via subflow assignment"),
		loc(child, 27, "call_subflow.input_var1 influences create_case.AccountId: flow into recordCreates via influence over AccountId in run mode SystemModeWithoutSharing"))
	cases := []struct {
		name      string
		workspace *engineapi.Workspace
		expected  []engineapi.Violation
	}{
		{"both in workspace and targeted", engineapi.NewWorkspace("someId", []string{ws}, nil, nil), []engineapi.Violation{expected}},
		{"neither targeted", engineapi.NewWorkspace("someId", []string{ws, noViolations}, []string{noViolations}, nil), nil},
		{"only child targeted", engineapi.NewWorkspace("someId", []string{ws}, []string{child}, nil), nil},
		{"only parent targeted", engineapi.NewWorkspace("someId", []string{ws}, []string{parent}, nil), []engineapi.Violation{expected}},
		{"only parent in workspace", engineapi.NewWorkspace("someId", []string{parent}, []string{parent}, nil), nil},
		{"only child in workspace", engineapi.NewWorkspace("someId", []string{child}, []string{child}, nil), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := runEngine(t, preventPassingUserDataRules, c.workspace)
			expectViolations(t, res.Violations, c.expected...)
			if len(c.expected) == 1 && !reflect.DeepEqual(res.Violations[0], c.expected[0]) {
				t.Errorf("got %+v", res.Violations[0])
			}
		})
	}
}

func TestRunRulesParentWithSinkCallsChildWithSource(t *testing.T) {
	ws := exampleWorkspace(t, "parent-with-sink-calls-sub-with-source")
	p := examples(t)
	parent := filepath.Join(ws, "parent_with_sink.flow-meta.xml")
	child := filepath.Join(ws, "child_with_source.flow-meta.xml")
	expected := flowViolation("PreventPassingUserDataIntoElementWithoutSharing", withoutSharingMessage,
		loc(child, 35, "enter_text_subflow.enter_text_subflow: Initialization"),
		loc(child, 10, "enter_text_subflow.enter_text_subflow influences assign_enter_to_output.output_var1: Variable Assignment"),
		loc(parent, 35, "assign_enter_to_output.output_var1 influences call_subflow.call_subflow.output_var1: output via subflow assignment"),
		loc(parent, 8, "call_subflow.call_subflow.output_var1 influences get_records.SuppliedName: flow into recordLookups via influence over SuppliedName in run mode SystemModeWithoutSharing"))
	cases := []struct {
		name      string
		workspace *engineapi.Workspace
		expected  []engineapi.Violation
	}{
		{"both in workspace and targeted", engineapi.NewWorkspace("someId", []string{ws}, nil, nil), []engineapi.Violation{expected}},
		{"neither targeted", engineapi.NewWorkspace("someId", []string{parent, child, p.example3}, []string{p.example3}, nil), nil},
		{"only child targeted", engineapi.NewWorkspace("someId", []string{ws}, []string{child}, nil), nil},
		{"only parent targeted", engineapi.NewWorkspace("someId", []string{ws}, []string{parent}, nil), []engineapi.Violation{expected}},
		{"only parent in workspace", engineapi.NewWorkspace("someId", []string{parent}, []string{parent}, nil), nil},
		{"only child in workspace", engineapi.NewWorkspace("someId", []string{child}, []string{child}, nil), nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res := runEngine(t, preventPassingUserDataRules, c.workspace)
			expectViolations(t, res.Violations, c.expected...)
		})
	}
}

func TestEngineVersionResemblesSemanticVersion(t *testing.T) {
	v, err := NewEngine(nil).EngineVersion(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`\d+\.\d+\.\d+.*`).MatchString(v) {
		t.Fatalf("got %q", v)
	}
}

func TestRuleNamesMatchQueryIDs(t *testing.T) {
	rules := AllRuleNames()
	queries := scanner.QueryIDs()
	sort.Strings(rules)
	sort.Strings(queries)
	if !reflect.DeepEqual(rules, queries) {
		t.Fatalf("rules %v, queries %v", rules, queries)
	}
	seen := map[string]bool{}
	for _, r := range rules {
		if seen[r] {
			t.Errorf("duplicate rule %s", r)
		}
		seen[r] = true
	}
}

// The upstream wrapper rejects results files that are not JSON or do not
// have the expected fields.  The Go engine has no results file; the same
// errors come from the scan outcomes that upstream turns into such files.
func TestScanOutcomesBecomeUpstreamErrors(t *testing.T) {
	folder := t.TempDir()
	if got := scanError(scanner.ErrEmptyResultsFile, filepath.Join(folder, "sfca-flow.log")).Error(); !strings.Contains(got, "Results file contents are not a valid JSON") {
		t.Errorf("got %q", got)
	}
	logFile := filepath.Join(folder, "sfca-flow.log")
	if got := scanError(scanner.ErrNoResultsFile, logFile).Error(); got != "Unexpected error: The Flow Scanner did not produce a results file, which usually means it failed to parse one or more flows. See the log file for details: "+logFile {
		t.Errorf("got %q", got)
	}
	job := &scanner.JobResult{QueryIDs: []string{"TriggerCallout"}, Results: map[string][]scanner.RuleResult{
		"TriggerCallout": {{QueryID: "TriggerCallout", Flow: []scanner.FlowNode{}}},
	}}
	if err := validateResults(job); err == nil || !strings.HasPrefix(err.Error(), "Unexpected error: Could not parse results from ") {
		t.Errorf("got %v", err)
	}
}
