package cmd

// Tests transcribed from test/commands/code-analyzer/run.test.ts,
// rules.test.ts and config.test.ts of the code-analyzer sf plugin 5.16.0,
// plus tests of the command line handling that sf itself does: the
// manifest, unknown commands, --json, --flags-dir and the comma warning.
//
// Not ported:
//   - run.test.ts "`code-analyzer run` end to end tests" > "Testing default
//     arguments": it expects the PMD ApexDoc rule's "Missing ApexDoc
//     comment" violation; the PMD engine is not ported.  e2e_test.go runs
//     the built plugin with the regex engine instead.
//   - run.test.ts "`code-analyzer run` with --target-org flag" (2 cases):
//     they run the ApexGuru engine against an unauthenticated org and only
//     check that no parse error is printed.  TestRunTargetOrg covers the flag
//     parsing and TestOrgProvider the org lookup.
//   - run.test.ts "end to end tests for inline suppressions" (2 cases):
//     they run PMD rules (ApexDoc, AvoidDebugStatements).
//   - rules.test.ts "Testing default arguments": it expects rules from the
//     cpd and pmd engines, which are not ported.  e2e_test.go runs
//     "rules -r regex" instead.
//   - config.test.ts "Testing default arguments" is ported as the config
//     case of TestE2E in e2e_test.go, with -r regex, since it needs the
//     real engines.
//   - ast-dump.test.ts is transcribed in astdump_test.go.

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engines/apexguru"
)

// cliEnvironment returns an environment like the one the sf captures in
// testdata/cli were made in: stdout and stderr are not terminals and
// COLORTERM is truecolor.  vars are additional name, value pairs.
func cliEnvironment(vars ...string) environment {
	env := environment{vars: map[string]string{"COLORTERM": "truecolor"}}
	for i := 0; i+1 < len(vars); i += 2 {
		env.vars[vars[i]] = vars[i+1]
	}
	return env
}

// cliUseEnvironment makes Run use env, and restores the package state the
// test changes.
func cliUseEnvironment(t *testing.T, env environment) {
	t.Helper()
	savedEnvironment, savedTheme := currentEnvironment, theme
	currentEnvironment = func() environment { return env }
	t.Setenv(sfplugin.EnvBinName, "")
	t.Cleanup(func() {
		currentEnvironment, theme = savedEnvironment, savedTheme
	})
}

type cliResult struct {
	stdout string
	stderr string
	code   int
}

// cliRunWith runs a command line in env.
func cliRunWith(t *testing.T, env environment, args ...string) cliResult {
	t.Helper()
	cliUseEnvironment(t, env)
	var out, errOut bytes.Buffer
	code := Run(args, &out, &errOut)
	return cliResult{stdout: out.String(), stderr: errOut.String(), code: code}
}

// cliRun runs a command line in the environment of the sf captures.
func cliRun(t *testing.T, args ...string) cliResult {
	t.Helper()
	return cliRunWith(t, cliEnvironment(), args...)
}

type cliRunCapture struct {
	called bool
	input  RunInput
	deps   RunDependencies
}

// cliCaptureRun replaces the run action with one that records its input
// and dependencies.
func cliCaptureRun(t *testing.T) *cliRunCapture {
	t.Helper()
	c := &cliRunCapture{}
	saved := runAction
	runAction = func(_ context.Context, deps RunDependencies, input RunInput) error {
		c.called, c.input, c.deps = true, input, deps
		return nil
	}
	t.Cleanup(func() { runAction = saved })
	return c
}

type cliRulesCapture struct {
	called bool
	input  RulesInput
	deps   RulesDependencies
}

func cliCaptureRules(t *testing.T) *cliRulesCapture {
	t.Helper()
	c := &cliRulesCapture{}
	saved := rulesAction
	rulesAction = func(_ context.Context, deps RulesDependencies, input RulesInput) error {
		c.called, c.input, c.deps = true, input, deps
		return nil
	}
	t.Cleanup(func() { rulesAction = saved })
	return c
}

type cliConfigCapture struct {
	called bool
	input  ConfigInput
	deps   ConfigDependencies
}

func cliCaptureConfig(t *testing.T) *cliConfigCapture {
	t.Helper()
	c := &cliConfigCapture{}
	saved := configAction
	configAction = func(_ context.Context, deps ConfigDependencies, input ConfigInput) error {
		c.called, c.input, c.deps = true, input, deps
		return nil
	}
	t.Cleanup(func() { configAction = saved })
	return c
}

// cliChdirToProject changes to a new folder holding the package.json and
// LICENSE files the upstream tests use as existing files.
func cliChdirToProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, name := range []string{"package.json", "LICENSE"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("{}"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	return dir
}

// cliMustSucceed fails the test when the command did not exit with 0.
func cliMustSucceed(t *testing.T, r cliResult) {
	t.Helper()
	if r.code != 0 {
		t.Fatalf("exit code %d, stderr:\n%s", r.code, r.stderr)
	}
}

// cliMustFail checks that the command failed with an error containing
// message and that the action was not called.
func cliMustFail(t *testing.T, r cliResult, called bool, message string) {
	t.Helper()
	if r.code == 0 {
		t.Fatalf("exit code 0, want failure with %q", message)
	}
	if !strings.Contains(r.stderr, message) {
		t.Errorf("stderr does not contain %q:\n%s", message, r.stderr)
	}
	if called {
		t.Error("the action was called")
	}
}

func cliStrings(values ...string) []string { return values }

func cliCheckList(t *testing.T, name string, got, want []string) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %#v, want %#v", name, got, want)
	}
}

func cliResultsWriterFiles(t *testing.T, writer ResultsWriter) []string {
	t.Helper()
	composite, ok := writer.(compositeResultsWriter)
	if !ok {
		t.Fatalf("writer is %T, want compositeResultsWriter", writer)
	}
	files := []string{}
	for _, w := range composite.writers {
		files = append(files, w.(*resultsFileWriter).file)
	}
	return files
}

func cliRulesWriterFiles(t *testing.T, writer RulesWriter) []string {
	t.Helper()
	composite, ok := writer.(compositeRulesWriter)
	if !ok {
		t.Fatalf("writer is %T, want compositeRulesWriter", writer)
	}
	files := []string{}
	for _, w := range composite.writers {
		files = append(files, w.(*rulesFileWriter).file)
	}
	return files
}

// cliListFlagCases are the cases upstream repeats for each multiple,
// comma-delimited flag.
func cliListFlagCases(long, short string) []struct {
	name string
	args []string
	want []string
} {
	return []struct {
		name string
		args []string
		want []string
	}{
		{"Can be supplied once with a single value", cliStrings(long, "./somedirectory"), cliStrings("./somedirectory")},
		{"Can be supplied once with multiple comma-separated values", cliStrings(long, "./somedirectory,./someotherdirectory"), cliStrings("./somedirectory", "./someotherdirectory")},
		{"Can be supplied multiple times with one value each", cliStrings(long, "./somedirectory", long, "./someotherdirectory"), cliStrings("./somedirectory", "./someotherdirectory")},
		{"Can be supplied multiple times with multiple comma-separated values", cliStrings(long, "./somedirectory,./anotherdirectory", long, "./someotherdirectory,./yetanotherdirectory"),
			cliStrings("./somedirectory", "./anotherdirectory", "./someotherdirectory", "./yetanotherdirectory")},
		{"Can be referenced by its shortname, " + short, cliStrings(short, "./somedirectory"), cliStrings("./somedirectory")},
	}
}

// cliRuleSelectorCases are the --rule-selector cases of the three upstream
// test files; each file uses different selector strings.
func cliRuleSelectorCases(oneSpaced, twoSpaced1, twoSpaced2 []string) []struct {
	name string
	args []string
	want []string
} {
	return []struct {
		name string
		args []string
		want []string
	}{
		{"Can be supplied once with a single value", cliStrings("--rule-selector", "abcde"), cliStrings("abcde")},
		{"Can be supplied once with multiple space-separated values", cliStrings("--rule-selector", strings.Join(oneSpaced, " ")), oneSpaced},
		{"Can be supplied multiple times with one value each", cliStrings("--rule-selector", "abcde", "--rule-selector", "defgh"), cliStrings("abcde", "defgh")},
		{"Can be supplied multiple times with multiple space-separated values each", cliStrings("--rule-selector", strings.Join(twoSpaced1, " "), "--rule-selector", strings.Join(twoSpaced2, " ")),
			append(append([]string{}, twoSpaced1...), twoSpaced2...)},
		{"Can be referenced by its shortname, -r", cliStrings("-r", "abcde"), cliStrings("abcde")},
	}
}

func TestRunWorkspace(t *testing.T) {
	cases := append(cliListFlagCases("--workspace", "-w"), struct {
		name string
		args []string
		want []string
	}{"Defaults to value of \".\"", nil, cliStrings(".")})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRun(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "run"}, tc.args...)...))
			if !c.called {
				t.Fatal("the run action was not called")
			}
			cliCheckList(t, "Workspace", c.input.Workspace, tc.want)
		})
	}
}

func TestRunTarget(t *testing.T) {
	for _, tc := range cliListFlagCases("--target", "-t") {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRun(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "run"}, tc.args...)...))
			cliCheckList(t, "Target", c.input.Target, tc.want)
		})
	}
	t.Run("Is unused if not directly specified", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
		if c.input.Target != nil {
			t.Errorf("Target = %#v, want nil", c.input.Target)
		}
	})
}

func TestRunRuleSelector(t *testing.T) {
	cases := append(cliRuleSelectorCases(cliStrings("abcde", "defgh"), cliStrings("a,(bc):de", "hijlk"), cliStrings("defgh", "mnopq")), struct {
		name string
		args []string
		want []string
	}{"Defaults to value of \"Recommended\"", nil, cliStrings("Recommended")})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRun(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "run"}, tc.args...)...))
			cliCheckList(t, "RuleSelector", c.input.RuleSelector, tc.want)
		})
	}
}

func TestRuleSelectorWhitespaceSplitting(t *testing.T) {
	// Upstream replaces each run of whitespace (/\s+/g) with one space,
	// trims, and splits at spaces.
	cases := []struct {
		value string
		want  []string
	}{
		{"  a \t b\n c  ", cliStrings("a", "b", "c")},
		{"a\u00a0b", cliStrings("a", "b")},
		{"x", cliStrings("x")},
	}
	for _, tc := range cases {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "-r", tc.value))
		cliCheckList(t, "RuleSelector of "+tc.value, c.input.RuleSelector, tc.want)
	}
}

func TestRunSeverityThreshold(t *testing.T) {
	valid := []struct {
		sev string
		exp core.SeverityLevel
	}{
		{"1", 1}, {"2", 2}, {"3", 3}, {"4", 4}, {"5", 5},
		{"criticAL", 1}, {"High", 2}, {"moderate", 3}, {"low", 4}, {"info", 5},
	}
	for _, tc := range valid {
		t.Run("Accepts valid severity value: "+tc.sev, func(t *testing.T) {
			c := cliCaptureRun(t)
			cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "--severity-threshold", tc.sev))
			if c.input.SeverityThreshold != tc.exp {
				t.Errorf("SeverityThreshold = %d, want %d", c.input.SeverityThreshold, tc.exp)
			}
		})
	}
	invalid := []struct{ invalidSev, reason string }{
		{"0", "it is integer < 1"},
		{"7", "it is integer > 5"},
		{"beep", "it is not a valid severity string"},
	}
	for _, tc := range invalid {
		t.Run("Rejects invalid severity "+tc.invalidSev+" because "+tc.reason, func(t *testing.T) {
			c := cliCaptureRun(t)
			r := cliRun(t, "code-analyzer", "run", "--severity-threshold", tc.invalidSev)
			cliMustFail(t, r, c.called, "Expected --severity-threshold="+tc.invalidSev+" to be one of:")
			if r.code != 1 {
				t.Errorf("exit code %d, want 1", r.code)
			}
		})
	}
	t.Run("Can only be supplied once", func(t *testing.T) {
		c := cliCaptureRun(t)
		r := cliRun(t, "code-analyzer", "run", "--severity-threshold", "critical", "--severity-threshold", "high")
		cliMustFail(t, r, c.called, "Flag --severity-threshold can only be specified once")
	})
	t.Run("Is unused if not directly specified", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
		if c.input.SeverityThreshold != 0 {
			t.Errorf("SeverityThreshold = %d, want 0", c.input.SeverityThreshold)
		}
	})
	t.Run("Can be referenced by its shortname, -s", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "-s", "3"))
		if c.input.SeverityThreshold != 3 {
			t.Errorf("SeverityThreshold = %d, want 3", c.input.SeverityThreshold)
		}
	})
}

func TestConvertThreshold(t *testing.T) {
	_, err := convertThreshold("9")
	want := `Expected --severity-threshold=9 to be one of: ["Critical","High","Moderate","Low","Info",1,2,3,4,5]`
	if err == nil || err.Error() != want {
		t.Errorf("convertThreshold(9) error = %v, want %s", err, want)
	}
	if e := asCommandError(err); e.exitCode != 1 || e.label() != "1" {
		t.Errorf("exit code %d label %s, want 1 and 1", e.exitCode, e.label())
	}
}

// cliConfigFileCases runs the --config-file cases shared by the three
// upstream test files.  run executes the command line with the given flags
// and returns whether the action was called and its config file.
func cliConfigFileCases(t *testing.T, command string, captured func(t *testing.T) func() (bool, string)) {
	t.Run("Accepts a real file", func(t *testing.T) {
		cliChdirToProject(t)
		get := captured(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", command, "--config-file", "package.json"))
		if called, file := get(); !called || file != "package.json" {
			t.Errorf("called %v, ConfigFile %q, want package.json", called, file)
		}
	})
	t.Run("Rejects non-existent file", func(t *testing.T) {
		cliChdirToProject(t)
		get := captured(t)
		r := cliRun(t, "code-analyzer", command, "--config-file", "definitelyFakeFile.json")
		called, _ := get()
		cliMustFail(t, r, called, "No file found at definitelyFakeFile.json")
		if r.code != 2 {
			t.Errorf("exit code %d, want 2", r.code)
		}
	})
	t.Run("Rejects a folder", func(t *testing.T) {
		cliChdirToProject(t)
		get := captured(t)
		r := cliRun(t, "code-analyzer", command, "--config-file", ".")
		called, _ := get()
		cliMustFail(t, r, called, ". exists but is not a file")
	})
	t.Run("Can only be supplied once", func(t *testing.T) {
		cliChdirToProject(t)
		get := captured(t)
		r := cliRun(t, "code-analyzer", command, "--config-file", "package.json", "--config-file", "LICENSE")
		called, _ := get()
		cliMustFail(t, r, called, "Flag --config-file can only be specified once")
	})
	t.Run("Is unused if not directly specified", func(t *testing.T) {
		cliChdirToProject(t)
		get := captured(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", command))
		if _, file := get(); file != "" {
			t.Errorf("ConfigFile = %q, want empty", file)
		}
	})
	t.Run("Can be referenced by its shortname, -c", func(t *testing.T) {
		cliChdirToProject(t)
		get := captured(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", command, "-c", "package.json"))
		if _, file := get(); file != "package.json" {
			t.Errorf("ConfigFile = %q, want package.json", file)
		}
	})
}

func TestRunConfigFile(t *testing.T) {
	cliConfigFileCases(t, "run", func(t *testing.T) func() (bool, string) {
		c := cliCaptureRun(t)
		return func() (bool, string) { return c.called, c.input.ConfigFile }
	})
}

func TestRunOutputFile(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"Can be supplied once with a single value", cliStrings("--output-file", "./somefile.json"), cliStrings("./somefile.json")},
		{"Can be supplied once with multiple comma-separated values", cliStrings("--output-file", "./somefile.json,./someotherfile.xml"), cliStrings("./somefile.json", "./someotherfile.xml")},
		{"Can be supplied multiple times with one value each", cliStrings("--output-file", "./somefile.json", "--output-file", "./someotherfile.xml"), cliStrings("./somefile.json", "./someotherfile.xml")},
		{"Can be supplied multiple times with multiple comma-separated values", cliStrings("--output-file", "./somefile.json,./someotherfile.xml", "--output-file", "./athirdfile.csv,./afourthfile.json"),
			cliStrings("./somefile.json", "./someotherfile.xml", "./athirdfile.csv", "./afourthfile.json")},
		{"Can be referenced by its shortname, -f", cliStrings("-f", "./somefile.json"), cliStrings("./somefile.json")},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRun(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "run"}, tc.args...)...))
			cliCheckList(t, "writer files", cliResultsWriterFiles(t, c.deps.Writer), tc.want)
			cliCheckList(t, "OutputFile", c.input.OutputFile, tc.want)
		})
	}
	t.Run("Is an empty list when not specified", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
		cliCheckList(t, "OutputFile", c.input.OutputFile, []string{})
	})
	t.Run("Rejects an unsupported extension before running", func(t *testing.T) {
		c := cliCaptureRun(t)
		r := cliRun(t, "code-analyzer", "run", "-f", "out.txt")
		cliMustFail(t, r, c.called, "The output file out.txt has an unsupported extension.")
	})
}

func TestRunView(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want ResultsViewer
	}{
		{`Accepts the value, "table"`, cliStrings("--view", "table"), resultsTableDisplayer{}},
		{`Accepts the value, "detail"`, cliStrings("--view", "detail"), resultsDetailDisplayer{}},
		{"Can be referenced by its shortname, -v", cliStrings("-v", "detail"), resultsDetailDisplayer{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRun(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "run"}, tc.args...)...))
			if reflect.TypeOf(c.deps.ResultsViewer) != reflect.TypeOf(tc.want) {
				t.Errorf("ResultsViewer is %T, want %T", c.deps.ResultsViewer, tc.want)
			}
		})
	}
	t.Run("Rejects all other values", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustFail(t, cliRun(t, "code-analyzer", "run", "--view", "beep"), c.called, "Expected --view=beep to be one of:")
	})
	t.Run("Can be supplied only once", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustFail(t, cliRun(t, "code-analyzer", "run", "--view", "detail", "--view", "table"), c.called, "Flag --view can only be specified once")
	})
}

func TestRunTelemetry(t *testing.T) {
	// Upstream passes an SfCliTelemetryEmitter; the plugin has no sf
	// telemetry and passes an emitter that drops the events.
	c := cliCaptureRun(t)
	cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
	if _, ok := c.deps.TelemetryEmitter.(noTelemetry); !ok {
		t.Errorf("TelemetryEmitter is %T, want noTelemetry", c.deps.TelemetryEmitter)
	}
}

func TestRunTargetOrg(t *testing.T) {
	t.Run("Can be supplied with a value", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "--target-org", "test-org"))
		if c.input.TargetOrg == nil || *c.input.TargetOrg != "test-org" {
			t.Errorf("TargetOrg = %v, want test-org", c.input.TargetOrg)
		}
	})
	t.Run("Can be referenced by its shortname, -o", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "-o", "my-org"))
		if c.input.TargetOrg == nil || *c.input.TargetOrg != "my-org" {
			t.Errorf("TargetOrg = %v, want my-org", c.input.TargetOrg)
		}
	})
	t.Run("Is unused if not directly specified", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
		if c.input.TargetOrg != nil {
			t.Errorf("TargetOrg = %q, want nil", *c.input.TargetOrg)
		}
	})
	t.Run("Is passed to the ApexGuru org provider", func(t *testing.T) {
		cliUseOrg(t, cliOrg, true)
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "-o", "my-alias"))
		orgs := c.deps.PluginsFactory.(enginePluginsFactory).orgs
		org, err := orgs(context.Background(), "my-alias")
		if err != nil || org.Username != cliOrg.Username {
			t.Errorf("org provider returned %+v, %v; want the org force resolved", org, err)
		}
	})
	t.Run("Is not a flag of the rules and config commands", func(t *testing.T) {
		for _, command := range []string{"rules", "config"} {
			r := cliRun(t, "code-analyzer", command, "-o", "x")
			if r.code != 2 || !strings.Contains(r.stderr, "Nonexistent flag: -o") {
				t.Errorf("%s -o: exit code %d, stderr %q", command, r.code, r.stderr)
			}
		}
	})
}

func TestRunBooleanFlags(t *testing.T) {
	c := cliCaptureRun(t)
	cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
	if c.input.IncludeFixes || c.input.IncludeSuggestions || c.input.NoSuppressions == nil || *c.input.NoSuppressions {
		t.Errorf("defaults: IncludeFixes %v, IncludeSuggestions %v, NoSuppressions %v", c.input.IncludeFixes, c.input.IncludeSuggestions, c.input.NoSuppressions)
	}
	c = cliCaptureRun(t)
	cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "--include-fixes", "--include-suggestions", "--no-suppressions"))
	if !c.input.IncludeFixes || !c.input.IncludeSuggestions || c.input.NoSuppressions == nil || !*c.input.NoSuppressions {
		t.Errorf("given: IncludeFixes %v, IncludeSuggestions %v, NoSuppressions %v", c.input.IncludeFixes, c.input.IncludeSuggestions, c.input.NoSuppressions)
	}
}

func TestRunDependencies(t *testing.T) {
	c := cliCaptureRun(t)
	cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
	if len(c.deps.ProgressListeners) != 2 {
		t.Fatalf("%d progress listeners, want 2", len(c.deps.ProgressListeners))
	}
	if _, ok := c.deps.ProgressListeners[0].(*engineRunProgressSpinner); !ok {
		t.Errorf("first progress listener is %T", c.deps.ProgressListeners[0])
	}
	if _, ok := c.deps.ProgressListeners[1].(*ruleSelectionProgressSpinner); !ok {
		t.Errorf("second progress listener is %T", c.deps.ProgressListeners[1])
	}
	if len(c.deps.LogListeners) != 1 {
		t.Errorf("%d log listeners, want 1", len(c.deps.LogListeners))
	}
	if _, ok := c.deps.ConfigFactory.(configFactory); !ok {
		t.Errorf("ConfigFactory is %T", c.deps.ConfigFactory)
	}
}

func TestRunOutputFileAndView(t *testing.T) {
	t.Run("When --output-file and --view are both present, both are used", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "--output-file", "beep.json", "--view", "detail"))
		cliCheckList(t, "writer files", cliResultsWriterFiles(t, c.deps.Writer), cliStrings("beep.json"))
		if _, ok := c.deps.ResultsViewer.(resultsDetailDisplayer); !ok {
			t.Errorf("ResultsViewer is %T", c.deps.ResultsViewer)
		}
	})
	t.Run("When --output-file is present and --view is not, --view is a no-op", func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "--output-file", "beep.json"))
		cliCheckList(t, "writer files", cliResultsWriterFiles(t, c.deps.Writer), cliStrings("beep.json"))
		if _, ok := c.deps.ResultsViewer.(resultsNoOpDisplayer); !ok {
			t.Errorf("ResultsViewer is %T", c.deps.ResultsViewer)
		}
	})
	t.Run(`When --output-file and --view are both absent, --view defaults to "table"`, func(t *testing.T) {
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run"))
		cliCheckList(t, "writer files", cliResultsWriterFiles(t, c.deps.Writer), []string{})
		if _, ok := c.deps.ResultsViewer.(resultsTableDisplayer); !ok {
			t.Errorf("ResultsViewer is %T", c.deps.ResultsViewer)
		}
	})
}

func TestRulesRuleSelector(t *testing.T) {
	cases := append(cliRuleSelectorCases(cliStrings("ab,cde", "def:gh"), cliStrings("ab,cde", "hi:jlk"), cliStrings("de:(a,b):fgh", "mnopq")), struct {
		name string
		args []string
		want []string
	}{"Defaults to value of \"Recommended\"", nil, cliStrings("Recommended")})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRules(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "rules"}, tc.args...)...))
			if !c.called {
				t.Fatal("the rules action was not called")
			}
			cliCheckList(t, "RuleSelector", c.input.RuleSelector, tc.want)
		})
	}
}

func TestRulesConfigFile(t *testing.T) {
	cliConfigFileCases(t, "rules", func(t *testing.T) func() (bool, string) {
		c := cliCaptureRules(t)
		return func() (bool, string) { return c.called, c.input.ConfigFile }
	})
}

func TestRulesOutputFile(t *testing.T) {
	file1 := filepath.Join("my", "first", "rules-output.json")
	file2 := filepath.Join("my", "second", "rules-output.csv")
	file3 := filepath.Join("my", "third", "rules-output.json")
	file4 := filepath.Join("my", "fourth", "rules-output.csv")
	cases := []struct {
		name string
		args []string
		want []string
	}{
		{"Can be supplied once with a single value", cliStrings("--output-file", file1), cliStrings(file1)},
		{"Can be supplied once with multiple comma-separated values", cliStrings("--output-file", file1+","+file2), cliStrings(file1, file2)},
		{"Can be supplied multiple times with one value each", cliStrings("--output-file", file1, "--output-file", file2), cliStrings(file1, file2)},
		{"Can be supplied multiple times with multiple comma-separated values", cliStrings("--output-file", file1+","+file2, "--output-file", file3+","+file4), cliStrings(file1, file2, file3, file4)},
		{"Can be referenced by its shortname, -f", cliStrings("-f", file1), cliStrings(file1)},
		{"Is optional", nil, []string{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRules(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "rules"}, tc.args...)...))
			cliCheckList(t, "OutputFile", c.input.OutputFile, tc.want)
			cliCheckList(t, "writer files", cliRulesWriterFiles(t, c.deps.Writer), tc.want)
		})
	}
	t.Run("Rejects an unsupported extension before running", func(t *testing.T) {
		c := cliCaptureRules(t)
		r := cliRun(t, "code-analyzer", "rules", "-f", "out.txt")
		cliMustFail(t, r, c.called, "The output file out.txt has an unsupported extension. Valid extension(s): .json, .csv")
	})
}

func TestRulesView(t *testing.T) {
	cases := []struct {
		name string
		args []string
		want RuleViewer
	}{
		{`Accepts the value, "table"`, cliStrings("--view", "table"), ruleTableDisplayer{}},
		{`Accepts the value, "detail"`, cliStrings("--view", "detail"), ruleDetailDisplayer{}},
		{`Defaults to value of "table"`, nil, ruleTableDisplayer{}},
		{"Can be referenced by its shortname, -v", cliStrings("-v", "detail"), ruleDetailDisplayer{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRules(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "rules"}, tc.args...)...))
			if reflect.TypeOf(c.deps.Viewer) != reflect.TypeOf(tc.want) {
				t.Errorf("Viewer is %T, want %T", c.deps.Viewer, tc.want)
			}
		})
	}
	t.Run("Rejects all other values", func(t *testing.T) {
		c := cliCaptureRules(t)
		cliMustFail(t, cliRun(t, "code-analyzer", "rules", "--view", "beep"), c.called, "Expected --view=beep to be one of:")
	})
	t.Run("Can be supplied only once", func(t *testing.T) {
		c := cliCaptureRules(t)
		cliMustFail(t, cliRun(t, "code-analyzer", "rules", "--view", "detail", "--view", "table"), c.called, "Flag --view can only be specified once")
	})
}

func TestRulesWorkspaceAndTarget(t *testing.T) {
	flags := []struct {
		long, short string
		get         func(RulesInput) []string
	}{
		{"--workspace", "-w", func(in RulesInput) []string { return in.Workspace }},
		{"--target", "-t", func(in RulesInput) []string { return in.Target }},
	}
	for _, flag := range flags {
		t.Run(flag.long, func(t *testing.T) {
			for _, tc := range cliListFlagCases(flag.long, flag.short) {
				t.Run(tc.name, func(t *testing.T) {
					c := cliCaptureRules(t)
					cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "rules"}, tc.args...)...))
					cliCheckList(t, flag.long, flag.get(c.input), tc.want)
				})
			}
			t.Run("Is unused if not directly specified", func(t *testing.T) {
				c := cliCaptureRules(t)
				cliMustSucceed(t, cliRun(t, "code-analyzer", "rules"))
				if got := flag.get(c.input); got != nil {
					t.Errorf("%s = %#v, want nil", flag.long, got)
				}
			})
		})
	}
}

func TestRulesOutputFileAndView(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		files []string
		want  RuleViewer
	}{
		{`When --output-file and --view is set to "detail", writer is set and view is set to "detail" display`,
			cliStrings("--output-file", "rules-output.json", "--view", "detail"), cliStrings("rules-output.json"), ruleDetailDisplayer{}},
		{`When --output-file and --view is set to "table", writer is set and view is set to "table" display`,
			cliStrings("--output-file", "rules-output.json", "--view", "table"), cliStrings("rules-output.json"), ruleTableDisplayer{}},
		{"When --output-file is present and --view is not, view is set to a noop display",
			cliStrings("--output-file", "rules-output.json"), cliStrings("rules-output.json"), rulesNoOpDisplayer{}},
		{`When --output-file and --view are both absent, writer is not set and --view defaults to "table" display`,
			nil, []string{}, ruleTableDisplayer{}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureRules(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "rules"}, tc.args...)...))
			cliCheckList(t, "writer files", cliRulesWriterFiles(t, c.deps.Writer), tc.files)
			if reflect.TypeOf(c.deps.Viewer) != reflect.TypeOf(tc.want) {
				t.Errorf("Viewer is %T, want %T", c.deps.Viewer, tc.want)
			}
		})
	}
}

func TestRulesDependencies(t *testing.T) {
	c := cliCaptureRules(t)
	cliMustSucceed(t, cliRun(t, "code-analyzer", "rules"))
	if len(c.deps.ProgressListeners) != 1 {
		t.Fatalf("%d progress listeners, want 1", len(c.deps.ProgressListeners))
	}
	if _, ok := c.deps.ProgressListeners[0].(*ruleSelectionProgressSpinner); !ok {
		t.Errorf("progress listener is %T", c.deps.ProgressListeners[0])
	}
}

func TestConfigRuleSelector(t *testing.T) {
	cases := append(cliRuleSelectorCases(cliStrings("abc,(asdf:eee):de", "de:fgh"), cliStrings("ab,(qq:zz),cde", "hijlk"), cliStrings("defgh", "mnopq")), struct {
		name string
		args []string
		want []string
	}{"Defaults to value of \"all\"", nil, cliStrings("all")})
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := cliCaptureConfig(t)
			cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "config"}, tc.args...)...))
			if !c.called {
				t.Fatal("the config action was not called")
			}
			cliCheckList(t, "RuleSelector", c.input.RuleSelector, tc.want)
		})
	}
}

func TestConfigConfigFile(t *testing.T) {
	cliConfigFileCases(t, "config", func(t *testing.T) func() (bool, string) {
		c := cliCaptureConfig(t)
		return func() (bool, string) { return c.called, c.input.ConfigFile }
	})
}

func TestConfigWorkspaceAndTarget(t *testing.T) {
	flags := []struct {
		long, short string
		get         func(ConfigInput) []string
	}{
		{"--workspace", "-w", func(in ConfigInput) []string { return in.Workspace }},
		{"--target", "-t", func(in ConfigInput) []string { return in.Target }},
	}
	for _, flag := range flags {
		t.Run(flag.long, func(t *testing.T) {
			// Upstream's config tests have no case for several
			// comma-separated values given several times; it is kept
			// here since the flag is the same.
			for _, tc := range cliListFlagCases(flag.long, flag.short) {
				t.Run(tc.name, func(t *testing.T) {
					c := cliCaptureConfig(t)
					cliMustSucceed(t, cliRun(t, append([]string{"code-analyzer", "config"}, tc.args...)...))
					cliCheckList(t, flag.long, flag.get(c.input), tc.want)
				})
			}
			t.Run("Is unused if not directly specified", func(t *testing.T) {
				c := cliCaptureConfig(t)
				cliMustSucceed(t, cliRun(t, "code-analyzer", "config"))
				if got := flag.get(c.input); got != nil {
					t.Errorf("%s = %#v, want nil", flag.long, got)
				}
			})
		})
	}
}

func TestConfigOutputFile(t *testing.T) {
	for _, flag := range []string{"--output-file", "-f"} {
		t.Run("Can be supplied with "+flag, func(t *testing.T) {
			c := cliCaptureConfig(t)
			cliMustSucceed(t, cliRun(t, "code-analyzer", "config", flag, "./somefile.yml"))
			if c.input.OutputFile != "./somefile.yml" {
				t.Errorf("OutputFile = %q", c.input.OutputFile)
			}
			writer, ok := c.deps.Writer.(*configFileWriter)
			if !ok || writer.file != "./somefile.yml" {
				t.Errorf("Writer = %#v, want a file writer of ./somefile.yml", c.deps.Writer)
			}
		})
	}
	t.Run("Cannot be supplied multiple times", func(t *testing.T) {
		c := cliCaptureConfig(t)
		r := cliRun(t, "code-analyzer", "config", "--output-file", "./somefile.yml", "--output-file", "./someotherfile.yml")
		cliMustFail(t, r, c.called, "Flag --output-file can only be specified once")
	})
	t.Run("Is not comma-delimited", func(t *testing.T) {
		c := cliCaptureConfig(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "config", "-f", "a,b.yml"))
		if c.input.OutputFile != "a,b.yml" {
			t.Errorf("OutputFile = %q, want a,b.yml", c.input.OutputFile)
		}
	})
	t.Run("Is unused if not directly specified", func(t *testing.T) {
		c := cliCaptureConfig(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "config"))
		if c.input.OutputFile != "" || c.deps.Writer != nil {
			t.Errorf("OutputFile = %q, Writer = %#v", c.input.OutputFile, c.deps.Writer)
		}
	})
	t.Run("Rejects an unsupported extension before running", func(t *testing.T) {
		c := cliCaptureConfig(t)
		cliMustFail(t, cliRun(t, "code-analyzer", "config", "-f", "out.json"), c.called, "Error (1):\x1b[39m\x1b[22m The output file out.json has an unsupported extension. Valid extensions include: .yaml/.yml.\n\n\n")
	})
}

func TestConfigBooleanFlags(t *testing.T) {
	for _, flag := range []string{"--no-suppressions", "--include-unmodified-rules"} {
		t.Run(flag+" can be specified as a boolean flag", func(t *testing.T) {
			c := cliCaptureConfig(t)
			cliMustSucceed(t, cliRun(t, "code-analyzer", "config", flag))
			got := c.input.NoSuppressions
			if flag == "--include-unmodified-rules" {
				got = c.input.IncludeUnmodifiedRules
			}
			if !got {
				t.Errorf("%s not set", flag)
			}
		})
	}
	t.Run("Both are false by default when not specified", func(t *testing.T) {
		c := cliCaptureConfig(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "config"))
		if c.input.NoSuppressions || c.input.IncludeUnmodifiedRules {
			t.Errorf("NoSuppressions %v, IncludeUnmodifiedRules %v", c.input.NoSuppressions, c.input.IncludeUnmodifiedRules)
		}
	})
	t.Run("A boolean flag takes no value", func(t *testing.T) {
		c := cliCaptureConfig(t)
		r := cliRun(t, "code-analyzer", "config", "--no-suppressions=true")
		cliMustFail(t, r, c.called, "Unexpected argument: true")
	})
}

func TestConfigDependencies(t *testing.T) {
	c := cliCaptureConfig(t)
	cliMustSucceed(t, cliRun(t, "code-analyzer", "config"))
	if _, ok := c.deps.Viewer.(configStyledYAMLViewer); !ok {
		t.Errorf("Viewer is %T", c.deps.Viewer)
	}
	if len(c.deps.ProgressListeners) != 1 {
		t.Errorf("%d progress listeners, want 1", len(c.deps.ProgressListeners))
	}
}

func TestManifest(t *testing.T) {
	m := Manifest()
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}
	if m.Name != "code-analyzer" || m.Version != "5.17.0" || m.Protocol != sfplugin.ProtocolVersion {
		t.Errorf("Name %q Version %q Protocol %d", m.Name, m.Version, m.Protocol)
	}
	wantTopics := []sfplugin.Topic{{ID: "code-analyzer", Summary: "Analyze your code to ensure it adheres to best practices."}}
	if !reflect.DeepEqual(m.Topics, wantTopics) {
		t.Errorf("Topics = %+v", m.Topics)
	}
	want := []sfplugin.Command{
		{ID: "code-analyzer ast-dump", Summary: "Dump the Abstract Syntax Tree (AST) for a given source file.", Org: sfplugin.OrgNone},
		{ID: "code-analyzer config", Summary: "Output the current state of configuration for Code Analyzer.", Org: sfplugin.OrgNone},
		{ID: "code-analyzer rules", Summary: "List the rules that are available to analyze your code.", Org: sfplugin.OrgNone},
		{ID: "code-analyzer run", Summary: "Analyze your code with a selection of rules to ensure good coding practices.", Org: sfplugin.OrgOptional},
	}
	if !reflect.DeepEqual(m.Commands, want) {
		t.Errorf("Commands = %+v\nwant %+v", m.Commands, want)
	}
	var out, errOut bytes.Buffer
	if code := sfplugin.Run(m, []string{sfplugin.DescribeArg}, &out, &errOut, nil); code != 0 {
		t.Fatalf("describe exit code %d: %s", code, errOut.String())
	}
	parsed, err := sfplugin.ParseManifest(out.Bytes())
	if err != nil || !reflect.DeepEqual(parsed, m) {
		t.Errorf("written manifest parses to %+v, %v", parsed, err)
	}
}

func TestUnknownCommand(t *testing.T) {
	cases := []struct {
		args  []string
		words string
		topic string
	}{
		{cliStrings("code-analyzer", "rules", "extra"), "code-analyzer rules extra", "code-analyzer"},
		{cliStrings("code-analyzer", "bogus", "-r", "x"), "code-analyzer bogus", "code-analyzer"},
		{cliStrings("code-analyzer:bogus", "-r", "x"), "code-analyzer bogus", "code-analyzer"},
		{cliStrings("code-analyzer:rules:extra"), "code-analyzer rules extra", "code-analyzer"},
		{cliStrings("code-analyzer", "run", "a", "b", "--view", "table"), "code-analyzer run a b", "code-analyzer"},
		{cliStrings("other"), "other", "other"},
	}
	for _, tc := range cases {
		r := cliRun(t, tc.args...)
		want := " ›   Warning: \x1b[33m" + tc.words + "\x1b[39m is not a sf command.\n" +
			" ›   Error: Run \x1b[36m\x1b[1msf help " + tc.topic + "\x1b[22m\x1b[39m for a list of available commands.\n"
		if r.code != 127 || r.stderr != want || r.stdout != "" {
			t.Errorf("%v: exit code %d, stdout %q, stderr %q\nwant %q", tc.args, r.code, r.stdout, r.stderr, want)
		}
	}
	t.Run("names the bin name force passes", func(t *testing.T) {
		cliUseEnvironment(t, environment{vars: map[string]string{}})
		t.Setenv(sfplugin.EnvBinName, "force --sf")
		var out, errOut bytes.Buffer
		code := Run(cliStrings("code-analyzer", "nope"), &out, &errOut)
		want := " ›   Warning: code-analyzer nope is not a sf command.\n ›   Error: Run force --sf help code-analyzer for a list of available commands.\n"
		if code != 127 || errOut.String() != want {
			t.Errorf("exit code %d, stderr %q, want %q", code, errOut.String(), want)
		}
	})
}

func TestColonSeparatedCommandID(t *testing.T) {
	c := cliCaptureRules(t)
	cliMustSucceed(t, cliRun(t, "code-analyzer:rules", "-r", "regex"))
	cliCheckList(t, "RuleSelector", c.input.RuleSelector, cliStrings("regex"))

	// sf parses the words after a colon-form id as arguments, so they are
	// unexpected arguments rather than part of an unknown command.
	r := cliRun(t, "code-analyzer:run", "a", "b", "--view", "table")
	want := "\x1b[1m\x1b[31mError (2):\x1b[39m\x1b[22m Unexpected arguments: a, b\nSee more help with --help\n\n\n"
	if r.code != 2 || r.stderr != want {
		t.Errorf("exit code %d, stderr %q, want %q", r.code, r.stderr, want)
	}
	r = cliRun(t, "code-analyzer:rules", "extra", "-v", "bad")
	want = "\x1b[1m\x1b[31mError (1):\x1b[39m\x1b[22m Expected --view=bad to be one of: detail, table\nSee more help with --help\n\n\n"
	if r.code != 1 || r.stderr != want {
		t.Errorf("exit code %d, stderr %q, want %q", r.code, r.stderr, want)
	}
}

func TestJSONFlagIsNotAvailable(t *testing.T) {
	// The commands set enableJsonFlag = false.
	for _, command := range []string{"run", "rules", "config"} {
		r := cliRun(t, "code-analyzer", command, "--json")
		want := "\x1b[1m\x1b[31mError (2):\x1b[39m\x1b[22m Nonexistent flag: --json\nSee more help with --help\n\n\n"
		if r.code != 2 || r.stderr != want {
			t.Errorf("%s --json: exit code %d, stderr %q", command, r.code, r.stderr)
		}
	}
}

func TestNonexistentFlags(t *testing.T) {
	r := cliRun(t, "code-analyzer", "rules", "--bogus", "-z")
	if r.code != 2 || !strings.Contains(r.stderr, "Nonexistent flags: --bogus, -z\n") {
		t.Errorf("exit code %d, stderr %q", r.code, r.stderr)
	}
	// Option values are checked before nonexistent flags are reported.
	r = cliRun(t, "code-analyzer", "rules", "--bogus", "-v", "x")
	if r.code != 1 || !strings.Contains(r.stderr, "Expected --view=x to be one of: detail, table") {
		t.Errorf("exit code %d, stderr %q", r.code, r.stderr)
	}
}

func TestFlagValueForms(t *testing.T) {
	cases := []struct {
		args []string
		want []string
	}{
		{cliStrings("--rule-selector=a"), cliStrings("a")},
		{cliStrings("-ra"), cliStrings("a")},
		{cliStrings("-r=a"), cliStrings("a")},
		// The values of a multiple flag continue until the next flag.
		{cliStrings("-r", "a", "b", "-r", "c"), cliStrings("a", "b", "c")},
		// After "--" the arguments are not flags or values.
		{cliStrings("-r", "a", "--", "b"), nil},
	}
	for _, tc := range cases {
		c := cliCaptureRules(t)
		r := cliRun(t, append([]string{"code-analyzer", "rules"}, tc.args...)...)
		if tc.want == nil {
			if r.code != 2 || !strings.Contains(r.stderr, "Unexpected argument: b") {
				t.Errorf("%v: exit code %d, stderr %q", tc.args, r.code, r.stderr)
			}
			continue
		}
		cliMustSucceed(t, r)
		cliCheckList(t, strings.Join(tc.args, " "), c.input.RuleSelector, tc.want)
	}
}

func TestFlagExpectsValue(t *testing.T) {
	cases := []struct {
		args    []string
		message string
	}{
		{cliStrings("-r"), "Flag --rule-selector expects a value"},
		{cliStrings("-r", "-v", "table"), "Flag --rule-selector expects a value"},
		{cliStrings("-v"), "Flag --view expects one of these values: detail, table"},
	}
	for _, tc := range cases {
		r := cliRun(t, append([]string{"code-analyzer", "rules"}, tc.args...)...)
		want := "\x1b[1m\x1b[31mError (1):\x1b[39m\x1b[22m " + tc.message + "\n\n\n"
		if r.code != 1 || r.stderr != want {
			t.Errorf("%v: exit code %d, stderr %q, want %q", tc.args, r.code, r.stderr, want)
		}
	}
}

func TestUnexpectedArgumentSuggestions(t *testing.T) {
	r := cliRun(t, "code-analyzer", "run", "-v", "table", "x", "y")
	want := "\x1b[1m\x1b[31mError (2):\x1b[39m\x1b[22m Unexpected arguments: x, y\nSee more help with --help\n\n\n" +
		"\x1b[2mTry this:\x1b[22m\n\n\x1b[2m--view \"table x y\"\x1b[22m\n\n"
	if r.code != 2 || r.stderr != want {
		t.Errorf("exit code %d, stderr %q\nwant %q", r.code, r.stderr, want)
	}
}

// cliWriteFiles creates files in dir from name, contents pairs.
func cliWriteFiles(t *testing.T, dir string, files ...string) {
	t.Helper()
	for i := 0; i+1 < len(files); i += 2 {
		if err := os.WriteFile(filepath.Join(dir, files[i]), []byte(files[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestFlagsDir(t *testing.T) {
	t.Run("adds a flag for each file and a value for each line", func(t *testing.T) {
		dir := t.TempDir()
		cliWriteFiles(t, dir,
			"rule-selector", "regex\n# a comment\n  // another comment\npmd:Security\n",
			"view", "detail\n",
			"w", "src\n",
			"target", "a.cls\r\nb.cls\r\n",
		)
		c := cliCaptureRules(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "rules", "--flags-dir", dir))
		cliCheckList(t, "RuleSelector", c.input.RuleSelector, cliStrings("regex", "pmd:Security"))
		cliCheckList(t, "Workspace", c.input.Workspace, cliStrings("src"))
		cliCheckList(t, "Target", c.input.Target, cliStrings("a.cls", "b.cls"))
		if _, ok := c.deps.Viewer.(ruleDetailDisplayer); !ok {
			t.Errorf("Viewer is %T", c.deps.Viewer)
		}
	})
	t.Run("adds file values after the command line values of a multiple flag", func(t *testing.T) {
		dir := t.TempDir()
		cliWriteFiles(t, dir, "rule-selector", "fromfile")
		c := cliCaptureRules(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "rules", "-r", "fromargs", "--flags-dir", dir))
		cliCheckList(t, "RuleSelector", c.input.RuleSelector, cliStrings("fromargs", "fromfile"))
	})
	t.Run("ignores a file for a single-valued flag given on the command line", func(t *testing.T) {
		dir := t.TempDir()
		cliWriteFiles(t, dir, "view", "detail", "include-fixes", "")
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "-v", "table", "--include-fixes", "--flags-dir", dir))
		if _, ok := c.deps.ResultsViewer.(resultsTableDisplayer); !ok {
			t.Errorf("ResultsViewer is %T", c.deps.ResultsViewer)
		}
	})
	t.Run("an empty file gives a flag without a value", func(t *testing.T) {
		dir := t.TempDir()
		cliWriteFiles(t, dir, "include-fixes", "", "no-suppressions", "\n")
		c := cliCaptureRun(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "run", "--flags-dir", dir))
		if !c.input.IncludeFixes || !*c.input.NoSuppressions {
			t.Errorf("IncludeFixes %v NoSuppressions %v", c.input.IncludeFixes, *c.input.NoSuppressions)
		}
	})
	t.Run("a JSON file gives one value of compact JSON", func(t *testing.T) {
		dir := t.TempDir()
		cliWriteFiles(t, dir, "rule-selector.json", "{\n  \"a\": [1, 2]\n}\n")
		c := cliCaptureRules(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "rules", "--flags-dir", dir))
		cliCheckList(t, "RuleSelector", c.input.RuleSelector, cliStrings(`{"a":[1,2]}`))
	})
	t.Run("a file with an extension is not ignored when its flag is given", func(t *testing.T) {
		// sf compares the flags given with the file names, extension
		// included, so view.txt adds a second --view.
		dir := t.TempDir()
		cliWriteFiles(t, dir, "view.txt", "detail")
		c := cliCaptureRules(t)
		cliMustFail(t, cliRun(t, "code-analyzer", "rules", "-v", "table", "--flags-dir", dir), c.called, "Flag --view can only be specified once")
	})
	t.Run("a missing folder adds nothing", func(t *testing.T) {
		c := cliCaptureRules(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "rules", "--flags-dir", filepath.Join(t.TempDir(), "none")))
		cliCheckList(t, "RuleSelector", c.input.RuleSelector, cliStrings("Recommended"))
	})
	t.Run("a folder name starting with a dash is not read", func(t *testing.T) {
		got := expandFlagsDir(runCommand.flags(), cliStrings("--flags-dir", "-r"))
		cliCheckList(t, "args", got, cliStrings("--flags-dir", "-r"))
	})
	t.Run("--flags-dir=folder is not expanded", func(t *testing.T) {
		dir := t.TempDir()
		cliWriteFiles(t, dir, "view", "detail")
		got := expandFlagsDir(rulesCommand.flags(), cliStrings("--flags-dir="+dir))
		cliCheckList(t, "args", got, cliStrings("--flags-dir="+dir))
	})
	t.Run("files are read in name order", func(t *testing.T) {
		dir := t.TempDir()
		cliWriteFiles(t, dir, "workspace", "w1", "target", "t1", "rule-selector", "r1")
		got := expandFlagsDir(rulesCommand.flags(), cliStrings("--flags-dir", dir))
		cliCheckList(t, "args", got, cliStrings("--flags-dir", dir, "--rule-selector", "r1", "--target", "t1", "--workspace", "w1"))
	})
}

func TestCommaWarning(t *testing.T) {
	warning := "\x1b[1m\x1b[33mWarning:\x1b[39m\x1b[22m The input format for array arguments has changed. Use this format: --array-flag value1 --array-flag value2 --array-flag value3\n"
	t.Run("is printed last on stderr", func(t *testing.T) {
		saved := rulesAction
		rulesAction = func(_ context.Context, deps RulesDependencies, _ RulesInput) error {
			deps.LogListeners[0].(*logEventDisplayer).display.DisplayWarning("from the action")
			return nil
		}
		t.Cleanup(func() { rulesAction = saved })
		r := cliRun(t, "code-analyzer", "rules", "-r", "regex:(2,3)")
		want := "\x1b[1m\x1b[33mWarning:\x1b[39m\x1b[22m from the action\n" + warning
		if r.code != 0 || r.stderr != want {
			t.Errorf("exit code %d, stderr %q\nwant %q", r.code, r.stderr, want)
		}
	})
	t.Run("follows the error of a failed command", func(t *testing.T) {
		r := cliRun(t, "code-analyzer", "rules", "-w", "a,b", "-v", "x")
		want := "\x1b[1m\x1b[31mError (1):\x1b[39m\x1b[22m Expected --view=x to be one of: detail, table\nSee more help with --help\n\n\n" + warning
		if r.code != 1 || r.stderr != want {
			t.Errorf("exit code %d, stderr %q\nwant %q", r.code, r.stderr, want)
		}
	})
	t.Run("is printed by every command, which all have comma-delimited flags", func(t *testing.T) {
		cliCaptureRun(t)
		cliCaptureConfig(t)
		for _, command := range []string{"run", "config"} {
			r := cliRun(t, "code-analyzer", command, "-r", "a,b")
			if r.stderr != warning {
				t.Errorf("%s: stderr %q", command, r.stderr)
			}
		}
	})
	t.Run("is not printed for an escaped comma", func(t *testing.T) {
		c := cliCaptureRules(t)
		r := cliRun(t, "code-analyzer", "rules", "-w", `a\,b`)
		cliMustSucceed(t, r)
		if r.stderr != "" {
			t.Errorf("stderr %q", r.stderr)
		}
		cliCheckList(t, "Workspace", c.input.Workspace, cliStrings("a,b"))
	})
	t.Run("is printed for a comma at the start of an argument", func(t *testing.T) {
		cliCaptureRules(t)
		if r := cliRun(t, "code-analyzer", "rules", "-r", ",x"); r.stderr != warning {
			t.Errorf("stderr %q", r.stderr)
		}
	})
}

func TestDelimitedValues(t *testing.T) {
	cases := []struct {
		value string
		want  []string
	}{
		{"a, b ,c", cliStrings("a", "b", "c")},
		{`"a,b",c`, cliStrings(`"a`, `b"`, "c")},
		{`"quoted"`, cliStrings("quoted")},
		{`'single'`, cliStrings("single")},
		{`a\,b,c`, cliStrings("a,b", "c")},
		{"a,,b", cliStrings("a", "", "b")},
	}
	for _, tc := range cases {
		cliCheckList(t, tc.value, splitDelimited(tc.value, ","), tc.want)
	}
}

// cliOrg is the org the tests pass as the one force resolved.
var cliOrg = sfplugin.Org{InstanceURL: "https://example.my.salesforce.com", AccessToken: "token", APIVersion: "62.0", Username: "user@example.com", OrgID: "00D000000000001"}

// cliUseOrg makes orgFromEnv report org, or no org when ok is false.
func cliUseOrg(t *testing.T, org sfplugin.Org, ok bool) {
	t.Helper()
	saved := orgFromEnv
	orgFromEnv = func() (sfplugin.Org, bool) { return org, ok }
	t.Cleanup(func() { orgFromEnv = saved })
}

func TestOrgProvider(t *testing.T) {
	wantOrg := apexguru.Org{InstanceURL: cliOrg.InstanceURL, AccessToken: cliOrg.AccessToken, APIVersion: cliOrg.APIVersion, Username: cliOrg.Username, OrgID: cliOrg.OrgID}
	cases := []struct {
		name      string
		hasOrg    bool
		flag      string
		targetOrg string
		// wantErr is "" for success, "noorg" for errNoOrg and "orgerror"
		// for an *apexguru.OrgError.
		wantErr string
	}{
		{"the default org when target_org is empty", true, "", "", ""},
		{"no org when force resolved none", false, "", "", "noorg"},
		{"the org of --target-org when target_org names it", true, "my-alias", "my-alias", ""},
		{"the org whose username target_org names", true, "", "user@example.com", ""},
		{"the org whose username target_org names with a different --target-org", true, "my-alias", "user@example.com", ""},
		{"an error for an org force did not resolve", true, "", "other-alias", "orgerror"},
		{"an error for an org different from --target-org", true, "my-alias", "other-alias", "orgerror"},
		{"an error for --target-org when force resolved no org", false, "my-alias", "my-alias", "orgerror"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cliUseOrg(t, cliOrg, tc.hasOrg)
			org, err := newOrgProvider(tc.flag)(context.Background(), tc.targetOrg)
			switch tc.wantErr {
			case "":
				if err != nil || org != wantOrg {
					t.Errorf("got %+v, %v; want %+v", org, err, wantOrg)
				}
			case "noorg":
				if err != errNoOrg {
					t.Errorf("error %v, want errNoOrg", err)
				}
				var orgErr *apexguru.OrgError
				if errors.As(err, &orgErr) {
					t.Error("errNoOrg is an *apexguru.OrgError; the engine would not show upstream's message")
				}
			case "orgerror":
				var orgErr *apexguru.OrgError
				if !errors.As(err, &orgErr) {
					t.Fatalf("error %v (%T), want *apexguru.OrgError", err, err)
				}
				want := "The apexguru engine's target_org value '" + tc.targetOrg + "' names an org that this plugin cannot connect to: " +
					"the plugin uses only the org that sf resolves before running it. Pass --target-org " + tc.targetOrg + " to code-analyzer run."
				if orgErr.Message != want {
					t.Errorf("message %q\nwant %q", orgErr.Message, want)
				}
				if org != (apexguru.Org{}) {
					t.Errorf("org %+v returned with the error", org)
				}
			}
		})
	}
	t.Run("rules and config use only the default org", func(t *testing.T) {
		cliUseOrg(t, cliOrg, true)
		rules := cliCaptureRules(t)
		config := cliCaptureConfig(t)
		cliMustSucceed(t, cliRun(t, "code-analyzer", "rules"))
		cliMustSucceed(t, cliRun(t, "code-analyzer", "config"))
		for name, factory := range map[string]EnginePluginsFactory{"rules": rules.deps.PluginsFactory, "config": config.deps.PluginsFactory} {
			orgs := factory.(enginePluginsFactory).orgs
			if org, err := orgs(context.Background(), ""); err != nil || org != wantOrg {
				t.Errorf("%s: default org %+v, %v", name, org, err)
			}
			var orgErr *apexguru.OrgError
			if _, err := orgs(context.Background(), "my-alias"); !errors.As(err, &orgErr) {
				t.Errorf("%s: alias error %v", name, err)
			}
		}
	})
}
