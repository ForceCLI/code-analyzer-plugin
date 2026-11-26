package retirejs

import (
	"context"
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Plugin creates the retire-js engine.
type Plugin struct {
	newExecutor func() Executor
}

// NewPlugin returns the retire-js engine plugin.
func NewPlugin() engineapi.EnginePlugin {
	return &Plugin{}
}

// NewPluginWithExecutor returns a plugin whose engines use the executors
// newExecutor returns.  Tests use it.
func NewPluginWithExecutor(newExecutor func() Executor) *Plugin {
	return &Plugin{newExecutor: newExecutor}
}

// ConfigDescription describes the configuration of the retire-js engine,
// which has no fields.
func ConfigDescription() engineapi.ConfigDescription {
	return engineapi.ConfigDescription{Overview: getMessage("ConfigOverview")}
}

// AvailableEngineNames returns ["retire-js"].
func (p *Plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig describes the configuration.  It panics for another
// engine name, as the upstream method throws.
func (p *Plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if err := validateEngineName(engineName); err != nil {
		panic(err)
	}
	return ConfigDescription()
}

// CreateEngineConfig accepts only an empty configuration.
func (p *Plugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{}); err != nil {
		return nil, err
	}
	return engineapi.NewConfigObject(), nil
}

// CreateEngine creates the retire-js engine.
func (p *Plugin) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	var executor Executor
	if p.newExecutor != nil {
		executor = p.newExecutor()
	}
	return NewEngine(executor), nil
}

func validateEngineName(engineName string) error {
	if engineName != EngineName {
		return errors.New(getMessage("UnsupportedEngineName", engineName))
	}
	return nil
}
