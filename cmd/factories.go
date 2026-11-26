package cmd

import (
	"context"
	"os"
	"path/filepath"

	"github.com/ForceCLI/force/sfplugin"

	"github.com/ForceCLI/code-analyzer-plugin/core"
	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/apexguru"
)

// CLIOverrides are configuration values given by command flags.  A nil
// field is not given.
type CLIOverrides struct {
	NoSuppressions *bool
	TargetOrg      *string
}

// ConfigFactory creates the configuration of a command run.
type ConfigFactory interface {
	Create(configPath string, overrides *CLIOverrides) (*core.CodeAnalyzerConfig, error)
}

// EnginePluginsFactory creates the engine plugins of a command run.
type EnginePluginsFactory interface {
	Create() []engineapi.EnginePlugin
}

var configFileNames = []string{"code-analyzer.yaml", "code-analyzer.yml"}

// configFactory reads the --config-file file, or else code-analyzer.yaml or
// code-analyzer.yml in the current folder, and applies the flag overrides
// the way upstream does: through the raw YAML of the file.
type configFactory struct{}

func (configFactory) Create(configPath string, overrides *CLIOverrides) (*core.CodeAnalyzerConfig, error) {
	if overrides == nil || (overrides.NoSuppressions == nil && overrides.TargetOrg == nil) {
		if configPath != "" {
			return core.ConfigFromFile(configPath)
		}
		if found := seekConfigInCurrentDirectory(); found != "" {
			return core.ConfigFromFile(found)
		}
		return core.ConfigWithDefaults(), nil
	}
	usedPath := configPath
	if usedPath == "" {
		usedPath = seekConfigInCurrentDirectory()
	}
	if usedPath != "" {
		return createConfigFromFile(usedPath, overrides)
	}
	return createConfigFromCLIOverrides(overrides)
}

func seekConfigInCurrentDirectory() string {
	for _, name := range configFileNames {
		path, err := filepath.Abs(name)
		if err != nil {
			continue
		}
		if _, err := os.Stat(path); err == nil {
			return path
		}
	}
	return ""
}

func readRawYAMLFile(path string) *engineapi.ConfigObject {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	parsed, err := engineapi.ParseYAML(data)
	if err != nil {
		return nil
	}
	object, _ := parsed.(*engineapi.ConfigObject)
	return object
}

// createConfigFromFile applies the overrides to the raw configuration of
// the file.  As upstream does, the result is built from the parsed object,
// so its config_root defaults to the current folder rather than the file's
// folder.
func createConfigFromFile(path string, overrides *CLIOverrides) (*core.CodeAnalyzerConfig, error) {
	raw := readRawYAMLFile(path)
	var suppressions *engineapi.ConfigObject
	if raw != nil {
		if value, ok := raw.Get("suppressions"); ok {
			suppressions, _ = value.(*engineapi.ConfigObject)
		}
	}
	targetOrg := ""
	if overrides.TargetOrg != nil {
		targetOrg = *overrides.TargetOrg
	}
	disableExplicitlySet := suppressions != nil && suppressions.Has("disable_suppressions")
	if disableExplicitlySet && targetOrg == "" {
		return core.ConfigFromFile(path)
	}
	if raw == nil {
		return core.ConfigFromFile(path)
	}
	hasBulkSuppressions := false
	if suppressions != nil {
		for _, key := range suppressions.Keys() {
			value, _ := suppressions.Get(key)
			if _, isArray := value.([]any); key != "disable_suppressions" && isArray {
				hasBulkSuppressions = true
			}
		}
	}
	merged := raw.Clone()
	if overrides.NoSuppressions != nil {
		var newSuppressions *engineapi.ConfigObject
		if hasBulkSuppressions {
			newSuppressions = suppressions.Clone()
		} else {
			newSuppressions = engineapi.NewConfigObject()
		}
		newSuppressions.Set("disable_suppressions", *overrides.NoSuppressions)
		merged.Set("suppressions", newSuppressions)
	}
	if targetOrg != "" {
		engines := engineapi.NewConfigObject()
		if value, ok := merged.Get("engines"); ok {
			if existing, isObject := value.(*engineapi.ConfigObject); isObject {
				engines = existing.Clone()
			}
		}
		apexGuru := engineapi.NewConfigObject()
		if value, ok := engines.Get("apexguru"); ok {
			if existing, isObject := value.(*engineapi.ConfigObject); isObject {
				apexGuru = existing.Clone()
			}
		}
		apexGuru.Set("target_org", targetOrg)
		engines.Set("apexguru", apexGuru)
		merged.Set("engines", engines)
	}
	return core.ConfigFromObject(merged, "")
}

func createConfigFromCLIOverrides(overrides *CLIOverrides) (*core.CodeAnalyzerConfig, error) {
	object := engineapi.NewConfigObject()
	if overrides.NoSuppressions != nil && *overrides.NoSuppressions {
		object.Set("suppressions", engineapi.ObjectOf("disable_suppressions", true))
	}
	if overrides.TargetOrg != nil && *overrides.TargetOrg != "" {
		object.Set("engines", engineapi.ObjectOf("apexguru", engineapi.ObjectOf("target_org", *overrides.TargetOrg)))
	}
	if object.Len() == 0 {
		return core.ConfigWithDefaults(), nil
	}
	return core.ConfigFromObject(object, "")
}

// EnginePlugins returns the engine plugins of a command run, given the org
// provider for the ApexGuru engine.  main sets it; when it is nil a run has
// no engines.
var EnginePlugins func(orgs apexguru.OrgProvider) []engineapi.EnginePlugin

type enginePluginsFactory struct {
	orgs apexguru.OrgProvider
}

func (f enginePluginsFactory) Create() []engineapi.EnginePlugin {
	if EnginePlugins == nil {
		return nil
	}
	return EnginePlugins(f.orgs)
}

// orgFromEnv reads the org force passes to the plugin.  Tests replace it.
var orgFromEnv = sfplugin.OrgFromEnv

// newOrgProvider returns the org provider of the ApexGuru engine.  The
// plugin cannot resolve an alias or username itself: it can use only the
// org force resolved before starting it, which is the org named by
// --target-org or the default org.  flagTargetOrg is the value of
// --target-org; empty when the flag is not given.
func newOrgProvider(flagTargetOrg string) apexguru.OrgProvider {
	return func(ctx context.Context, targetOrg string) (apexguru.Org, error) {
		envOrg, ok := orgFromEnv()
		org := apexguru.Org{
			InstanceURL: envOrg.InstanceURL,
			AccessToken: envOrg.AccessToken,
			APIVersion:  envOrg.APIVersion,
			Username:    envOrg.Username,
			OrgID:       envOrg.OrgID,
		}
		if targetOrg == "" {
			if !ok {
				return apexguru.Org{}, errNoOrg
			}
			return org, nil
		}
		resolvedByForce := flagTargetOrg != "" && targetOrg == flagTargetOrg
		if ok && (resolvedByForce || targetOrg == envOrg.Username) {
			return org, nil
		}
		return apexguru.Org{}, &apexguru.OrgError{Message: "The apexguru engine's target_org value '" + targetOrg +
			"' names an org that this plugin cannot connect to: the plugin uses only the org that " + sfplugin.BinName() +
			" resolves before running it. Pass --target-org " + targetOrg + " to code-analyzer run."}
	}
}

var errNoOrg = &noOrgError{}

type noOrgError struct{}

func (*noOrgError) Error() string { return "no org" }
