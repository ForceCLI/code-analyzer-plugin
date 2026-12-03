package pmd

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// htmlRules are the 5 rules of HTML that code-analyzer describes.
var htmlRules = []string{"AvoidHardCodedCredentialsInAura", "AvoidInlineStyles", "AvoidUnescapedHtmlInAura",
	"UnnecessaryTypeAttribute", "UseAltAttributeForImages"}

// htmlWorkspaceDifferences are the differences of the port from sf on
// testdata/htmlWorkspace, written as jsWorkspaceDifference. Each comes
// from an upstream bug the port does not reproduce (PORT_NOTES.md,
// "Upstream bugs not reproduced").
var htmlWorkspaceDifferences = []jsWorkspaceDifference{
	{"", "AvoidInlineStyles static/declaration.html:3:1-3:19 Avoid inline styles",
		"bug 34: LineNumbers finds the declaration <!x> at the later <?, so it does not find the p (processing error in sf)"},
	{"AvoidHardCodedCredentialsInAura aura/creds/creds.cmp:12:5-12:33 Detected a potential hard coded secret in aura:attribute \"its_a_token\"",
		"AvoidHardCodedCredentialsInAura aura/creds/creds.cmp:12:5-12:33 Detected a potential hard coded secret in aura:attribute \"it's_a_token\"",
		"bug 1: MessageFormat removes the single quote"},
	{"",
		"AvoidHardCodedCredentialsInAura aura/noName/noName.cmp:3:5-3:62 Detected a potential hard coded secret in aura:attribute \"apiKey\"",
		"bug 35: an aura:attribute without a name throws a NullPointerException (processing error in sf)"},
	{"",
		"AvoidHardCodedCredentialsInAura aura/noName/noName.cmp:4:5-4:25 Detected a potential hard coded secret in aura:attribute \"token\"",
		"bug 35: an aura:attribute without a name throws a NullPointerException (processing error in sf)"},
	{"AvoidInlineStyles lwc/rules/rules.html:6:9-6:39 Avoid inline styles",
		"AvoidInlineStyles lwc/rules/rules.html:6:9-6:50 Avoid inline styles",
		"bug 32: LineNumbers measures the text by its decoded length"},
	{"AvoidInlineStyles lwc/rules/rules.html:7:9-7:33 Avoid inline styles",
		"AvoidInlineStyles lwc/rules/rules.html:7:9-7:71 Avoid inline styles",
		"bug 33: LineNumbers ends the start tag at the > in the attribute value"},
	{"AvoidInlineStyles lwc/rules/rules.html:8:9-9:21 Avoid inline styles",
		"AvoidInlineStyles lwc/rules/rules.html:8:9-10:10 Avoid inline styles",
		"bug 37: LineNumbers does not recognize the end tag </span\\n>"},
	{"",
		"AvoidInlineStyles lwc/rules/rules.html:11:9-11:57 Avoid inline styles",
		"bug 36: @style misses STYLE"},
	{"",
		"UseAltAttributeForImages lwc/rules/rules.html:12:9-12:30 The image is missing an alternate text.",
		"bug 36: the rule selects img in lower case only"},
	{"UseAltAttributeForImages lwc/rules/rules.html:13:9-15:5 The image is missing an alternate text.",
		"UseAltAttributeForImages lwc/rules/rules.html:13:9-13:30 The image is missing an alternate text.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UseAltAttributeForImages lwc/rules/rules.html:4:5-16:41 The image is missing an alternate text.",
		"UseAltAttributeForImages lwc/rules/rules.html:4:5-4:26 The image is missing an alternate text.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it (src={imageUrl}/ is an unquoted value, so the tag is not self-closing)"},
	{"AvoidInlineStyles lwc/voids/voids.html:2:5-9:37 Avoid inline styles",
		"AvoidInlineStyles lwc/voids/voids.html:2:5-2:44 Avoid inline styles",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"AvoidInlineStyles lwc/voids/voids.html:3:5-9:37 Avoid inline styles",
		"AvoidInlineStyles lwc/voids/voids.html:3:5-3:29 Avoid inline styles",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"AvoidInlineStyles lwc/voids/voids.html:4:5-9:37 Avoid inline styles",
		"AvoidInlineStyles lwc/voids/voids.html:4:5-4:29 Avoid inline styles",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UnnecessaryTypeAttribute lwc/voids/voids.html:5:5-9:37 Type attribute for link and script elements is not needed.",
		"UnnecessaryTypeAttribute lwc/voids/voids.html:5:5-5:57 Type attribute for link and script elements is not needed.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UseAltAttributeForImages lwc/voids/voids.html:6:5-9:37 The image is missing an alternate text.",
		"UseAltAttributeForImages lwc/voids/voids.html:6:5-6:26 The image is missing an alternate text.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"AvoidInlineStyles lwc/voids/voids.html:9:5-9:36 Avoid inline styles",
		"AvoidInlineStyles lwc/voids/voids.html:9:5-9:58 Avoid inline styles",
		"bug 32: LineNumbers measures the text by its decoded length"},
	{"UnnecessaryTypeAttribute static/bom.html:6:1-12:57 Type attribute for link and script elements is not needed.",
		"UnnecessaryTypeAttribute static/bom.html:6:1-6:53 Type attribute for link and script elements is not needed.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UnnecessaryTypeAttribute static/bom.html:7:1-12:57 Type attribute for link and script elements is not needed.",
		"UnnecessaryTypeAttribute static/bom.html:7:1-7:53 Type attribute for link and script elements is not needed.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UseAltAttributeForImages static/bom.html:9:41-9:83 The image is missing an alternate text.",
		"",
		"bug 30: jsoup's XML parser reads the script's content as markup"},
	{"UnnecessaryTypeAttribute static/page.html:6:1-12:57 Type attribute for link and script elements is not needed.",
		"UnnecessaryTypeAttribute static/page.html:6:1-6:53 Type attribute for link and script elements is not needed.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UnnecessaryTypeAttribute static/page.html:7:1-12:57 Type attribute for link and script elements is not needed.",
		"UnnecessaryTypeAttribute static/page.html:7:1-7:53 Type attribute for link and script elements is not needed.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UseAltAttributeForImages static/page.html:9:41-9:83 The image is missing an alternate text.",
		"",
		"bug 30: jsoup's XML parser reads the script's content as markup"},
	{"AvoidInlineStyles static/malformed.html:5:1-5:25 Avoid inline styles",
		"AvoidInlineStyles static/malformed.html:5:1-5:24 Avoid inline styles",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UseAltAttributeForImages static/malformed.html:5:1-5:25 The image is missing an alternate text.",
		"UseAltAttributeForImages static/malformed.html:5:1-5:24 The image is missing an alternate text.",
		"bug 31: jsoup's XML parser gives a void element the nodes after it"},
	{"UnnecessaryTypeAttribute static/malformed.html:10:1-10:33 Type attribute for link and script elements is not needed.",
		"UnnecessaryTypeAttribute static/malformed.html:10:1-11:16 Type attribute for link and script elements is not needed.",
		"bug 30: the end tags after the unclosed script close it in PMD; its content is text to the end of the file"},
	{"",
		"AvoidInlineStyles static/bom.html:17:1-17:36 Avoid inline styles",
		"bug 34: LineNumbers looks for the --> of the comment <!-- a --!>, finds none and goes on at the end of the text, so it does not find the p and div after it (processing error in sf)"},
	{"",
		"AvoidInlineStyles static/bom.html:19:1-19:29 Avoid inline styles",
		"bug 34: LineNumbers looks for the --> of the comment <!-- a --!>, finds none and goes on at the end of the text, so it does not find the p and div after it (processing error in sf)"},
	{"",
		"AvoidInlineStyles static/page.html:17:1-17:36 Avoid inline styles",
		"bug 34: LineNumbers looks for the --> of the comment <!-- a --!>, finds none and goes on at the end of the text, so it does not find the p and div after it (processing error in sf)"},
	{"",
		"AvoidInlineStyles static/page.html:19:1-19:29 Avoid inline styles",
		"bug 34: LineNumbers looks for the --> of the comment <!-- a --!>, finds none and goes on at the end of the text, so it does not find the p and div after it (processing error in sf)"},
}

// TestRunRules_matches_code_analyzer_on_the_html_workspace compares a run
// of the 5 HTML rules with what sf reported for testdata/htmlWorkspace
// (testdata/sf_run_htmlWorkspace.json, captured with code-analyzer 5.17.0
// by sf code-analyzer run -w . -r pmd:HTML in that folder, and the
// processing errors of its log). The port differs from sf only as
// htmlWorkspaceDifferences lists, and the violations of both come in the
// same order.
func TestRunRules_matches_code_analyzer_on_the_html_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_run_htmlWorkspace.json"))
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
	for _, d := range htmlWorkspaceDifferences {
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
			delete(replaced, line)
			line = r
		}
		want = append(want, line)
	}
	if len(removed) != 0 || len(replaced) != 0 {
		t.Errorf("sf does not report %v %v", removed, replaced)
	}

	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	violations := run(t, engine, htmlRules, newWorkspace(testDataPath("htmlWorkspace")))
	root := testDataPath("htmlWorkspace") + string(os.PathSeparator)
	var got []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		got = append(got, violationLine(v.RuleName, strings.TrimPrefix(l.File, root), l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	want = append(want, added...)
	sortedGot, sortedWant := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(sortedGot, sortedWant) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(sortedGot, "\n"), strings.Join(sortedWant, "\n"))
	}
	var common, sfOrder []string
	for _, line := range got {
		if slices.Contains(want, line) && !slices.Contains(added, line) {
			common = append(common, line)
		}
	}
	for _, line := range want {
		if !slices.Contains(added, line) {
			sfOrder = append(sfOrder, line)
		}
	}
	if !slices.Equal(common, sfOrder) {
		t.Errorf("order:\n%s\nwant\n%s", strings.Join(common, "\n"), strings.Join(sfOrder, "\n"))
	}

	// sf reports the processing errors of bugs 35 and 34 (their order is
	// not compared: 5.16.0 and 5.17.0 report them in different orders);
	// the port reports none.
	var sfErrors []string
	for _, e := range captured.ProcessingErrors {
		sfErrors = append(sfErrors, e.File)
	}
	slices.Sort(sfErrors)
	if !slices.Equal(sfErrors, []string{"aura/noName/noName.cmp", "static/bom.html", "static/declaration.html", "static/page.html"}) {
		t.Errorf("sf reports %v", captured.ProcessingErrors)
	}
	if errs := events.logEvents(engineapi.LogLevelError); len(errs) != 0 {
		t.Errorf("errors: %v", errs)
	}
}
