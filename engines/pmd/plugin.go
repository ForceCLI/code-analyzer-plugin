package pmd

import (
	"context"
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EngineName is the name of the pmd engine.
const EngineName = "pmd"

// EngineVersion is the version of code-analyzer-pmd-engine this package
// ports.
const EngineVersion = "0.48.0"

// PMDVersion is the version of PMD whose rules the engine describes.
const PMDVersion = "7.29.0"

// Plugin creates the pmd engine.  Upstream's PmdCpdEnginesPlugin also
// creates the cpd engine, which this port's engines/cpd package creates.
type Plugin struct{}

// NewPlugin returns the pmd engine plugin.
func NewPlugin() engineapi.EnginePlugin {
	return &Plugin{}
}

// AvailableEngineNames returns ["pmd"].
func (p *Plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig describes the configuration of the pmd engine.  It
// panics for another engine name, as the upstream method throws.
func (p *Plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if err := validateEngineName(engineName); err != nil {
		panic(err)
	}
	return ConfigDescription()
}

// CreateEngineConfig validates the configuration of the pmd engine and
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

// CreateEngine creates the pmd engine with a configuration that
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
