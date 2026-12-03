// Package cpd is a port of the cpd engine of code-analyzer-pmd-engine
// 0.48.0, which finds duplicate blocks of code with the copy-paste
// detector (CPD) of PMD 7.29.0.  Upstream runs CPD in Java; this package
// ports CPD's match algorithm and builds CPD's token streams in Go (see
// PORT_NOTES.md).
package cpd

import (
	"context"
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EngineName is the name of the cpd engine.
const EngineName = "cpd"

// EngineVersion is the version of code-analyzer-pmd-engine this package
// ports.
const EngineVersion = "0.48.0"

// Plugin creates the cpd engine.  Upstream's PmdCpdEnginesPlugin creates
// both the pmd and the cpd engine; in this port each engine has its own
// plugin.
type Plugin struct{}

// NewPlugin returns the cpd engine plugin.
func NewPlugin() engineapi.EnginePlugin {
	return &Plugin{}
}

// AvailableEngineNames returns ["cpd"].
func (p *Plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig describes the configuration of the cpd engine.  It
// panics for another engine name, as the upstream method throws.
func (p *Plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if err := validateEngineName(engineName); err != nil {
		panic(err)
	}
	return ConfigDescription()
}

// CreateEngineConfig validates the configuration of the cpd engine and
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

// CreateEngine creates the cpd engine with a configuration that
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
