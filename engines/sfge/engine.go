package sfge

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

var (
	relevantFileExtensions = []string{".cls", ".trigger", "-meta.xml", ".page", ".component"}
	targetFileExtensions   = []string{".cls", ".trigger"}
)

// Engine is the sfge engine.
type Engine struct {
	engineapi.EventEmitter
	config Config
	runner CommandRunner

	mu sync.Mutex
	// aerChecked records that the aer command ran, and missingFacts the
	// facts the rules read that its aer deduce does not give.
	aerChecked    bool
	missingFacts  []string
	relevantFiles map[string][]string
}

// NewEngine creates the engine.  A nil runner runs commands with os/exec.
func NewEngine(config Config, runner CommandRunner) *Engine {
	if runner == nil {
		runner = ExecRunner{}
	}
	if config.AerCommand == "" {
		config.AerCommand = defaultAerCommand
	}
	return &Engine{config: config, runner: runner, relevantFiles: map[string][]string{}}
}

func (e *Engine) Name() string {
	return EngineName
}

func (e *Engine) EngineVersion(ctx context.Context) (string, error) {
	return EngineVersion, nil
}

// DescribeRules returns the rules, or none when the workspace has no file
// the rules read.  It runs the aer command (see checkAer) so that a missing
// aer command is reported before rules are selected; an aer without the
// facts the rules read is reported when they run.
func (e *Engine) DescribeRules(ctx context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	e.EmitDescribeRulesProgressEvent(5)
	if options.Workspace != nil {
		files, err := e.relevantWorkspaceFiles(options.Workspace)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			e.EmitDescribeRulesProgressEvent(100)
			return []engineapi.RuleDescription{}, nil
		}
	}
	if err := e.checkAer(ctx); err != nil {
		return nil, err
	}
	e.EmitDescribeRulesProgressEvent(95)
	descriptions := ruleDescriptions()
	e.EmitDescribeRulesProgressEvent(100)
	return descriptions, nil
}

// checkAer checks that the aer command runs, and records the facts the
// rules read that its aer deduce does not give.
func (e *Engine) checkAer(ctx context.Context) error {
	e.mu.Lock()
	checked := e.aerChecked
	e.mu.Unlock()
	if checked {
		return nil
	}
	// aer deduce lists the predicates it gives facts for, whether or not
	// the folder it reads has any; an empty folder makes this quick.
	dir, err := os.MkdirTemp("", "sfge-aer-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	args := []string{"deduce", dir, "--quiet", "--predicates"}
	e.EmitLogEvent(engineapi.LogLevelFine, getMessage("LoggingAerCommand", formatCommand(e.config.AerCommand, args)))
	stdout, stderr, err := e.runner.Run(ctx, e.config.AerCommand, args, nil)
	if err != nil {
		return commandError(ctx, e.config.AerCommand, args, stderr, err)
	}
	missing := missingPredicates(string(stdout))
	e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("FoundAer", e.config.AerCommand))
	e.mu.Lock()
	e.aerChecked = true
	e.missingFacts = missing
	e.mu.Unlock()
	return nil
}

// checkAerFacts checks the aer command and returns an error naming the
// facts the rules read that its aer deduce does not give.
func (e *Engine) checkAerFacts(ctx context.Context) error {
	if err := e.checkAer(ctx); err != nil {
		return err
	}
	e.mu.Lock()
	missing := e.missingFacts
	e.mu.Unlock()
	if len(missing) > 0 {
		return errors.New(getMessage("AerLacksFacts", e.config.AerCommand, strings.Join(missing, ", "), aerCommandFieldPath))
	}
	return nil
}

func (e *Engine) relevantWorkspaceFiles(workspace *engineapi.Workspace) ([]string, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if files, ok := e.relevantFiles[workspace.ID()]; ok {
		return files, nil
	}
	all, err := workspace.WorkspaceFiles()
	if err != nil {
		return nil, err
	}
	files := []string{}
	for _, f := range all {
		if hasExtension(f, relevantFileExtensions) {
			files = append(files, f)
		}
	}
	e.relevantFiles[workspace.ID()] = files
	return files, nil
}

func hasExtension(file string, extensions []string) bool {
	lower := strings.ToLower(file)
	for _, ext := range extensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

// RunRules runs the selected rules.  aer deduce reads every file of the
// workspace; violations are reported for entry points and types in the
// targeted Apex files.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	e.EmitRunRulesProgressEvent(2, "")
	empty := engineapi.EngineRunResults{Violations: []engineapi.Violation{}}
	selected := selectRules(ruleNames)
	if len(selected) == 0 || options.Workspace == nil {
		e.EmitRunRulesProgressEvent(100, "")
		return empty, nil
	}
	allTargeted, err := options.Workspace.TargetedFiles()
	if err != nil {
		return empty, err
	}
	targeted := map[string]bool{}
	for _, f := range allTargeted {
		if hasExtension(f, targetFileExtensions) {
			targeted[f] = true
		}
	}
	if len(targeted) == 0 {
		e.EmitRunRulesProgressEvent(100, "")
		return empty, nil
	}
	if err := e.warnIfWorkspaceIncomplete(options.Workspace); err != nil {
		return empty, err
	}
	if err := e.checkAerFacts(ctx); err != nil {
		return empty, err
	}
	e.EmitRunRulesProgressEvent(5, "")

	relevant, err := e.relevantWorkspaceFiles(options.Workspace)
	if err != nil {
		return empty, err
	}
	files := map[string]string{}
	for _, f := range relevant {
		files[canonicalPath(f)] = f
	}
	var targets []string
	for f := range targeted {
		targets = append(targets, canonicalPath(f))
	}
	sort.Strings(targets)

	var queries []string
	for _, r := range selected {
		queries = append(queries, r.queries...)
	}
	queries = append(queries, infoQueries...)
	args := []string{"deduce"}
	args = append(args, options.Workspace.RawFilesAndFolders()...)
	args = append(args, "--quiet", "--program", "-")
	for _, q := range queries {
		args = append(args, "--query", q)
	}
	e.EmitLogEvent(engineapi.LogLevelFine, getMessage("LoggingAerCommand", formatCommand(e.config.AerCommand, args)))
	stdout, stderr, err := e.runner.Run(ctx, e.config.AerCommand, args, []byte(program(targets)))
	if err != nil {
		return empty, commandError(ctx, e.config.AerCommand, args, stderr, err)
	}
	if text := strings.TrimSpace(string(stderr)); text != "" {
		e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("AerStdErr", text))
	}
	e.EmitRunRulesProgressEvent(90, "")

	results, err := parseMangleOutput(string(stdout))
	if err != nil {
		return empty, errors.New(getMessage("UnparsableAerOutput", err.Error()))
	}
	d, err := newDeduced(results, files)
	if err != nil {
		return empty, errors.New(getMessage("UnparsableAerOutput", err.Error()))
	}
	var violations []engineapi.Violation
	for _, r := range selected {
		violations = append(violations, r.convert(d, e)...)
	}
	sortViolations(violations)
	if violations == nil {
		violations = []engineapi.Violation{}
	}
	e.EmitRunRulesProgressEvent(100, "")
	return engineapi.EngineRunResults{Violations: violations}, nil
}

// warnIfWorkspaceIncomplete logs a warning for each folder that holds
// relevant files the workspace leaves out, as upstream does.
func (e *Engine) warnIfWorkspaceIncomplete(workspace *engineapi.Workspace) error {
	relevant, err := e.relevantWorkspaceFiles(workspace)
	if err != nil {
		return err
	}
	counts := map[string]int{}
	var dirs []string
	for _, f := range relevant {
		dir := filepath.Dir(f)
		if _, ok := counts[dir]; !ok {
			dirs = append(dirs, dir)
		}
		counts[dir]++
	}
	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		all := 0
		for _, entry := range entries {
			if hasExtension(entry.Name(), relevantFileExtensions) {
				all++
			}
		}
		if all != counts[dir] {
			e.EmitLogEvent(engineapi.LogLevelWarn, getMessage("WorkspaceAppearsIncomplete", all-counts[dir], dir))
		}
	}
	return nil
}

func uniqueStrings(values []string) []string {
	seen := map[string]bool{}
	var result []string
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			result = append(result, v)
		}
	}
	return result
}

func sortViolations(violations []engineapi.Violation) {
	key := func(v engineapi.Violation) string {
		var b strings.Builder
		b.WriteString(v.RuleName)
		for _, l := range v.CodeLocations {
			fmt.Fprintf(&b, "\x00%s\x00%09d\x00%09d", l.File, l.StartLine, l.StartColumn)
		}
		b.WriteString("\x00" + v.Message)
		return b.String()
	}
	sort.SliceStable(violations, func(i, j int) bool { return key(violations[i]) < key(violations[j]) })
}
