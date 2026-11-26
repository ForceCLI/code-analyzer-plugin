package flow

import (
	"context"
	"reflect"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func callCreateEngineConfig(t *testing.T, overrides *engineapi.ConfigObject) (*engineapi.ConfigObject, error) {
	t.Helper()
	extractor := engineapi.NewConfigValueExtractor(overrides, "engines."+EngineName, "")
	return NewPlugin().CreateEngineConfig(context.Background(), EngineName, extractor)
}

func TestAvailableEngineNames(t *testing.T) {
	if got := NewPlugin().AvailableEngineNames(); !reflect.DeepEqual(got, []string{"flow"}) {
		t.Fatalf("got %v", got)
	}
}

func TestDescribeEngineConfigWithInvalidNamePanics(t *testing.T) {
	defer func() {
		r := recover()
		err, ok := r.(error)
		if !ok || err.Error() != getMessage("UnsupportedEngineName", "oops") {
			t.Fatalf("got %v", r)
		}
	}()
	NewPlugin().DescribeEngineConfig("oops")
}

func TestDescribeEngineConfig(t *testing.T) {
	got := NewPlugin().DescribeEngineConfig(EngineName)
	if !reflect.DeepEqual(got, ConfigDescription()) {
		t.Fatalf("got %+v", got)
	}
	if got.Overview != getMessage("ConfigOverview") {
		t.Errorf("overview %q", got.Overview)
	}
	field, ok := got.Field(PythonCommand)
	if !ok || field.ValueType != "string" || field.DefaultValue != nil {
		t.Errorf("field %+v", field)
	}
}

func TestCreateEngineConfigWithInvalidName(t *testing.T) {
	_, err := NewPlugin().CreateEngineConfig(context.Background(), "oops", engineapi.NewConfigValueExtractor(nil, "", ""))
	if err == nil || err.Error() != getMessage("UnsupportedEngineName", "oops") {
		t.Fatalf("got %v", err)
	}
}

// Upstream discovers python3 when python_command is not given.  This
// engine does not run Python and resolves the field to null.
func TestCreateEngineConfigWithoutPythonCommand(t *testing.T) {
	resolved, err := callCreateEngineConfig(t, engineapi.NewConfigObject())
	if err != nil {
		t.Fatal(err)
	}
	v, ok := resolved.Get(PythonCommand)
	if !ok || v != nil {
		t.Fatalf("got %v, %v", v, ok)
	}
}

func TestCreateEngineConfigWithInvalidKey(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf("unknownField", float64(3)))
	expected := engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog, "ConfigObjectContainsInvalidKey",
		"engines.flow", "unknownField", `["python_command"]`)
	if err == nil || err.Error() != expected {
		t.Fatalf("got %v", err)
	}
}

// Upstream validates the command and its Python version; here the value
// is accepted unchecked and kept.
func TestCreateEngineConfigWithPythonCommand(t *testing.T) {
	resolved, err := callCreateEngineConfig(t, engineapi.ObjectOf(PythonCommand, "customPython"))
	if err != nil {
		t.Fatal(err)
	}
	if v, _ := resolved.Get(PythonCommand); v != "customPython" {
		t.Fatalf("got %v", v)
	}
}

func TestCreateEngineConfigWithNonStringPythonCommand(t *testing.T) {
	_, err := callCreateEngineConfig(t, engineapi.ObjectOf(PythonCommand, float64(3)))
	expected := engineapi.MessageFromCatalog(engineapi.SharedMessageCatalog, "ConfigValueMustBeOfType",
		"engines.flow.python_command", "string", "number")
	if err == nil || err.Error() != expected {
		t.Fatalf("got %v", err)
	}
}

func TestCreateEngineWithInvalidName(t *testing.T) {
	_, err := NewPlugin().CreateEngine(context.Background(), "oops", engineapi.NewConfigObject())
	if err == nil || err.Error() != getMessage("UnsupportedEngineName", "oops") {
		t.Fatalf("got %v", err)
	}
}

func TestCreateEngine(t *testing.T) {
	e, err := NewPlugin().CreateEngine(context.Background(), EngineName, engineapi.ObjectOf(PythonCommand, "python3"))
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := e.(*Engine); !ok {
		t.Fatalf("got %T", e)
	}
}
