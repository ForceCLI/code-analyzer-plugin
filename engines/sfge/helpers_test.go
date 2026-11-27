package sfge

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

var upstreamDataFolder = mustAbs(filepath.Join("testdata", "upstream"))

func mustAbs(path string) string {
	abs, err := filepath.Abs(path)
	if err != nil {
		panic(err)
	}
	return abs
}

type goldLocation struct {
	File        string `json:"file"`
	StartLine   int    `json:"startLine"`
	StartColumn int    `json:"startColumn"`
}

type goldViolation struct {
	RuleName             string         `json:"ruleName"`
	Message              string         `json:"message"`
	CodeLocations        []goldLocation `json:"codeLocations"`
	PrimaryLocationIndex int            `json:"primaryLocationIndex"`
}

type goldResults struct {
	Violations []goldViolation `json:"violations"`
}

func toGold(results engineapi.EngineRunResults) goldResults {
	gold := goldResults{Violations: []goldViolation{}}
	for _, v := range results.Violations {
		gv := goldViolation{RuleName: v.RuleName, Message: v.Message, PrimaryLocationIndex: v.PrimaryLocationIndex}
		for _, l := range v.CodeLocations {
			gv.CodeLocations = append(gv.CodeLocations, goldLocation{File: l.File, StartLine: l.StartLine, StartColumn: l.StartColumn})
		}
		gold.Violations = append(gold.Violations, gv)
	}
	return gold
}

// readGoldfile reads an upstream goldfile, replacing {{RUNDIR}} with runDir
// and a path separator and {{PATHSEP}} with the path separator.
func readGoldfile(t *testing.T, relative, runDir string) goldResults {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(upstreamDataFolder, "goldfiles", relative))
	if err != nil {
		t.Fatal(err)
	}
	sep := string(filepath.Separator)
	text := strings.ReplaceAll(string(data), "{{RUNDIR}}", jsonEscape(runDir+sep))
	text = strings.ReplaceAll(text, "{{PATHSEP}}", jsonEscape(sep))
	var gold goldResults
	if err := json.Unmarshal([]byte(text), &gold); err != nil {
		t.Fatal(err)
	}
	return gold
}

func jsonEscape(s string) string {
	b, _ := json.Marshal(s)
	return string(b[1 : len(b)-1])
}

func asJSON(v any) string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b)
}

// recordingRunner returns the output of aer deduce recorded in
// testdata/recorded/<name>.out.  With SFGE_RECORD set it runs the aer of
// requireAer instead and rewrites the recording.  Recordings hold
// {{TESTDATA}} in place of the canonical path of the testdata folder, so
// they replay on any machine.
type recordingRunner struct {
	t    *testing.T
	name string
}

var testdataFolder = canonicalPath(mustAbs("testdata"))

func (r recordingRunner) Run(ctx context.Context, command string, args []string, stdin []byte) ([]byte, []byte, error) {
	if isPredicateProbe(args) {
		return []byte(predicateListing(requiredPredicates())), nil, nil
	}
	path := filepath.Join("testdata", "recorded", r.name+".out")
	if os.Getenv("SFGE_RECORD") != "" {
		stdout, stderr, err := ExecRunner{}.Run(ctx, requireAer(r.t), args, stdin)
		if err != nil {
			return stdout, stderr, err
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			r.t.Fatal(err)
		}
		recorded := strings.ReplaceAll(string(stdout), testdataFolder, "{{TESTDATA}}")
		if err := os.WriteFile(path, []byte(recorded), 0o644); err != nil {
			r.t.Fatal(err)
		}
		return stdout, stderr, nil
	}
	recorded, err := os.ReadFile(path)
	if err != nil {
		r.t.Fatalf("no recorded output %s; run the tests with SFGE_RECORD=1 and SFGE_AER_COMMAND set: %v", path, err)
	}
	return []byte(strings.ReplaceAll(string(recorded), "{{TESTDATA}}", jsonUnescapedMangle(testdataFolder))), nil, nil
}

// jsonUnescapedMangle escapes a path as it appears inside a Mangle string.
func jsonUnescapedMangle(path string) string {
	quoted := mangleString(path)
	return quoted[1 : len(quoted)-1]
}

// requireAer returns the aer command the integration tests run: the
// SFGE_AER_COMMAND environment variable, or aer on the PATH.  The test is
// skipped when there is none or when its aer deduce does not give every fact
// the rules read.
func requireAer(t *testing.T) string {
	t.Helper()
	command := os.Getenv("SFGE_AER_COMMAND")
	if command == "" {
		path, err := exec.LookPath("aer")
		if err != nil {
			t.Skip("aer is not on PATH and SFGE_AER_COMMAND is not set")
		}
		command = path
	}
	out, err := exec.Command(command, "deduce", t.TempDir(), "--quiet", "--predicates").Output()
	if err != nil {
		t.Skipf("%s deduce --predicates failed: %v", command, err)
	}
	if missing := missingPredicates(string(out)); len(missing) > 0 {
		t.Skipf("%s deduce does not give %s; set SFGE_AER_COMMAND to an aer that does", command, strings.Join(missing, ", "))
	}
	return command
}

// isPredicateProbe reports whether args are those of the engine's check of
// the predicates aer deduce gives.
func isPredicateProbe(args []string) bool {
	return len(args) > 0 && args[0] == "deduce" && args[len(args)-1] == "--predicates"
}

// predicateListing writes predicates as aer deduce --predicates lists them.
func predicateListing(names []string) string {
	var b strings.Builder
	for _, name := range names {
		b.WriteString(name + "/2\t0\n")
	}
	return b.String()
}

func runEngine(t *testing.T, runner CommandRunner, command string, files, targets []string, ruleNames []string) (engineapi.EngineRunResults, []engineapi.Event) {
	t.Helper()
	engine := NewEngine(Config{AerCommand: command}, runner)
	var events []engineapi.Event
	engine.OnEvent(func(e engineapi.Event) { events = append(events, e) })
	workspace := engineapi.NewWorkspace("id", files, targets, nil)
	results, err := engine.RunRules(context.Background(), ruleNames, engineapi.RunOptions{Workspace: workspace})
	if err != nil {
		t.Fatal(err)
	}
	return results, events
}
