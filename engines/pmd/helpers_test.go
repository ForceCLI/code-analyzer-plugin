package pmd

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// packageFolder is the folder of the package, where go test starts.
var packageFolder, _ = os.Getwd()

func testDataPath(parts ...string) string {
	return filepath.Join(append([]string{packageFolder, "testdata"}, parts...)...)
}

func describeOptions(t *testing.T, workspace *engineapi.Workspace) engineapi.DescribeOptions {
	return engineapi.DescribeOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace}
}

func runOptions(t *testing.T, workspace *engineapi.Workspace) engineapi.RunOptions {
	return engineapi.RunOptions{LogFolder: t.TempDir(), WorkingFolder: t.TempDir(), Workspace: workspace}
}

func newWorkspace(files ...string) *engineapi.Workspace {
	return engineapi.NewWorkspace("id", files, nil, nil)
}

func newWorkspaceWithTargets(files, targets []string) *engineapi.Workspace {
	return engineapi.NewWorkspace("id", files, targets, nil)
}

func describe(t *testing.T, engine engineapi.Engine, workspace *engineapi.Workspace) []engineapi.RuleDescription {
	t.Helper()
	descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, workspace))
	if err != nil {
		t.Fatal(err)
	}
	return descriptions
}

func run(t *testing.T, engine engineapi.Engine, ruleNames []string, workspace *engineapi.Workspace) []engineapi.Violation {
	t.Helper()
	results, err := engine.RunRules(context.Background(), ruleNames, runOptions(t, workspace))
	if err != nil {
		t.Fatal(err)
	}
	return results.Violations
}

type goldRule struct {
	Name          string   `json:"name"`
	SeverityLevel int      `json:"severityLevel"`
	Tags          []string `json:"tags"`
	Description   string   `json:"description"`
	ResourceURLs  []string `json:"resourceUrls"`
}

// expectedRulesFromGoldFile is getExpectedRulesFromGoldFile.
func expectedRulesFromGoldFile(t *testing.T, file string) []engineapi.RuleDescription {
	t.Helper()
	data, err := os.ReadFile(testDataPath("pmdGoldfiles", file))
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.ReplaceAll(string(data), "{{PMD_VERSION}}", PMDVersion))
	var gold []goldRule
	if err := json.Unmarshal(data, &gold); err != nil {
		t.Fatal(err)
	}
	descriptions := make([]engineapi.RuleDescription, len(gold))
	for i, g := range gold {
		descriptions[i] = engineapi.RuleDescription{Name: g.Name, SeverityLevel: engineapi.SeverityLevel(g.SeverityLevel),
			Tags: g.Tags, Description: g.Description, ResourceURLs: g.ResourceURLs}
	}
	return descriptions
}

// sortRulesByName sorts by name with localeCompare.
func sortRulesByName(lists ...[]engineapi.RuleDescription) []engineapi.RuleDescription {
	result := slices.Concat(lists...)
	collator := collate.New(language.English)
	slices.SortStableFunc(result, func(a, b engineapi.RuleDescription) int {
		return collator.CompareString(a.Name, b.Name)
	})
	return result
}

func expectDescriptions(t *testing.T, got, want []engineapi.RuleDescription) {
	t.Helper()
	if len(got) != len(want) {
		t.Errorf("got %d descriptions, want %d", len(got), len(want))
	}
	for i := range min(len(got), len(want)) {
		if !sameDescription(got[i], want[i]) {
			t.Errorf("description %d:\n got  %+v\n want %+v", i, got[i], want[i])
		}
	}
}

func sameDescription(a, b engineapi.RuleDescription) bool {
	return a.Name == b.Name && a.SeverityLevel == b.SeverityLevel && slices.Equal(a.Tags, b.Tags) &&
		a.Description == b.Description && slices.Equal(nonNil(a.ResourceURLs), nonNil(b.ResourceURLs))
}

func nonNil(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func ruleNamed(t *testing.T, descriptions []engineapi.RuleDescription, name string) engineapi.RuleDescription {
	t.Helper()
	var found []engineapi.RuleDescription
	for _, d := range descriptions {
		if d.Name == name {
			found = append(found, d)
		}
	}
	if len(found) != 1 {
		t.Fatalf("expected to find 1 rule with name '%s' but found %d", name, len(found))
	}
	return found[0]
}

// eventCollector records the events of an engine.
type eventCollector struct {
	mu     sync.Mutex
	events []engineapi.Event
}

func collectEvents(engine engineapi.Engine) *eventCollector {
	c := &eventCollector{}
	engine.OnEvent(func(event engineapi.Event) {
		c.mu.Lock()
		defer c.mu.Unlock()
		c.events = append(c.events, event)
	})
	return c
}

func (c *eventCollector) logEvents(level engineapi.LogLevel) []engineapi.LogEvent {
	c.mu.Lock()
	defer c.mu.Unlock()
	var result []engineapi.LogEvent
	for _, event := range c.events {
		if log, ok := event.(engineapi.LogEvent); ok && log.LogLevel == level {
			result = append(result, log)
		}
	}
	return result
}

func (c *eventCollector) describeProgress() []float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var result []float64
	for _, event := range c.events {
		if p, ok := event.(engineapi.DescribeRulesProgressEvent); ok {
			result = append(result, p.PercentComplete)
		}
	}
	return result
}

func (c *eventCollector) runProgress() []float64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	var result []float64
	for _, event := range c.events {
		if p, ok := event.(engineapi.RunRulesProgressEvent); ok {
			result = append(result, p.PercentComplete)
		}
	}
	return result
}

// sampleViolation is a violation of a file of
// testdata/samplePmdWorkspace/sampleViolations.
func sampleViolation(rule, message, file string, startLine, startColumn, endLine, endColumn int) engineapi.Violation {
	return engineapi.Violation{
		RuleName: rule,
		Message:  message,
		CodeLocations: []engineapi.CodeLocation{{
			File:        testDataPath("samplePmdWorkspace", "sampleViolations", file),
			StartLine:   startLine,
			StartColumn: startColumn,
			EndLine:     engineapi.Int(endLine),
			EndColumn:   engineapi.Int(endColumn),
		}},
	}
}

func sameViolation(a, b engineapi.Violation) bool {
	if a.RuleName != b.RuleName || a.Message != b.Message || a.PrimaryLocationIndex != b.PrimaryLocationIndex ||
		len(a.CodeLocations) != len(b.CodeLocations) {
		return false
	}
	for i := range a.CodeLocations {
		x, y := a.CodeLocations[i], b.CodeLocations[i]
		if x.File != y.File || x.StartLine != y.StartLine || x.StartColumn != y.StartColumn ||
			*x.EndLine != *y.EndLine || *x.EndColumn != *y.EndColumn || x.Comment != y.Comment {
			return false
		}
	}
	return true
}

func expectContainsViolation(t *testing.T, violations []engineapi.Violation, want engineapi.Violation) {
	t.Helper()
	for _, v := range violations {
		if sameViolation(v, want) {
			return
		}
	}
	t.Errorf("violations do not contain %s at %+v (%q); got %s", want.RuleName, want.CodeLocations[0], want.Message, formatViolations(violations))
}

func formatViolations(violations []engineapi.Violation) string {
	var lines []string
	for _, v := range violations {
		l := v.CodeLocations[0]
		lines = append(lines, v.RuleName+" "+filepath.Base(l.File)+":"+itoa(l.StartLine)+":"+itoa(l.StartColumn)+"-"+itoa(*l.EndLine)+":"+itoa(*l.EndColumn)+" "+v.Message)
	}
	return "\n" + strings.Join(lines, "\n")
}

func itoa(n int) string {
	return strconv.Itoa(n)
}

// describeBuiltIn describes the rules of rulesets of the engine's jars for
// PMD language ids, without a class path.
func describeBuiltIn(rulesetFileNames []string, languages []string) ([]*ruleInfo, error) {
	return describeRulesFor(newRulesetLoader(newResources(nil), nil), rulesetFileNames, languages, nil)
}

// compileRuleForTest is compileRule with the warning of a rule that is not
// run as the error.
func compileRuleForTest(info *ruleInfo) (*rule, error) {
	r, notRun, err := compileRule(info)
	if err == nil && notRun != "" {
		err = errors.New(notRun)
	}
	return r, err
}
