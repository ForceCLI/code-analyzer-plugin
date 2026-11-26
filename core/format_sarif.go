package core

import (
	"path/filepath"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

const sarifInformationURI = "https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/engines.html"

func formatResultsSARIF(results *RunResults) string {
	runDir := results.RunDirectory()
	runs := []any{}
	for _, engineName := range results.EngineNames() {
		engineResults, _ := results.EngineRunResults(engineName)
		if engineResults.ViolationCount() > 0 {
			runs = append(runs, toSarifRun(engineResults, runDir))
		}
	}
	log := engineapi.ObjectOf(
		"version", "2.1.0",
		"$schema", "http://json.schemastore.org/sarif-2.1.0",
		"runs", runs,
	)
	return jsonStringify(log, "  ")
}

func toSarifRun(engineResults *EngineRunResults, runDir string) *engineapi.ConfigObject {
	violations := engineResults.Violations()
	var rules []*Rule
	for _, v := range violations {
		found := false
		for _, r := range rules {
			if r == v.Rule() {
				found = true
				break
			}
		}
		if !found {
			rules = append(rules, v.Rule())
		}
	}
	ruleDescriptors := make([]any, len(rules))
	for i, r := range rules {
		ruleDescriptors[i] = toSarifReportingDescriptor(r)
	}
	sarifResults := make([]any, len(violations))
	for i, v := range violations {
		ruleIndex := -1
		for j, r := range rules {
			if r.Name() == v.Rule().Name() {
				ruleIndex = j
				break
			}
		}
		sarifResults[i] = toSarifResult(v, runDir, ruleIndex)
	}
	run := engineapi.ObjectOf(
		"tool", engineapi.ObjectOf(
			"driver", engineapi.ObjectOf(
				"name", engineResults.EngineName(),
				"semanticVersion", engineResults.EngineVersion(),
				"informationUri", sarifInformationURI,
				"rules", ruleDescriptors,
			),
		),
		"results", sarifResults,
		"invocations", []any{
			engineapi.ObjectOf(
				"executionSuccessful", true,
				"workingDirectory", engineapi.ObjectOf("uri", runDir),
			),
		},
	)
	if insights := engineResults.Insights(); insights != nil {
		run.Set("properties", engineapi.ObjectOf("insights", insights))
	}
	return run
}

func toSarifResult(violation *Violation, runDir string, ruleIndex int) *engineapi.ConfigObject {
	primary := violation.CodeLocations()[violation.PrimaryLocationIndex()]
	related := make([]any, len(violation.CodeLocations()))
	for i, l := range violation.CodeLocations() {
		related[i] = toSarifLocation(l, runDir)
	}
	level := "warning"
	if violation.Rule().SeverityLevel() < 3 {
		level = "error"
	}
	result := engineapi.ObjectOf(
		"ruleId", violation.Rule().Name(),
		"ruleIndex", float64(ruleIndex),
		"level", level,
		"message", engineapi.ObjectOf("text", violation.Message()),
		"locations", []any{toSarifLocation(primary, runDir)},
		"relatedLocations", related,
	)
	if fixes := violation.Fixes(); len(fixes) > 0 {
		sarifFixes := make([]any, len(fixes))
		for i, f := range fixes {
			sarifFixes[i] = toSarifFix(f, runDir)
		}
		result.Set("fixes", sarifFixes)
	}
	return result
}

func toSarifRegion(location CodeLocation) *engineapi.ConfigObject {
	region := engineapi.NewConfigObject()
	setOptionalInt(region, "startLine", location.StartLine())
	setOptionalInt(region, "startColumn", location.StartColumn())
	setOptionalInt(region, "endLine", location.EndLine())
	setOptionalInt(region, "endColumn", location.EndColumn())
	return region
}

func toSarifFix(fix Fix, runDir string) *engineapi.ConfigObject {
	location := fix.Location()
	artifactLocation := engineapi.NewConfigObject()
	if file := location.File(); file != "" {
		artifactLocation.Set("uri", encodeURI(relativePath(runDir, file)))
		artifactLocation.Set("uriBaseId", encodeURI(runDir))
	}
	return engineapi.ObjectOf(
		"artifactChanges", []any{
			engineapi.ObjectOf(
				"artifactLocation", artifactLocation,
				"replacements", []any{
					engineapi.ObjectOf(
						"deletedRegion", toSarifRegion(location),
						"insertedContent", engineapi.ObjectOf("text", fix.FixedCode()),
					),
				},
			),
		},
	)
}

func toSarifLocation(location CodeLocation, runDir string) *engineapi.ConfigObject {
	if location.File() == "" {
		return engineapi.ObjectOf("physicalLocation", engineapi.ObjectOf("artifactLocation", engineapi.NewConfigObject()))
	}
	return engineapi.ObjectOf(
		"physicalLocation", engineapi.ObjectOf(
			"artifactLocation", engineapi.ObjectOf(
				"uri", encodeURI(relativePath(runDir, location.File())),
				"uriBaseId", encodeURI(runDir),
			),
			"region", toSarifRegion(location),
		),
	)
}

func toSarifReportingDescriptor(rule *Rule) *engineapi.ConfigObject {
	descriptor := engineapi.ObjectOf(
		"id", rule.Name(),
		"properties", engineapi.ObjectOf(
			"category", stringsToAny(rule.Tags()),
			"severity", float64(rule.SeverityLevel()),
		),
	)
	if urls := rule.ResourceURLs(); len(urls) > 0 && urls[0] != "" {
		descriptor.Set("helpUri", urls[0])
	}
	return descriptor
}

// relativePath returns the path from "from" to "to" as Node's path.relative
// does, which returns an empty string for the same path.
func relativePath(from, to string) string {
	rel, err := filepath.Rel(from, to)
	if err != nil {
		return to
	}
	if rel == "." {
		return ""
	}
	return rel
}
