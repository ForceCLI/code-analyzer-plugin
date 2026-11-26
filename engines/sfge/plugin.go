// Package sfge is a Code Analyzer engine that evaluates a subset of the
// Salesforce Graph Engine (SFGE) rules with the "aer deduce" command.  It
// takes the place of the Java SFGE engine of code-analyzer-sfge-engine
// 0.25.0.  aer is a separate program; the engine runs it as an external
// command and never links to it.
package sfge

import (
	"context"
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EngineName is the name of the engine.
const EngineName = "sfge"

// EngineVersion is the version the engine reports.
const EngineVersion = "0.25.0"

const (
	defaultAerCommand      = "aer"
	aerCommandFieldPath    = "engines.sfge.aer_command"
	disableEngineFieldPath = "engines.sfge.disable_engine"
)

// Config is the resolved configuration of the engine.
type Config struct {
	// AerCommand is the aer command: a command name found on the path or
	// an absolute path.
	AerCommand string
}

// ConfigDescription describes the configuration of the engine.
var ConfigDescription = engineapi.ConfigDescription{
	Overview: getMessage("ConfigOverview"),
	FieldDescriptions: []engineapi.ConfigFieldDescription{
		{
			Field:           "aer_command",
			DescriptionText: getMessage("ConfigFieldDescription_aer_command"),
			ValueType:       "string",
			DefaultValue:    defaultAerCommand,
		},
	},
}

// Option configures the plugin.
type Option func(*plugin)

// WithCommandRunner makes the engines of the plugin run aer through runner.
func WithCommandRunner(runner CommandRunner) Option {
	return func(p *plugin) {
		p.runner = runner
	}
}

type plugin struct {
	runner CommandRunner
}

// NewPlugin returns the plugin that creates the sfge engine.
func NewPlugin(options ...Option) engineapi.EnginePlugin {
	p := &plugin{runner: ExecRunner{}}
	for _, o := range options {
		o(p)
	}
	return p
}

func (p *plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig returns an empty description for an engine name
// other than sfge, since the interface has no way to return an error.
func (p *plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if engineName != EngineName {
		return engineapi.ConfigDescription{}
	}
	return ConfigDescription
}

func (p *plugin) CreateEngineConfig(ctx context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	config, err := validateConfig(extractor)
	if err != nil {
		return nil, err
	}
	return engineapi.ObjectOf("aer_command", config.AerCommand), nil
}

func (p *plugin) CreateEngine(ctx context.Context, engineName string, resolvedConfig *engineapi.ConfigObject) (engineapi.Engine, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	config := Config{AerCommand: defaultAerCommand}
	if resolvedConfig != nil {
		if v, ok := resolvedConfig.Get("aer_command"); ok {
			if s, ok := v.(string); ok && s != "" {
				config.AerCommand = s
			}
		}
	}
	return NewEngine(config, p.runner), nil
}

func validateEngineName(engineName string) error {
	if engineName != EngineName {
		return errors.New(getMessage("UnsupportedEngineName", engineName))
	}
	return nil
}

// validateConfig checks the user's configuration and fills in defaults.
// Like upstream's java_command, aer_command must be a bare command name or
// an absolute path, so that a configuration file in a repository cannot
// name a program inside the repository.
func validateConfig(extractor *engineapi.ConfigValueExtractor) (Config, error) {
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{"aer_command"}); err != nil {
		return Config{}, err
	}
	command, err := extractor.ExtractString("aer_command", defaultAerCommand, nil)
	if err != nil {
		return Config{}, err
	}
	if command == "" {
		command = defaultAerCommand
	}
	fieldPath := extractor.FieldPath("aer_command")
	if _, err := engineapi.ValidateJavaCommand(command, fieldPath); err != nil {
		return Config{}, errors.New(getMessage("InvalidConfigValue", fieldPath, err.Error()))
	}
	return Config{AerCommand: command}, nil
}
