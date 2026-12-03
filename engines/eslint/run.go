package eslint

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/typeinfo"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// language_options.json is written by generate/extract-language-options.js:
// the language options ESLint computes for each default file extension
// with the base configuration.
//
//go:embed language_options.json
var languageOptionsJSON []byte

type fileLanguageOptions struct {
	EcmaVersion   int            `json:"ecmaVersion"`
	SourceType    string         `json:"sourceType"`
	Parser        string         `json:"parser"`
	ParserOptions map[string]any `json:"parserOptions"`
	GlobalCount   int            `json:"globalCount"`
	Settings      map[string]any `json:"settings"`
}

var loadLanguageOptions = sync.OnceValue(func() map[string]fileLanguageOptions {
	data := map[string]fileLanguageOptions{}
	if err := json.Unmarshal(languageOptionsJSON, &data); err != nil {
		panic("eslint: the embedded language_options.json is invalid: " + err.Error())
	}
	return data
})

// linterRule returns the linter rule of a catalog rule: its metadata from
// the catalog and, when it is ported, its create function. Rules that are
// not ported have no Create; they are still defined, so that directive
// comments that name them are valid, as in ESLint.
func linterRule(info RuleInfo) *linter.Rule {
	rule := &linter.Rule{Meta: linter.RuleMeta{
		Type:           info.Type,
		Fixable:        info.Fixable,
		HasSuggestions: info.HasSuggestions,
		Messages:       info.Messages,
		Schema:         info.Schema,
	}}
	if len(info.DefaultOptions) > 0 {
		var defaults []any
		if err := json.Unmarshal(info.DefaultOptions, &defaults); err == nil && defaults != nil {
			if info.DefaultOptionsInMeta {
				rule.Meta.DefaultOptions = defaults
				rule.Meta.DefaultOptionsJSON = info.DefaultOptions
			} else {
				rule.DefaultOptions = defaults
			}
		}
	}
	if create, ok := rules.Lookup(info.Name); ok {
		rule.Create = create
	}
	return rule
}

var linterRules = sync.OnceValue(func() map[string]*linter.Rule {
	result := map[string]*linter.Rule{}
	for _, info := range loadCatalog().Rules {
		result[info.Name] = linterRule(info)
	}
	return result
})

// LinterRule returns the rule of the catalog with the given name as the
// linter runs it, with its metadata. Rule.Create is nil for rules that are
// not ported.
func LinterRule(name string) (*linter.Rule, bool) {
	rule, ok := linterRules()[name]
	return rule, ok
}

func ruleDefinition(name string) *linter.Rule {
	return linterRules()[name]
}

// isPorted reports whether a rule has a Go implementation.
func isPorted(name string) bool {
	rule, ok := linterRules()[name]
	return ok && rule.Create != nil
}

// fileKind is how the base configuration parses a file.
type fileKind int

const (
	kindOther fileKind = iota
	kindJavaScript
	kindTypeScript
	kindHTML
	kindCSS
)

func (e *Engine) fileKind(file string) fileKind {
	ext := strings.ToLower(filepath.Ext(file))
	for _, candidate := range e.config.FileExtensions.JavaScript {
		if strings.HasSuffix(filepath.Base(file), candidate) || strings.ToLower(candidate) == ext {
			return kindJavaScript
		}
	}
	for _, candidate := range e.config.FileExtensions.TypeScript {
		if strings.HasSuffix(filepath.Base(file), candidate) || strings.ToLower(candidate) == ext {
			return kindTypeScript
		}
	}
	for _, candidate := range e.config.FileExtensions.HTML {
		if strings.HasSuffix(filepath.Base(file), candidate) || strings.ToLower(candidate) == ext {
			return kindHTML
		}
	}
	for _, candidate := range e.config.FileExtensions.CSS {
		if strings.HasSuffix(filepath.Base(file), candidate) || strings.ToLower(candidate) == ext {
			return kindCSS
		}
	}
	return kindOther
}

// languageOptionsFor returns the language options that upstream's base
// configuration gives a file. TypeScript files use typescript-eslint's
// parser. JavaScript files use @babel/eslint-parser where an element with
// Babel's options applies to them (the LWC elements, and the JavaScript
// element when the extensions include ".js"), and espree with JSX
// otherwise. The globals are those of the first element, and for the
// files the LWC elements apply to, those of the LWC, Jest and Lightning
// elements.
func (e *Engine) languageOptionsFor(file string, kind fileKind) linter.LanguageOptions {
	switch kind {
	case kindOther:
		// A file of the other extensions that a user's object configures:
		// ESLint's JavaScript language with its default options (espree,
		// the latest ecmaVersion, sourceType "module", or "commonjs" for
		// .cjs files as ESLint's default configuration sets) and the
		// globals of the base configuration's first element.
		sourceType := "module"
		if strings.HasSuffix(file, ".cjs") {
			sourceType = "commonjs"
		}
		return linter.LanguageOptions{
			EcmaVersion: loadLanguageOptions()[".js"].EcmaVersion,
			SourceType:  sourceType,
			Globals:     scope.EngineBaseConfigGlobals,
			ParserName:  "espree",
			Parser:      estree.Options{Flavor: estree.FlavorESTree, SourceType: sourceType},
		}
	case kindCSS:
		// The SLDS CSS element: language "css/css" with tolerant parsing.
		return linter.LanguageOptions{Language: linter.LanguageCSS, Globals: scope.EngineBaseConfigGlobals}
	case kindHTML:
		// The SLDS HTML element: the JavaScript language with
		// @html-eslint/parser, ecmaVersion 2021 and sourceType "module".
		return linter.LanguageOptions{
			Language:    linter.LanguageHTML,
			EcmaVersion: 2021,
			SourceType:  "module",
			Globals:     scope.EngineBaseConfigGlobals,
			ParserName:  "@html-eslint/parser",
		}
	}
	data := loadLanguageOptions()
	ext := filepath.Ext(file)
	entry, known := data[ext]
	if !known {
		entry = data[".js"]
		if kind == kindTypeScript {
			entry = data[".ts"]
		}
		entry.SourceType = "module"
	}
	options := linter.LanguageOptions{
		EcmaVersion:   entry.EcmaVersion,
		SourceType:    entry.SourceType,
		Globals:       scope.EngineBaseConfigGlobals,
		ParserName:    entry.Parser,
		ParserOptions: entry.ParserOptions,
	}
	if kind == kindTypeScript {
		options.Parser = estree.Options{TypeScript: true, Flavor: estree.FlavorTSESTree, SourceType: "module"}
		// typescript-estree enables JSX by the extension: never for .ts,
		// .mts and .cts, always for .tsx, and for other extensions when
		// ecmaFeatures.jsx is set, as the React configuration does.
		switch strings.ToLower(ext) {
		case ".ts", ".mts", ".cts":
		default:
			options.Parser.JSX = true
		}
		return options
	}
	exts := e.config.FileExtensions.JavaScript
	useJS := !e.config.DisableJavaScriptBaseConfig && len(exts) > 0
	useLWC := !e.config.DisableLWCBaseConfig && len(exts) > 0
	lwcFile := useLWC && !strings.HasSuffix(filepath.Base(file), ".jsx")
	babel := false
	switch {
	case useJS && useLWC:
		babel = true
		options.Globals = scope.MergeGlobals(scope.EngineBaseConfigGlobals, scope.LWCConfigGlobals)
	case useLWC:
		babel = lwcFile
	default:
		babel = slices.Contains(exts, ".js")
	}
	if lwcFile {
		options.Globals = scope.MergeGlobals(scope.EngineBaseConfigGlobals, scope.LWCConfigGlobals, scope.JestConfigGlobals, scope.LightningConfigGlobals)
	}
	if babel {
		// @babel/eslint-parser parses every file as a module, with JSX
		// (@babel/preset-react) and decorators.
		options.Parser = estree.Options{JSX: true, Flavor: estree.FlavorBabel, SourceType: "module"}
		options.ParserName = "@babel/eslint-parser"
		return options
	}
	options.Parser = estree.Options{
		JSX:          true,
		Flavor:       estree.FlavorESTree,
		SourceType:   options.SourceType,
		GlobalReturn: globalReturn(options.ParserOptions) && options.SourceType != "module",
	}
	options.ParserName = "espree"
	options.ParserOptions = map[string]any{"ecmaFeatures": map[string]any{"jsx": true}}
	return options
}

// fileConfig returns the linter configuration of a file: the rules the
// configuration array turns on for it, with their options merged with the
// rules' default options, in rule name order, and the settings, globals
// and linter options of the base configuration with those of the user's
// objects. The options of the rules that run are validated against the
// rules' schemas, as ESLint validates those of every rule that is on,
// which assigns the schemas' defaults; the base configuration's options of
// the other rules are valid
// (TestBaseConfig_rule_options_match_the_rule_schemas), and the user's are
// validated by the configuration lookup.
func (e *Engine) fileConfig(configs *configArray, file string, kind fileKind, runs func(ruleID string, severity int) bool) (*linter.Config, bool, error) {
	fileConfiguration, status, err := configs.configFor(file)
	if err != nil {
		return nil, true, e.configLookupError(err, file, configs)
	}
	if status != statusMatched {
		return nil, false, nil
	}
	ruleEntries := fileConfiguration.rules
	names := make([]string, 0, len(ruleEntries))
	for name := range ruleEntries {
		names = append(names, name)
	}
	sort.Strings(names)
	config := &linter.Config{
		LanguageOptions:               e.languageOptionsFor(file, kind),
		ReportUnusedDisableDirectives: "off",
		ReportUnusedInlineConfigs:     "off",
		// ESLint looks the rules of directive comments up in the plugins of
		// the file's merged configuration, so a rule of a plugin that no
		// element of the file has is not found.
		RuleDefinition: func(ruleID string) *linter.Rule {
			if namespace, _ := parseRuleID(ruleID); !fileConfiguration.plugins[namespace] {
				return nil
			}
			return ruleDefinition(ruleID)
		},
	}
	switch kind {
	case kindCSS:
		config.Settings = sldsCSSSettings()
	case kindHTML, kindOther:
		config.Settings = map[string]any{}
	default:
		config.Settings = loadLanguageOptions()[".js"].Settings
	}
	if users := fileConfiguration.userElements; len(users) > 0 {
		config.Settings = settingsFor(config.Settings, users)
		linterOptionsFor(users, &config.NoInlineConfig, &config.ReportUnusedDisableDirectives, &config.ReportUnusedInlineConfigs)
		if globals := userGlobals(users); len(globals) > 0 {
			added := make([]scope.Global, 0, len(globals))
			for _, g := range globals {
				value, err := scope.NormalizeConfigGlobal(g.value)
				if err != nil {
					return nil, true, err
				}
				added = append(added, scope.Global{Name: g.name, Value: value})
			}
			config.LanguageOptions.Globals = scope.MergeGlobals(config.LanguageOptions.Globals, added)
		}
	}
	for _, name := range names {
		entry := ruleEntries[name]
		var options []any
		for _, raw := range entry.Options {
			var v any
			if err := json.Unmarshal(raw, &v); err == nil {
				options = append(options, v)
			}
		}
		if rule := ruleDefinition(name); rule != nil {
			if entry.Severity > 0 && runs(name, entry.Severity) {
				var err error
				if options, err = e.normalizedOptions(name, rule, entry, options); err != nil {
					return nil, true, err
				}
			} else {
				options = linter.DeepMergeArrays(rule.Meta.DefaultOptions, options)
			}
		}
		config.Rules = append(config.Rules, linter.ConfiguredRule{ID: name, Severity: entry.Severity, Options: options})
	}
	return config, true, nil
}

type normalizedOptions struct {
	options []any
	err     error
}

// normalizedOptions returns linter.NormalizeRuleOptions of a base
// configuration entry. The result depends only on the rule and the entry,
// so it is computed once per engine; each file gets a copy.
func (e *Engine) normalizedOptions(name string, rule *linter.Rule, entry ruleEntry, options []any) ([]any, error) {
	var key strings.Builder
	key.WriteString(name)
	for _, raw := range entry.Options {
		key.WriteByte(0)
		key.Write(raw)
	}
	cached, ok := e.normalized.Load(key.String())
	if !ok {
		normalized, err := linter.NormalizeRuleOptions(name, rule, options)
		cached, _ = e.normalized.LoadOrStore(key.String(), normalizedOptions{normalized, err})
	}
	n := cached.(normalizedOptions)
	return copyOptionValue(n.options).([]any), n.err
}

func copyOptionValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = copyOptionValue(e)
		}
		return m
	case []any:
		list := make([]any, len(x))
		for i, e := range x {
			list[i] = copyOptionValue(e)
		}
		return list
	}
	return v
}

// lintResult is ESLint's LintResult for a file: its messages and its text.
type lintResult struct {
	file     string
	source   string
	messages []linter.Message
	err      error
	// warnings are the process warnings ESLint emitted for the file.
	warnings []processWarning
}

type processWarning struct {
	message, warningType string
}

// processWarnings is where emitProcessWarnings writes; tests replace it.
var processWarnings io.Writer = os.Stderr

// traceWarningsHint makes the hint that Node.js prints after a process's
// first warning appear once per process.
var traceWarningsHint sync.Once

// emitProcessWarnings writes the warnings that ESLint emits with
// process.emitWarning, such as ESLintEnvWarning, in the order of the
// files, in the form Node.js prints them to standard error.
func emitProcessWarnings(results []lintResult) {
	for _, result := range results {
		for _, w := range result.warnings {
			fmt.Fprintf(processWarnings, "(node:%d) %s: %s\n", os.Getpid(), w.warningType, w.message)
			traceWarningsHint.Do(func() {
				fmt.Fprintln(processWarnings, "(Use `node --trace-warnings ...` to show where the warning was created)")
			})
		}
	}
}

// runFiles lints the files to scan with the selected rules that are
// ported, emitting progress from 30% to 95% as each file is parsed.
func (e *Engine) runFiles(eslintCtx *eslintContext, ruleNames []string) []lintResult {
	files := eslintCtx.filesToScan
	selected := map[string]bool{}
	for _, name := range ruleNames {
		selected[name] = true
	}
	configs := eslintCtx.configs
	cwd, _ := os.Getwd()
	l := &linter.Linter{Cwd: cwd}

	results := make([]lintResult, len(files))
	var progressMu sync.Mutex
	scanned := 0
	fileScanned := func() {
		progressMu.Lock()
		defer progressMu.Unlock()
		scanned++
		e.EmitRunRulesProgressEvent(30+(95-30)*(float64(scanned)/float64(len(files))), "")
	}
	ruleFilter := func(ruleID string, _ int) bool {
		return selected[ruleID] && isPorted(ruleID)
	}

	// The project service of upstream's TypeScript base configuration
	// opens each TypeScript file with the current directory as its project
	// root path and gives it the program of its default configured
	// project, or a parsing error when it has none. The project's
	// compiler options choose the libs of the scope analysis, and when a
	// rule that requires type information runs, its program gives the
	// types. The files of a project are then linted together, and each
	// program is built once and dropped after the last file of its
	// project.
	var projects *typeinfo.Projects
	tsconfigs := make([]string, len(files))
	var groups []string
	if !e.config.DisableTypeScriptBaseConfig {
		lookup := typeinfo.NewProjectLookup(cwd)
		for i, file := range files {
			if e.fileKind(file) == kindTypeScript {
				tsconfigs[i] = lookup.DefaultProject(file)
			}
		}
		if slices.ContainsFunc(ruleNames, func(name string) bool { return isPorted(name) && RequiresTypeChecking(name) }) {
			projects = newProjects()
			groups = tsconfigs
		}
	}

	lintInParallel(files, groups, maxPrograms, func(i int) {
		results[i] = e.lintFile(l, configs, files[i], tsconfigs[i], ruleFilter, fileScanned, projects)
	}, func(tsconfig string) {
		projects.Drop(tsconfig)
	})
	return results
}

// newProjects is replaced by tests that inspect the programs of a run.
var newProjects = typeinfo.NewProjects

// RequiresTypeChecking reports whether a rule of the catalog requires type
// information (docs.requiresTypeChecking).
func RequiresTypeChecking(name string) bool {
	info, ok := LookupRule(name)
	return ok && info.RequiresTypeChecking
}

// sourceBudget is the number of bytes of source files that the workers of
// runFiles lint at the same time; a larger file is linted alone. The
// syntax tree, tokens, scopes and code paths of a file take about 250
// times its size while its rules run: 1.2 GB for a minified bundle of
// 4.5 MB.
var sourceBudget int64 = 8 << 20

// maxPrograms is the number of TypeScript programs that runFiles keeps at
// the same time. Linting salesforcedx-vscode (77 projects with their
// node_modules) with the four typed rules alone took 27.7 GB with 65
// programs kept at once, 4.0 GB with 2 and 6.3 GB with 4; with all the
// rules of -r eslint, 2 programs at a time was also the fastest.
var maxPrograms = 2

// lintInParallel calls lint with the index of each file on one worker per
// processor, holding at most sourceBudget bytes of source at a time. The
// files are started in order of decreasing size, so that the large files
// that the budget keeps from running together do not hold back the small
// files that follow them in path order. The results do not depend on the
// order.
//
// A file whose group is not "" is linted while its group is open: a group
// opens when its first file starts and closes, with a call of closed,
// when its last file has been linted, and at most maxOpen groups are open
// at a time. A worker takes the largest of the files that can start: the
// next file without a group, the next file of each open group, and the
// first file of the next group when fewer than maxOpen are open. Groups
// open in the order of their first file in files. When no file can start
// because maxOpen groups are open and each has started all its files, the
// worker waits for a group to close; the files those groups are linting
// do not depend on the waiting worker, so the wait ends.
func lintInParallel(files []string, groups []string, maxOpen int, lint func(i int), closed func(group string)) {
	s := newLintScheduler(files, groups, maxOpen)
	budget := engineapi.NewByteBudget(sourceBudget)
	var wg sync.WaitGroup
	for range min(runtime.GOMAXPROCS(0), len(files)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				i, g, ok := s.next()
				if !ok {
					return
				}
				budget.Acquire(s.sizes[i])
				lint(i)
				budget.Release(s.sizes[i])
				if g != nil {
					s.done(g, closed)
				}
			}
		}()
	}
	wg.Wait()
}

// fileGroup is a group of lintInParallel's files.
type fileGroup struct {
	name string
	// files are the indexes of the group's files in order of decreasing
	// size.
	files []int
	// started is the number of files that have been started, running the
	// number of those that are being linted.
	started, running int
}

type lintScheduler struct {
	mu      sync.Mutex
	changed *sync.Cond
	sizes   []int64
	// plain are the files without a group in order of decreasing size;
	// those before nextPlain have been started.
	plain     []int
	nextPlain int
	// waiting are the groups that have not been opened, in the order of
	// their first file.
	waiting []*fileGroup
	open    []*fileGroup
	maxOpen int
}

func newLintScheduler(files []string, groups []string, maxOpen int) *lintScheduler {
	s := &lintScheduler{sizes: make([]int64, len(files)), maxOpen: max(maxOpen, 1)}
	s.changed = sync.NewCond(&s.mu)
	byName := map[string]*fileGroup{}
	for i, file := range files {
		if info, err := os.Stat(file); err == nil {
			s.sizes[i] = info.Size()
		}
		if i >= len(groups) || groups[i] == "" {
			s.plain = append(s.plain, i)
			continue
		}
		g := byName[groups[i]]
		if g == nil {
			g = &fileGroup{name: groups[i]}
			byName[groups[i]] = g
			s.waiting = append(s.waiting, g)
		}
		g.files = append(g.files, i)
	}
	bySize := func(list []int) {
		sort.SliceStable(list, func(a, b int) bool { return s.sizes[list[a]] > s.sizes[list[b]] })
	}
	bySize(s.plain)
	for _, g := range s.waiting {
		bySize(g.files)
	}
	return s
}

// next returns the next file to lint and its group, nil for a file
// without a group, or false when every file has been started.
func (s *lintScheduler) next() (int, *fileGroup, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for {
		file, size := -1, int64(-1)
		var group *fileGroup
		consider := func(i int, g *fileGroup) {
			if s.sizes[i] > size {
				file, size, group = i, s.sizes[i], g
			}
		}
		if s.nextPlain < len(s.plain) {
			consider(s.plain[s.nextPlain], nil)
		}
		for _, g := range s.open {
			if g.started < len(g.files) {
				consider(g.files[g.started], g)
			}
		}
		if len(s.open) < s.maxOpen && len(s.waiting) > 0 {
			consider(s.waiting[0].files[0], s.waiting[0])
		}
		if file >= 0 {
			if group == nil {
				s.nextPlain++
				return file, nil, true
			}
			if group.started == 0 {
				s.waiting = s.waiting[1:]
				s.open = append(s.open, group)
			}
			group.started++
			group.running++
			return file, group, true
		}
		if len(s.waiting) == 0 {
			return 0, nil, false
		}
		s.changed.Wait()
	}
}

// done records that a file of a group has been linted, and closes the
// group after its last file.
func (s *lintScheduler) done(g *fileGroup, closed func(group string)) {
	s.mu.Lock()
	g.running--
	last := g.started == len(g.files) && g.running == 0
	s.mu.Unlock()
	if !last {
		return
	}
	// The group stays open until closed returns, so that a group that
	// opens next does not overlap it.
	closed(g.name)
	s.mu.Lock()
	s.open = slices.DeleteFunc(s.open, func(o *fileGroup) bool { return o == g })
	s.changed.Broadcast()
	s.mu.Unlock()
}

func (e *Engine) lintFile(l *linter.Linter, configs *configArray, file string, tsconfig string, ruleFilter func(string, int) bool, fileScanned func(), projects *typeinfo.Projects) lintResult {
	result := lintResult{file: file}
	kind := e.fileKind(file)
	content, err := os.ReadFile(file)
	if err != nil {
		result.err = err
		return result
	}
	result.source = string(content)
	config, ok, err := e.fileConfig(configs, file, kind, ruleFilter)
	if err != nil {
		result.err = err
		return result
	}
	if !ok {
		// The files to scan are the files the configuration array
		// configures.
		fileScanned()
		return result
	}
	var services *typeinfo.Services
	if kind == kindTypeScript && !e.config.DisableTypeScriptBaseConfig {
		// tsconfig is the file's default configured project, or "".
		var message string
		if tsconfig == "" {
			message = projectServiceNotFound(file)
		}
		var program *tsapi.Program
		var sourceFile *tsapi.SourceFile
		if projects != nil && message == "" {
			if program = projects.Program(tsconfig); program != nil {
				sourceFile = program.SourceFile(file)
			}
			if sourceFile == nil {
				// The program could not be built, or it lacks a file that
				// the lookup found in the configuration's file list or in
				// the program it built.
				message = projectServiceNotFound(file)
			}
		}
		if message != "" {
			result.messages = []linter.Message{{Fatal: true, Severity: 2, Message: "Parsing error: " + message}}
			return result
		}
		if sourceFile != nil {
			defer func() {
				if services != nil {
					services.Close()
				}
			}()
		}
		onSourceCode := func(sc *linter.SourceCode) {
			sc.ParserServices[typeinfo.ConfigKey] = tsconfig
			if sourceFile != nil && sc.AST != nil {
				services = typeinfo.NewServices(program, sourceFile, sc.AST, sc.Text)
				sc.ParserServices[typeinfo.ServicesKey] = services
			}
			fileScanned()
		}
		var programScope *linter.ProgramScope
		if options, ok := typeinfo.ScopeOptionsOfConfig(tsconfig); ok {
			programScope = &linter.ProgramScope{Lib: options.Lib, JSXPragma: options.JSXPragma, JSXFragmentName: options.JSXFragmentName,
				AutomaticJSXRuntime: options.AutomaticJSXRuntime}
		}
		return e.verify(l, config, result, ruleFilter, onSourceCode, programScope)
	}
	return e.verify(l, config, result, ruleFilter, func(*linter.SourceCode) { fileScanned() }, nil)
}

func (e *Engine) verify(l *linter.Linter, config *linter.Config, result lintResult, ruleFilter func(string, int) bool, onSourceCode func(*linter.SourceCode), programScope *linter.ProgramScope) lintResult {
	verified, err := l.Verify(result.source, config, linter.VerifyOptions{
		Filename:     result.file,
		RuleFilter:   ruleFilter,
		OnSourceCode: onSourceCode,
		ProgramScope: programScope,
		EmitWarning: func(message, warningType string) {
			result.warnings = append(result.warnings, processWarning{message: message, warningType: warningType})
		},
	})
	if err != nil {
		result.err = err
		return result
	}
	result.messages = verified.Messages
	return result
}

// toViolations ports toViolations of upstream's engine.ts: messages
// without a rule are logged, and the violations of rules that were not
// selected are logged at debug level and left out.
func (e *Engine) toViolations(results []lintResult, specifiedRules map[string]bool, includeFixes, includeSuggestions bool) []engineapi.Violation {
	violations := []engineapi.Violation{}
	for _, result := range results {
		var lineStartOffsets []int
		for _, m := range result.messages {
			if m.RuleID == "" {
				// ESLint reports a parsing error and other problems of the
				// file without a rule.
				if m.Fatal {
					e.EmitLogEvent(engineapi.LogLevelError, getMessage("ESLintErroredWhenScanningFile", result.file, engineapi.Indent(m.Message, "    ")))
				} else {
					e.EmitLogEvent(engineapi.LogLevelWarn, getMessage("ESLintWarnedWhenScanningFile", result.file, engineapi.Indent(m.Message, "    ")))
				}
				continue
			}
			needsFileContent := (includeFixes && m.Fix != nil) || (includeSuggestions && len(m.Suggestions) > 0)
			if needsFileContent && lineStartOffsets == nil {
				lineStartOffsets = computeLineStartOffsets(result.source)
			}
			violation := toViolation(result.file, m, includeFixes, includeSuggestions, lineStartOffsets)
			if specifiedRules[violation.RuleName] {
				violations = append(violations, violation)
			} else {
				e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("ViolationFoundFromUnregisteredRule", violation.RuleName, violationJSON(violation)))
			}
		}
	}
	return violations
}

func toViolation(file string, m linter.Message, includeFixes, includeSuggestions bool, lineStartOffsets []int) engineapi.Violation {
	violation := engineapi.Violation{
		RuleName: m.RuleID,
		Message:  m.Message,
		CodeLocations: []engineapi.CodeLocation{{
			File:        file,
			StartLine:   max(m.Line, 1),
			StartColumn: max(m.Column, 1),
			EndLine:     normalizeEndValue(m.EndLine),
			EndColumn:   normalizeEndValue(m.EndColumn),
		}},
		PrimaryLocationIndex: 0,
	}
	if lineStartOffsets == nil {
		return violation
	}
	if includeFixes && m.Fix != nil {
		violation.Fixes = []engineapi.Fix{{Location: fixLocation(file, m.Fix.Range, lineStartOffsets), FixedCode: m.Fix.Text}}
	}
	if includeSuggestions && len(m.Suggestions) > 0 {
		for _, s := range m.Suggestions {
			violation.Suggestions = append(violation.Suggestions, engineapi.Suggestion{Location: fixLocation(file, s.Fix.Range, lineStartOffsets), Message: s.Desc})
		}
	}
	return violation
}

func normalizeEndValue(v int) *int {
	if v > 0 {
		return engineapi.Int(v)
	}
	return nil
}

// computeLineStartOffsets returns the UTF-16 offsets of the lines of the
// file's content, split at "\n" only, as upstream does. The content
// includes a byte order mark when the file has one.
func computeLineStartOffsets(content string) []int {
	offsets := []int{0}
	unit := 0
	for _, r := range content {
		if r >= 0x10000 {
			unit += 2
		} else {
			unit++
		}
		if r == '\n' {
			offsets = append(offsets, unit)
		}
	}
	return offsets
}

// indexToLineColumn converts a UTF-16 offset to a 1-based line and column.
func indexToLineColumn(index int, lineStartOffsets []int) (int, int) {
	low, high := 0, len(lineStartOffsets)-1
	for low < high {
		mid := (low + high + 2) / 2
		if mid >= len(lineStartOffsets) || lineStartOffsets[mid] > index {
			high = mid - 1
		} else {
			low = mid
		}
	}
	return low + 1, index - lineStartOffsets[low] + 1
}

func fixLocation(file string, r ast.Range, lineStartOffsets []int) engineapi.CodeLocation {
	startLine, startColumn := indexToLineColumn(r[0], lineStartOffsets)
	endLine, endColumn := indexToLineColumn(r[1], lineStartOffsets)
	return engineapi.CodeLocation{
		File:        file,
		StartLine:   startLine,
		StartColumn: startColumn,
		EndLine:     engineapi.Int(endLine),
		EndColumn:   engineapi.Int(endColumn),
	}
}

type jsonLocation struct {
	File        string `json:"file"`
	StartLine   int    `json:"startLine"`
	StartColumn int    `json:"startColumn"`
	EndLine     *int   `json:"endLine,omitempty"`
	EndColumn   *int   `json:"endColumn,omitempty"`
}

type jsonFix struct {
	Location  jsonLocation `json:"location"`
	FixedCode string       `json:"fixedCode"`
}

type jsonSuggestion struct {
	Location jsonLocation `json:"location"`
	Message  string       `json:"message"`
}

type jsonViolation struct {
	RuleName             string           `json:"ruleName"`
	Message              string           `json:"message"`
	CodeLocations        []jsonLocation   `json:"codeLocations"`
	PrimaryLocationIndex int              `json:"primaryLocationIndex"`
	Fixes                []jsonFix        `json:"fixes,omitempty"`
	Suggestions          []jsonSuggestion `json:"suggestions,omitempty"`
}

func toJSONLocation(l engineapi.CodeLocation) jsonLocation {
	return jsonLocation{File: l.File, StartLine: l.StartLine, StartColumn: l.StartColumn, EndLine: l.EndLine, EndColumn: l.EndColumn}
}

// violationJSON is JSON.stringify(violation, null, 2).
func violationJSON(v engineapi.Violation) string {
	j := jsonViolation{RuleName: v.RuleName, Message: v.Message, PrimaryLocationIndex: v.PrimaryLocationIndex}
	for _, l := range v.CodeLocations {
		j.CodeLocations = append(j.CodeLocations, toJSONLocation(l))
	}
	for _, f := range v.Fixes {
		j.Fixes = append(j.Fixes, jsonFix{Location: toJSONLocation(f.Location), FixedCode: f.FixedCode})
	}
	for _, s := range v.Suggestions {
		j.Suggestions = append(j.Suggestions, jsonSuggestion{Location: toJSONLocation(s.Location), Message: s.Message})
	}
	var out bytes.Buffer
	enc := json.NewEncoder(&out)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", "  ")
	_ = enc.Encode(j)
	return strings.TrimSuffix(out.String(), "\n")
}

// unportedRules returns the selected rules that have no Go implementation.
func unportedRules(ruleNames []string) []string {
	var result []string
	for _, name := range ruleNames {
		if !isPorted(name) {
			result = append(result, name)
		}
	}
	return result
}

// ruleErrorMessage is the message of the engine error for an exception
// that ESLint throws while linting, without its stack trace and the dump
// of the ESLint options.
func ruleErrorMessage(err error) string {
	text := err.Error()
	name := "Error"
	if re, ok := err.(*linter.RuleError); ok {
		switch re.Cause.(type) {
		case linter.TypeError:
			name = "TypeError"
		case linter.RangeError:
			name = "RangeError"
		case linter.SyntaxError:
			name = "SyntaxError"
		case interface{ ErrorName() string }:
			name = re.Cause.(interface{ ErrorName() string }).ErrorName()
		}
	}
	return getMessage("ESLintThrewException", "ESLint.lintFiles", engineapi.Indent(fmt.Sprintf("%s: %s", name, text), "  | "))
}

// globalReturn reports whether parserOptions.ecmaFeatures.globalReturn is
// set. espree applies it only to scripts and CommonJS files.
func globalReturn(parserOptions map[string]any) bool {
	ecmaFeatures, _ := parserOptions["ecmaFeatures"].(map[string]any)
	value, _ := ecmaFeatures["globalReturn"].(bool)
	return value
}

// sldsCSSSettings are the settings of the SLDS CSS element: sldsRules, the
// rules of the element with their severities, which rules read through
// isRuleEnabled.
var sldsCSSSettings = sync.OnceValue(func() map[string]any {
	rules := map[string]any{}
	for _, block := range loadCatalog().Configs.SLDSCSS {
		for name, entry := range block.Rules {
			// The plugin's eslint.rules.json writes the severities as
			// "warn" and "error".
			switch entry.Severity {
			case 1:
				rules[name] = "warn"
			case 2:
				rules[name] = "error"
			default:
				rules[name] = "off"
			}
		}
	}
	return map[string]any{"sldsRules": rules}
})
