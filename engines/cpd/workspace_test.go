package cpd

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// workspaceRules are the rules of the six languages.
var workspaceRules = []string{"DetectCopyPasteForApex", "DetectCopyPasteForHtml", "DetectCopyPasteForJavascript",
	"DetectCopyPasteForTypescript", "DetectCopyPasteForVisualforce", "DetectCopyPasteForXml"}

type sfRun struct {
	Violations []struct {
		Rule      string `json:"rule"`
		Message   string `json:"message"`
		Locations []struct {
			File                                       string
			StartLine, StartColumn, EndLine, EndColumn int
		} `json:"locations"`
	} `json:"violations"`
	ProcessingErrors []struct {
		File    string `json:"file"`
		Message string `json:"message"`
	} `json:"processingErrors"`
}

func violationLines(violations []engineapi.Violation) []string {
	var lines []string
	for _, v := range violations {
		var locations []string
		for _, l := range v.CodeLocations {
			file := strings.TrimPrefix(l.File, testDataPath("cpdWorkspace")+string(os.PathSeparator))
			locations = append(locations, fmt.Sprintf("%s:%d:%d-%d:%d", file, l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn))
		}
		lines = append(lines, v.RuleName+" | "+v.Message+" | "+strings.Join(locations, " "))
	}
	return lines
}

// runWorkspace runs the rules on testdata/cpdWorkspace with the minimum
// token counts of its code-analyzer.yml and returns the violations and the
// processing errors with paths relative to the workspace.
func runWorkspace(t *testing.T) ([]string, []string) {
	t.Helper()
	engine := NewEngine(configWith(func(c *Config) {
		c.MinimumTokens = map[string]int{LanguageApex: 20, LanguageHTML: 15, LanguageJavaScript: 20,
			LanguageTypeScript: 20, LanguageVisualforce: 20, LanguageXML: 15}
	}))
	var errors []string
	engine.OnEvent(func(event engineapi.Event) {
		if e, ok := event.(engineapi.LogEvent); ok && e.LogLevel == engineapi.LogLevelError {
			errors = append(errors, strings.ReplaceAll(e.Message, testDataPath("cpdWorkspace")+string(os.PathSeparator), ""))
		}
	})
	violations := mustRunRules(t, engine, workspaceRules, newWorkspace(testDataPath("cpdWorkspace")))
	return violationLines(violations), errors
}

func capturedWorkspaceRun(t *testing.T) ([]string, []string) {
	t.Helper()
	data, err := os.ReadFile(testDataPath("sf_run_cpdWorkspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captured sfRun
	if err := json.Unmarshal(data, &captured); err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, v := range captured.Violations {
		var locations []string
		for _, l := range v.Locations {
			locations = append(locations, fmt.Sprintf("%s:%d:%d-%d:%d", l.File, l.StartLine, l.StartColumn, l.EndLine, l.EndColumn))
		}
		lines = append(lines, v.Rule+" | "+v.Message+" | "+strings.Join(locations, " "))
	}
	var errors []string
	for _, e := range captured.ProcessingErrors {
		errors = append(errors, getMessage("ProcessingErrorForFile", "CPD", e.File, engineapi.Indent(e.Message, "    ")))
	}
	return lines, errors
}

func replaceLine(t *testing.T, lines []string, old, new string) []string {
	t.Helper()
	i := slices.Index(lines, old)
	if i < 0 {
		t.Fatalf("sf did not report %s", old)
	}
	lines = slices.Clone(lines)
	if new == "" {
		return slices.Delete(lines, i, i+1)
	}
	lines[i] = new
	return lines
}

const (
	nestedTemplateSf   = "DetectCopyPasteForJavascript | Duplicate code detected for language 'javascript'. Found 2 code locations containing the same block of code consisting of 48 tokens across 7 lines. | js/templates.js:1:23-7:2 js/templates.js:8:24-14:2"
	nestedTemplatePort = "DetectCopyPasteForJavascript | Duplicate code detected for language 'javascript'. Found 2 code locations containing the same block of code consisting of 42 tokens across 7 lines. | js/templates.js:1:23-7:2 js/templates.js:8:24-14:2"
)

// TestRunRules_matches_code_analyzer_on_the_cpd_workspace compares a run
// on testdata/cpdWorkspace with what sf reported
// (testdata/sf_run_cpdWorkspace.json, captured with code-analyzer 5.17.0
// by sf code-analyzer run -w . -r cpd in that folder, with the processing
// errors of its log): the violations in their order and the processing
// errors.  The port differs where upstream has a bug (PORT_NOTES.md,
// "Upstream bugs not reproduced"):
//
//   - PMD reads the content of a script element as markup, which gives
//     html/page.html four more tokens (p, x, /p and a second text).
//   - PMD locates the tokens after the emoji of apex/Repeated.cls one
//     column too early.
//   - PMD's ECMAScript 5 lexer fails on the private field of
//     js/statements.js, so sf reports no duplicate in it.
//   - PMD's ECMAScript 5 lexer ends a template literal at the first
//     backquote of a nested one, which gives js/templates.js six more
//     tokens.
//   - PMD's Visualforce lexer reads the content of a script element as
//     markup, and fails on the "<" of its loop in vf/first.page and
//     vf/second.page; the port reads the content as the parser reads it,
//     so it finds the duplicates of those pages, of the functions of
//     vf/scripts.component and of the markup the four pages share.
func TestRunRules_matches_code_analyzer_on_the_cpd_workspace(t *testing.T) {
	want, wantErrors := capturedWorkspaceRun(t)
	vfDuplicate := "DetectCopyPasteForVisualforce | Duplicate code detected for language 'visualforce'. Found %d code locations containing the same block of code consisting of %d tokens across %d lines. | %s"
	want = replaceLine(t, want,
		fmt.Sprintf(vfDuplicate, 2, 43, 4, "vf/fourth.component:3:30-6:11 vf/third.component:3:25-6:11"),
		fmt.Sprintf(vfDuplicate, 2, 126, 12, "vf/first.page:1:1-12:13 vf/second.page:1:1-12:13"))
	want = slices.Insert(want, 1,
		fmt.Sprintf(vfDuplicate, 2, 88, 1, "vf/scripts.component:3:21-3:125 vf/scripts.component:4:23-4:127"),
		fmt.Sprintf(vfDuplicate, 2, 61, 7, "vf/first.page:1:1-7:17 vf/third.component:1:1-7:17"),
		fmt.Sprintf(vfDuplicate, 4, 43, 4, "vf/first.page:3:25-6:11 vf/fourth.component:3:30-6:11 vf/second.page:3:25-6:11 vf/third.component:3:25-6:11"))
	want = replaceLine(t, want,
		"DetectCopyPasteForHtml | Duplicate code detected for language 'html'. Found 2 code locations containing the same block of code consisting of 34 tokens across 11 lines. | html/copy.html:1:1-11:9 html/page.html:1:1-11:9",
		"DetectCopyPasteForHtml | Duplicate code detected for language 'html'. Found 2 code locations containing the same block of code consisting of 30 tokens across 11 lines. | html/copy.html:1:1-11:9 html/page.html:1:1-11:9")
	want = replaceLine(t, want,
		"DetectCopyPasteForApex | Duplicate code detected for language 'apex'. Found 2 code locations containing the same block of code consisting of 32 tokens across 7 lines. | apex/Repeated.cls:2:32-8:6 apex/Repeated.cls:26:32-32:5",
		"DetectCopyPasteForApex | Duplicate code detected for language 'apex'. Found 2 code locations containing the same block of code consisting of 32 tokens across 7 lines. | apex/Repeated.cls:2:32-8:6 apex/Repeated.cls:26:33-32:6")
	want = replaceLine(t, want, nestedTemplateSf, nestedTemplatePort)
	want = append(want, "DetectCopyPasteForJavascript | Duplicate code detected for language 'javascript'. Found 2 code locations containing the same block of code consisting of 34 tokens across 9 lines. | js/statements.js:8:11-16:2 js/statements.js:17:11-25:2")
	// The errors of vf/first.page, vf/second.page and js/statements.js.
	wantErrors = slices.Delete(wantErrors, len(wantErrors)-1, len(wantErrors))
	wantErrors = slices.Delete(wantErrors, 3, 4)
	wantErrors = slices.Delete(wantErrors, 1, 2)

	got, gotErrors := runWorkspace(t)
	if !slices.Equal(got, want) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(gotErrors, wantErrors) {
		t.Errorf("errors:\n%s\nwant\n%s", strings.Join(gotErrors, "\n"), strings.Join(wantErrors, "\n"))
	}
}

// TestRunRules_with_quirks_reproduces_code_analyzer_on_the_cpd_workspace
// runs the same comparison with quirks, which reproduces the upstream
// bugs other than the one of nested template literals.
func TestRunRules_with_quirks_reproduces_code_analyzer_on_the_cpd_workspace(t *testing.T) {
	quirks = true
	defer func() { quirks = false }()
	want, wantErrors := capturedWorkspaceRun(t)
	want = replaceLine(t, want, nestedTemplateSf, nestedTemplatePort)
	got, gotErrors := runWorkspace(t)
	if !slices.Equal(got, want) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	if !slices.Equal(gotErrors, wantErrors) {
		t.Errorf("errors:\n%s\nwant\n%s", strings.Join(gotErrors, "\n"), strings.Join(wantErrors, "\n"))
	}
}
