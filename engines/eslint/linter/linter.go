// Package linter is a port of the core of ESLint 9.39.5's Linter
// (lib/linter): parsing a file with skyfire's ESTree parser, the
// SourceCode and token store of the file, running rules through the
// selectors of their listeners, directive comments, reports with fixes and
// suggestions, and disable directives.
//
// Scope analysis comes from engines/eslint/scope and code path analysis
// from engines/eslint/codepath; Linter.AnalyzeScope and
// Linter.TraversalSteps replace them.
package linter

import (
	"errors"
	"fmt"
	"runtime/debug"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// ConfiguredRule is a rule of a configuration with its severity (0 off, 1
// warn, 2 error) and its options, with the rule's default options already
// merged as ESLint's config normalization does.
type ConfiguredRule struct {
	ID       string
	Severity int
	Options  []any
}

// Config is the configuration of a file, as ESLint's calculated config.
type Config struct {
	// Rules are the configured rules in configuration order.
	Rules           []ConfiguredRule
	Settings        map[string]any
	LanguageOptions LanguageOptions
	// NoInlineConfig is linterOptions.noInlineConfig.
	NoInlineConfig bool
	// ReportUnusedDisableDirectives is "off", "warn" or "error".
	ReportUnusedDisableDirectives string
	// ReportUnusedInlineConfigs is "off", "warn" or "error".
	ReportUnusedInlineConfigs string
	// RuleDefinition returns the definition of a rule of the plugins of
	// the configuration, or nil when there is no such rule. Rules can be
	// defined without being configured.
	RuleDefinition func(ruleID string) *Rule
}

// VerifyOptions are the options of a verification.
type VerifyOptions struct {
	Filename         string
	PhysicalFilename string
	// AllowInlineConfig false ignores directive comments.
	DisallowInlineConfig bool
	// RuleFilter decides which configured rules run.
	RuleFilter   func(ruleID string, severity int) bool
	DisableFixes bool
	// OnSourceCode is called after a successful parse, before rules run.
	OnSourceCode func(*SourceCode)
}

// Linter runs rules on files.
type Linter struct {
	// Cwd is the working directory rules see.
	Cwd string
	// AnalyzeScope runs scope analysis on a tree; nil selects the package's
	// AnalyzeScope.
	AnalyzeScope func(program *ast.Program, options *LanguageOptions) (*scope.ScopeManager, error)
	// TraversalSteps returns the traversal steps of a tree with code path
	// events. When nil, CodePathSteps gives them.
	TraversalSteps func(program *ast.Program) []Step
}

// Result is the result of verifying a file.
type Result struct {
	// Messages are the problems that are not suppressed, sorted by
	// location.
	Messages []Message
	// SuppressedMessages are the problems that directives suppress.
	SuppressedMessages []Message
	// SourceCode is nil when the file could not be parsed.
	SourceCode *SourceCode
}

// RuleError is an error that a rule or the traversal raised, which ESLint
// throws out of Linter#verify.
type RuleError struct {
	Message string
	RuleID  string
	Cause   any
	Stack   string
}

func (e *RuleError) Error() string { return e.Message }

var shebangReplacement = shebangPattern

// Parse parses text with skyfire as ESLint's JavaScript language parses a
// file: a leading #! line is turned into a line comment first.
func Parse(text string, options estree.Options) (*ast.Program, *estree.Error) {
	toParse := text
	if loc := shebangReplacement.FindStringIndex(text); loc != nil {
		toParse = "//" + text[2:]
	}
	program, err := estree.Parse(toParse, options)
	if err != nil {
		var perr *estree.Error
		if errors.As(err, &perr) {
			return nil, perr
		}
		return nil, &estree.Error{Message: err.Error()}
	}
	return program, nil
}

// Verify lints a text with a configuration, as ESLint's Linter#verify with
// a flat configuration and no processor. A problem of the file, such as a
// parsing error, is a message; an error that a rule throws is returned as
// a *RuleError.
func (l *Linter) Verify(text string, config *Config, options VerifyOptions) (result *Result, err error) {
	hasBOM := strings.HasPrefix(text, "\uFEFF")
	if hasBOM {
		text = text[len("\uFEFF"):]
	}
	filename := options.Filename
	if filename == "" {
		filename = "<input>"
	}
	physicalFilename := options.PhysicalFilename
	if physicalFilename == "" {
		physicalFilename = filename
	}

	program, perr := Parse(text, config.LanguageOptions.Parser)
	if perr != nil {
		return &Result{Messages: []Message{{
			Fatal:    true,
			Severity: 2,
			Message:  "Parsing error: " + strings.TrimSpace(perr.Message),
			Line:     perr.Line,
			Column:   perr.Column16,
		}}}, nil
	}

	flavor := config.LanguageOptions.Parser.Flavor
	if flavor == estree.FlavorDefault {
		flavor = estree.FlavorESTree
		if config.LanguageOptions.Parser.TypeScript {
			flavor = estree.FlavorTSESTree
		}
	}
	sc := NewSourceCode(text, program, SourceCodeOptions{HasBOM: hasBOM, Steps: l.TraversalSteps, Flavor: flavor})
	analyze := l.AnalyzeScope
	if analyze == nil {
		analyze = AnalyzeScope
	}
	manager, err := analyze(program, &config.LanguageOptions)
	if err != nil {
		return nil, err
	}
	sc.scopeManager = manager

	defer func() {
		if r := recover(); r != nil {
			result, err = nil, toRuleError(r, filename, sc)
		}
	}()

	ruleMapper := config.RuleDefinition
	if ruleMapper == nil {
		ruleMapper = func(string) *Rule { return nil }
	}
	report := &fileReport{ruleMapper: ruleMapper, sourceCode: sc, disableFixes: options.DisableFixes}

	sc.ApplyLanguageOptions(&config.LanguageOptions)

	allowInlineConfig := !options.DisallowInlineConfig
	warnInlineConfig := config.NoInlineConfig && allowInlineConfig
	inlineRules := map[string]ConfiguredRule{}
	var inlineOrder []string
	if allowInlineConfig {
		if warnInlineConfig {
			for _, node := range sc.GetInlineConfigNodes() {
				loc := node.Loc
				report.addWarning(lintingProblem{
					message: "'" + sc.Slice(node.Range[0], node.Range[1]) + "' has no effect because you have 'noInlineConfig' setting in your config.",
					loc:     &loc,
				})
			}
		} else {
			configs, problems := sc.ApplyInlineConfig()
			for _, p := range problems {
				loc := p.Loc
				report.addFatal(lintingProblem{ruleID: p.RuleID, message: p.Message, loc: &loc})
			}
			for _, inline := range configs {
				loc := inline.Loc
				for _, entry := range inline.Rules {
					ruleID := entry.Key
					rule := ruleMapper(ruleID)
					if rule == nil {
						report.addError(lintingProblem{ruleID: ruleID, loc: &loc})
						continue
					}
					if _, ok := inlineRules[ruleID]; ok {
						report.addError(lintingProblem{
							message: "Rule \"" + ruleID + "\" is already configured by another configuration comment in the preceding code. This configuration is ignored.",
							loc:     &loc,
						})
						continue
					}
					configured, problem := inlineRuleConfig(config, rule, ruleID, entry.Value)
					if problem != "" {
						report.addError(lintingProblem{ruleID: ruleID, message: problem, loc: &loc})
						continue
					}
					if config.ReportUnusedInlineConfigs != "" && config.ReportUnusedInlineConfigs != "off" {
						addProblemIfSameSeverityAndOptions(config, &loc, report, ruleID, configured, entry.Value, config.ReportUnusedInlineConfigs)
					}
					inlineRules[ruleID] = configured
					inlineOrder = append(inlineOrder, ruleID)
				}
			}
		}
	}

	var directives []*disableDirective
	if allowInlineConfig && !warnInlineConfig {
		disable, problems := sc.GetDisableDirectives()
		for _, p := range problems {
			loc := p.Loc
			report.addError(lintingProblem{ruleID: p.RuleID, message: p.Message, loc: &loc})
		}
		for _, d := range disable {
			directives = append(directives, createDisableDirectives(d, ruleMapper, report)...)
		}
	}

	// Object.assign({}, config.rules, inlineRules): inline entries replace
	// configured ones in place and new ones go at the end.
	configuredRules := make([]ConfiguredRule, 0, len(config.Rules)+len(inlineOrder))
	seen := map[string]bool{}
	for _, r := range config.Rules {
		if inline, ok := inlineRules[r.ID]; ok {
			r = inline
		}
		seen[r.ID] = true
		configuredRules = append(configuredRules, r)
	}
	for _, id := range inlineOrder {
		if !seen[id] {
			configuredRules = append(configuredRules, inlineRules[id])
		}
	}

	if err := sc.Finalize(); err != nil {
		return nil, err
	}
	if options.OnSourceCode != nil {
		options.OnSourceCode(sc)
	}

	ruleFilter := options.RuleFilter
	if ruleFilter == nil {
		ruleFilter = func(string, int) bool { return true }
	}
	if err := l.runRules(sc, configuredRules, ruleMapper, config, filename, physicalFilename, ruleFilter, report); err != nil {
		return nil, err
	}

	problems := make([]*Message, len(report.messages))
	for i := range report.messages {
		problems[i] = &report.messages[i]
	}
	sort.SliceStable(problems, func(i, j int) bool {
		return compareLocations(problems[i].Line, problems[i].Column, problems[j].Line, problems[j].Column) < 0
	})
	reportUnused := config.ReportUnusedDisableDirectives
	if reportUnused == "" {
		reportUnused = "off"
	}
	final := applyDisableDirectives(sc, directives, problems, options.DisableFixes, reportUnused, configuredRules, ruleFilter)
	result = &Result{SourceCode: sc, Messages: []Message{}, SuppressedMessages: []Message{}}
	for _, m := range final {
		if m.Suppressions != nil {
			result.SuppressedMessages = append(result.SuppressedMessages, *m)
		} else {
			result.Messages = append(result.Messages, *m)
		}
	}
	return result, nil
}

// inlineRuleConfig computes the configuration of a rule that an /* eslint
// */ comment configures, or returns the problem of the comment.
func inlineRuleConfig(config *Config, rule *Rule, ruleID string, value any) (ConfiguredRule, string) {
	inline, ok := value.([]any)
	if !ok {
		inline = []any{value}
	}
	if len(inline) == 0 || !IsValidSeverity(inline[0]) {
		return ConfiguredRule{}, "Inline configuration for rule \"" + ruleID + "\" is invalid:\n\tExpected severity of \"off\", 0, \"warn\", 1, \"error\", or 2. You passed \"" + jsString(value) + "\".\n"
	}
	severity := severityNumber(inline[0])
	var options []any
	existing, configured := configuredRule(config, ruleID)
	if len(inline) == 1 && configured {
		// A comment with only a severity keeps the configured options.
		options = existing.Options
	} else {
		options = DeepMergeArrays(rule.Meta.DefaultOptions, toOptionValues(inline[1:]))
	}
	return ConfiguredRule{ID: ruleID, Severity: severity, Options: options}, ""
}

func configuredRule(config *Config, ruleID string) (ConfiguredRule, bool) {
	for _, r := range config.Rules {
		if r.ID == ruleID {
			return r, true
		}
	}
	return ConfiguredRule{}, false
}

func severityNumber(v any) int {
	switch x := v.(type) {
	case float64:
		return int(x)
	case int:
		return x
	case string:
		switch x {
		case "warn":
			return 1
		case "error":
			return 2
		}
	}
	return 0
}

func severityString(n int) string {
	switch n {
	case 1:
		return "warn"
	case 2:
		return "error"
	}
	return "off"
}

// addProblemIfSameSeverityAndOptions reports an inline configuration that
// does not change the configured severity and options.
func addProblemIfSameSeverityAndOptions(config *Config, loc *ast.SourceLocation, report *fileReport, ruleID string, configured ConfiguredRule, inlineValue any, severity string) {
	existing, ok := configuredRule(config, ruleID)
	existingSeverity := "off"
	if ok {
		existingSeverity = severityString(existing.Severity)
	}
	if existingSeverity != severityString(configured.Severity) {
		return
	}
	alreadyConfigured := "is not enabled so can't be turned off"
	if ok {
		alreadyConfigured = "is already configured to '" + existingSeverity + "'"
	}
	inlineLength := 1
	if list, isList := inlineValue.([]any); isList {
		inlineLength = len(list)
	}
	var message string
	switch {
	case (ok && len(existing.Options) == 0 && len(configured.Options) == 0) || existingSeverity == "off":
		message = "Unused inline config ('" + ruleID + "' " + alreadyConfigured + ")."
	case !containsDifferentProperty(configured.Options, existing.Options):
		if inlineLength == 1 {
			message = "Unused inline config ('" + ruleID + "' " + alreadyConfigured + ")."
		} else {
			message = "Unused inline config ('" + ruleID + "' " + alreadyConfigured + " with the same options)."
		}
	}
	if message == "" {
		return
	}
	switch severity {
	case "warn", "1":
		report.addWarning(lintingProblem{message: message, loc: loc})
	case "error", "2":
		report.addError(lintingProblem{message: message, loc: loc})
	}
}

func (l *Linter) runRules(sc *SourceCode, configuredRules []ConfiguredRule, ruleMapper func(string) *Rule, config *Config,
	filename, physicalFilename string, ruleFilter func(string, int) bool, report *fileReport) error {
	v := newVisitor()
	steps := sc.Traverse()
	parserOptions := config.LanguageOptions.ParserOptions
	if parserOptions == nil {
		parserOptions = map[string]any{}
	}
	settings := config.Settings
	if settings == nil {
		settings = map[string]any{}
	}
	for _, configured := range configuredRules {
		ruleID, severity := configured.ID, configured.Severity
		if severity == 0 || !ruleFilter(ruleID, severity) {
			continue
		}
		rule := ruleMapper(ruleID)
		if rule == nil {
			report.addError(lintingProblem{ruleID: ruleID})
			continue
		}
		ctx := &RuleContext{
			ID:               ruleID,
			Options:          configured.Options,
			Settings:         settings,
			LanguageOptions:  &config.LanguageOptions,
			ParserOptions:    parserOptions,
			Filename:         filename,
			PhysicalFilename: physicalFilename,
			Cwd:              l.Cwd,
			SourceCode:       sc,
		}
		if ctx.Options == nil {
			ctx.Options = []any{}
		}
		ctx.report = func(d ReportDescriptor) {
			problem := report.addRuleMessage(ruleID, severity, d)
			if problem.Fix != nil && rule.Meta.Fixable == "" {
				panic(errors.New("Fixable rules must set the `meta.fixable` property to \"code\" or \"whitespace\"."))
			}
			if len(problem.Suggestions) > 0 && !rule.Meta.HasSuggestions {
				panic(errors.New("Rules with suggestions must set the `meta.hasSuggestions` property to `true`."))
			}
		}
		listeners := createRuleListeners(rule, ctx)
		if listeners == nil {
			return &RuleError{Message: "The create() function for rule '" + ruleID + "' did not return an object.", RuleID: ruleID}
		}
		// The order in which a rule's listeners are added does not change
		// the order of the calls: selectors are sorted by specificity and
		// then by their text.
		names := make([]string, 0, len(listeners))
		for name := range listeners {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			listener := listeners[name]
			if err := validateListener(ruleID, name, listener); err != nil {
				return err
			}
			v.add(name, ruleListener{ruleID: ruleID, f: listener}.call)
		}
	}
	return traverse(sc, v, steps)
}

type ruleListener struct {
	ruleID string
	f      any
}

// ruleErrorPanic is a panic in a listener, with the rule that raised it.
type ruleErrorPanic struct {
	ruleID string
	err    any
	stack  string
}

func (l ruleListener) call(args ...any) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(ruleErrorPanic); ok {
				panic(r)
			}
			panic(ruleErrorPanic{ruleID: l.ruleID, err: r, stack: string(debug.Stack())})
		}
	}()
	callListener(l.f, args)
}

func createRuleListeners(rule *Rule, ctx *RuleContext) (listeners Listeners) {
	defer func() {
		if r := recover(); r != nil {
			// ESLint does not name the rule of an error in create() in the
			// "Rule:" line.
			panic(fmt.Errorf("Error while loading rule '%s': %s", ctx.ID, panicMessage(r)))
		}
	}()
	return rule.Create(ctx)
}

func panicMessage(r any) string {
	switch x := r.(type) {
	case error:
		return x.Error()
	case string:
		return x
	}
	return fmt.Sprint(r)
}

// toRuleError builds the error ESLint throws for an exception during
// linting: the message, "Occurred while linting <file>:<line>" and the
// rule.
func toRuleError(r any, filename string, sc *SourceCode) *RuleError {
	var currentNode ast.Node
	if te, ok := r.(traversalError); ok {
		currentNode = te.currentNode
		r = te.err
	}
	ruleID, stack := "", ""
	if rp, ok := r.(ruleErrorPanic); ok {
		ruleID, stack = rp.ruleID, rp.stack
		r = rp.err
	}
	message := panicMessage(r) + "\nOccurred while linting " + filename
	if currentNode != nil {
		message += fmt.Sprintf(":%d", currentNode.GetLoc().Start.Line)
	}
	if ruleID != "" {
		message += "\nRule: \"" + ruleID + "\""
	}
	return &RuleError{Message: message, RuleID: ruleID, Cause: r, Stack: stack}
}
