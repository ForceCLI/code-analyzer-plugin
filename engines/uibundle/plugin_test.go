package uibundle

import (
	"context"
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

func TestGetAvailableEngineNames_returns_uibundle(t *testing.T) {
	names := NewPlugin().AvailableEngineNames()
	if len(names) != 1 || names[0] != "uibundle" {
		t.Errorf("names = %v", names)
	}
}

func TestCreateEngine_with_an_invalid_name_returns_an_error(t *testing.T) {
	_, err := NewPlugin().CreateEngine(context.Background(), "error_engine", engineapi.NewConfigObject())
	if err == nil || err.Error() != getMessage("UnsupportedEngineName", "error_engine") {
		t.Errorf("err = %v", err)
	}
}

func TestCreateEngine_with_uibundle_returns_the_engine(t *testing.T) {
	engine, err := NewPlugin().CreateEngine(context.Background(), "uibundle", engineapi.NewConfigObject())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := engine.(*Engine); !ok || engine.Name() != "uibundle" {
		t.Errorf("engine = %#v", engine)
	}
}
