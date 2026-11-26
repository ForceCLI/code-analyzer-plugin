package regex

import (
	"context"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func TestEndToEnd(t *testing.T) {
	plugin := NewPlugin()
	names := plugin.AvailableEngineNames()
	if len(names) != 1 {
		t.Fatalf("AvailableEngineNames() = %v", names)
	}
	customConfig := customRulesConfig("NoTodos", engineapi.ObjectOf(
		"description", "Detects TODO comments in code",
		"regex", `/TODO/gi`,
	))
	resolved, err := plugin.CreateEngineConfig(context.Background(), names[0], engineapi.NewConfigValueExtractor(customConfig, "engines.regex", ""))
	if err != nil {
		t.Fatal(err)
	}
	engine, err := plugin.CreateEngine(context.Background(), names[0], resolved)
	if err != nil {
		t.Fatal(err)
	}
	ws := workspace("id", []string{testDataPath(t, "workspaceWithPythonFile")}, nil)
	descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	var recommended []string
	for _, d := range descriptions {
		for _, tag := range d.Tags {
			if tag == "Recommended" {
				recommended = append(recommended, d.Name)
				break
			}
		}
	}
	results, err := engine.RunRules(context.Background(), recommended, runOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	rulesFor := func(ext string) []string {
		var rules []string
		for _, v := range results.Violations {
			if filepath.Ext(v.CodeLocations[0].File) == ext {
				rules = append(rules, v.RuleName)
			}
		}
		return rules
	}
	if got := rulesFor(".py"); !reflect.DeepEqual(got, []string{"NoTodos"}) {
		t.Errorf(".py violations = %v", got)
	}
	if got := rulesFor(".cls"); !reflect.DeepEqual(got, []string{"NoTrailingWhitespace"}) {
		t.Errorf(".cls violations = %v", got)
	}
}
