package pmd

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// jsRules are the 19 rules of JavaScript that code-analyzer describes.
var jsRules = []string{"AssignmentInOperand", "AvoidConsoleStatements", "AvoidLwcBubblesComposedTrue", "AvoidTrailingComma",
	"AvoidWithStatement", "ConsistentReturn", "EqualComparison", "ForLoopsMustUseBraces-javascript", "GlobalVariable",
	"IfElseStmtsMustUseBraces-javascript", "IfStmtsMustUseBraces-javascript", "InaccurateNumericLiteral", "NoElseReturn",
	"ScopeForInVariable", "UnnecessaryBlock", "UnnecessaryParentheses", "UnreachableCode", "UseBaseWithParseInt",
	"WhileLoopsMustUseBraces-javascript"}

// jsWorkspaceDifference is a violation sf reports and the port does not
// (Port empty), one the port reports and sf does not (Sf empty), or both
// for a violation the port reports differently. Lines are written as
// violationLine writes them, with the path relative to the workspace.
type jsWorkspaceDifference struct {
	Sf, Port string
	Reason   string
}

// jsWorkspaceDifferences are the differences of the port from sf on
// testdata/jsWorkspace. Each comes from an upstream bug the port does not
// reproduce (PORT_NOTES.md, "Upstream bugs not reproduced") or from a file
// that Rhino does not parse.
var jsWorkspaceDifferences = []jsWorkspaceDifference{
	{"GlobalVariable es5/droppedComment.js:2:53-2:58 Avoid using global variables", "",
		"AstRoot.addComment drops a comment whose relative position equals another comment's position, so its NOPMD is lost"},
	{"ForLoopsMustUseBraces-javascript es5/labeledLoop.js:2:12-5:10 Avoid using for statements without curly braces",
		"ForLoopsMustUseBraces-javascript es5/labeledLoop.js:2:12-2:59 Avoid using 'for' statements without curly braces",
		"Rhino's region of a labeled loop in a function"},
	{"GlobalVariable es5/nonBmp.js:1:14-1:24 Avoid using global variables",
		"GlobalVariable es5/nonBmp.js:1:15-1:25 Avoid using global variables",
		"Rhino counts a character outside the BMP as one position"},
	{"IfStmtsMustUseBraces-javascript es5/nonBmp.js:1:26-2:11 Avoid using if statements without curly braces",
		"IfStmtsMustUseBraces-javascript es5/nonBmp.js:2:1-2:12 Avoid using if statements without curly braces",
		"Rhino counts a character outside the BMP as one position"},
	{"", "GlobalVariable es5/optionalCatch.js:4:5-4:15 Avoid using global variables",
		"CatchClause.visit fails on a catch without a parameter (processing error in sf)"},
	{"", "IfStmtsMustUseBraces-javascript es5/optionalCatch.js:6:1-6:22 Avoid using if statements without curly braces",
		"CatchClause.visit fails on a catch without a parameter (processing error in sf)"},
	{"ScopeForInVariable es5/rules.js:23:6-23:9 The for-in loop variable 'null' should be explicitly scoped with var to avoid pollution.",
		"ScopeForInVariable es5/rules.js:23:6-23:9 The for-in loop variable 'key' should be explicitly scoped with 'var' to avoid pollution.",
		"XPathRule gives a Name node's message the argument null"},
	{"", "GlobalVariable es5/taggedTemplate.js:2:1-2:11 Avoid using global variables",
		"Rhino creates a TaggedTemplateLiteral without a region (processing error in sf)"},
	{"GlobalVariable es5/upstream.js:11:9-11:14 Avoid using global variables", "",
		"Rhino does not give an arrow function a parent scope"},
	{"GlobalVariable es5/upstream.js:18:9-18:14 Avoid using global variables", "",
		"Rhino does not define the catch parameter"},
	{"GlobalVariable es5/upstream.js:23:5-23:10 Avoid using global variables", "",
		"Rhino does not define the names of a destructuring declaration"},
	{"IfElseStmtsMustUseBraces-javascript es5/upstream.js:25:19-25:29 Avoid using if...else statements without curly braces",
		"IfElseStmtsMustUseBraces-javascript es5/upstream.js:25:18-25:29 Avoid using 'if...else' statements without curly braces",
		"Rhino's UnaryExpression starts at its operand"},
	{"IfStmtsMustUseBraces-javascript es5/upstream.js:26:1-26:22 Avoid using if statements without curly braces",
		"IfStmtsMustUseBraces-javascript es5/upstream.js:26:1-26:28 Avoid using if statements without curly braces",
		"Rhino's ThrowStatement without a semicolon has the length of its expression"},
	{"IfStmtsMustUseBraces-javascript es5/upstream.js:27:1-28:3 Avoid using if statements without curly braces",
		"IfStmtsMustUseBraces-javascript es5/upstream.js:27:1-27:19 Avoid using if statements without curly braces",
		"Rhino's concise arrow function ends after the next token"},
	{"GlobalVariable es5/upstream.js:27:8-28:3 Avoid using global variables",
		"GlobalVariable es5/upstream.js:27:8-27:19 Avoid using global variables",
		"Rhino's concise arrow function ends after the next token"},
	{"IfStmtsMustUseBraces-javascript es5/upstream.js:29:1-29:15 Avoid using if statements without curly braces",
		"IfStmtsMustUseBraces-javascript es5/upstream.js:29:1-29:25 Avoid using if statements without curly braces",
		"Rhino's DoLoop without a semicolon ends at its body"},
	{"AssignmentInOperand es5/upstream.js:30:22-30:27 Avoid assignments in operands", "",
		"PMD's rule chain reports the node once for each enclosing ConditionalExpression"},
	{"ScopeForInVariable es5/upstream.js:31:6-31:9 The for-in loop variable 'null' should be explicitly scoped with var to avoid pollution.",
		"ScopeForInVariable es5/upstream.js:31:6-31:9 The for-in loop variable 'key' should be explicitly scoped with 'var' to avoid pollution.",
		"XPathRule gives a Name node's message the argument null"},
	{"UnreachableCode es5/rules.js:46:5-46:14 A 'return', 'break', 'continue', or 'throw' statement should be the last in a block.", "",
		"UnreachableCode counts a comment after the return as a statement"},
	{"GlobalVariable es5/upstream.js:35:5-35:20 Avoid using global variables", "",
		"GlobalVariable selects an assignment whose right side is a global name"},
	{"GlobalVariable es5/upstream.js:37:5-37:22 Avoid using global variables", "",
		"GlobalVariable selects an assignment whose right side is a global name"},
	{"GlobalVariable lwc/bubbles/bubbles.js:17:13-17:35 Avoid using global variables", "",
		"GlobalVariable selects an assignment whose right side is a global name"},
	{"GlobalVariable invalid/syntaxError.js:2:1-2:10 Avoid using global variables", "",
		"Rhino's error recovery; the port reports a processing error"},
	{"GlobalVariable lwc/bubbles/bubbles.js:11:5-11:19 Avoid using global variables", "",
		"Rhino's error recovery makes class fields statements"},
	{"GlobalVariable lwc/bubbles/bubbles.js:12:5-12:20 Avoid using global variables", "",
		"Rhino's error recovery makes class fields statements"},
	{"", "AssignmentInOperand lwc/bubbles/bubbles.js:30:17-30:35 Avoid assignments in operands",
		"Rhino's error recovery skips the arrow function"},
	{"", "NoElseReturn lwc/bubbles/bubbles.js:37:9-41:10 The else block is unnecessary",
		"Rhino's error recovery skips the getter"},
	{"GlobalVariable modern/rejected.js:12:15-12:20 Avoid using global variables", "",
		"Rhino's error recovery after the for statements it rejects"},
	{"GlobalVariable modern/rejected.js:15:15-15:20 Avoid using global variables", "",
		"Rhino's error recovery after the for statements it rejects"},
	{"", "GlobalVariable modern/rejected.js:4:5-4:17 Avoid using global variables",
		"Rhino rejects for (const ... of ...)"},
	{"", "GlobalVariable modern/rejected.js:8:5-8:14 Avoid using global variables",
		"Rhino rejects a comment in a for header"},
	{"", "NoElseReturn modern/rejected.js:11:5-17:6 The else block is unnecessary",
		"Rhino's error recovery after the for statements it rejects"},
}

// jsQuotedMessages are sf's messages of the JavaScript rules whose
// single quotes MessageFormat removes (upstream bug 1), and the port's.
var jsQuotedMessages = map[string]string{
	"A function should not mix return statements with and without a result.": "A function should not mix 'return' statements with and without a result.",
	"Avoid using with - its bad news":                                        "Avoid using with - it's bad news",
	"Avoid using for statements without curly braces":                        "Avoid using 'for' statements without curly braces",
	"Avoid using if...else statements without curly braces":                  "Avoid using 'if...else' statements without curly braces",
	"Avoid using while statements without curly braces":                      "Avoid using 'while' statements without curly braces",
	"Use ===/!== to compare with true/false or Numbers":                      "Use '==='/'!==' to compare with true/false or Numbers",
}

// TestRunRules_matches_code_analyzer_on_the_javascript_workspace compares
// a run of the 19 JavaScript rules with what sf reported for
// testdata/jsWorkspace (testdata/sf_run_jsWorkspace.json, captured with
// code-analyzer 5.16.0 by sf code-analyzer run -w . -r pmd:JavaScript in
// that folder, and the processing errors of its log; 5.17.0 reports the
// same). The files in es5
// are parsed by Rhino without errors; the port differs from sf there only
// as jsWorkspaceDifferences lists. The other files use syntax Rhino does
// not parse.
func TestRunRules_matches_code_analyzer_on_the_javascript_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_run_jsWorkspace.json"))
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
	removed := map[string]bool{}
	replaced := map[string]string{}
	var added []string
	for _, d := range jsWorkspaceDifferences {
		switch {
		case d.Port == "":
			removed[d.Sf] = true
		case d.Sf == "":
			added = append(added, d.Port)
		default:
			replaced[d.Sf] = d.Port
		}
	}
	var want []string
	for _, v := range captured.Violations {
		line := violationLine(v.Rule, v.File, v.StartLine, v.StartColumn, v.EndLine, v.EndColumn, v.Message)
		if removed[line] {
			delete(removed, line)
			continue
		}
		if r, ok := replaced[line]; ok {
			line = r
		} else if m, ok := jsQuotedMessages[v.Message]; ok {
			line = violationLine(v.Rule, v.File, v.StartLine, v.StartColumn, v.EndLine, v.EndColumn, m)
		}
		want = append(want, line)
	}
	if len(removed) != 0 {
		t.Errorf("sf does not report %v", removed)
	}
	want = append(want, added...)

	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	violations := run(t, engine, jsRules, newWorkspace(testDataPath("jsWorkspace")))
	root := testDataPath("jsWorkspace") + string(os.PathSeparator)
	var got []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		got = append(got, violationLine(v.RuleName, strings.TrimPrefix(l.File, root), l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	sortedGot, sortedWant := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(sortedGot, sortedWant) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(sortedGot, "\n"), strings.Join(sortedWant, "\n"))
	}
	// The violations of both come in sf's order.
	var common []string
	for _, line := range got {
		if slices.Contains(want, line) && !slices.Contains(added, line) {
			common = append(common, line)
		}
	}
	var sfOrder []string
	for _, line := range want {
		if !slices.Contains(added, line) {
			sfOrder = append(sfOrder, line)
		}
	}
	if !slices.Equal(common, sfOrder) {
		t.Errorf("order:\n%s\nwant\n%s", strings.Join(common, "\n"), strings.Join(sfOrder, "\n"))
	}

	// sf reports three processing errors, for upstream bugs; the port
	// reports one, for the file that is not valid JavaScript.
	if len(captured.ProcessingErrors) != 3 {
		t.Errorf("sf reports %d processing errors", len(captured.ProcessingErrors))
	}
	var gotErrors []string
	for _, e := range events.logEvents(engineapi.LogLevelError) {
		gotErrors = append(gotErrors, e.Message)
	}
	wantErrors := []string{getMessage("ProcessingErrorForFile", "PMD", testDataPath("jsWorkspace", "invalid", "syntaxError.js"),
		engineapi.Indent(`ParseException: Parse exception: SyntaxError at line 1, column 5: Expected identifier but found "="`, "    "))}
	if !slices.Equal(gotErrors, wantErrors) {
		t.Errorf("errors:\n%s\nwant\n%s", strings.Join(gotErrors, "\n"), strings.Join(wantErrors, "\n"))
	}
}
