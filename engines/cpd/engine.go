package cpd

import (
	"context"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd"
)

// ruleNamePrefix is RULE_NAME_PREFIX.
const ruleNamePrefix = "DetectCopyPasteFor"

// resourceURL is the resource of every rule.
const resourceURL = "https://docs.pmd-code.org/latest/pmd_userdocs_cpd.html#refactoring-duplicates"

// lexers are the token streams that the port builds, by language.
var lexers = map[string]lexer{
	LanguageApex:        apexLexer{},
	LanguageHTML:        htmlLexer{},
	LanguageJavaScript:  ecmascriptLexer{},
	LanguageTypeScript:  typescriptLexer{},
	LanguageVisualforce: visualforceLexer{},
	LanguageXML:         xmlLexer{},
}

// Engine is the cpd engine (CpdEngine).
type Engine struct {
	engineapi.EventEmitter
	config        Config
	extToLanguage map[string]string

	mu       sync.Mutex
	liaisons map[string]*workspaceLiaison
}

// NewEngine creates the cpd engine with a resolved configuration.
func NewEngine(config Config) *Engine {
	return &Engine{
		config:        config,
		extToLanguage: pmd.ExtensionToLanguage(config.FileExtensions),
		liaisons:      map[string]*workspaceLiaison{},
	}
}

func (e *Engine) Name() string {
	return EngineName
}

func (e *Engine) EngineVersion(context.Context) (string, error) {
	return EngineVersion, nil
}

// Config returns the configuration of the engine.
func (e *Engine) Config() Config {
	return e.config
}

// DescribeRules returns one rule for each selected language that has files
// in the workspace (each selected language when there is no workspace).
func (e *Engine) DescribeRules(_ context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	liaison := e.workspaceLiaison(options.Workspace)
	e.EmitDescribeRulesProgressEvent(33)
	languages, err := liaison.relevantLanguages()
	if err != nil {
		return nil, err
	}
	descriptions := make([]engineapi.RuleDescription, len(languages))
	for i, language := range languages {
		descriptions[i] = createRuleForLanguage(language)
	}
	e.EmitDescribeRulesProgressEvent(100)
	return descriptions, nil
}

// createRuleForLanguage is createRuleForLanguage.  Only the programming
// languages are recommended.
func createRuleForLanguage(language string) engineapi.RuleDescription {
	var tags []string
	switch language {
	case LanguageApex, LanguageJavaScript, LanguageTypeScript, LanguageVisualforce:
		tags = append(tags, engineapi.TagRecommended)
	}
	tags = append(tags, engineapi.TagDesign, makeFirstCharUpperCase(language))
	return engineapi.RuleDescription{
		Name:          ruleNameForLanguage(language),
		SeverityLevel: engineapi.SeverityInfo,
		Tags:          tags,
		Description:   getMessage("DetectCopyPasteForLanguageRuleDescription", language),
		ResourceURLs:  []string{resourceURL},
	}
}

func ruleNameForLanguage(language string) string {
	return ruleNamePrefix + makeFirstCharUpperCase(language)
}

func makeFirstCharUpperCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// languageFromRuleName is getLanguageFromRuleName.
func languageFromRuleName(ruleName string) (string, error) {
	language := strings.ToLower(ruleName[min(len(ruleName), len(ruleNamePrefix)):])
	if !slices.Contains(availableLanguages, language) {
		languagesJSON, _ := engineapi.MarshalJSONNoEscape(availableLanguages)
		return "", fmt.Errorf("Unexpected error: The rule '%s' does not map to a supported CPD language: %s", ruleName, languagesJSON)
	}
	return language, nil
}

// toCpdLanguageID converts javascript to CPD's id, ecmascript.
func toCpdLanguageID(language string) string {
	if language == LanguageJavaScript {
		return "ecmascript"
	}
	return language
}

// RunRules runs CPD for the languages of the selected rules on the files
// of each language, and reports each match as a violation.
func (e *Engine) RunRules(_ context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	empty := engineapi.EngineRunResults{Violations: []engineapi.Violation{}}
	liaison := e.workspaceLiaison(options.Workspace)
	languageFiles, err := liaison.relevantLanguageToFiles()
	if err != nil {
		return empty, err
	}
	e.EmitRunRulesProgressEvent(2, "")

	var languages []string
	for _, name := range ruleNames {
		language, err := languageFromRuleName(name)
		if err != nil {
			return empty, err
		}
		if !slices.Contains(languages, language) {
			languages = append(languages, language)
		}
	}
	var runs []languageRun
	for _, language := range languages {
		files := languageFiles[language]
		if len(files) == 0 {
			continue
		}
		runs = append(runs, languageRun{cpdLanguage: toCpdLanguageID(language), files: files,
			minimumTokens: e.config.MinimumTokens[language], lexer: lexers[language]})
	}
	if len(runs) == 0 {
		e.EmitRunRulesProgressEvent(100, "")
		return empty, nil
	}

	e.EmitRunRulesProgressEvent(5, "")
	emitProgress := func(inner float64) {
		e.EmitRunRulesProgressEvent(5+93*(inner/100), "")
	}
	emitProgress(5)
	emitProgress(10)
	results := e.runCPD(runs, func(percent float64) {
		emitProgress(10 + 80*(percent/100))
	})
	emitProgress(95)
	emitProgress(100)

	violations := []engineapi.Violation{}
	for _, cpdLanguage := range javaHashMapOrder(runLanguageIDs(runs)) {
		languageResults, ok := results[cpdLanguage]
		if !ok {
			continue
		}
		language := toLanguage(cpdLanguage)
		for _, m := range languageResults.matches {
			violations = append(violations, toViolation(language, m))
		}
		for _, perr := range languageResults.processingErrors {
			e.EmitLogEvent(engineapi.LogLevelError, getMessage("ProcessingErrorForFile", "CPD", perr.file, engineapi.Indent(perr.message, "    ")))
		}
	}
	e.EmitRunRulesProgressEvent(100, "")
	return engineapi.EngineRunResults{Violations: violations}, nil
}

// runCPD is CpdRunner.run: each language in the order of the run data,
// with the results of the languages that have matches or processing
// errors.
func (e *Engine) runCPD(runs []languageRun, report func(float64)) map[string]languageRunResults {
	counts := make([]int, len(runs))
	for i, run := range runs {
		counts[i] = len(run.files)
	}
	reporter := newProgressReporter(runLanguageIDs(runs), counts, report)
	results := map[string]languageRunResults{}
	for _, run := range runs {
		e.EmitLogEvent(engineapi.LogLevelFine, getMessage("RunningCpdForLanguage", run.cpdLanguage, len(run.files),
			run.minimumTokens, strconv.FormatBool(e.config.SkipDuplicateFiles)))
		listener := &languageListener{reporter: reporter, language: run.cpdLanguage, totalNumFiles: len(run.files)}
		languageResults := runLanguage(run, e.config.SkipDuplicateFiles, listener)
		if len(languageResults.matches) > 0 || len(languageResults.processingErrors) > 0 {
			results[run.cpdLanguage] = languageResults
		}
	}
	return results
}

func runLanguageIDs(runs []languageRun) []string {
	ids := make([]string, len(runs))
	for i, run := range runs {
		ids[i] = run.cpdLanguage
	}
	return ids
}

// toLanguage converts CPD's ecmascript back to javascript.
func toLanguage(cpdLanguage string) string {
	if cpdLanguage == "ecmascript" {
		return LanguageJavaScript
	}
	return cpdLanguage
}

func toViolation(language string, m cpdMatch) engineapi.Violation {
	locations := make([]engineapi.CodeLocation, len(m.blockLocations))
	for i, b := range m.blockLocations {
		locations[i] = engineapi.CodeLocation{
			File:        b.file,
			StartLine:   b.startLine,
			StartColumn: b.startCol,
			EndLine:     engineapi.Int(b.endLine),
			EndColumn:   engineapi.Int(b.endCol),
		}
	}
	return engineapi.Violation{
		RuleName: ruleNameForLanguage(language),
		Message: getMessage("DetectCopyPasteForLanguageViolationMessage", language, m.numBlocks,
			m.numTokensInBlock, m.numNonemptyLinesInBlock),
		PrimaryLocationIndex: 0,
		CodeLocations:        locations,
	}
}

func (e *Engine) workspaceLiaison(workspace *engineapi.Workspace) *workspaceLiaison {
	key := cacheKey(workspace)
	e.mu.Lock()
	defer e.mu.Unlock()
	liaison, ok := e.liaisons[key]
	if !ok {
		liaison = &workspaceLiaison{workspace: workspace, selectedLanguages: e.config.RuleLanguages, extToLanguage: e.extToLanguage}
		e.liaisons[key] = liaison
	}
	return liaison
}

func cacheKey(workspace *engineapi.Workspace) string {
	if workspace != nil {
		return "workspace:" + workspace.ID()
	}
	cwd, _ := os.Getwd()
	return "cwd:" + cwd
}

// workspaceLiaison is WorkspaceLiaison: the targeted files of each rule
// language, found by extension.
type workspaceLiaison struct {
	workspace         *engineapi.Workspace
	selectedLanguages []string
	extToLanguage     map[string]string

	once  sync.Once
	files map[string][]string
	err   error
}

// relevantLanguageToFiles returns the files of each selected language
// that has any.  Without a workspace, every selected language is relevant
// and has no files.
func (w *workspaceLiaison) relevantLanguageToFiles() (map[string][]string, error) {
	w.once.Do(func() {
		w.files = map[string][]string{}
		if w.workspace == nil {
			for _, l := range w.selectedLanguages {
				w.files[l] = []string{}
			}
			return
		}
		targeted, err := w.workspace.TargetedFiles()
		if err != nil {
			w.err = err
			return
		}
		for _, f := range targeted {
			l, ok := w.extToLanguage[strings.ToLower(pmd.NodeExtname(f))]
			if !ok || !slices.Contains(w.selectedLanguages, l) {
				continue
			}
			w.files[l] = append(w.files[l], f)
		}
	})
	return w.files, w.err
}

func (w *workspaceLiaison) relevantLanguages() ([]string, error) {
	files, err := w.relevantLanguageToFiles()
	if err != nil {
		return nil, err
	}
	languages := make([]string, 0, len(files))
	for l := range files {
		languages = append(languages, l)
	}
	engineapi.SortStrings(languages)
	return languages, nil
}
