package uibundle

import (
	"context"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Engine is the uibundle engine.
type Engine struct {
	engineapi.EventEmitter
}

// NewEngine creates the uibundle engine.
func NewEngine() *Engine {
	return &Engine{}
}

func (e *Engine) Name() string {
	return EngineName
}

func (e *Engine) EngineVersion(ctx context.Context) (string, error) {
	return EngineVersion, nil
}

// DescribeRules returns all rules, whatever the workspace.
func (e *Engine) DescribeRules(ctx context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	return rules(), nil
}

type bundleTarget struct {
	distPath string
	// sourcePath is empty when the bundle has no src folder.
	sourcePath string
}

// RunRules runs the selected rules on each bundle of the targeted files.
// A bundle is a folder with a dist folder that holds a ui-bundle.json or
// *.uibundle-meta.xml file, or that holds a dist folder with a targeted
// file in it.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	var selected []string
	for _, name := range ruleNames {
		if isRuleName(name) {
			selected = append(selected, name)
		}
	}
	if len(selected) == 0 {
		return engineapi.EngineRunResults{Violations: []engineapi.Violation{}}, nil
	}
	targets, err := findBundleTargets(options.Workspace)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	if len(targets) == 0 {
		e.EmitLogEvent(engineapi.LogLevelInfo, getMessage("NoBundleTargetsFound", EngineName))
		return engineapi.EngineRunResults{Violations: []engineapi.Violation{}}, nil
	}
	violations := []engineapi.Violation{}
	for _, target := range targets {
		if err := ctx.Err(); err != nil {
			return engineapi.EngineRunResults{}, err
		}
		if violations, err = e.runOnTarget(target, selected, violations); err != nil {
			return engineapi.EngineRunResults{}, err
		}
	}
	return engineapi.EngineRunResults{Violations: violations}, nil
}

type distValidator struct {
	rule string
	run  func(distPath string) (validatorResult, error)
}

type sourceValidator struct {
	rule string
	run  func(sourcePath, distPath string, index sourceIndex) (validatorResult, error)
}

func (e *Engine) runOnTarget(target bundleTarget, selected []string, violations []engineapi.Violation) ([]engineapi.Violation, error) {
	distOnly := []distValidator{
		{missingSourcemapRule, validateMissingSourcemaps},
		{pathLeakageRule, validatePathLeakage},
		{invalidSourceReferencesRule, validateInvalidSourceReferences},
		{vlqIntegrityRule, validateVlqIntegrity},
		{coverageAnalysisRule, validateCoverageAnalysis},
	}
	for _, v := range distOnly {
		if !slices.Contains(selected, v.rule) {
			continue
		}
		result, err := v.run(target.distPath)
		if err != nil {
			return nil, err
		}
		violations = e.consumeResult(v.rule, target.distPath, result, violations)
	}

	var active []sourceValidator
	for _, v := range []sourceValidator{
		{sourceContentVerificationRule, validateSourceContent},
		{structuralCoherenceRule, validateStructuralCoherence},
		{tokenConsistencyRule, validateTokenConsistency},
	} {
		if slices.Contains(selected, v.rule) {
			active = append(active, v)
		}
	}
	if len(active) == 0 {
		return violations, nil
	}
	if target.sourcePath == "" {
		for _, v := range active {
			e.EmitLogEvent(engineapi.LogLevelWarn, getMessage("SkippedNoSourceTree", EngineName, v.rule, target.distPath))
		}
		return violations, nil
	}
	index := buildSourceIndex(target.sourcePath)
	for _, v := range active {
		result, err := v.run(target.sourcePath, target.distPath, index)
		if err != nil {
			return nil, err
		}
		violations = e.consumeResult(v.rule, target.distPath, result, violations)
	}
	return violations, nil
}

func (e *Engine) consumeResult(ruleName, distPath string, result validatorResult, violations []engineapi.Violation) []engineapi.Violation {
	if result.Skipped != "" {
		e.EmitLogEvent(engineapi.LogLevelWarn, getMessage("SkippedForTarget", EngineName, ruleName, distPath, result.Skipped))
		return violations
	}
	for _, finding := range result.Findings {
		violations = append(violations, toViolation(finding))
	}
	return violations
}

// toViolation converts a finding to a violation with 1-based line and
// column, using 1 for a finding that applies to the whole file.
func toViolation(finding validatorFinding) engineapi.Violation {
	startLine := 1
	if finding.StartLine != nil {
		startLine = max(1, *finding.StartLine)
	}
	startColumn := 1
	if finding.StartColumn != nil {
		startColumn = max(1, *finding.StartColumn)
	}
	return engineapi.Violation{
		RuleName:             finding.RuleName,
		Message:              finding.Message,
		PrimaryLocationIndex: 0,
		CodeLocations:        []engineapi.CodeLocation{{File: finding.File, StartLine: startLine, StartColumn: startColumn}},
	}
}

func findBundleTargets(workspace *engineapi.Workspace) ([]bundleTarget, error) {
	if workspace == nil {
		return nil, nil
	}
	targetedFiles, err := workspace.TargetedFiles()
	if err != nil {
		return nil, err
	}
	var bundleRoots []string
	seen := map[string]bool{}
	add := func(root string) {
		if !seen[root] {
			seen[root] = true
			bundleRoots = append(bundleRoots, root)
		}
	}
	for _, file := range targetedFiles {
		base := filepath.Base(file)
		if base == "ui-bundle.json" || strings.HasSuffix(base, ".uibundle-meta.xml") {
			add(filepath.Dir(file))
		}
	}
	for _, file := range targetedFiles {
		if dist, ok := findAncestorNamed(file, "dist"); ok {
			add(filepath.Dir(dist))
		}
	}
	var targets []bundleTarget
	for _, root := range bundleRoots {
		distPath := filepath.Join(root, "dist")
		if !isDirectory(distPath) {
			continue
		}
		srcPath := filepath.Join(root, "src")
		sourcePath := ""
		if isDirectory(srcPath) {
			sourcePath = srcPath
		}
		targets = append(targets, bundleTarget{distPath: distPath, sourcePath: sourcePath})
	}
	return targets, nil
}

// findAncestorNamed returns the path up to and including the last path
// segment equal to name, which may be the file itself.
func findAncestorNamed(filePath, name string) (string, bool) {
	parts := strings.Split(filePath, string(filepath.Separator))
	last := -1
	for i, part := range parts {
		if part == name {
			last = i
		}
	}
	if last <= 0 {
		return "", false
	}
	return strings.Join(parts[:last+1], string(filepath.Separator)), true
}
