package flow

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/flow/scanner"
)

const (
	// preInvocationRunPercent is the progress reported before Flow Scanner
	// starts.
	preInvocationRunPercent = 10
	// postInvocationRunPercent is the progress reported when Flow Scanner
	// has scanned every flow.
	postInvocationRunPercent = 90
)

// Engine runs the Flow Scanner queries as code analyzer rules.
type Engine struct {
	engineapi.EventEmitter
	clock engineapi.Clock

	mu             sync.Mutex
	targetedCache  map[string][]string
	workspaceCache map[string][]string
}

// NewEngine returns a flow engine that names its log file with clock.
func NewEngine(clock engineapi.Clock) *Engine {
	if clock == nil {
		clock = engineapi.RealClock{}
	}
	return &Engine{clock: clock, targetedCache: map[string][]string{}, workspaceCache: map[string][]string{}}
}

// Name returns "flow".
func (e *Engine) Name() string { return EngineName }

// EngineVersion returns the version of the upstream flow engine package.
func (e *Engine) EngineVersion(context.Context) (string, error) { return EngineVersion, nil }

// DescribeRules returns every rule, or none when the workspace has no
// targeted flow files.
func (e *Engine) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.EmitDescribeRulesProgressEvent(0)
	if options.Workspace != nil {
		targeted, err := e.targetedFlows(options.Workspace)
		if err != nil {
			return nil, err
		}
		if len(targeted) == 0 {
			e.EmitLogEvent(engineapi.LogLevelDebug, "No Flow files have been targeted in the workspace. Returning no flow rules.")
			e.EmitDescribeRulesProgressEvent(100)
			return []engineapi.RuleDescription{}, nil
		}
	}
	e.EmitDescribeRulesProgressEvent(75)
	rules := make([]engineapi.RuleDescription, 0, len(ruleNames))
	for _, name := range AllRuleNames() {
		d, err := DescriptionForRule(name)
		if err != nil {
			return nil, err
		}
		rules = append(rules, d)
	}
	e.EmitDescribeRulesProgressEvent(100)
	return rules, nil
}

// RunRules runs the named rules on the targeted flow files.  Subflows are
// followed into any flow file of the workspace.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.EmitRunRulesProgressEvent(0, "")
	targeted, err := e.targetedFlows(options.Workspace)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	if len(targeted) == 0 {
		return engineapi.EngineRunResults{Violations: []engineapi.Violation{}}, nil
	}
	workspace, err := e.workspaceFlows(options.Workspace)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	logFile := filepath.Join(options.LogFolder, "sfca-flow-"+engineapi.FormatDateTime(e.clock)+".log")
	e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("WritingFlowLogToFile", logFile))
	e.EmitRunRulesProgressEvent(preInvocationRunPercent, "")

	results, err := e.runFlowScanner(ctx, workspace, targeted, logFile, options.WorkingFolder, ruleNames)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	e.EmitRunRulesProgressEvent(100, "")
	return results, nil
}

// runFlowScanner scans the targeted flows with the rules as queries and
// converts the report into violations, as the TypeScript wrapper's
// runFlowScannerRules and toEngineRunResults do.
func (e *Engine) runFlowScanner(ctx context.Context, workspace, targeted []string, logFile, workingFolder string, ruleNames []string) (engineapi.EngineRunResults, error) {
	queries := append([]string{}, ruleNames...)
	job, err := scanner.Scan(ctx, scanner.Options{
		WorkspaceFiles: workspace,
		TargetFiles:    targeted,
		Queries:        queries,
		LogFile:        logFile,
		Debug:          true,
		Progress: func(percent float64) {
			e.EmitRunRulesProgressEvent(normalizeRelativeCompletionPercentage(percent), "")
		},
	})
	if err != nil {
		return engineapi.EngineRunResults{}, scanError(err, workingFolder)
	}
	if err := validateResults(job); err != nil {
		return engineapi.EngineRunResults{}, err
	}
	return toEngineRunResults(job), nil
}

// scanError turns the outcomes in which upstream's Python process leaves no
// usable results file into the errors the TypeScript wrapper throws.
func scanError(err error, workingFolder string) error {
	resultsFile := filepath.Join(workingFolder, "flowScannerResultsFile.json")
	switch {
	case errors.Is(err, scanner.ErrNoResultsFile):
		return errors.New("ENOENT: no such file or directory, open '" + resultsFile + "'")
	case errors.Is(err, scanner.ErrEmptyResultsFile):
		return errors.New(getMessage("ResultsFileNotValidJson", ""))
	}
	return err
}

func (e *Engine) targetedFlows(w *engineapi.Workspace) ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if cached, ok := e.targetedCache[w.ID()]; ok {
		return cached, nil
	}
	files, err := w.TargetedFiles()
	if err != nil {
		return nil, err
	}
	flows := filterFlowFiles(files)
	e.targetedCache[w.ID()] = flows
	return flows, nil
}

func (e *Engine) workspaceFlows(w *engineapi.Workspace) ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if cached, ok := e.workspaceCache[w.ID()]; ok {
		return cached, nil
	}
	files, err := w.WorkspaceFiles()
	if err != nil {
		return nil, err
	}
	flows := filterFlowFiles(files)
	e.workspaceCache[w.ID()] = flows
	return flows, nil
}

func filterFlowFiles(files []string) []string {
	flows := []string{}
	for _, f := range files {
		if fileIsFlowFile(f) {
			flows = append(flows, f)
		}
	}
	return flows
}

func fileIsFlowFile(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".flow") || strings.HasSuffix(lower, ".flow-meta.xml")
}

// normalizeRelativeCompletionPercentage converts the percentage of flows
// scanned into the progress of the engine as a whole.
func normalizeRelativeCompletionPercentage(flowPercentage float64) float64 {
	spread := float64(postInvocationRunPercent - preInvocationRunPercent)
	return preInvocationRunPercent + (flowPercentage*spread)/100
}

// validateResults applies the checks of the TypeScript wrapper's
// executionResultsAreValid to the report.  Upstream's TriggerCallout
// results have no elem_code, so any of them fails these checks.
func validateResults(job *scanner.JobResult) error {
	for _, id := range job.QueryIDs {
		for _, r := range job.Results[id] {
			if !ruleResultIsValid(r) {
				encoded, _ := job.MarshalJSON()
				return errors.New(getMessage("CouldNotParseExecutionResults", string(encoded)))
			}
		}
	}
	return nil
}

func ruleResultIsValid(r scanner.RuleResult) bool {
	if r.ElemCode == nil || r.ElemName == nil || r.Field == nil {
		return false
	}
	if r.Flow == nil {
		return r.ElemLineNo != nil && r.Filename != nil
	}
	for _, n := range r.Flow {
		if n.InfluencedVar == nil || n.InfluencerVar == nil || n.ElementName == nil || n.Comment == nil ||
			n.FlowPath == nil || n.SourceText == nil {
			return false
		}
	}
	return true
}

func toEngineRunResults(job *scanner.JobResult) engineapi.EngineRunResults {
	results := engineapi.EngineRunResults{Violations: []engineapi.Violation{}}
	for _, id := range job.QueryIDs {
		for _, r := range job.Results[id] {
			if r.Flow != nil {
				results.Violations = append(results.Violations, engineapi.Violation{
					RuleName:             r.QueryID,
					Message:              r.Description,
					CodeLocations:        toCodeLocations(r.Flow),
					PrimaryLocationIndex: len(r.Flow) - 1,
					ResourceURLs:         []string{},
				})
				continue
			}
			results.Violations = append(results.Violations, engineapi.Violation{
				RuleName: r.QueryID,
				Message:  r.Description,
				CodeLocations: []engineapi.CodeLocation{{
					File:        *r.Filename,
					StartLine:   *r.ElemLineNo,
					StartColumn: 1,
				}},
				PrimaryLocationIndex: 0,
				ResourceURLs:         []string{},
			})
		}
	}
	return results
}

func toCodeLocations(nodes []scanner.FlowNode) []engineapi.CodeLocation {
	locations := make([]engineapi.CodeLocation, 0, len(nodes))
	previous := ""
	for i, n := range nodes {
		full := *n.ElementName + "." + *n.InfluencedVar
		var comment string
		if i == 0 {
			comment = getMessage("FirstNodeComment", full, *n.Comment)
		} else {
			comment = getMessage("SubsequentNodeComment", previous, full, *n.Comment)
		}
		locations = append(locations, engineapi.CodeLocation{
			File:        *n.FlowPath,
			StartLine:   n.LineNo,
			StartColumn: 1,
			Comment:     comment,
		})
		previous = full
	}
	return locations
}
