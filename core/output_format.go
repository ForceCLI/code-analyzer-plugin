package core

import (
	"bufio"
	"fmt"
	"io"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// OutputFormat names a format for results or rules.
type OutputFormat string

const (
	OutputFormatCSV   OutputFormat = "CSV"
	OutputFormatJSON  OutputFormat = "JSON"
	OutputFormatXML   OutputFormat = "XML"
	OutputFormatHTML  OutputFormat = "HTML"
	OutputFormatSARIF OutputFormat = "SARIF"
)

// codeAnalyzerCoreName is the name core's version is reported under.
const codeAnalyzerCoreName = "code-analyzer"

func unsupportedOutputFormat(format OutputFormat) error {
	return fmt.Errorf("Unsupported output format: %s", format)
}

// makeRelativeIfPossible removes rootDir from the start of file.
func makeRelativeIfPossible(file, rootDir string) string {
	if file != "" && strings.HasPrefix(file, rootDir) {
		return file[len(rootDir):]
	}
	return file
}

func identity(s string) string { return s }

// toJSONResultsOutput builds the object of the JSON format.  sanitize is
// applied to the text fields that the HTML format escapes.
func toJSONResultsOutput(results *RunResults, sanitize func(string) string) *engineapi.ConfigObject {
	runDir := results.RunDirectory()
	output := engineapi.NewConfigObject()
	output.Set("runDir", runDir)
	output.Set("violationCounts", engineapi.ObjectOf(
		"total", float64(results.ViolationCount()),
		"sev1", float64(results.ViolationCountOfSeverity(SeverityCritical)),
		"sev2", float64(results.ViolationCountOfSeverity(SeverityHigh)),
		"sev3", float64(results.ViolationCountOfSeverity(SeverityModerate)),
		"sev4", float64(results.ViolationCountOfSeverity(SeverityLow)),
		"sev5", float64(results.ViolationCountOfSeverity(SeverityInfo)),
	))
	versions := engineapi.ObjectOf(codeAnalyzerCoreName, results.CoreVersion())
	for _, engineName := range results.EngineNames() {
		engineResults, _ := results.EngineRunResults(engineName)
		versions.Set(engineName, engineResults.EngineVersion())
	}
	output.Set("versions", versions)
	// The output object of each violation is built as it is written: a
	// run can report millions of violations.
	violations := results.Violations()
	output.Set("violations", jsonArray{length: len(violations), element: func(i int) any {
		return toJSONViolationOutput(violations[i], runDir, sanitize)
	}})
	insightsByEngine := engineapi.NewConfigObject()
	for _, engineName := range results.EngineNames() {
		if insights := results.EngineInsights(engineName); insights != nil {
			insightsByEngine.Set(engineName, insights)
		}
	}
	if insightsByEngine.Len() > 0 {
		output.Set("insights", insightsByEngine)
	}
	return output
}

func toJSONViolationOutput(violation *Violation, runDir string, sanitize func(string) string) *engineapi.ConfigObject {
	rule := violation.Rule()
	tags := make([]any, len(rule.Tags()))
	for i, t := range rule.Tags() {
		tags[i] = sanitize(t)
	}
	locations := []any{}
	for _, l := range violation.CodeLocations() {
		locations = append(locations, toJSONCodeLocationOutput(l, runDir))
	}
	output := engineapi.ObjectOf(
		"rule", sanitize(rule.Name()),
		"engine", sanitize(rule.EngineName()),
		"severity", float64(rule.SeverityLevel()),
		"tags", tags,
		"primaryLocationIndex", float64(violation.PrimaryLocationIndex()),
		"locations", locations,
		"message", sanitize(violation.Message()),
		"resources", stringsToAny(violation.ResourceURLs()),
	)
	if fixes := violation.Fixes(); len(fixes) > 0 {
		fixOutputs := make([]any, len(fixes))
		for i, f := range fixes {
			fixOutputs[i] = engineapi.ObjectOf(
				"location", toJSONCodeLocationOutput(f.Location(), runDir),
				"fixedCode", f.FixedCode(),
			)
		}
		output.Set("fixes", fixOutputs)
	}
	if suggestions := violation.Suggestions(); len(suggestions) > 0 {
		suggestionOutputs := make([]any, len(suggestions))
		for i, s := range suggestions {
			suggestionOutputs[i] = engineapi.ObjectOf(
				"location", toJSONCodeLocationOutput(s.Location(), runDir),
				"message", sanitize(s.Message()),
			)
		}
		output.Set("suggestions", suggestionOutputs)
	}
	return output
}

// toJSONCodeLocationOutput leaves out the fields that are undefined, as
// JSON.stringify leaves out undefined properties.
func toJSONCodeLocationOutput(location CodeLocation, runDir string) *engineapi.ConfigObject {
	output := engineapi.NewConfigObject()
	if file := makeRelativeIfPossible(location.File(), runDir); file != "" {
		output.Set("file", file)
	}
	setOptionalInt(output, "startLine", location.StartLine())
	setOptionalInt(output, "startColumn", location.StartColumn())
	setOptionalInt(output, "endLine", location.EndLine())
	setOptionalInt(output, "endColumn", location.EndColumn())
	if location.Comment() != "" {
		output.Set("comment", location.Comment())
	}
	return output
}

func setOptionalInt(object *engineapi.ConfigObject, key string, value *int) {
	if value != nil {
		object.Set(key, float64(*value))
	}
}

func formatResultsJSON(results *RunResults) string {
	return jsonStringify(toJSONResultsOutput(results, identity), "  ")
}

// writeResultsJSON writes the JSON format of the results to w as it is
// produced, without holding the whole text.
func writeResultsJSON(w io.Writer, results *RunResults) error {
	b := bufio.NewWriter(w)
	writeJSONValue(b, toJSONResultsOutput(results, identity), "  ", "")
	return b.Flush()
}
