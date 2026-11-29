package cmd

// End-to-end tests: they build the plugin executable from the module root,
// whose main.go wires the real engines, and run it as force would.  They
// take a few seconds and are skipped with -short.

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/force/sfplugin"
)

type cliE2E struct {
	bin    string
	dir    string
	tmpDir string
}

// cliBuildPlugin builds the plugin and creates a folder holding ws/A.cls,
// a class whose first line ends with two spaces.
func cliBuildPlugin(t *testing.T) cliE2E {
	t.Helper()
	if testing.Short() {
		t.Skip("builds and runs the plugin")
	}
	root := t.TempDir()
	e := cliE2E{bin: filepath.Join(root, "code-analyzer"), dir: filepath.Join(root, "project"), tmpDir: filepath.Join(root, "tmp")}
	build := exec.Command("go", "build", "-o", e.bin, ".")
	build.Dir = ".."
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, output)
	}
	for _, dir := range []string{filepath.Join(e.dir, "ws"), e.tmpDir} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	cliWriteFiles(t, filepath.Join(e.dir, "ws"), "A.cls", cliClassA)
	return e
}

// run runs the plugin in the project folder with colors off and TMPDIR,
// where the log files go, in the test's folder.
func (e cliE2E) run(t *testing.T, args ...string) cliResult {
	t.Helper()
	c := exec.Command(e.bin, args...)
	c.Dir = e.dir
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		switch {
		case name == "FORCE_COLOR", name == "COLORTERM", name == "CI", name == "TMPDIR", name == "OCLIF_COLUMNS", strings.HasPrefix(name, "SF_"):
			continue
		}
		c.Env = append(c.Env, entry)
	}
	c.Env = append(c.Env, "NO_COLOR=1", "TMPDIR="+e.tmpDir)
	var out, errOut bytes.Buffer
	c.Stdout, c.Stderr = &out, &errOut
	err := c.Run()
	code := 0
	if exitErr, ok := err.(*exec.ExitError); ok {
		code = exitErr.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return cliResult{stdout: out.String(), stderr: errOut.String(), code: code}
}

func cliMustContain(t *testing.T, name, text string, wants ...string) {
	t.Helper()
	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("%s does not contain %q:\n%s", name, want, text)
		}
	}
}

func TestE2E(t *testing.T) {
	e := cliBuildPlugin(t)

	t.Run("manifest", func(t *testing.T) {
		r := e.run(t, sfplugin.DescribeArg)
		if r.code != 0 {
			t.Fatalf("exit code %d: %s", r.code, r.stderr)
		}
		manifest, err := sfplugin.ParseManifest([]byte(r.stdout))
		if err != nil {
			t.Fatal(err)
		}
		if manifest.Name != "code-analyzer" || len(manifest.Commands) != 4 {
			t.Errorf("manifest %+v", manifest)
		}
	})

	logLine := "    " + e.tmpDir + string(filepath.Separator) + "sfca-"

	t.Run("run with an output file", func(t *testing.T) {
		results := filepath.Join(e.dir, "results.json")
		r := e.run(t, "code-analyzer", "run", "-r", "regex", "-w", "ws", "-f", results)
		if r.code != 0 {
			t.Fatalf("exit code %d: %s", r.code, r.stderr)
		}
		cliMustContain(t, "stdout", r.stdout,
			"\nStreaming logs in real time to:\n"+logLine,
			"\n=== Summary\n\nFound 1 violation(s) across 1 file(s):\n    1 Info severity violation(s) found.\n\nResults written to:\n    "+results+"\n\nAdditional log information written to:\n"+logLine)
		if strings.Contains(r.stdout, "Violation file paths") {
			t.Error("the results are shown although an output file is given")
		}
		cliMustContain(t, "stderr", r.stderr, "Selecting rules... done.\n", "Executing rules... done. Executed rules from regex.\n")
		data, err := os.ReadFile(results)
		if err != nil {
			t.Fatal(err)
		}
		var parsed struct {
			RunDir          string `json:"runDir"`
			ViolationCounts struct {
				Total int `json:"total"`
				Sev5  int `json:"sev5"`
			} `json:"violationCounts"`
			Violations []struct {
				Rule      string `json:"rule"`
				Engine    string `json:"engine"`
				Severity  int    `json:"severity"`
				Message   string `json:"message"`
				Locations []struct {
					File        string `json:"file"`
					StartLine   int    `json:"startLine"`
					StartColumn int    `json:"startColumn"`
					EndColumn   int    `json:"endColumn"`
				} `json:"locations"`
			} `json:"violations"`
		}
		if err := json.Unmarshal(data, &parsed); err != nil {
			t.Fatalf("results.json: %v\n%s", err, data)
		}
		if parsed.RunDir != e.dir+string(filepath.Separator) || parsed.ViolationCounts.Total != 1 || parsed.ViolationCounts.Sev5 != 1 || len(parsed.Violations) != 1 {
			t.Fatalf("results.json:\n%s", data)
		}
		v := parsed.Violations[0]
		if v.Rule != "NoTrailingWhitespace" || v.Engine != "regex" || v.Severity != 5 || v.Message != "Found trailing whitespace at the end of a line of code." ||
			len(v.Locations) != 1 || v.Locations[0].File != filepath.Join("ws", "A.cls") || v.Locations[0].StartLine != 1 || v.Locations[0].StartColumn != 17 || v.Locations[0].EndColumn != 19 {
			t.Errorf("violation %+v", v)
		}
	})

	t.Run("run with the detail view", func(t *testing.T) {
		r := e.run(t, "code-analyzer", "run", "-r", "regex", "-w", "ws", "-v", "detail")
		if r.code != 0 {
			t.Fatalf("exit code %d: %s", r.code, r.stderr)
		}
		cliMustContain(t, "stdout", r.stdout,
			"\nViolation file paths relative to '"+e.dir+string(filepath.Separator)+"'.\n\n=== 1. NoTrailingWhitespace\n"+
				"    severity: 5 (Info)\n    engine:   regex\n    message:  Found trailing whitespace at the end of a line of code.\n"+
				"    location: "+filepath.Join("ws", "A.cls")+" (1:17-1:19)\n",
			"\n=== Summary\n\nFound 1 violation(s) across 1 file(s):\n")
	})

	t.Run("run with the table view and a severity threshold", func(t *testing.T) {
		r := e.run(t, "code-analyzer", "run", "-r", "regex", "-w", "ws", "-s", "5")
		if r.code != 5 {
			t.Fatalf("exit code %d, want 5: %s", r.code, r.stderr)
		}
		// The table shows paths relative to the longest common parent
		// folder of the violations, unlike the detail view, which uses the
		// run folder.
		cliMustContain(t, "stdout", r.stdout,
			"Violation file paths relative to '"+filepath.Join(e.dir, "ws")+"'.\n",
			"  1   5 (Info)   regex:NoTrailingWhitespace   A.cls:1:17   Found trailing whitespace at the end of a line of code.\n")
		if !strings.HasSuffix(r.stderr, "Error (ThresholdExceeded): 1 violations met or exceeded the severity threshold of \"Info\".\n\n\n") {
			t.Errorf("stderr %q", r.stderr)
		}
	})

	t.Run("rules", func(t *testing.T) {
		r := e.run(t, "code-analyzer", "rules", "-r", "regex")
		if r.code != 0 {
			t.Fatalf("exit code %d: %s", r.code, r.stderr)
		}
		cliMustContain(t, "stdout", r.stdout,
			"  #   Name ",
			" NoTrailingWhitespace ",
			"\n=== Summary\n\nFound ",
			" regex rule(s) found.\n\nAdditional log information written to:\n"+logLine)
		if strings.Contains(r.stdout, "Found 0 rule") {
			t.Errorf("no rules: %s", r.stdout)
		}
	})

	t.Run("config", func(t *testing.T) {
		r := e.run(t, "code-analyzer", "config", "-r", "regex")
		if r.code != 0 {
			t.Fatalf("exit code %d: %s", r.code, r.stderr)
		}
		cliMustContain(t, "stdout", r.stdout,
			"# CODE ANALYZER CONFIGURATION\n",
			"config_root: null # Last calculated by the config command as: \""+e.dir+"\"\n",
			"log_folder: null # Last calculated by the config command as: \""+e.tmpDir+"\"\n",
			"  # REGEX ENGINE RULE OVERRIDES\n",
			"  # REGEX ENGINE CONFIGURATION\n",
			"# END OF CODE ANALYZER CONFIGURATION\n",
			"\n=== Summary\n\nAdditional log information written to:\n"+logLine)
	})

	t.Run("ast-dump", func(t *testing.T) {
		r := e.run(t, "code-analyzer", "ast-dump", "--file", filepath.Join("ws", "A.cls"))
		if r.code != 0 || r.stderr != "" {
			t.Fatalf("exit code %d: %s", r.code, r.stderr)
		}
		want := "<?xml version='1.0' encoding='UTF-8' ?>\n<ApexFile DefiningType='A' Image='' RealLoc='true'>\n"
		if !strings.HasPrefix(r.stdout, want) || !strings.HasSuffix(r.stdout, "</ApexFile>\n\n") {
			t.Errorf("stdout %q", r.stdout)
		}
		r = e.run(t, "code-analyzer", "ast-dump", "--file", filepath.Join("ws", "A.cls"), "--format", "json", "--json")
		if r.code != 0 || r.stdout != "" || r.stderr != "" {
			t.Errorf("--json: exit code %d, stdout %q, stderr %q", r.code, r.stdout, r.stderr)
		}
		r = e.run(t, "code-analyzer", "ast-dump", "--file", filepath.Join("ws", "A.cls"), "-l", "javascript")
		if r.code != 1 || r.stderr != "Error (1): Failed to parse AST: Parse exception: SyntaxError at line 1, column 8: Expected \";\" but found \"class\"\n\n\n" {
			t.Errorf("javascript: exit code %d, stderr %q", r.code, r.stderr)
		}
		r = e.run(t, "code-analyzer", "ast-dump", "--file", filepath.Join("ws", "A.cls"), "-l", "xml")
		if r.code != 1 || r.stderr != "Error (1): Failed to parse AST: Parse exception: org.xml.sax.SAXParseException; lineNumber: 1; columnNumber: 1; Content is not allowed in prolog.\n\n\n" {
			t.Errorf("xml: exit code %d, stderr %q", r.code, r.stderr)
		}
	})

	t.Run("an error exits with its code", func(t *testing.T) {
		r := e.run(t, "code-analyzer", "rules", "--bogus")
		if r.code != 2 || r.stderr != "Error (2): Nonexistent flag: --bogus\nSee more help with --help\n\n\n" {
			t.Errorf("exit code %d, stderr %q", r.code, r.stderr)
		}
	})
}
