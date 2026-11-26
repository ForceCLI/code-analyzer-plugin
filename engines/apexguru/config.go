package apexguru

import (
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Config is the resolved configuration of the ApexGuru engine.  The
// durations are in milliseconds and are numbers, as in the configuration
// file.
type Config struct {
	// TargetOrg is the alias or username of the org to scan with; empty to
	// use the default org.  The CLI sets it from --target-org.
	TargetOrg string
	// APITimeoutMs is the longest a workspace scan may take.
	APITimeoutMs float64
	// APIInitialRetryMs is the wait before the second poll for results.
	APIInitialRetryMs float64
	// APIMaxRetryMs is the longest wait between polls.
	APIMaxRetryMs float64
	// APIBackoffMultiplier multiplies the wait after each poll.
	APIBackoffMultiplier float64
}

// DefaultConfig is the configuration used when the user sets no values.
var DefaultConfig = Config{
	APITimeoutMs:         300000,
	APIInitialRetryMs:    2000,
	APIMaxRetryMs:        60000,
	APIBackoffMultiplier: 2,
}

const (
	keyTargetOrg            = "target_org"
	keyAPITimeoutMs         = "api_timeout_ms"
	keyAPIInitialRetryMs    = "api_initial_retry_ms"
	keyAPIMaxRetryMs        = "api_max_retry_ms"
	keyAPIBackoffMultiplier = "api_backoff_multiplier"
)

// ConfigDescription describes the configuration of the ApexGuru engine.
var ConfigDescription = engineapi.ConfigDescription{
	Overview: "Configuration for ApexGuru Engine. Authentication is handled via Salesforce CLI (sf org login web). Use --target-org flag to specify the org.",
	FieldDescriptions: []engineapi.ConfigFieldDescription{
		{
			Field:           keyTargetOrg,
			DescriptionText: "Target Salesforce org alias or username. If not specified, uses the default SF CLI org. This value is typically set by the CLI --target-org flag.",
			ValueType:       "string",
			DefaultValue:    nil,
		},
		{
			Field:           keyAPITimeoutMs,
			DescriptionText: "Maximum time to wait for ApexGuru API response (in milliseconds). Default: 300000 (5 minutes)",
			ValueType:       "number",
			DefaultValue:    float64(300000),
		},
		{
			Field:           keyAPIInitialRetryMs,
			DescriptionText: "Initial retry delay for polling ApexGuru API (in milliseconds). Default: 2000 (2 seconds)",
			ValueType:       "number",
			DefaultValue:    float64(2000),
		},
		{
			Field:           keyAPIMaxRetryMs,
			DescriptionText: "Maximum retry delay for polling (in milliseconds). Exponential backoff will not exceed this value. Default: 60000 (60 seconds)",
			ValueType:       "number",
			DefaultValue:    float64(60000),
		},
		{
			Field:           keyAPIBackoffMultiplier,
			DescriptionText: "Backoff multiplier for exponential backoff polling. Each retry delay is multiplied by this value. Default: 2",
			ValueType:       "number",
			DefaultValue:    float64(2),
		},
	},
}

// validateAndNormalizeConfig checks the user's configuration and returns
// it with the defaults filled in.  target_org is present in the result
// only when the user set it.
func validateAndNormalizeConfig(extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{
		keyTargetOrg,
		keyAPITimeoutMs,
		keyAPIInitialRetryMs,
		keyAPIMaxRetryMs,
		keyAPIBackoffMultiplier,
	}); err != nil {
		return nil, err
	}

	result := engineapi.NewConfigObject()
	if extractor.HasValueDefinedFor(keyTargetOrg) {
		targetOrg, err := extractor.ExtractRequiredString(keyTargetOrg, nil)
		if err != nil {
			return nil, err
		}
		result.Set(keyTargetOrg, targetOrg)
	}

	timeout, err := extractor.ExtractNumber(keyAPITimeoutMs, DefaultConfig.APITimeoutMs)
	if err != nil {
		return nil, err
	}
	if timeout <= 0 {
		return nil, errors.New("api_timeout_ms must be greater than 0")
	}

	initialRetry, err := extractor.ExtractNumber(keyAPIInitialRetryMs, DefaultConfig.APIInitialRetryMs)
	if err != nil {
		return nil, err
	}
	if initialRetry <= 0 {
		return nil, errors.New("api_initial_retry_ms must be greater than 0")
	}

	maxRetry, err := extractor.ExtractNumber(keyAPIMaxRetryMs, DefaultConfig.APIMaxRetryMs)
	if err != nil {
		return nil, err
	}
	if maxRetry <= 0 {
		return nil, errors.New("api_max_retry_ms must be greater than 0")
	}
	if maxRetry < initialRetry {
		return nil, errors.New("api_max_retry_ms must be greater than or equal to api_initial_retry_ms")
	}

	multiplier, err := extractor.ExtractNumber(keyAPIBackoffMultiplier, DefaultConfig.APIBackoffMultiplier)
	if err != nil {
		return nil, err
	}
	if multiplier < 1 {
		return nil, errors.New("api_backoff_multiplier must be greater than or equal to 1")
	}

	result.Set(keyAPITimeoutMs, timeout)
	result.Set(keyAPIInitialRetryMs, initialRetry)
	result.Set(keyAPIMaxRetryMs, maxRetry)
	result.Set(keyAPIBackoffMultiplier, multiplier)
	return result, nil
}

// configFromObject reads a resolved configuration.  Missing values take
// their defaults.
func configFromObject(object *engineapi.ConfigObject) Config {
	config := DefaultConfig
	if v, ok := object.Get(keyTargetOrg); ok {
		if s, ok := v.(string); ok {
			config.TargetOrg = s
		}
	}
	number := func(key string, target *float64) {
		if v, ok := object.Get(key); ok {
			if n, ok := engineapi.ToFloat(v); ok {
				*target = n
			}
		}
	}
	number(keyAPITimeoutMs, &config.APITimeoutMs)
	number(keyAPIInitialRetryMs, &config.APIInitialRetryMs)
	number(keyAPIMaxRetryMs, &config.APIMaxRetryMs)
	number(keyAPIBackoffMultiplier, &config.APIBackoffMultiplier)
	return config
}
