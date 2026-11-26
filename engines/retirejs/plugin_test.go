package retirejs

import (
	"context"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func TestPluginAvailableEngineNames(t *testing.T) {
	if got := NewPlugin().AvailableEngineNames(); !reflect.DeepEqual(got, []string{"retire-js"}) {
		t.Errorf("AvailableEngineNames() = %v", got)
	}
}

func TestPluginDescribeEngineConfig(t *testing.T) {
	got := NewPlugin().DescribeEngineConfig("retire-js")
	if !reflect.DeepEqual(got, ConfigDescription()) || got.Overview != getMessage("ConfigOverview") || got.FieldDescriptions != nil {
		t.Errorf("DescribeEngineConfig() = %#v", got)
	}
}

func TestPluginDescribeEngineConfigWithWrongEngine(t *testing.T) {
	defer func() {
		r := recover()
		err, ok := r.(error)
		if !ok || err.Error() != getMessage("UnsupportedEngineName", "oops") {
			t.Errorf("recovered %v", r)
		}
	}()
	NewPlugin().DescribeEngineConfig("oops")
}

func TestPluginCreateEngine(t *testing.T) {
	engine, err := NewPlugin().CreateEngine(context.Background(), "retire-js", engineapi.NewConfigObject())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := engine.(*Engine); !ok {
		t.Errorf("CreateEngine() = %T", engine)
	}
}

func TestPluginCreateEngineWithWrongEngine(t *testing.T) {
	_, err := NewPlugin().CreateEngine(context.Background(), "oops", engineapi.NewConfigObject())
	if err == nil || err.Error() != getMessage("UnsupportedEngineName", "oops") {
		t.Errorf("error = %v", err)
	}
}

func TestPluginCreateEngineConfig(t *testing.T) {
	plugin := NewPlugin()
	extractor := func(object *engineapi.ConfigObject) *engineapi.ConfigValueExtractor {
		return engineapi.NewConfigValueExtractor(object, "engines.retire-js", "")
	}
	if _, err := plugin.CreateEngineConfig(context.Background(), "oops", extractor(engineapi.NewConfigObject())); err == nil ||
		err.Error() != getMessage("UnsupportedEngineName", "oops") {
		t.Errorf("wrong engine: error = %v", err)
	}
	_, err := plugin.CreateEngineConfig(context.Background(), "retire-js", extractor(engineapi.ObjectOf("unknownField", 3.0)))
	expected := engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog, "ConfigObjectContainsInvalidKey", "engines.retire-js", "unknownField", "[]")
	if err == nil || err.Error() != expected {
		t.Errorf("unknown field: error = %v", err)
	}
	resolved, err := plugin.CreateEngineConfig(context.Background(), "retire-js", extractor(engineapi.NewConfigObject()))
	if err != nil || resolved.Len() != 0 {
		t.Errorf("empty config: %v, %v", resolved, err)
	}
}

func TestEndToEnd(t *testing.T) {
	plugin := NewPlugin()
	names := plugin.AvailableEngineNames()
	if len(names) != 1 {
		t.Fatalf("AvailableEngineNames() = %v", names)
	}
	engine, err := plugin.CreateEngine(context.Background(), names[0], engineapi.NewConfigObject())
	if err != nil {
		t.Fatal(err)
	}
	ws := workspace("id", []string{testDataPath(t)}, []string{
		// 3 violations: 1 file with 3 vulnerabilities
		testDataPath(t, "scenarios", "1_hasJsLibraryWithVulnerability"),
		// 6 violations: 2 files each with 3 vulnerabilities
		testDataPath(t, "scenarios", "6_hasVulnerableResourceAndZipFiles", "ZipFileAsResource.resource"),
	})
	descriptions, err := engine.DescribeRules(context.Background(), describeOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	if len(descriptions) != 4 {
		t.Fatalf("DescribeRules() = %v", descriptions)
	}
	var ruleNames []string
	for _, d := range descriptions {
		ruleNames = append(ruleNames, d.Name)
	}
	results, err := engine.RunRules(context.Background(), ruleNames, runOptions(t, ws))
	if err != nil {
		t.Fatal(err)
	}
	if len(results.Violations) != 9 {
		t.Errorf("got %d violations", len(results.Violations))
	}
}
