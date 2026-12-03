// Package eslint ports the eslint engine 0.48.0 of code analyzer: its
// configuration, the base configurations that decide which rules apply to
// which files, and the catalog of the rules those configurations name.
// The rules do not run yet; see PORT_NOTES.md.
package eslint

import (
	"context"
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Plugin creates the eslint engine.
type Plugin struct{}

// NewPlugin returns the eslint engine plugin.
func NewPlugin() engineapi.EnginePlugin {
	return &Plugin{}
}

// AvailableEngineNames returns ["eslint"].
func (p *Plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig describes the configuration of the eslint engine.
// It panics for another engine name, as the upstream method throws.
func (p *Plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if err := validateEngineName(engineName); err != nil {
		panic(err)
	}
	return ConfigDescription()
}

// CreateEngineConfig validates the configuration of the eslint engine and
// returns it with the defaults filled in.
func (p *Plugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	config, err := validateAndNormalizeConfig(extractor)
	if err != nil {
		return nil, err
	}
	return config.Object(), nil
}

// CreateEngine creates the eslint engine with a configuration that
// CreateEngineConfig returned.
func (p *Plugin) CreateEngine(_ context.Context, engineName string, resolvedConfig *engineapi.ConfigObject) (engineapi.Engine, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	return NewEngine(configFromObject(resolvedConfig)), nil
}

func validateEngineName(engineName string) error {
	if engineName != EngineName {
		return errors.New(getMessage("UnsupportedEngineName", engineName))
	}
	return nil
}
