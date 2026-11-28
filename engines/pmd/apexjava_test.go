package pmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// apexRuleNames returns the names of the 84 Apex rules the engine
// describes.
func apexRuleNames(t *testing.T) []string {
	t.Helper()
	infos, err := describeRulesFor(sfcaRulesetsToMakeAvailable, []string{"apex"})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, info := range infos {
		names = append(names, info.Name)
	}
	return names
}

// quotedMessageRules returns the rules whose message has a single quote
// that MessageFormat removes (upstream bug 1).
func quotedMessageRules(t *testing.T) map[string]bool {
	t.Helper()
	infos, err := describeRulesFor(sfcaRulesetsToMakeAvailable, []string{"apex"})
	if err != nil {
		t.Fatal(err)
	}
	quoted := map[string]bool{}
	for _, info := range infos {
		if strings.Contains(strings.ReplaceAll(info.Def.Message, "''", ""), "'") {
			quoted[info.Name] = true
		}
	}
	return quoted
}

// TestRunRules_matches_code_analyzer_on_the_apex_java_rules_workspace
// compares a run of all 84 Apex rules on testdata/apexJavaRulesWorkspace
// with what sf reported (testdata/sf_run_apexJavaRulesWorkspace.json,
// captured with code-analyzer 5.16.0 by sf code-analyzer run -w
// apexJavaRulesWorkspace -r pmd:Apex). The workspace has files that
// trigger each Java rule of Apex and its edge cases, in one folder per
// category. The port differs from sf where upstream has a bug
// (PORT_NOTES.md, "Upstream bugs not reproduced"); the differences are
// listed below. Messages are compared without the single quotes that
// MessageFormat removes from some rules' messages (bug 1).
func TestRunRules_matches_code_analyzer_on_the_apex_java_rules_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_run_apexJavaRulesWorkspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Violations []capturedViolation `json:"violations"`
	}
	if err := json.Unmarshal(data, &captured); err != nil {
		t.Fatal(err)
	}
	quoted := quotedMessageRules(t)
	line := func(rule, file string, startLine, startColumn, endLine, endColumn int, message string) string {
		if quoted[rule] {
			message = strings.ReplaceAll(message, "'", "")
		}
		return violationLine(rule, file, startLine, startColumn, endLine, endColumn, message)
	}
	var want []string
	for _, v := range captured.Violations {
		want = append(want, line(v.Rule, v.File, v.StartLine, v.StartColumn, v.EndLine, v.EndColumn, v.Message))
	}

	// Violations sf reports and the port does not, or reports otherwise.
	notInPort := []string{
		// A class without methods of its own has the highest method
		// value Integer.MIN_VALUE in upstream; the port reports 0.
		"NcssCount design/Big.cls:4:8-1150:2 The class 'Big' has a NCSS line count of 1,132 (limit: 500, highest: -2147483648).",
		"CognitiveComplexity design/CognitiveNested.cls:1:8-45:2 The class 'CognitiveNested' has a total cognitive complexity of 71 (highest -2147483648), current threshold is 50",
		// Upstream counts the first condition below a for loop instead
		// of the loop's own condition.
		"CyclomaticComplexity design/CycloLoops.cls:2:12-16:6 The method 'noCondition(Integer)' has a cyclomatic complexity of 13.",
		"CyclomaticComplexity design/CycloLoops.cls:17:12-26:6 The method 'ternaryInit(Integer, Boolean, Boolean)' has a cyclomatic complexity of 12.",
		// Upstream resolves the calls of constructors in the order of a
		// HashSet of nodes and reports this DML call in some runs only.
		"ApexCRUDViolation crud/CrudConstructorDml.cls:3:9-3:27 Validate CRUD permission before SOQL/DML operation or enforce user mode",
		// Upstream reports these twice: a constructor of a class named
		// Init, and calls in a nested class once per enclosing class.
		"ApexCSRF errorprone_performance/Init.cls:2:12-4:6 Avoid making DML operations in Apex class constructor or initializers",
		"AvoidUnsafePasswordManagementUse appexchange/Passwords.cls:26:13-26:47 resetPassword() is invoked inside a controller; ensure that resetPassword() does not use tainted input",
		"AvoidChangeProtectionUnprotected appexchange/Protection.cls:17:13-17:94 Object/Custom Permission changed to Unprotected inside a controller",
	}
	// Violations the port reports and sf does not.
	notInSf := []string{
		"NcssCount design/Big.cls:4:8-1150:2 The class 'Big' has a NCSS line count of 1,132 (limit: 500, highest: 0).",
		"CognitiveComplexity design/CognitiveNested.cls:1:8-45:2 The class 'CognitiveNested' has a total cognitive complexity of 71 (highest 0), current threshold is 50",
		"CyclomaticComplexity design/CycloLoops.cls:2:12-16:6 The method 'noCondition(Integer)' has a cyclomatic complexity of 12.",
		"CyclomaticComplexity design/CycloLoops.cls:17:12-26:6 The method 'ternaryInit(Integer, Boolean, Boolean)' has a cyclomatic complexity of 10.",
		// Upstream fails on Schema.sObjectType without an object and on
		// System.setPassword without a variable, and loses the file's
		// violations of the rule.
		"ApexCRUDViolation crud/CrudSchemaOnly.cls:4:13-4:22 Validate CRUD permission before SOQL/DML operation or enforce user mode",
		"ApexCRUDViolation crud/CrudSchemaOnly.cls:9:9-9:18 Validate CRUD permission before SOQL/DML operation or enforce user mode",
		"AvoidUnsafePasswordManagementUse appexchange/LiteralPassword.cls:9:9-9:43 resetPassword() is invoked inside a controller; ensure that resetPassword() does not use tainted input",
		// Upstream reads seeAllData from the class's first annotation,
		// whatever its name.
		"AvoidNonRestrictiveQueries errorprone_performance/QueriesSuppressedFirstTest.cls:6:27-6:51 Avoid SOQL queries without a where or limit statement",
		// Upstream does not check calls and assignments nested in other
		// calls and assignments.
		"AvoidHardcodedCredentialsInVarAssign appexchange/Credentials.cls:28:17-28:28 Hard coded credentials assigned to variable: secretToken  matched the token: TOKEN",
		"AvoidUnauthorizedGetSessionIdInApex appexchange/Sessions.cls:8:29-8:52 User of UserInfo.getSessionId might not be authorized",
		"AvoidUnauthorizedGetSessionIdInApex appexchange/Sessions.cls:9:14-9:37 User of UserInfo.getSessionId might not be authorized",
		"AvoidUnauthorizedGetSessionIdInApex appexchange/Headers.cls:12:52-12:75 User of UserInfo.getSessionId might not be authorized",
		"AvoidGetInstanceWithTaint appexchange/GetInstances.cls:9:31-9:67 getInstance() is invoked with tainted parameter",
		"AvoidInvalidCrudContentDistribution appexchange/ContentDist.cls:7:23-7:76 Do not use Schema.DescribeSObjectResult methods to enforce CRUD check on ContentDistribution",
	}
	for _, l := range notInPort {
		i := slices.Index(want, l)
		if i < 0 {
			t.Fatalf("sf does not report %s", l)
		}
		want = slices.Delete(want, i, i+1)
	}
	want = append(want, notInSf...)

	dir := testDataPath("apexJavaRulesWorkspace")
	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	violations := run(t, engine, apexRuleNames(t), newWorkspace(dir))
	var got []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		rel, err := filepath.Rel(dir, l.File)
		if err != nil {
			t.Fatal(err)
		}
		got = append(got, line(v.RuleName, filepath.ToSlash(rel), l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	sortedGot, sortedWant := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(sortedGot, sortedWant) {
		var onlyGot, onlyWant []string
		for _, l := range sortedGot {
			if !slices.Contains(sortedWant, l) {
				onlyGot = append(onlyGot, l)
			}
		}
		for _, l := range sortedWant {
			if !slices.Contains(sortedGot, l) {
				onlyWant = append(onlyWant, l)
			}
		}
		t.Errorf("%d violations, want %d\nonly the port:\n%s\nonly expected:\n%s", len(got), len(want),
			strings.Join(onlyGot, "\n"), strings.Join(onlyWant, "\n"))
	}
	// Apart from the differences, the violations come in sf's order.
	var sfOrder, portOrder []string
	for _, l := range want {
		if !slices.Contains(notInSf, l) {
			sfOrder = append(sfOrder, l)
		}
	}
	for _, l := range got {
		if !slices.Contains(notInSf, l) {
			portOrder = append(portOrder, l)
		}
	}
	for i := range min(len(sfOrder), len(portOrder)) {
		if sfOrder[i] != portOrder[i] {
			t.Errorf("violation %d: %s, sf reports %s", i, portOrder[i], sfOrder[i])
			break
		}
	}
	// sf reports processing errors for the three files where upstream
	// fails; the port reports none.
	if errs := events.logEvents(engineapi.LogLevelError); len(errs) != 0 {
		t.Errorf("errors = %v", errs)
	}
}
