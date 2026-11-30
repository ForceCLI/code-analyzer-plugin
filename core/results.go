package core

import (
	"errors"
	"io"
	"os"
	"path/filepath"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// CoreVersion is the version of code-analyzer-core this package is a port
// of.  It is reported in the results as the version of "code-analyzer".
const CoreVersion = "0.53.0"

// CodeLocation is a range of code in a file.  Lines and columns start at 1.
// The location of a violation that code analyzer reports for a failed engine
// has no file, lines or columns; only a comment.
type CodeLocation struct {
	file        string
	startLine   *int
	startColumn *int
	endLine     *int
	endColumn   *int
	comment     string
}

func newCodeLocation(apiLocation engineapi.CodeLocation) CodeLocation {
	location := CodeLocation{
		file:        toAbsolutePath(apiLocation.File),
		startLine:   engineapi.Int(apiLocation.StartLine),
		startColumn: engineapi.Int(apiLocation.StartColumn),
		comment:     apiLocation.Comment,
	}
	if apiLocation.EndLine != nil {
		location.endLine = engineapi.Int(*apiLocation.EndLine)
		if apiLocation.EndColumn != nil {
			location.endColumn = engineapi.Int(*apiLocation.EndColumn)
		}
	}
	return location
}

// undefinedCodeLocation is the location of violations that have no code
// location.
func undefinedCodeLocation() CodeLocation {
	return CodeLocation{comment: getMessage("UndefinedCodeLocationComment")}
}

// File returns the absolute path of the file; empty when the location has
// no file.
func (l CodeLocation) File() string { return l.file }

// StartLine returns the first line; nil when undefined.
func (l CodeLocation) StartLine() *int { return l.startLine }

// StartColumn returns the column on the first line; nil when undefined.
func (l CodeLocation) StartColumn() *int { return l.startColumn }

// EndLine returns the last line; nil when undefined.
func (l CodeLocation) EndLine() *int { return l.endLine }

// EndColumn returns the column on the last line; nil when undefined, which
// it always is when EndLine is undefined.
func (l CodeLocation) EndColumn() *int { return l.endColumn }

// Comment returns context about the location; empty when absent.
func (l CodeLocation) Comment() string { return l.comment }

// Fix is a replacement of the code at a location that resolves a violation.
type Fix struct {
	location  CodeLocation
	fixedCode string
}

// Location returns the location of the code to replace.
func (f Fix) Location() CodeLocation { return f.location }

// FixedCode returns the replacement code.
func (f Fix) FixedCode() string { return f.fixedCode }

// Suggestion is advice about the code at a location.
type Suggestion struct {
	location CodeLocation
	message  string
}

// Location returns the location the suggestion is about.
func (s Suggestion) Location() CodeLocation { return s.location }

// Message returns the suggested change.
func (s Suggestion) Message() string { return s.message }

// Violation is one finding of a rule.
type Violation struct {
	rule                 *Rule
	message              string
	codeLocations        []CodeLocation
	primaryLocationIndex int
	resourceURLs         []string
	fixes                []Fix
	suggestions          []Suggestion
}

func newViolation(apiViolation engineapi.Violation, rule *Rule) *Violation {
	violation := &Violation{
		rule:                 rule,
		message:              apiViolation.Message,
		primaryLocationIndex: apiViolation.PrimaryLocationIndex,
		fixes:                []Fix{},
		suggestions:          []Suggestion{},
	}
	violation.codeLocations = make([]CodeLocation, len(apiViolation.CodeLocations))
	for i, l := range apiViolation.CodeLocations {
		violation.codeLocations[i] = newCodeLocation(l)
	}
	urls := append([]string{}, rule.ResourceURLs()...)
	if apiViolation.ResourceURLs != nil {
		ruleURLs := rule.ResourceURLs()
		for _, url := range apiViolation.ResourceURLs {
			if !containsString(ruleURLs, url) {
				urls = append(urls, url)
			}
		}
	}
	violation.resourceURLs = urls
	for _, f := range apiViolation.Fixes {
		violation.fixes = append(violation.fixes, Fix{location: newCodeLocation(f.Location), fixedCode: f.FixedCode})
	}
	for _, s := range apiViolation.Suggestions {
		violation.suggestions = append(violation.suggestions, Suggestion{location: newCodeLocation(s.Location), message: s.Message})
	}
	return violation
}

// errorStack returns the text JavaScript's Error.stack begins with.  Go
// errors carry no stack, so the stack frames that upstream includes are
// absent.
func errorStack(err error) string {
	return "Error: " + err.Error()
}

func newLocationlessViolation(rule *Rule, message string) *Violation {
	return &Violation{
		rule:          rule,
		message:       message,
		codeLocations: []CodeLocation{undefinedCodeLocation()},
		resourceURLs:  []string{},
		fixes:         []Fix{},
		suggestions:   []Suggestion{},
	}
}

func newUnexpectedEngineErrorViolation(engineName string, err error) *Violation {
	return newLocationlessViolation(newUnexpectedEngineErrorRule(engineName),
		getMessage("UnexpectedEngineErrorViolationMessage", engineName, errorStack(err)))
}

func newUninstantiableEngineErrorViolation(engineName string, err error) *Violation {
	return newLocationlessViolation(newUninstantiableEngineErrorRule(engineName),
		getMessage("UninstantiableEngineErrorViolationMessage", engineName, errorStack(err)))
}

// Rule returns the rule that was violated.
func (v *Violation) Rule() *Rule { return v.rule }

// Message returns the violation message.
func (v *Violation) Message() string { return v.message }

// CodeLocations returns the locations of the violation; there is at least
// one.
func (v *Violation) CodeLocations() []CodeLocation { return v.codeLocations }

// PrimaryLocation returns the main location of the violation.
func (v *Violation) PrimaryLocation() CodeLocation {
	return v.codeLocations[v.primaryLocationIndex]
}

// PrimaryLocationIndex returns the index of the primary location in
// CodeLocations.
func (v *Violation) PrimaryLocationIndex() int { return v.primaryLocationIndex }

// ResourceURLs returns the rule's URLs followed by the violation's own URLs
// that the rule does not already list.
func (v *Violation) ResourceURLs() []string { return v.resourceURLs }

// Fixes returns the fixes that resolve the violation; empty when there are
// none.
func (v *Violation) Fixes() []Fix { return v.fixes }

// Suggestions returns advice for resolving the violation; empty when there
// is none.
func (v *Violation) Suggestions() []Suggestion { return v.suggestions }

// EngineRunResults are the results of one engine's run.
type EngineRunResults struct {
	engineName    string
	engineVersion string
	violations    []*Violation
	insights      *engineapi.ConfigObject
}

// NewEngineRunResults converts the results an engine returned.  Each
// violation's rule must be in the selection.
func NewEngineRunResults(engineName, engineVersion string, apiResults engineapi.EngineRunResults, selection *RuleSelection) (*EngineRunResults, error) {
	results := &EngineRunResults{
		engineName:    engineName,
		engineVersion: engineVersion,
		violations:    make([]*Violation, 0, len(apiResults.Violations)),
		insights:      apiResults.Insights,
	}
	for _, v := range apiResults.Violations {
		rule, err := selection.Rule(engineName, v.RuleName)
		if err != nil {
			return nil, err
		}
		results.violations = append(results.violations, newViolation(v, rule))
	}
	return results, nil
}

func newErroneousEngineRunResults(engineName, engineVersion string, violation *Violation) *EngineRunResults {
	return &EngineRunResults{engineName: engineName, engineVersion: engineVersion, violations: []*Violation{violation}}
}

func newUninstantiableEngineRunResults(engineName string, err error) *EngineRunResults {
	return newErroneousEngineRunResults(engineName, "unknown", newUninstantiableEngineErrorViolation(engineName, err))
}

func newUnexpectedErrorEngineRunResults(engineName, engineVersion string, err error) *EngineRunResults {
	return newErroneousEngineRunResults(engineName, engineVersion, newUnexpectedEngineErrorViolation(engineName, err))
}

// withViolations returns a copy of the results with other violations.
func (r *EngineRunResults) withViolations(violations []*Violation) *EngineRunResults {
	return &EngineRunResults{engineName: r.engineName, engineVersion: r.engineVersion, violations: violations, insights: r.insights}
}

// EngineName returns the name of the engine.
func (r *EngineRunResults) EngineName() string { return r.engineName }

// EngineVersion returns the version of the engine; "unknown" when the engine
// could not be created.
func (r *EngineRunResults) EngineVersion() string { return r.engineVersion }

// ViolationCount returns the number of violations.
func (r *EngineRunResults) ViolationCount() int { return len(r.violations) }

// ViolationCountOfSeverity returns the number of violations of rules with
// the given severity.
func (r *EngineRunResults) ViolationCountOfSeverity(severity SeverityLevel) int {
	count := 0
	for _, v := range r.violations {
		if v.Rule().SeverityLevel() == severity {
			count++
		}
	}
	return count
}

// Violations returns the violations.
func (r *EngineRunResults) Violations() []*Violation { return r.violations }

// Insights returns the data the engine gave about its run; nil when it
// gave none.
func (r *EngineRunResults) Insights() *engineapi.ConfigObject { return r.insights }

// RunResults are the results of a run of all the selected engines.
type RunResults struct {
	clock       engineapi.Clock
	runDir      string
	engineNames []string
	engines     map[string]*EngineRunResults
}

// NewRunResults returns empty results.  clock is used for the timestamp of
// the HTML format; the system clock when nil.  runDir is the folder file
// paths are made relative to in the output formats; the current directory
// followed by a separator when empty.
func NewRunResults(clock engineapi.Clock, runDir string) *RunResults {
	if clock == nil {
		clock = engineapi.RealClock{}
	}
	if runDir == "" {
		cwd, _ := os.Getwd()
		runDir = cwd + string(filepath.Separator)
	}
	return &RunResults{clock: clock, runDir: runDir, engines: map[string]*EngineRunResults{}}
}

// AddEngineRunResults adds or replaces the results of an engine.
func (r *RunResults) AddEngineRunResults(results *EngineRunResults) {
	if _, ok := r.engines[results.EngineName()]; !ok {
		r.engineNames = append(r.engineNames, results.EngineName())
	}
	r.engines[results.EngineName()] = results
}

// RunDirectory returns the folder the run happened in, with a trailing
// separator.
func (r *RunResults) RunDirectory() string { return r.runDir }

// CoreVersion returns the version of code analyzer core.
func (r *RunResults) CoreVersion() string { return CoreVersion }

// ViolationCount returns the number of violations of all engines.
func (r *RunResults) ViolationCount() int {
	count := 0
	for _, name := range r.engineNames {
		count += r.engines[name].ViolationCount()
	}
	return count
}

// ViolationCountOfSeverity returns the number of violations of all engines
// whose rules have the given severity.
func (r *RunResults) ViolationCountOfSeverity(severity SeverityLevel) int {
	count := 0
	for _, name := range r.engineNames {
		count += r.engines[name].ViolationCountOfSeverity(severity)
	}
	return count
}

// Violations returns the violations of all engines, engine by engine.
func (r *RunResults) Violations() []*Violation {
	violations := []*Violation{}
	for _, name := range r.engineNames {
		violations = append(violations, r.engines[name].Violations()...)
	}
	return violations
}

// EngineNames returns the names of the engines that ran.
func (r *RunResults) EngineNames() []string {
	return append([]string{}, r.engineNames...)
}

// EngineRunResults returns the results of an engine.
func (r *RunResults) EngineRunResults(engineName string) (*EngineRunResults, error) {
	results, ok := r.engines[engineName]
	if !ok {
		return nil, errors.New(getMessage("EngineRunResultsMissing", engineName))
	}
	return results, nil
}

// EngineInsights returns the insights of an engine; nil when it gave none
// or did not run.
func (r *RunResults) EngineInsights(engineName string) *engineapi.ConfigObject {
	if results, ok := r.engines[engineName]; ok {
		return results.Insights()
	}
	return nil
}

// ToFormattedOutput writes the results in the given format.
func (r *RunResults) ToFormattedOutput(format OutputFormat) (string, error) {
	switch format {
	case OutputFormatCSV:
		return formatResultsCSV(r), nil
	case OutputFormatJSON:
		return formatResultsJSON(r), nil
	case OutputFormatXML:
		return formatResultsXML(r)
	case OutputFormatHTML:
		return formatResultsHTML(r, r.clock), nil
	case OutputFormatSARIF:
		return formatResultsSARIF(r), nil
	}
	return "", unsupportedOutputFormat(format)
}

// WriteFormattedOutput writes the results in the given format to w. The
// JSON format is written as it is produced, so that the text of a run
// with millions of violations is not held in memory; the other formats
// are written as ToFormattedOutput returns them.
func (r *RunResults) WriteFormattedOutput(w io.Writer, format OutputFormat) error {
	if format == OutputFormatJSON {
		return writeResultsJSON(w, r)
	}
	output, err := r.ToFormattedOutput(format)
	if err != nil {
		return err
	}
	_, err = io.WriteString(w, output)
	return err
}
