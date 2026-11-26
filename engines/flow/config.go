package flow

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

// PythonCommand is the configuration field that names the Python command
// upstream runs Flow Scanner with.  This engine runs Flow Scanner in Go; it
// accepts the field so that existing configurations stay valid and ignores
// its value.
const PythonCommand = "python_command"

// ConfigDescription describes the flow engine configuration.
func ConfigDescription() engineapi.ConfigDescription {
	return engineapi.ConfigDescription{
		Overview: getMessage("ConfigOverview"),
		FieldDescriptions: []engineapi.ConfigFieldDescription{{
			Field:           PythonCommand,
			DescriptionText: getMessage("ConfigFieldDescription_python_command_unused"),
			ValueType:       "string",
			DefaultValue:    nil,
		}},
	}
}

// validateAndNormalizeConfig accepts only python_command, which must be a
// string or null.  The resolved configuration keeps the value given, or
// null.  Upstream instead runs the command, checks for Python 3.10 or
// later, and stores the command it found.
func validateAndNormalizeConfig(extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{PythonCommand}); err != nil {
		return nil, err
	}
	var value any
	if extractor.HasValueDefinedFor(PythonCommand) {
		s, err := extractor.ExtractRequiredString(PythonCommand, nil)
		if err != nil {
			return nil, err
		}
		value = s
	}
	return engineapi.ObjectOf(PythonCommand, value), nil
}
