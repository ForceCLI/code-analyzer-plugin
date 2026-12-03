package pmd

// Tests of this port: runs compared with code-analyzer 5.16.0, the
// upstream bugs the port does not reproduce, PMD's message formatting,
// suppression, ordering and descriptions.

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// runWorkspaceRules are the rules sf_run_runWorkspace.json was captured
// with: sf code-analyzer run -w . -r pmd:<rule> ... in
// testdata/runWorkspace (code-analyzer 5.16.0; 5.17.0 reports the same).
var runWorkspaceRules = []string{"EmptyCatchBlock", "EmptyIfStmt", "AvoidDebugStatements", "ForLoopsMustUseBraces",
	"IfStmtsMustUseBraces", "WhileLoopsMustUseBraces", "IfElseStmtsMustUseBraces", "AvoidDirectAccessTriggerMap"}

// quotedMessages are the messages of the ported rules whose single quotes
// PMD removes (see formatMessage), as the port reports them.
var quotedMessages = map[string]string{
	"EmptyIfStmt":              "Avoid empty 'if' statements",
	"EmptyWhileStmt":           "Avoid empty 'while' statements",
	"ForLoopsMustUseBraces":    "Avoid using 'for' statements without curly braces",
	"IfElseStmtsMustUseBraces": "Avoid using 'if...else' statements without curly braces",
	"WhileLoopsMustUseBraces":  "Avoid using 'while' statements without curly braces",
}

type capturedViolation struct {
	Rule        string `json:"rule"`
	Message     string `json:"message"`
	File        string `json:"file"`
	StartLine   int    `json:"startLine"`
	StartColumn int    `json:"startColumn"`
	EndLine     int    `json:"endLine"`
	EndColumn   int    `json:"endColumn"`
}

// TestRunRules_matches_code_analyzer_on_the_run_workspace compares a run
// with the violations sf reported for testdata/runWorkspace: NOPMD
// comments, @SuppressWarnings annotations, a byte order mark, CRLF line
// endings, characters outside the BMP, triggers and an upper case file
// extension.  The messages differ only by the quotes PMD removes, which
// also changes the order of two violations at one location.
func TestRunRules_matches_code_analyzer_on_the_run_workspace(t *testing.T) {
	data, err := os.ReadFile(testDataPath("sf_run_runWorkspace.json"))
	if err != nil {
		t.Fatal(err)
	}
	var captured struct {
		Violations []capturedViolation `json:"violations"`
	}
	if err := json.Unmarshal(data, &captured); err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, v := range captured.Violations {
		message := v.Message
		if quoted, ok := quotedMessages[v.Rule]; ok {
			if strings.ReplaceAll(quoted, "'", "") != message {
				t.Fatalf("%s: sf message %q", v.Rule, message)
			}
			message = quoted
		}
		want = append(want, violationLine(v.Rule, testDataPath("runWorkspace", v.File), v.StartLine, v.StartColumn, v.EndLine, v.EndColumn, message))
	}
	violations := run(t, NewEngine(DefaultConfig()), runWorkspaceRules, newWorkspace(testDataPath("runWorkspace")))
	var got []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		got = append(got, violationLine(v.RuleName, l.File, l.StartLine, l.StartColumn, *l.EndLine, *l.EndColumn, v.Message))
	}
	sortedGot, sortedWant := slices.Sorted(slices.Values(got)), slices.Sorted(slices.Values(want))
	if !slices.Equal(sortedGot, sortedWant) {
		t.Errorf("violations:\n%s\nwant\n%s", strings.Join(sortedGot, "\n"), strings.Join(sortedWant, "\n"))
	}
	// The locations come in sf's order.
	location := func(line string) string { return strings.Fields(line)[1] }
	for i := range min(len(got), len(want)) {
		if location(got[i]) != location(want[i]) {
			t.Errorf("violation %d at %s, sf reports %s", i, location(got[i]), location(want[i]))
		}
	}
}

func violationLine(rule, file string, startLine, startColumn, endLine, endColumn int, message string) string {
	return rule + " " + file + ":" + itoa(startLine) + ":" + itoa(startColumn) + "-" + itoa(endLine) + ":" + itoa(endColumn) + " " + message
}

// Upstream keys its extension map with the extensions as configured and
// looks up the lower case extension of each file, so with ".CLS" in the
// configuration sf reports nothing for testdata/runWorkspace (checked
// with code-analyzer 5.16.0).  The port matches extensions without regard
// to case.
func TestRunRules_matches_file_extensions_configured_in_upper_case(t *testing.T) {
	resolved := mustCreateEngineConfig(t, engineapi.ObjectOf("file_extensions", engineapi.ObjectOf("apex", []any{".CLS", ".trigger"})), testFolder)
	if got := stringField(t, mustObject(t, resolved, "file_extensions"), "apex"); !slices.Equal(got, []string{".CLS", ".trigger"}) {
		t.Errorf("resolved apex extensions = %v", got)
	}
	engine := NewEngine(configFromObject(resolved))
	violations := run(t, engine, []string{"EmptyIfStmt"}, newWorkspace(testDataPath("runWorkspace")))
	var files []string
	for _, v := range violations {
		files = append(files, filepath.Base(v.CodeLocations[0].File))
	}
	want := []string{"Bom.cls", "Bom.cls", "Multi.cls", "Multi.cls", "Multi.cls", "Supp.cls", "Supp.cls", "Supp.cls", "Upper.CLS", "Upper.CLS"}
	if !slices.Equal(files, want) {
		t.Errorf("files = %v, want %v", files, want)
	}
}

func mustObject(t *testing.T, object *engineapi.ConfigObject, key string) *engineapi.ConfigObject {
	t.Helper()
	value, _ := object.Get(key)
	o, ok := value.(*engineapi.ConfigObject)
	if !ok {
		t.Fatalf("%s is %T", key, value)
	}
	return o
}

func TestRunRules_reports_the_quotes_of_rule_messages(t *testing.T) {
	infos, err := describeBuiltIn(nil, []string{"apex"})
	if err != nil {
		t.Fatal(err)
	}
	for rule, want := range quotedMessages {
		info := fetchRuleInfoByRuleName(infos, rule)
		got, err := makeMessage(info.Def.Message, []string{"x"}, func(string) (string, bool) { return "", false })
		if err != nil || got != want {
			t.Errorf("%s: %q, %v; want %q", rule, got, err, want)
		}
	}
}

// The rules of PMD's built-in rulesets and of the AppExchange rulesets are
// all ported; a custom ruleset can name the two rule classes of the
// engine's jars that are not, DomXPathRule and UnnecessaryPmdSuppressionRule.
func TestRunRules_with_only_rules_that_are_not_ported_warns_and_reports_nothing(t *testing.T) {
	dir := t.TempDir()
	ruleset := filepath.Join(dir, "unported.xml")
	if err := os.WriteFile(ruleset, []byte(`<?xml version="1.0"?>
<ruleset name="Unported" xmlns="http://pmd.sourceforge.net/ruleset/2.0.0">
    <description>Rules whose classes are not ported</description>
    <rule name="DomRule" language="xml" message="m" class="net.sourceforge.pmd.lang.xml.rule.DomXPathRule">
        <description>d</description>
        <priority>3</priority>
        <properties>
            <property name="xpath" value="/a"/>
        </properties>
    </rule>
    <rule name="NoUnnecessarySuppression" language="apex" message="m" class="net.sourceforge.pmd.lang.rule.impl.UnnecessaryPmdSuppressionRule">
        <description>d</description>
        <priority>3</priority>
    </rule>
</ruleset>
`), 0o644); err != nil {
		t.Fatal(err)
	}
	src := filepath.Join(dir, "src")
	if err := os.Mkdir(src, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, content := range map[string]string{"a.xml": "<a/>\n", "A.cls": "public class A {}\n"} {
		if err := os.WriteFile(filepath.Join(src, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	config := DefaultConfig()
	config.CustomRulesets = []string{ruleset}
	engine := NewEngine(config)
	events := collectEvents(engine)
	got := run(t, engine, []string{"DomRule", "NoUnnecessarySuppression", "AvoidDebugStatements-javascript"}, newWorkspace(src))
	if len(got) != 0 {
		t.Errorf("got %s", formatViolations(got))
	}
	// AvoidDebugStatements-javascript names no rule and is not counted.
	warnings := events.logEvents(engineapi.LogLevelWarn)
	if len(warnings) != 1 || warnings[0].Message != getMessage("RulesNotPorted", 2, 2) {
		t.Errorf("warnings = %v", warnings)
	}
	debug := events.logEvents(engineapi.LogLevelDebug)
	if len(debug) != 1 || debug[0].Message != getMessage("RulesNotPortedList", "DomRule, NoUnnecessarySuppression") {
		t.Errorf("debug = %v", debug)
	}
	if len(events.logEvents(engineapi.LogLevelError)) != 0 {
		t.Errorf("errors = %v", events.logEvents(engineapi.LogLevelError))
	}
}

// portedApexJavaRules are the Java rules of Apex that package
// apex/rules ports.
var portedApexJavaRules = slices.Concat([]string{"AvoidGlobalModifier", "AvoidLogicInTrigger", "ApexCRUDViolation"},
	[]string{"ApexAssertionsShouldIncludeMessage", "ApexUnitTestClassShouldHaveAsserts",
		"ApexUnitTestClassShouldHaveRunAs", "ApexUnitTestClassShouldHaveRunRelevantTestsAnnotation",
		"ApexUnitTestShouldNotUseSeeAllDataTrue", "QueueableWithoutFinalizer",
		"UnusedLocalVariable", "AnnotationsNamingConventions", "ClassNamingConventions",
		"FieldDeclarationsShouldBeAtStart", "FieldNamingConventions", "FormalParameterNamingConventions",
		"LocalVariableNamingConventions", "MethodNamingConventions", "PropertyNamingConventions"},
	[]string{"ApexBadCrypto", "ApexDangerousMethods", "ApexInsecureEndpoint", "ApexOpenRedirect", "ApexSharingViolations",
		"ApexSOQLInjection", "ApexSuggestUsingNamedCred", "ApexXSSFromEscapeFalse", "ApexXSSFromURLParam"},
	[]string{"ApexCSRF", "AvoidHardcodingId", "AvoidInterfaceAsMapKey", "AvoidNonExistentAnnotations", "AvoidStatefulDatabaseResult",
		"InaccessibleAuraEnabledGetter", "InvocableClassNoArgConstructor", "MethodWithSameNameAsEnclosingClass",
		"OverrideBothEqualsAndHashcode", "TypeShadowsBuiltInNamespace", "AvoidNonRestrictiveQueries", "OperationWithHighCostInLoop",
		"OperationWithLimitsInLoop"},
	[]string{"AvoidBooleanMethodParameters", "AvoidDeeplyNestedIfStmts", "CognitiveComplexity", "CyclomaticComplexity",
		"ExcessiveClassLength", "ExcessiveParameterList", "ExcessivePublicCount", "NcssConstructorCount", "NcssCount",
		"NcssMethodCount", "NcssTypeCount", "StdCyclomaticComplexity", "TooManyFields", "UnusedMethod", "ApexDoc"},
	[]string{"AvoidChangeProtectionUnprotected", "AvoidGetInstanceWithTaint", "AvoidGlobalInstallUninstallHandlers",
		"AvoidHardcodedCredentialsInFieldDecls", "AvoidHardcodedCredentialsInHttpHeader", "AvoidHardcodedCredentialsInSetPassword",
		"AvoidHardcodedCredentialsInVarAssign", "AvoidHardcodedCredentialsInVarDecls", "AvoidInvalidCrudContentDistribution",
		"AvoidSecurityEnforcedOldApiVersion", "AvoidUnauthorizedApiSessionIdInApex", "AvoidUnauthorizedGetSessionIdInApex",
		"AvoidUnsafePasswordManagementUse"})

func TestRunRules_runs_the_ported_rules(t *testing.T) {
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"apex", "ecmascript", "html", "visualforce", "xml"})
	if err != nil {
		t.Fatal(err)
	}
	var ported []string
	for _, info := range infos {
		if isPortedRule(info) {
			ported = append(ported, info.Name)
			if _, err := compileRuleForTest(info); err != nil {
				t.Error(err)
			}
		}
	}
	slices.Sort(ported)
	want := []string{"ApexUnitTestMethodShouldHaveIsTestAnnotation", "AvoidDebugStatements", "AvoidDirectAccessTriggerMap",
		"AvoidFutureAnnotation", "DebugsShouldUseLoggingLevel", "EagerlyLoadedDescribeSObjectResult", "EmptyCatchBlock",
		"EmptyIfStmt", "EmptyStatementBlock", "EmptyTryOrFinallyBlock", "EmptyWhileStmt", "ForLoopsMustUseBraces",
		"IfElseStmtsMustUseBraces", "IfStmtsMustUseBraces", "OneDeclarationPerLine", "TestMethodsMustBeInTestClasses",
		"WhileLoopsMustUseBraces"}
	want = append(want, portedApexJavaRules...)
	want = append(want, xmlRules...)
	for _, r := range jsRules {
		want = append(want, strings.TrimSuffix(r, "-javascript"))
	}
	want = append(want, htmlRules...)
	want = append(want, vfRules...)
	slices.Sort(want)
	if !slices.Equal(ported, want) {
		t.Errorf("ported = %v", ported)
	}
}

func TestRunRules_uses_the_properties_of_the_rule(t *testing.T) {
	// DebugsShouldUseLoggingLevel reports LoggingLevel.DEBUG only when
	// strictMode is true; its ruleset sets false.
	dir := t.TempDir()
	file := filepath.Join(dir, "Debug.cls")
	source := "public class Debug {\n    void a() {\n        System.debug(LoggingLevel.DEBUG, 'x');\n        System.debug('y');\n    }\n}\n"
	if err := os.WriteFile(file, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	violations := run(t, NewEngine(DefaultConfig()), []string{"DebugsShouldUseLoggingLevel"}, newWorkspace(dir))
	if len(violations) != 1 || violations[0].CodeLocations[0].StartLine != 4 {
		t.Errorf("got %s", formatViolations(violations))
	}
}

func TestRunRules_reports_a_processing_error_for_each_file_that_does_not_parse(t *testing.T) {
	dir := t.TempDir()
	for name, source := range map[string]string{
		"Good.cls": "public class Good { void a() { System.debug('x'); } }",
		"Bad.cls":  "public class Bad { void a() { System.debug('x') } }",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(source), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	engine := NewEngine(DefaultConfig())
	events := collectEvents(engine)
	violations := run(t, engine, []string{"AvoidDebugStatements"}, newWorkspace(dir))
	if len(violations) != 1 || filepath.Base(violations[0].CodeLocations[0].File) != "Good.cls" {
		t.Errorf("got %s", formatViolations(violations))
	}
	errs := events.logEvents(engineapi.LogLevelError)
	bad := filepath.Join(dir, "Bad.cls")
	want := "PMD issued a processing error for file '" + bad + "':\n" +
		"    ParseException: Parse exception: com.google.summit.SummitAST$ParseException: Failed to parse " + bad + ":\n" +
		"    Syntax error at 1:48: missing ';' at '}'"
	if len(errs) != 1 || errs[0].Message != want {
		t.Errorf("errors = %v\nwant %q", errs, want)
	}
}

func TestSortPMDViolations_orders_as_pmds_report(t *testing.T) {
	violations := []pmdViolation{
		{Rule: "B", Message: "m", File: "/a/b.cls", BeginLine: 1, BeginColumn: 1, EndLine: 1, EndColumn: 2},
		{Rule: "A", Message: "m", File: "/a/b.cls", BeginLine: 1, BeginColumn: 1, EndLine: 1, EndColumn: 2},
		{Rule: "C", Message: "m", File: "/a/b.cls", BeginLine: 1, BeginColumn: 1, EndLine: 1, EndColumn: 1},
		{Rule: "D", Message: "l", File: "/a/b.cls", BeginLine: 1, BeginColumn: 1, EndLine: 9, EndColumn: 9},
		{Rule: "E", Message: "m", File: "/a/b.cls", BeginLine: 1, BeginColumn: 0, EndLine: 1, EndColumn: 1},
		{Rule: "F", Message: "m", File: "/a/a.cls", BeginLine: 9, BeginColumn: 9, EndLine: 9, EndColumn: 9},
		// U+FF5E sorts after U+1F600 by code point and before it by
		// UTF-16 code unit, as Java compares.
		{Rule: "G", Message: "m", File: "/a/\U0001F600.cls", BeginLine: 1, BeginColumn: 1, EndLine: 1, EndColumn: 1},
		{Rule: "H", Message: "m", File: "/a/～.cls", BeginLine: 1, BeginColumn: 1, EndLine: 1, EndColumn: 1},
		{Rule: "I", Message: "m", File: "/a/b.cls", BeginLine: 0, BeginColumn: 5, EndLine: 1, EndColumn: 1},
	}
	sortPMDViolations(violations)
	var order string
	for _, v := range violations {
		order += v.Rule
	}
	if order != "FIEDCABGH" {
		t.Errorf("order = %s", order)
	}
}

func TestLimitedDescription_collapses_white_space_and_removes_markdown_links(t *testing.T) {
	r := &ruleDef{Description: "\n  First   line\n\tsee [the docs](https://example.com/x) and [b](c).\n  ", ExternalInfoURL: "https://u"}
	if got := limitedDescription(r); got != "First line see the docs and b." {
		t.Errorf("description = %q", got)
	}
}

func TestLimitedDescription_clips_long_descriptions_at_a_space(t *testing.T) {
	word := "abcdefghi "
	r := &ruleDef{Description: strings.Repeat(word, 60), ExternalInfoURL: "https://example.com/rule"}
	got := limitedDescription(r)
	clip := "... Learn more: https://example.com/rule"
	// 500 - len(clip) = 460, where a space is; the text before it is kept.
	want := strings.Repeat(word, 46)[:459] + clip
	if got != want {
		t.Errorf("description = %q\nwant          %q", got, want)
	}
	r.ExternalInfoURL = ""
	if got := limitedDescription(r); !strings.HasSuffix(got, "... Learn more: null") {
		t.Errorf("description = %q", got)
	}
}

func TestDescribeRulesFor_matches_the_rule_count_of_each_language(t *testing.T) {
	counts := map[string]int{}
	infos, err := describeBuiltIn(sfcaRulesetsToMakeAvailable, []string{"apex", "ecmascript", "html", "visualforce", "xml"})
	if err != nil {
		t.Fatal(err)
	}
	for _, info := range infos {
		counts[info.LanguageID]++
	}
	want := map[string]int{"apex": 85, "ecmascript": 19, "html": 5, "visualforce": 11, "xml": 15}
	for lang, n := range want {
		if counts[lang] != n {
			t.Errorf("%s: %d rules, want %d", lang, counts[lang], n)
		}
	}
}

func TestEngine_caches_the_rules_of_a_workspace(t *testing.T) {
	engine := NewEngine(DefaultConfig())
	workspace := newWorkspace(testDataPath("samplePmdWorkspace", "sampleViolations"))
	describe(t, engine, workspace)
	events := collectEvents(engine)
	if _, err := engine.RunRules(context.Background(), []string{"AvoidDebugStatements"}, runOptions(t, workspace)); err != nil {
		t.Fatal(err)
	}
	// Without the describe progress of 2.3 to 5; two Apex files.
	want := []float64{2, 6.86, 10.58, 14.3, 51.5, 88.7, 93.35, 98, 100}
	if got := events.runProgress(); !slices.Equal(got, want) {
		t.Errorf("progress = %v\nwant       %v", got, want)
	}
}

// The workers hold at most sourceBudget bytes of source at a time, and a
// file larger than the budget alone, so that the parallel analysis of
// large files, such as the minified bundles of salesforcedx-vscode, does
// not hold the trees of all of them at once.
func TestRunLanguage_analyzes_at_most_the_source_budget_at_a_time(t *testing.T) {
	saved := sourceBudget
	sourceBudget = 1000
	defer func() { sourceBudget = saved }()
	dir := t.TempDir()
	var files []string
	sizes := map[string]int64{}
	for i, size := range []int{300, 300, 300, 300, 2500, 300, 300, 999, 1, 300, 300, 300} {
		file := filepath.Join(dir, "f"+itoa(i)+".js")
		if err := os.WriteFile(file, []byte(strings.Repeat("x", size)), 0o644); err != nil {
			t.Fatal(err)
		}
		files = append(files, file)
		sizes[file] = int64(size)
	}
	var mu sync.Mutex
	held, maxHeld := int64(0), int64(0)
	ran := 0
	runFile := func(file string, _ []*rule) ([]pmdViolation, []processingError) {
		mu.Lock()
		held += sizes[file]
		if sizes[file] > sourceBudget && held != sizes[file] {
			t.Errorf("%s was analyzed with %d other bytes", filepath.Base(file), held-sizes[file])
		} else if sizes[file] <= sourceBudget {
			maxHeld = max(maxHeld, held)
		}
		ran++
		mu.Unlock()
		time.Sleep(2 * time.Millisecond)
		mu.Lock()
		held -= sizes[file]
		mu.Unlock()
		return nil, nil
	}
	runLanguage(context.Background(), files, []*rule{{info: &ruleInfo{}}}, runFile, func(int) {})
	if ran != len(files) {
		t.Errorf("%d files analyzed, want %d", ran, len(files))
	}
	if maxHeld > sourceBudget {
		t.Errorf("%d bytes analyzed at once, budget %d", maxHeld, sourceBudget)
	}
}
