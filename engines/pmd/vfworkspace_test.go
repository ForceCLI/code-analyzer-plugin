package pmd

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// vfWorkspaceDifferences are the differences of the port from sf on
// testdata/vfWorkspace, written as jsWorkspaceDifference. Each comes from
// an upstream bug the port does not reproduce (PORT_NOTES.md, "Upstream
// bugs not reproduced"); in sf the file or the rule fails with a
// processing error instead.
var vfWorkspaceDifferences = []jsWorkspaceDifference{
	{"", "VfUnescapeEl force-app/main/default/pages/emptyctrl.page:2:27-2:31 Avoid unescaped user controlled content in EL",
		"bug 45: an empty controller attribute names no class"},
	{"", "VfUnescapeEl resolution/c7/pages/p.page:2:27-2:31 Avoid unescaped user controlled content in EL",
		"bug 45: a controller attribute with only an EL expression names no class"},
	{"", "VfUnescapeEl resolution/c1/pages/p.page:2:27-2:46 Avoid unescaped user controlled content in EL",
		"bug 46: a field file without a full name stands for the field its file name names"},
	{"", "VfUnescapeEl rules/pages/ifargs.page:2:20-2:31 Avoid unescaped user controlled content in EL",
		"bug 47: IF with two arguments"},
	{"", "VfUnescapeEl rules/pages/ifargs.page:2:43-2:53 Avoid unescaped user controlled content in EL",
		"bug 47: the other expressions of the file"},
	{"", "VfUnescapeEl rules/pages/ifargs.page:3:20-3:24 Avoid unescaped user controlled content in EL",
		"bug 47: the other expressions of the file"},
	{"", "AvoidHardcodedSecretsInVFAttrs rules/pages/secrets.component:5:33-5:46 Potential hardcoded secrets detected in component attributes",
		"bug 48: the attributes after apex:attribute elements without a usable name"},
	{"", "AvoidHardcodedSecretsInVFAttrs rules/pages/secrets.component:6:50-6:63 Potential hardcoded secrets detected in component attributes",
		"bug 48"},
	{"", "AvoidHardcodedSecretsInVFAttrs rules/pages/secrets.component:7:46-7:56 Potential hardcoded secrets detected in component attributes",
		"bug 48"},
	{"", "AvoidHardcodedSecretsInVFAttrs rules/pages/secrets.component:8:11-8:28 Potential hardcoded secrets detected in component attributes",
		"bug 48"},
	{"", "AvoidHardcodedSecretsInVFAttrs rules/pages/secrets.component:8:29-8:38 Potential hardcoded secrets detected in component attributes",
		"bug 48"},
}

// vfWorkspaceErrorsNotReported are the files of sf's processing errors
// that the port does not report, by bug, as many times as sf reports them.
var vfWorkspaceErrorsNotReported = []string{
	"force-app/main/default/pages/emptyctrl.page", // bug 45
	"resolution/c7/pages/p.page",                  // bug 45
	"resolution/c1/pages/p.page",                  // bug 46
	"rules/pages/ifargs.page",                     // bug 47
	"rules/pages/secrets.component",               // bug 48
	"rules/pages/static.page",                     // bug 49, once for each of the four rules
	"rules/pages/static.page",
	"rules/pages/static.page",
	"rules/pages/static.page",
}

// TestRunRules_matches_code_analyzer_on_the_visualforce_workspace compares
// a run of the 11 Visualforce rules with what sf reported for
// testdata/vfWorkspace (testdata/sf_run_vfWorkspace.json, captured with
// code-analyzer 5.17.0 by sf code-analyzer run -w . -r pmd:Visualforce in
// that folder, and the processing errors of its log with the folder
// written {WORKSPACE}): data types from Apex controllers and extensions
// and from object metadata of both formats, the errors of malformed
// metadata and of metadata with a document type (resolution/c9 and c10,
// which 5.16.0 read), an Apex class that does not parse, parse and
// lexical errors,
// and each rule with its edge cases. The port differs from sf only as
// vfWorkspaceDifferences lists, the violations of both come in the same
// order, and the processing errors are sf's except those of the bugs and
// the list of expected tokens of the Apex syntax error.
func TestRunRules_matches_code_analyzer_on_the_visualforce_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_run_vfWorkspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Violations       []capturedViolation `json:"violations"`
		ProcessingErrors []struct {
			File    string `json:"file"`
			Message string `json:"message"`
		} `json:"processingErrors"`
	}
	if err := json.Unmarshal(data, &captured); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, v := range captured.Violations {
		want = append(want, violationLine(v.Rule, v.File, v.StartLine, v.StartColumn, v.EndLine, v.EndColumn, v.Message))
	}
	var added []string
	for _, d := range vfWorkspaceDifferences {
		added = append(added, d.Port)
	}

	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	violations := run(t, engine, vfRules, newWorkspace(testDataPath("vfWorkspace")))
	root := testDataPath("vfWorkspace") + string(os.PathSeparator)
	var got, common []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		line := violationLine(v.RuleName, strings.TrimPrefix(l.File, root), l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message)
		got = append(got, line)
		if !slices.Contains(added, line) {
			common = append(common, line)
		}
	}
	sortedGot, sortedWant := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(append(slices.Clone(want), added...)))
	if !slices.Equal(sortedGot, sortedWant) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(sortedGot, "\n"), strings.Join(sortedWant, "\n"))
	}
	if !slices.Equal(common, want) {
		t.Errorf("order:\n%s\nwant\n%s", strings.Join(common, "\n"), strings.Join(want, "\n"))
	}

	notReported := slices.Clone(vfWorkspaceErrorsNotReported)
	var wantErrors []string
	for _, e := range captured.ProcessingErrors {
		if i := slices.Index(notReported, e.File); i >= 0 {
			notReported = slices.Delete(notReported, i, i+1)
			continue
		}
		message := strings.ReplaceAll(e.Message, "{WORKSPACE}", strings.TrimSuffix(root, string(os.PathSeparator)))
		wantErrors = append(wantErrors, getMessage("ProcessingErrorForFile", "PMD", root+e.File, engineapi.Indent(message, "    ")))
	}
	if len(notReported) != 0 {
		t.Errorf("sf does not report errors for %v", notReported)
	}
	var gotErrors []string
	for _, e := range events.logEvents(engineapi.LogLevelError) {
		gotErrors = append(gotErrors, e.Message)
	}
	slices.Sort(gotErrors)
	slices.Sort(wantErrors)
	if len(gotErrors) != len(wantErrors) {
		t.Fatalf("errors:\n%s\nwant\n%s", strings.Join(gotErrors, "\n"), strings.Join(wantErrors, "\n"))
	}
	for i := range wantErrors {
		// The expected tokens of the Apex syntax error come from
		// apexfmt's grammar; the rest of the message is PMD's.
		if strings.Contains(wantErrors[i], "SummitAST$ParseException") {
			prefix, _, _ := strings.Cut(wantErrors[i], "expecting {")
			_, suffix, _ := strings.Cut(wantErrors[i], "Identifier}")
			if !strings.HasPrefix(gotErrors[i], prefix) || !strings.HasSuffix(gotErrors[i], suffix) {
				t.Errorf("error:\n%s\nwant\n%s", gotErrors[i], wantErrors[i])
			}
			continue
		}
		if gotErrors[i] != wantErrors[i] {
			t.Errorf("error:\n%s\nwant\n%s", gotErrors[i], wantErrors[i])
		}
	}
}
