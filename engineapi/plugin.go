package engineapi

import "context"

// ConfigDescription describes the configuration of an engine.
type ConfigDescription struct {
	// Overview is a short summary of the configuration; empty when absent.
	Overview string
	// FieldDescriptions describe the top-level fields, in the order they
	// are documented.
	FieldDescriptions []ConfigFieldDescription
}

// ConfigFieldDescription describes one field of an engine configuration.
type ConfigFieldDescription struct {
	// Field is the name of the field.
	Field           string
	DescriptionText string
	// ValueType is the documented type, such as "string" or "array".
	ValueType string
	// DefaultValue is the documented default; nil when there is no fixed
	// default.
	DefaultValue any
}

// Field returns the description of the named field.
func (d ConfigDescription) Field(name string) (ConfigFieldDescription, bool) {
	for _, field := range d.FieldDescriptions {
		if field.Field == name {
			return field, true
		}
	}
	return ConfigFieldDescription{}, false
}

// EnginePlugin creates engines.
type EnginePlugin interface {
	// AvailableEngineNames returns the names of the engines the plugin can
	// create.
	AvailableEngineNames() []string
	// DescribeEngineConfig describes the configuration of an engine.
	DescribeEngineConfig(engineName string) ConfigDescription
	// CreateEngineConfig validates the user's configuration of an engine
	// and returns it with defaults filled in.
	CreateEngineConfig(ctx context.Context, engineName string, extractor *ConfigValueExtractor) (*ConfigObject, error)
	// CreateEngine creates an engine with a resolved configuration.
	CreateEngine(ctx context.Context, engineName string, resolvedConfig *ConfigObject) (Engine, error)
}
