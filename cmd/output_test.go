package cmd

// Golden tests of the exact stdout, stderr and exit status of command lines,
// against outputs of the real sf 5.13.0 with the code-analyzer plugin,
// stored in testdata/cli as <case>.out, <case>.err and <case>.code.  The
// captures were made with stdout and stderr redirected to files and
// COLORTERM=truecolor, in a folder holding A.cls (a class whose first line
// ends with two spaces) and bad.yml.  The messages of these cases are the
// same in 5.16.0.

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/apexguru"
)

// cliTestdataDir is the absolute path of testdata/cli; tests change the
// current folder.
var cliTestdataDir, _ = filepath.Abs(filepath.Join("testdata", "cli"))

// cliCaptureFolder stands for the folder the sf captures ran in; the
// captured outputs were edited to use it in place of that folder.
const cliCaptureFolder = "/capture/ws1"

const cliClassA = "public class A {  \n\tString s = 'x';\n}\n"

type cliGolden struct {
	stdout, stderr string
	code           int
}

func cliReadGolden(t *testing.T, name string) cliGolden {
	t.Helper()
	read := func(ext string) string {
		data, err := os.ReadFile(filepath.Join(cliTestdataDir, name+"."+ext))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	code, err := strconv.Atoi(strings.TrimSpace(read("code")))
	if err != nil {
		t.Fatal(err)
	}
	return cliGolden{stdout: read("out"), stderr: read("err"), code: code}
}

// cliCaptureWorkspace creates a folder like the one of the captures and
// makes it the current folder.  The actions write their log files to a
// temporary folder instead of the log folder of the configuration, which
// the core computes from TMPDIR when the test process starts.  It returns
// the folder.
func cliCaptureWorkspace(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	ws := filepath.Join(root, "ws1")
	logs := filepath.Join(root, "logs")
	for _, dir := range []string{ws, filepath.Join(root, "out"), logs} {
		if err := os.Mkdir(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cliWriteFiles(t, ws, "A.cls", cliClassA, "bad.yml", "rules:\n  regex:\n    NoTrailingWhitespace: {severity: 9}\n")
	t.Chdir(ws)
	savedTick, savedRun, savedRules, savedConfig := spinnerTick, runAction, rulesAction, configAction
	spinnerTick = time.Hour
	fileSystem := cliLogFolderFileSystem{folder: logs}
	runAction = func(ctx context.Context, deps RunDependencies, input RunInput) error {
		deps.FileSystem = fileSystem
		return executeRun(ctx, deps, input)
	}
	rulesAction = func(ctx context.Context, deps RulesDependencies, input RulesInput) error {
		deps.FileSystem = fileSystem
		return executeRules(ctx, deps, input)
	}
	configAction = func(ctx context.Context, deps ConfigDependencies, input ConfigInput) error {
		deps.FileSystem = fileSystem
		return executeConfig(ctx, deps, input)
	}
	t.Cleanup(func() {
		spinnerTick, runAction, rulesAction, configAction = savedTick, savedRun, savedRules, savedConfig
	})
	return ws
}

// cliLogFolderFileSystem is the real file system, except that the write
// streams, which only the log writer uses, are created in folder.
type cliLogFolderFileSystem struct {
	realFileSystem
	folder string
}

func (f cliLogFolderFileSystem) CreateWriteStream(file string) (WriteStream, error) {
	return f.realFileSystem.CreateWriteStream(filepath.Join(f.folder, filepath.Base(file)))
}

var cliLogFile = regexp.MustCompile(`/\S*sfca-[0-9_]+\.log`)

// cliNormalize replaces log file paths and the capture folder, and drops
// the lines of the rule selection spinner, whose status lists the engines
// of the run, as cmdgold/cmp.sh does.
func cliNormalize(s, ws string) string {
	s = cliLogFile.ReplaceAllString(s, "LOG")
	if ws != "" {
		s = strings.ReplaceAll(s, cliCaptureFolder, ws)
	}
	var kept []string
	for _, line := range strings.SplitAfter(s, "\n") {
		if !strings.Contains(line, "Selecting rules...") {
			kept = append(kept, line)
		}
	}
	return strings.Join(kept, "")
}

func cliCompare(t *testing.T, name, got, want string) {
	t.Helper()
	if got == want {
		return
	}
	gotLines, wantLines := strings.Split(got, "\n"), strings.Split(want, "\n")
	for i := 0; i < max(len(gotLines), len(wantLines)); i++ {
		var g, w string
		if i < len(gotLines) {
			g = gotLines[i]
		}
		if i < len(wantLines) {
			w = wantLines[i]
		}
		if g != w {
			t.Errorf("%s differs at line %d:\n got: %q\nwant: %q", name, i+1, g, w)
			return
		}
	}
	t.Errorf("%s differs:\n got: %q\nwant: %q", name, got, want)
}

// TestOutputMatchesSf runs the captured command lines that need no engine
// and compares the output byte for byte.
func TestOutputMatchesSf(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"unknown-flag", cliStrings("code-analyzer", "rules", "--bogus")},
		{"unknown-short", cliStrings("code-analyzer", "rules", "-z")},
		{"bad-option", cliStrings("code-analyzer", "rules", "-v", "foo")},
		{"missing-config", cliStrings("code-analyzer", "rules", "-c", "nonexist.yml")},
		{"config-dir", cliStrings("code-analyzer", "rules", "-c", ".")},
		{"bad-threshold", cliStrings("code-analyzer", "run", "-r", "regex", "-s", "9")},
		{"unexpected-arg", cliStrings("code-analyzer", "rules", "extra")},
		{"missing-value", cliStrings("code-analyzer", "rules", "-r")},
		{"json-flag", cliStrings("code-analyzer", "rules", "--json")},
		{"view-twice", cliStrings("code-analyzer", "rules", "-v", "table", "-v", "detail")},
		{"bool-value", cliStrings("code-analyzer", "run", "--include-fixes=true", "-r", "regex")},
		{"bad-outfile", cliStrings("code-analyzer", "rules", "-r", "regex", "-f", "out.txt")},
		{"negative-glob", cliStrings("code-analyzer", "run", "-r", "regex", "-w", "!foo")},
		{"short-help", cliStrings("code-analyzer", "rules", "-h")},
		{"config-help", cliStrings("code-analyzer", "config", "--help")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := cliCaptureWorkspace(t)
			cliUseEnginePlugins(t, nil)
			want := cliReadGolden(t, tc.name)
			r := cliRun(t, tc.args...)
			if r.code != want.code {
				t.Errorf("exit code %d, want %d", r.code, want.code)
			}
			cliCompare(t, "stdout", cliNormalize(r.stdout, ws), cliNormalize(want.stdout, ws))
			cliCompare(t, "stderr", cliNormalize(r.stderr, ws), cliNormalize(want.stderr, ws))
		})
	}
}

// TestRunHelpMatchesSf compares the help of the run command with the sf
// 5.13.0 capture plus the --target-org flag that 5.16.0 added.
func TestRunHelpMatchesSf(t *testing.T) {
	want := cliReadGolden(t, "run-help-5.13").stdout
	edits := []struct{ old, new string }{
		{"    [-r <value>...] [-s <value>] [-v detail|table] [-f <value>...] [-c <value>]\n" +
			"    [--include-fixes] [--include-suggestions] [--no-suppressions]\n",
			"    [-o <value>] [-r <value>...] [-s <value>] [-v detail|table] [-f <value>...]\n" +
				"    [-c <value>] [--include-fixes] [--include-suggestions] [--no-suppressions]\n"},
		{"\n  -r, --rule-selector=<value>...    [default: Recommended]",
			"\n  -o, --target-org=<value>          Target org username or alias for remote\n" +
				"                                    analysis engines.\n" +
				"  -r, --rule-selector=<value>...    [default: Recommended]"},
	}
	for _, edit := range edits {
		if strings.Count(want, edit.old) != 1 {
			t.Fatalf("the capture does not contain %q once", edit.old)
		}
		want = strings.Replace(want, edit.old, edit.new, 1)
	}
	const descriptions = "\n  -r, --rule-selector=<value>...\n\n"
	if strings.Count(want, descriptions) != 1 {
		t.Fatalf("the capture does not contain %q once", descriptions)
	}
	want = strings.Replace(want, descriptions, "\n"+
		"  -o, --target-org=<value>\n\n"+
		"    Target org username or alias for remote analysis engines.\n\n"+
		"    Specify the username or alias of a Salesforce org when using engines that\n"+
		"    require remote connectivity, such as ApexGuru. The org must be authenticated\n"+
		"    with the Salesforce CLI.\n"+descriptions, 1)
	r := cliRun(t, "code-analyzer", "run", "--help")
	if r.code != 0 || r.stderr != "" {
		t.Errorf("exit code %d, stderr %q", r.code, r.stderr)
	}
	cliCompare(t, "stdout", r.stdout, want)
}

// cliUseEnginePlugins makes the commands use the given plugins.
func cliUseEnginePlugins(t *testing.T, plugins func() []engineapi.EnginePlugin) {
	t.Helper()
	saved := EnginePlugins
	if plugins == nil {
		EnginePlugins = nil
	} else {
		EnginePlugins = func(apexguru.OrgProvider) []engineapi.EnginePlugin { return plugins() }
	}
	t.Cleanup(func() { EnginePlugins = saved })
}

// cliStubRule is a rule of the stub engine.
type cliStubRule struct {
	name        string
	severity    engineapi.SeverityLevel
	tags        []string
	description string
}

// cliStubRules are rules with the names, severities, tags and descriptions
// of rules of the regex engine, in the order the regex engine describes
// them, so the stub's output matches the captures of the regex engine.
var cliStubRules = []cliStubRule{
	{"NoTrailingWhitespace", 5, cliStrings("Recommended", "CodeStyle", "Apex"), "Detects trailing whitespace (tabs or spaces) at the end of lines of code and lines that are only whitespace."},
	{"NoMixedIndentation", 3, cliStrings("Recommended", "CodeStyle", "Apex"), "Detects mixed indentation."},
	{"AvoidOldSalesforceApiVersions", 2, cliStrings("Recommended", "Security", "XML"), "Detects old API versions."},
	{"AvoidGetHeapSizeInLoop", 2, cliStrings("Recommended", "Performance", "Apex"), "Detects getHeapSize in loops."},
	{"MinVersionForAbstractVirtualClassesWithPrivateMethod", 2, cliStrings("Recommended", "BestPractices", "Apex"), "Detects private methods."},
}

// cliStubPlugin creates one engine, named "regex", that describes
// cliStubRules and reports trailing whitespace on the first line of A.cls
// as the regex engine's NoTrailingWhitespace rule does.
type cliStubPlugin struct{}

func (cliStubPlugin) AvailableEngineNames() []string { return cliStrings("regex") }

func (cliStubPlugin) DescribeEngineConfig(string) engineapi.ConfigDescription {
	return engineapi.ConfigDescription{Overview: "STUB ENGINE CONFIGURATION"}
}

func (cliStubPlugin) CreateEngineConfig(context.Context, string, *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	return engineapi.NewConfigObject(), nil
}

func (cliStubPlugin) CreateEngine(context.Context, string, *engineapi.ConfigObject) (engineapi.Engine, error) {
	return &cliStubEngine{}, nil
}

type cliStubEngine struct {
	engineapi.EventEmitter
}

func (*cliStubEngine) Name() string { return "regex" }

func (*cliStubEngine) EngineVersion(context.Context) (string, error) { return "0.0.1", nil }

func (*cliStubEngine) DescribeRules(context.Context, engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	var rules []engineapi.RuleDescription
	for _, r := range cliStubRules {
		rules = append(rules, engineapi.RuleDescription{Name: r.name, SeverityLevel: r.severity, Tags: r.tags, Description: r.description})
	}
	return rules, nil
}

func (e *cliStubEngine) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	results := engineapi.EngineRunResults{}
	if !containsString(ruleNames, "NoTrailingWhitespace") {
		return results, nil
	}
	files, err := options.Workspace.TargetedFiles()
	if err != nil {
		return results, err
	}
	for _, file := range files {
		if filepath.Base(file) != "A.cls" {
			continue
		}
		endLine, endColumn := 1, 19
		results.Violations = append(results.Violations, engineapi.Violation{
			RuleName:      "NoTrailingWhitespace",
			Message:       "Found trailing whitespace at the end of a line of code.",
			CodeLocations: []engineapi.CodeLocation{{File: file, StartLine: 1, StartColumn: 17, EndLine: &endLine, EndColumn: &endColumn}},
		})
	}
	return results, nil
}

func cliStubPlugins() []engineapi.EnginePlugin {
	return []engineapi.EnginePlugin{cliStubPlugin{}}
}

// TestOutputWithEnginesMatchesSf runs captured command lines that run the
// regex engine, with a stub engine that has the regex engine's name and
// produces its rules and violation, and compares the output with the
// capture.  The lines of the rule selection spinner are left out, since
// they list the engines of the run.
func TestOutputWithEnginesMatchesSf(t *testing.T) {
	cases := []struct {
		name string
		args []string
	}{
		{"run-table", cliStrings("code-analyzer", "run", "-r", "regex")},
		{"run-detail", cliStrings("code-analyzer", "run", "-r", "regex", "-v", "detail")},
		{"run-threshold", cliStrings("code-analyzer", "run", "-r", "regex", "-s", "5")},
		{"run-outfile", cliStrings("code-analyzer", "run", "-r", "regex", "-f", "../out/results.json")},
		{"comma-warning", cliStrings("code-analyzer", "rules", "-r", "regex:(2,3)")},
		{"rules-detail", cliStrings("code-analyzer", "rules", "-r", "regex:NoTrailingWhitespace", "-v", "detail")},
		{"bad-config", cliStrings("code-analyzer", "rules", "-c", "bad.yml")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ws := cliCaptureWorkspace(t)
			cliUseEnginePlugins(t, cliStubPlugins)
			want := cliReadGolden(t, tc.name)
			r := cliRun(t, tc.args...)
			if r.code != want.code {
				t.Errorf("exit code %d, want %d; stderr:\n%s", r.code, want.code, r.stderr)
			}
			cliCompare(t, "stdout", cliNormalize(r.stdout, ws), cliNormalize(want.stdout, ws))
			cliCompare(t, "stderr", cliNormalize(r.stderr, ws), cliNormalize(want.stderr, ws))
			if strings.Contains(tc.name, "run-") || strings.Contains(tc.name, "rules") || tc.name == "comma-warning" {
				cliCheckSelectionSpinner(t, r.stderr)
			}
		})
	}
}

// cliCheckSelectionSpinner checks the line the rule selection spinner
// writes when stderr is not a terminal: the action and each status without
// line breaks, ending with "done.".
func cliCheckSelectionSpinner(t *testing.T, stderr string) {
	t.Helper()
	line, _, _ := strings.Cut(stderr, "\n")
	pattern := regexp.MustCompile(`^(Selecting rules\.\.\. Eligible engines: regex; Completion: \d+%; Elapsed time: \d+s)+Selecting rules\.\.\. done\.$`)
	if !pattern.MatchString(line) {
		t.Errorf("rule selection line %q", line)
	}
	if !strings.Contains(line, "Completion: 100%") {
		t.Errorf("rule selection line %q does not reach 100%%", line)
	}
}

// TestConfigOutputStructure compares the parts of the config command's
// output that do not depend on the engines with the capture of
// "config -r regex": the top-level settings, the end of the configuration
// and the summary.
func TestConfigOutputStructure(t *testing.T) {
	ws := cliCaptureWorkspace(t)
	cliUseEnginePlugins(t, cliStubPlugins)
	want := cliReadGolden(t, "config-regex")
	r := cliRun(t, "code-analyzer", "config", "-r", "regex")
	if r.code != want.code {
		t.Fatalf("exit code %d, stderr:\n%s", r.code, r.stderr)
	}
	// The core computes the default config_root and log_folder from the
	// current folder and TMPDIR when the process starts, as upstream does
	// when its module loads; the test process starts in another folder.
	calculated := regexp.MustCompile(`(Last calculated by the config command as: )"[^"]*"`)
	normalize := func(s string) string {
		return calculated.ReplaceAllString(cliNormalize(s, ws), `$1PATH`)
	}
	got, expected := normalize(r.stdout), normalize(want.stdout)
	const rulesHeading = "\nrules:\n"
	end := "\x1b[2m# ======================================================================\x1b[22m\n\x1b[2m# END OF CODE ANALYZER CONFIGURATION\x1b[22m\n"
	for _, marker := range []string{rulesHeading, end} {
		if strings.Count(expected, marker) != 1 || strings.Count(got, marker) != 1 {
			t.Fatalf("marker %q found %d times in the capture and %d times in the output:\n%s", marker, strings.Count(expected, marker), strings.Count(got, marker), got)
		}
	}
	prefix := func(s string) string { return s[:strings.Index(s, rulesHeading)+len(rulesHeading)] }
	suffix := func(s string) string { return s[strings.LastIndex(s, end):] }
	cliCompare(t, "configuration before the rules", prefix(got), prefix(expected))
	cliCompare(t, "end of the configuration and summary", suffix(got), suffix(expected))
	if !strings.Contains(got, "  regex: {} \x1b[2m# Remove this empty object {} when you are ready to specify your first rule override\x1b[22m\n") {
		t.Errorf("no rule overrides of the regex engine:\n%s", got)
	}
	cliCheckSelectionSpinner(t, r.stderr)
}
