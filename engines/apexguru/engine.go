package apexguru

import (
	"context"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// apexFileExtensions are the extensions of the files ApexGuru analyzes.
var apexFileExtensions = []string{".cls", ".trigger"}

// Engine is the ApexGuru engine.  It sends the targeted Apex files to the
// ApexGuru service, which analyzes the whole set and returns every
// violation it finds; the engine then keeps the violations of the
// selected rules.
type Engine struct {
	engineapi.EventEmitter
	config  Config
	service *service
}

// NewEngine returns an ApexGuru engine with a resolved configuration.
// orgs supplies the org the engine scans with.
func NewEngine(config Config, orgs OrgProvider, opts ...Option) *Engine {
	e := &Engine{config: config}
	e.service = newService(config, orgs, e.EmitLogEvent, buildOptions(opts))
	return e
}

func (e *Engine) Name() string {
	return EngineName
}

func (e *Engine) EngineVersion(ctx context.Context) (string, error) {
	return EngineVersion, nil
}

// DescribeRules returns the ApexGuru rules, or no rules when the workspace
// has no targeted Apex files.  It does not contact the org.
func (e *Engine) DescribeRules(ctx context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.EmitDescribeRulesProgressEvent(0)

	if options.Workspace != nil {
		targetedFiles, err := options.Workspace.TargetedFiles()
		if err != nil {
			return nil, err
		}
		hasApexFiles := false
		for _, file := range targetedFiles {
			if isApexFile(filepath.Base(file)) {
				hasApexFiles = true
				break
			}
		}
		if !hasApexFiles {
			e.EmitLogEvent(engineapi.LogLevelDebug, "No Apex files in target set. Returning no ApexGuru rules.")
			e.EmitDescribeRulesProgressEvent(100)
			return []engineapi.RuleDescription{}, nil
		}
	}

	e.EmitDescribeRulesProgressEvent(100)
	return Rules(), nil
}

// RunRules scans the targeted Apex files.  Failures to reach the org or
// the service are not errors: the results have no violations and their
// insights say why the scan was skipped.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	if len(ruleNames) == 0 {
		return engineapi.EngineRunResults{Violations: []engineapi.Violation{}}, nil
	}
	selectedRules := map[string]bool{}
	for _, name := range ruleNames {
		selectedRules[name] = true
	}

	if err := e.service.initialize(ctx, e.config.TargetOrg); err != nil {
		if ctx.Err() != nil {
			return engineapi.EngineRunResults{}, ctx.Err()
		}
		e.service.cleanup()
		if isInvalidSessionError(err) {
			return e.skipWithError("INVALID_SESSION",
				"Code Analyzer skipped ApexGuru scan because your org session is invalid or expired. (401 Unauthorized: invalid session).\n"+
					"Re-authenticate: sf org login web\n"+
					"Then run the scan again.",
				""), nil
		}
		return e.skipWithError("NO_ORG_CONNECTION", err.Error(),
			"Please authenticate with 'sf org login web' or pass --target-org"), nil
	}

	workspace := options.Workspace
	if workspace == nil {
		e.service.cleanup()
		return engineapi.EngineRunResults{}, errors.New("ApexGuru requires a workspace")
	}
	workspaceRoot, hasRoot := workspace.Root()
	targetedFiles, err := workspace.TargetedFiles()
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	apexFiles := []string{}
	for _, file := range targetedFiles {
		if isApexFile(filepath.Base(file)) {
			apexFiles = append(apexFiles, file)
		}
	}
	if len(apexFiles) == 0 {
		e.service.cleanup()
		return engineapi.EngineRunResults{Violations: []engineapi.Violation{}}, nil
	}

	// The service needs one zip, so the files must share a root, which
	// they do not when they are on different drives.
	if !hasRoot {
		e.service.cleanup()
		return engineapi.EngineRunResults{}, errors.New("ApexGuru requires a common workspace root, but the targeted files do not share one.")
	}

	// Only the targeted Apex files are zipped.  Entry names are relative
	// to the workspace root, so the zip keeps the project layout.
	pathsToZip := apexFiles
	encodedPaths, _ := engineapi.MarshalJSONNoEscape(pathsToZip)
	e.EmitLogEvent(engineapi.LogLevelFine,
		fmt.Sprintf("[apexguru-diag] Zipping %d file(s) for SFAP: %s", len(pathsToZip), encodedPaths))

	defer e.service.cleanup()
	e.service.setProgressCallback(func(percent float64) {
		e.EmitRunRulesProgressEvent(percent, "")
	})

	results, err := e.scan(ctx, workspaceRoot, pathsToZip, selectedRules, options.IncludeSuggestions)
	if err != nil {
		if ctx.Err() != nil {
			return engineapi.EngineRunResults{}, ctx.Err()
		}
		return e.skipForScanError(err), nil
	}
	return results, nil
}

func (e *Engine) scan(ctx context.Context, workspaceRoot string, pathsToZip []string, selectedRules map[string]bool, includeSuggestions bool) (engineapi.EngineRunResults, error) {
	scan, err := e.service.scanWorkspace(ctx, workspaceRoot, pathsToZip)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}

	if err := e.logReturnedPaths(scan.Violations); err != nil {
		return engineapi.EngineRunResults{}, err
	}

	// The service removes the longest leading folder that all files in
	// the zip share from the paths it returns: for a zip of
	// unpackaged/config/foo.cls and unpackaged/config/bar.cls it returns
	// foo.cls and bar.cls.  A returned path is matched as a suffix of the
	// zipped paths to find the real file.
	resolveReturnedPath := func(returnedFile *string) (string, bool) {
		if returnedFile == nil || *returnedFile == "" {
			return "", false
		}
		normalized := strings.ReplaceAll(*returnedFile, `\`, "/")
		for _, absPath := range pathsToZip {
			absNormalized := strings.ReplaceAll(absPath, `\`, "/")
			if absNormalized == normalized || strings.HasSuffix(absNormalized, "/"+normalized) {
				return absPath, true
			}
		}
		return "", false
	}

	allViolations := make([]engineapi.Violation, 0, len(scan.Violations))
	primaryValid := make([]bool, 0, len(scan.Violations))
	for _, av := range scan.Violations {
		returnedFile := primaryOrFirstLocationFile(av)
		resolvedFile := "unknown"
		if resolved, ok := resolveReturnedPath(returnedFile); ok {
			resolvedFile = resolved
		} else if returnedFile != nil {
			resolvedFile = *returnedFile
		}
		v, valid := toViolation(av, resolvedFile, workspaceRoot, includeSuggestions, resolveReturnedPath)
		allViolations = append(allViolations, v)
		primaryValid = append(primaryValid, valid)
	}

	// Violations whose primary location is a file that does not exist are
	// dropped, such as those the suffix match could not resolve, like the
	// inner class path Foo.InnerHelper.cls, so that core never receives a
	// path that does not exist.
	violations := []engineapi.Violation{}
	for i, v := range allViolations {
		file := "(missing)"
		if primaryValid[i] {
			file = v.CodeLocations[v.PrimaryLocationIndex].File
			if fileExists(file) {
				if selectedRules[v.RuleName] {
					violations = append(violations, v)
				}
				continue
			}
		}
		e.EmitLogEvent(engineapi.LogLevelWarn,
			fmt.Sprintf("Dropping %s violation: primary location file does not exist on disk: %s", v.RuleName, file))
	}

	insights := engineapi.ObjectOf("status", "completed")
	if truthy(scan.AnalysisMode) {
		insights.Set("analysisMode", scan.AnalysisMode)
	}
	if truthy(scan.ScanMetadata) {
		insights.Set("scan", scan.ScanMetadata)
	}
	return engineapi.EngineRunResults{Violations: violations, Insights: insights}, nil
}

// logReturnedPaths logs the file and line of each violation as the
// service returned them, before they are resolved.
func (e *Engine) logReturnedPaths(violations []apexGuruViolation) error {
	entries := make([]any, 0, len(violations))
	for _, av := range violations {
		if av.Locations == nil {
			return fmt.Errorf("Cannot read properties of undefined (reading '%s')", primaryIndexText(av))
		}
		entry := engineapi.NewConfigObject()
		if av.Rule != nil {
			entry.Set("rule", *av.Rule)
		}
		if file := primaryOrFirstLocationFile(av); file != nil {
			entry.Set("file", *file)
		}
		if line := primaryOrFirstLocationStartLine(av); line != nil {
			entry.Set("startLine", *line)
		}
		entries = append(entries, entry)
	}
	encoded, err := engineapi.MarshalJSONNoEscape(entries)
	if err != nil {
		return err
	}
	e.EmitLogEvent(engineapi.LogLevelFine,
		fmt.Sprintf("[apexguru-diag] Raw SFAP violation paths (%d): %s", len(entries), encoded))
	return nil
}

func (e *Engine) skipForScanError(err error) engineapi.EngineRunResults {
	switch {
	case isScanTimeoutError(err):
		return e.skipWithError("SCAN_TIMEOUT",
			fmt.Sprintf("Code Analyzer skipped ApexGuru scan because the workspace scan timed out after %s. ", formatSeconds(e.config.APITimeoutMs))+
				"Increase the timeout setting in the Code Analyzer configuration file.",
			"")
	case isAPIUnavailableError(err):
		return e.skipWithError("API_UNAVAILABLE",
			"Code Analyzer skipped ApexGuru scan because the service is unavailable right now. "+
				"Try again later. If the issue persists, contact Salesforce Support.",
			"")
	}
	return e.skipWithError("UNEXPECTED_ERROR",
		"An unexpected error occurred: "+err.Error(),
		"An unexpected error occurred. Please try again or file a support ticket if the issue persists.")
}

// skipWithError returns results without violations whose insights give
// the reason the scan was skipped, after logging the reason as a warning
// and reporting the run complete.
func (e *Engine) skipWithError(code, message, remediation string) engineapi.EngineRunResults {
	e.EmitLogEvent(engineapi.LogLevelWarn, message)
	e.EmitRunRulesProgressEvent(100, "")
	return engineapi.EngineRunResults{
		Violations: []engineapi.Violation{},
		Insights: engineapi.ObjectOf(
			"status", "skipped",
			"error", engineapi.ObjectOf(
				"code", code,
				"message", message,
				"remediation", remediation,
			),
		),
	}
}

// isInvalidSessionError reports whether minting the Org JWT failed because
// the org's session is invalid or expired.
func isInvalidSessionError(err error) bool {
	msg := strings.ToLower(err.Error())
	return strings.Contains(msg, "401") || strings.Contains(msg, "invalid session") || strings.Contains(msg, "session id")
}

func isScanTimeoutError(err error) bool {
	return strings.Contains(err.Error(), "Workspace scan timed out")
}

// isAPIUnavailableError reports whether the message of err suggests a
// network failure, a timeout, or a server error.
func isAPIUnavailableError(err error) bool {
	msg := strings.ToLower(err.Error())
	for _, indicator := range []string{"econnrefused", "etimedout", "enotfound", "socket hang up",
		"connection refused", "timeout", "network", "502", "503", "504", "500"} {
		if strings.Contains(msg, indicator) {
			return true
		}
	}
	return false
}

func isApexFile(fileName string) bool {
	lower := strings.ToLower(fileName)
	for _, ext := range apexFileExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func fileExists(path string) bool {
	if path == "" {
		return false
	}
	_, err := os.Stat(path)
	return err == nil
}

// formatSeconds writes a number of milliseconds as seconds, with at most
// one decimal: "300 seconds", "1 second", "1.5 seconds".
func formatSeconds(ms float64) string {
	seconds := ms / 1000
	rounded := seconds
	if seconds != math.Trunc(seconds) {
		rounded = math.Floor(seconds*10+0.5) / 10
	}
	unit := "seconds"
	if rounded == 1 {
		unit = "second"
	}
	return engineapi.JSString(rounded) + " " + unit
}

// primaryLocation returns the primary location of av, and false when the
// primary location index does not name one of its locations.
func primaryLocation(av apexGuruViolation) (apexGuruLocation, bool) {
	index, ok := primaryIndex(av)
	if !ok {
		return apexGuruLocation{}, false
	}
	return av.Locations[index], true
}

func primaryIndex(av apexGuruViolation) (int, bool) {
	if av.PrimaryLocationIndex == nil {
		return 0, false
	}
	f := *av.PrimaryLocationIndex
	if f != math.Trunc(f) || f < 0 || f >= float64(len(av.Locations)) {
		return 0, false
	}
	return int(f), true
}

func primaryIndexText(av apexGuruViolation) string {
	if av.PrimaryLocationIndex == nil {
		return "undefined"
	}
	return engineapi.JSString(*av.PrimaryLocationIndex)
}

// primaryOrFirstLocationFile returns the file of the primary location, or
// of the first location when the primary location has none.
func primaryOrFirstLocationFile(av apexGuruViolation) *string {
	if loc, ok := primaryLocation(av); ok && loc.File != nil {
		return loc.File
	}
	if len(av.Locations) > 0 {
		return av.Locations[0].File
	}
	return nil
}

func primaryOrFirstLocationStartLine(av apexGuruViolation) *float64 {
	if loc, ok := primaryLocation(av); ok && loc.StartLine != nil {
		return loc.StartLine
	}
	if len(av.Locations) > 0 {
		return av.Locations[0].StartLine
	}
	return nil
}

type pathResolver func(returnedFile *string) (string, bool)

// toViolation converts a violation of the report.  Violations of rules
// missing from Rules are reported under FallbackRuleName, since core
// accepts only described rules.  valid is false when the primary location
// index does not name a location.
func toViolation(av apexGuruViolation, filePath, workspaceRoot string, includeSuggestions bool, resolve pathResolver) (engineapi.Violation, bool) {
	ruleName := FallbackRuleName
	if av.Rule != nil && IsKnownRule(*av.Rule) {
		ruleName = *av.Rule
	}

	locations := make([]engineapi.CodeLocation, len(av.Locations))
	for i, loc := range av.Locations {
		locations[i] = normalizeLocation(loc, filePath, workspaceRoot, resolve)
	}
	index, valid := primaryIndex(av)
	violation := engineapi.Violation{
		RuleName:             ruleName,
		Message:              av.Message,
		CodeLocations:        locations,
		PrimaryLocationIndex: index,
		ResourceURLs:         av.Resources,
	}

	if includeSuggestions && len(av.Suggestions) > 0 {
		violation.Suggestions = make([]engineapi.Suggestion, len(av.Suggestions))
		for i, suggestion := range av.Suggestions {
			// The message is a comment explaining the change followed by
			// the suggested code, and is kept as it is.
			violation.Suggestions[i] = engineapi.Suggestion{
				Location: normalizeLocation(suggestion.Location, filePath, workspaceRoot, resolve),
				Message:  suggestion.Message,
			}
		}
	}
	return violation, valid
}

// normalizeLocation converts a location of the report.  The start line and
// column default to 1.  The file is the zipped file the location's own
// file matches by suffix, else the location's file, else filePath; a
// relative path is resolved against the workspace root.
func normalizeLocation(location apexGuruLocation, filePath, workspaceRoot string, resolve pathResolver) engineapi.CodeLocation {
	rawFile := filePath
	if resolved, ok := resolve(location.File); ok {
		rawFile = resolved
	} else if location.File != nil {
		rawFile = *location.File
	}
	resolvedFile := rawFile
	if !filepath.IsAbs(rawFile) {
		resolvedFile = filepath.Join(workspaceRoot, rawFile)
	}

	return engineapi.CodeLocation{
		File:        resolvedFile,
		StartLine:   intOr(location.StartLine, 1),
		StartColumn: intOr(location.StartColumn, 1),
		EndLine:     optionalInt(location.EndLine),
		EndColumn:   optionalInt(location.EndColumn),
		Comment:     stringOr(location.Comment, ""),
	}
}

func intOr(value *float64, defaultValue int) int {
	if value == nil {
		return defaultValue
	}
	return int(*value)
}

func optionalInt(value *float64) *int {
	if value == nil {
		return nil
	}
	return engineapi.Int(int(*value))
}

func stringOr(value *string, defaultValue string) string {
	if value == nil {
		return defaultValue
	}
	return *value
}
