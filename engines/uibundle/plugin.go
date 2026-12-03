// Package uibundle is the uibundle engine of code analyzer.  It checks the
// build output of UI Bundles: that each compiled JavaScript file in dist/
// has a source map, that the source maps are well formed and free of
// absolute paths, and that the mappings trace the compiled code back to the
// submitted src/ tree.  It is a port of
// @salesforce/code-analyzer-uibundle-engine 0.3.0.
package uibundle

import (
	"context"
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EngineName is the name of the uibundle engine.
const EngineName = "uibundle"

// EngineVersion is the version of the upstream package this engine ports.
const EngineVersion = "0.3.0"

type plugin struct{}

// NewPlugin returns the plugin that creates the uibundle engine.
func NewPlugin() engineapi.EnginePlugin {
	return plugin{}
}

func (plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig returns an empty description: the engine has no
// configuration.
func (plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	return engineapi.ConfigDescription{}
}

// CreateEngineConfig returns the user's configuration unchanged, as the
// default implementation of EnginePluginV1 does.
func (plugin) CreateEngineConfig(ctx context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	return extractor.Object(), nil
}

func (plugin) CreateEngine(ctx context.Context, engineName string, resolvedConfig *engineapi.ConfigObject) (engineapi.Engine, error) {
	if engineName != EngineName {
		return nil, errors.New(getMessage("UnsupportedEngineName", engineName))
	}
	return NewEngine(), nil
}
