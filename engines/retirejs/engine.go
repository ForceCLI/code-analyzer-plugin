// Package retirejs is a port of the retire-js engine of Salesforce Code
// Analyzer (@salesforce/code-analyzer-retirejs-engine 0.39.0), which finds
// JavaScript libraries with known vulnerabilities, including inside zip
// archives such as static resources.  It includes a port of the matching
// logic of the retire npm package and embeds the vulnerability database
// the upstream package ships.
package retirejs

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Version is the version of the upstream package this engine ports.
const Version = "0.39.0"

// EngineName is the name of the retire-js engine.
const EngineName = "retire-js"

var (
	extensionsToTarget = append(append([]string{}, JSExtensions...), ".resource", ".zip")
	foldersToSkip      = []string{"node_modules", "bower_components"}
	// severities are the retire severities in the order rules are
	// described.
	severities     = []string{"critical", "high", "medium", "low"}
	severityLevels = map[string]engineapi.SeverityLevel{
		"critical": engineapi.SeverityCritical,
		"high":     engineapi.SeverityHigh,
		"medium":   engineapi.SeverityModerate,
		"low":      engineapi.SeverityLow,
	}
)

// Engine is the retire-js engine.
type Engine struct {
	engineapi.EventEmitter
	executor Executor

	mu                 sync.Mutex
	relevantFilesCache map[string][]string
}

// NewEngine creates the engine.  When executor is nil it uses an
// AdvancedExecutor that emits its log messages as events of the engine.
func NewEngine(executor Executor) *Engine {
	e := &Engine{relevantFilesCache: map[string][]string{}}
	if executor == nil {
		executor = NewAdvancedExecutor(func(level engineapi.LogLevel, message string) {
			e.EmitLogEvent(level, message)
		})
	}
	e.executor = executor
	return e
}

// Name returns "retire-js".
func (e *Engine) Name() string {
	return EngineName
}

// EngineVersion returns the version of the upstream package.
func (e *Engine) EngineVersion(context.Context) (string, error) {
	return Version, nil
}

// DescribeRules describes one rule per severity, or none when the
// workspace has no relevant files.
func (e *Engine) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	if options.Workspace != nil {
		files, err := e.getRelevantFiles(options.Workspace)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			return []engineapi.RuleDescription{}, nil
		}
	}
	descriptions := make([]engineapi.RuleDescription, 0, len(severities))
	for _, severity := range severities {
		descriptions = append(descriptions, engineapi.RuleDescription{
			Name:          toRuleName(severity),
			SeverityLevel: severityLevels[severity],
			Tags:          []string{engineapi.TagRecommended, engineapi.TagSecurity, engineapi.TagJavaScript},
			Description:   getMessage("RetireJsRuleDescription", severity),
			ResourceURLs:  []string{"https://retirejs.github.io/retire.js/"},
		})
	}
	return descriptions, nil
}

// RunRules scans the relevant files of the workspace and returns the
// violations of the named rules.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	files, err := e.getRelevantFiles(options.Workspace)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	findings, err := e.executor.Execute(ctx, files, options.WorkingFolder)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	violations := []engineapi.Violation{}
	for _, v := range toViolations(findings) {
		for _, name := range ruleNames {
			if v.RuleName == name {
				violations = append(violations, v)
				break
			}
		}
	}
	return engineapi.EngineRunResults{Violations: violations}, nil
}

func (e *Engine) getRelevantFiles(workspace *engineapi.Workspace) ([]string, error) {
	if workspace == nil {
		return nil, errors.New("Cannot read properties of undefined (reading 'getWorkspaceId')")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if files, ok := e.relevantFilesCache[workspace.ID()]; ok {
		return files, nil
	}
	all, err := workspace.TargetedFiles()
	if err != nil {
		return nil, err
	}
	files := reduceToRelevantFiles(all)
	e.relevantFilesCache[workspace.ID()] = files
	return files, nil
}

func toRuleName(severity string) string {
	if severity == "" {
		return "LibraryWithKnownSeverityVulnerability"
	}
	return "LibraryWithKnown" + strings.ToUpper(severity[:1]) + severity[1:] + "SeverityVulnerability"
}

func toViolations(findings []Finding) []engineapi.Violation {
	violations := []engineapi.Violation{}
	for _, finding := range findings {
		parts := strings.Split(finding.File, ZippedFileMarker)
		fileOrZipArchive := parts[0]
		fileInsideZipArchive := ""
		if len(parts) > 1 {
			fileInsideZipArchive = parts[1]
		}
		for _, result := range finding.Results {
			if result.Vulnerabilities == nil {
				continue
			}
			library := result.Component + " v" + result.Version
			for _, v := range result.Vulnerabilities {
				violations = append(violations, toViolation(v, library, fileOrZipArchive, fileInsideZipArchive))
			}
		}
	}
	return violations
}

func toViolation(v Vulnerability, library, fileOrZipArchive, fileInsideZipArchive string) engineapi.Violation {
	var message string
	if fileInsideZipArchive != "" {
		message = getMessage("VulnerableLibraryFoundInZipArchive", library, fileInsideZipArchive)
	} else {
		message = getMessage("LibraryContainsKnownVulnerability", library)
	}
	var details any = "undefined"
	if v.Identifiers != nil {
		details = jsonStringify(v.Identifiers)
	}
	message = message + " " + getMessage("UpgradeToLatestVersion") + "\n" + getMessage("VulnerabilityDetails", details)
	return engineapi.Violation{
		RuleName:             toRuleName(v.Severity),
		Message:              message,
		CodeLocations:        []engineapi.CodeLocation{{File: fileOrZipArchive, StartLine: 1, StartColumn: 1}},
		PrimaryLocationIndex: 0,
		ResourceURLs:         append([]string{}, v.Info...),
	}
}

func reduceToRelevantFiles(files []string) []string {
	set := map[string]bool{}
	for _, f := range files {
		set[f] = true
	}
	relevant := []string{}
	for _, f := range files {
		if isRelevantFile(f, set) {
			relevant = append(relevant, f)
		}
	}
	return relevant
}

func isRelevantFile(file string, files map[string]bool) bool {
	sep := string(filepath.Separator)
	for _, folder := range foldersToSkip {
		if strings.Contains(file, sep+folder+sep) {
			return false
		}
	}
	base := filepath.Base(file)
	ext := nodeExtname(base)
	lowerExt := strings.ToLower(ext)
	for _, e := range extensionsToTarget {
		if lowerExt == e {
			return true
		}
	}
	name := strings.TrimSuffix(base, ext)
	return files[filepath.Dir(file)+sep+name+".resource-meta.xml"]
}
