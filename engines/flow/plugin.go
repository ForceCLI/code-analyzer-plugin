// Package flow is the Flow Scanner engine of code analyzer: a Go port of
// @salesforce/code-analyzer-flow-engine 0.41.0 together with the Python
// Flow Scanner it runs, which is ported in the scanner subpackage.
package flow

import (
	"context"
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EngineName is the name of the flow engine.
const EngineName = "flow"

// EngineVersion is the version of the upstream package this engine ports.
const EngineVersion = "0.41.0"

// Plugin creates the flow engine.
type Plugin struct {
	clock engineapi.Clock
}

// NewPlugin returns the flow engine plugin.
func NewPlugin() engineapi.EnginePlugin {
	return &Plugin{clock: engineapi.RealClock{}}
}

// SetClock replaces the clock that names the Flow Scanner log file.
func (p *Plugin) SetClock(clock engineapi.Clock) {
	p.clock = clock
}

// AvailableEngineNames returns ["flow"].
func (p *Plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig describes the configuration of the flow engine.  It
// panics for another engine name, as the upstream method throws.
func (p *Plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if err := validateEngineName(engineName); err != nil {
		panic(err)
	}
	return ConfigDescription()
}

// CreateEngineConfig validates the configuration of the flow engine.
func (p *Plugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	return validateAndNormalizeConfig(extractor)
}

// CreateEngine creates the flow engine.
func (p *Plugin) CreateEngine(_ context.Context, engineName string, _ *engineapi.ConfigObject) (engineapi.Engine, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	return NewEngine(p.clock), nil
}

func validateEngineName(name string) error {
	if name != EngineName {
		return errors.New(getMessage("UnsupportedEngineName", name))
	}
	return nil
}
