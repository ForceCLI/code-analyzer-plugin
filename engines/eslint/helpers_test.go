package eslint

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// packageFolder is the folder of the package, where go test starts, which
// tests that change the current folder still find testdata in.
var packageFolder, _ = os.Getwd()

func testDataPath(t *testing.T, parts ...string) string {
	t.Helper()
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

// defaultConfigForTesting is upstream's DEFAULT_CONFIG_FOR_TESTING: the
// default configuration with the test folder as the config root.
func defaultConfigForTesting(t *testing.T) Config {
	t.Helper()
	config := DefaultConfig()
	config.ConfigRoot = packageFolder
	return config
}

// createEngineFromPlugin creates an engine through the plugin, as
// upstream's createEngineFromPlugin does.
func createEngineFromPlugin(t *testing.T, config Config) engineapi.Engine {
	t.Helper()
	engine, err := NewPlugin().CreateEngine(context.Background(), EngineName, config.Object())
	if err != nil {
		t.Fatal(err)
	}
	return engine
}

func describe(t *testing.T, engine engineapi.Engine, workspace *engineapi.Workspace) []engineapi.RuleDescription {
	t.Helper()
	descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, workspace))
	if err != nil {
		t.Fatal(err)
	}
	return descriptions
}

type goldRule struct {
	Name          string   `json:"name"`
	SeverityLevel int      `json:"severityLevel"`
	Tags          []string `json:"tags"`
	Description   string   `json:"description"`
	ResourceURLs  []string `json:"resourceUrls"`
}

func loadRuleDescriptions(t *testing.T, file string) []engineapi.RuleDescription {
	t.Helper()
	data, err := os.ReadFile(testDataPath(t, file))
	if err != nil {
		t.Fatal(err)
	}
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

// makeUniqueAndSorted removes descriptions with repeated names and sorts
// the rest by name with localeCompare.
func makeUniqueAndSorted(lists ...[]engineapi.RuleDescription) []engineapi.RuleDescription {
	seen := map[string]bool{}
	var result []engineapi.RuleDescription
	for _, list := range lists {
		for _, d := range list {
			if !seen[d.Name] {
				seen[d.Name] = true
				result = append(result, d)
			}
		}
	}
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
	wantByName := map[string]engineapi.RuleDescription{}
	for _, d := range want {
		wantByName[d.Name] = d
	}
	gotNames := map[string]bool{}
	for _, d := range got {
		gotNames[d.Name] = true
		w, ok := wantByName[d.Name]
		if !ok {
			t.Errorf("unexpected rule %s", d.Name)
			continue
		}
		if !sameDescription(d, w) {
			t.Errorf("rule %s:\n got  %+v\n want %+v", d.Name, d, w)
		}
	}
	for _, d := range want {
		if !gotNames[d.Name] {
			t.Errorf("missing rule %s", d.Name)
		}
	}
	if !t.Failed() {
		for i := range got {
			if got[i].Name != want[i].Name {
				t.Errorf("description %d is %s, want %s", i, got[i].Name, want[i].Name)
				break
			}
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

func filterDescriptions(descriptions []engineapi.RuleDescription, keep func(engineapi.RuleDescription) bool) []engineapi.RuleDescription {
	var result []engineapi.RuleDescription
	for _, d := range descriptions {
		if keep(d) {
			result = append(result, d)
		}
	}
	return result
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

func (c *eventCollector) hasLog(level engineapi.LogLevel, message string) bool {
	for _, log := range c.logEvents(level) {
		if log.Message == message {
			return true
		}
	}
	return false
}

func (c *eventCollector) logMessages(level engineapi.LogLevel) string {
	var messages []string
	for _, log := range c.logEvents(level) {
		messages = append(messages, log.Message)
	}
	return strings.Join(messages, "\n---\n")
}
