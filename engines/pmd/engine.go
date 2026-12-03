package pmd

import (
	"cmp"
	"context"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"

	"golang.org/x/text/collate"
	"golang.org/x/text/language"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/vf"
)

// Engine is the pmd engine.  It describes the rules of PMD 7.29.0, of the
// AppExchange rulesets and of the custom rulesets for the languages of the
// workspace, as code-analyzer-pmd-engine 0.48.0 does, and runs the rules
// that are ported to Go: the rules of Apex, XML, JavaScript, HTML and
// Visualforce, and the XPath rules of custom rulesets.
type Engine struct {
	engineapi.EventEmitter
	config        Config
	extToLanguage map[string]string

	mu        sync.Mutex
	liaisons  map[string]*workspaceLiaison
	ruleInfos map[string][]*ruleInfo
}

// NewEngine creates the pmd engine with a resolved configuration.
func NewEngine(config Config) *Engine {
	return &Engine{
		config:        config,
		extToLanguage: extensionToLanguage(config.FileExtensions),
		liaisons:      map[string]*workspaceLiaison{},
		ruleInfos:     map[string][]*ruleInfo{},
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

// DescribeRules returns the rules of the languages that have files in the
// workspace (all rule languages when there is no workspace), sorted by
// name.
func (e *Engine) DescribeRules(ctx context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	liaison := e.workspaceLiaison(options.Workspace)
	e.EmitDescribeRulesProgressEvent(5)
	infos, err := e.ruleInfoList(liaison, func(percent float64) {
		e.EmitDescribeRulesProgressEvent(5 + 90*(percent/100))
	})
	if err != nil {
		return nil, err
	}
	descriptions := make([]engineapi.RuleDescription, len(infos))
	for i, info := range infos {
		descriptions[i] = toRuleDescription(info)
	}
	collator := collate.New(language.English)
	slices.SortStableFunc(descriptions, func(a, b engineapi.RuleDescription) int {
		return collator.CompareString(a.Name, b.Name)
	})
	e.EmitDescribeRulesProgressEvent(100)
	return descriptions, nil
}

// ruleInfoList is getPmdRuleInfoList: the rules of the relevant languages,
// computed once per workspace.  emitProgress receives the progress of the
// describe command of upstream's wrapper.  The custom rulesets are loaded
// with the jar files of java_classpath_entries on the class path; the
// warnings about rules scheduled for removal are Warn logs.
func (e *Engine) ruleInfoList(liaison *workspaceLiaison, emitProgress func(float64)) ([]*ruleInfo, error) {
	key := cacheKey(liaison.workspace)
	e.mu.Lock()
	infos, ok := e.ruleInfos[key]
	e.mu.Unlock()
	if ok {
		return infos, nil
	}
	languages, err := liaison.relevantLanguages()
	if err != nil {
		return nil, err
	}
	infos = []*ruleInfo{}
	if len(languages) > 0 {
		emitProgress(10)
		pmdLanguages := make([]string, len(languages))
		for i, l := range languages {
			pmdLanguages[i] = toPmdLanguageID(l)
		}
		res := newResources(e.config.JavaClasspathEntries)
		defer res.close()
		if cwd, err := os.Getwd(); err == nil {
			res.staged = stageReferencedRulesets(e.config.CustomRulesets, cwd)
		}
		loader := newRulesetLoader(res, func(message string) {
			e.EmitLogEvent(engineapi.LogLevelWarn, message)
		})
		rulesets := append(append([]string{}, sfcaRulesetsToMakeAvailable...), e.config.CustomRulesets...)
		if infos, err = describeRulesFor(loader, rulesets, pmdLanguages, func(message string) {
			e.EmitLogEvent(engineapi.LogLevelFine, message)
		}); err != nil {
			return nil, err
		}
		emitProgress(80)
		emitProgress(90)
		emitProgress(100)
	}
	e.mu.Lock()
	e.ruleInfos[key] = infos
	e.mu.Unlock()
	return infos, nil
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
			l, ok := w.extToLanguage[strings.ToLower(nodeExtname(f))]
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

// RunRules runs the selected rules on the targeted files of their
// languages.  Selected rules that are not ported are not run; a warning
// gives their number.  A rule whose Java class comes from a jar file, and
// an XPath rule whose expression is missing or does not compile, are not
// run either; a warning names each.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	empty := engineapi.EngineRunResults{Violations: []engineapi.Violation{}}
	liaison := e.workspaceLiaison(options.Workspace)
	languageFiles, err := liaison.relevantLanguageToFiles()
	if err != nil {
		return empty, err
	}
	e.EmitRunRulesProgressEvent(2, "")
	infos, err := e.ruleInfoList(liaison, func(percent float64) {
		e.EmitRunRulesProgressEvent(2+3*(percent/100), "")
	})
	if err != nil {
		return empty, err
	}

	// The languages to run, in the order of the first selected rule of
	// each, and the rules of each that the port runs.
	var languages []string
	rulesByLanguage := map[string][]*rule{}
	var unported []string
	var notRun []string
	selectedCount := 0
	for _, name := range ruleNames {
		info := fetchRuleInfoByRuleName(infos, name)
		if info == nil {
			continue
		}
		selectedCount++
		lang := toLanguage(info.LanguageID)
		if len(languageFiles[lang]) == 0 {
			continue
		}
		if !slices.Contains(languages, lang) {
			languages = append(languages, lang)
		}
		switch {
		case info.Def.JarClass:
			notRun = append(notRun, getMessage("JavaRuleNotRun", toUniqueRuleName(info.Name, lang), info.Def.Class))
			continue
		case !isPortedRule(info):
			unported = append(unported, toUniqueRuleName(info.Name, lang))
			continue
		case !appliesToDefaultVersion(info.Def):
			// The rule's language versions exclude the version
			// code-analyzer gives PMD, so PMD does not apply it.
			continue
		}
		r, reason, err := compileRule(info)
		if err != nil {
			return empty, err
		}
		if reason != "" {
			notRun = append(notRun, reason)
			continue
		}
		rulesByLanguage[lang] = append(rulesByLanguage[lang], r)
	}
	for _, message := range notRun {
		e.EmitLogEvent(engineapi.LogLevelWarn, message)
	}
	if len(languages) == 0 {
		e.EmitRunRulesProgressEvent(100, "")
		return empty, nil
	}
	if len(unported) > 0 {
		e.EmitLogEvent(engineapi.LogLevelWarn, getMessage("RulesNotPorted", len(unported), selectedCount))
		e.EmitLogEvent(engineapi.LogLevelDebug, getMessage("RulesNotPortedList", strings.Join(unported, ", ")))
	}

	emitProgress := func(inner float64) {
		e.EmitRunRulesProgressEvent(5+93*(inner/100), "")
	}
	emitProgress(2)
	emitProgress(6)
	emitProgress(10)
	var runLanguages []string
	fileCounts := map[string]int{}
	// PMD 7.29.0's FileCollector leaves out a file that is a symbolic
	// link. The wrapper weighs each language by the files it gives PMD,
	// and PMD's listener counts the files PMD collects.
	collected := map[string][]string{}
	collectedCounts := map[string]int{}
	for _, lang := range languages {
		if len(rulesByLanguage[lang]) > 0 {
			runLanguages = append(runLanguages, lang)
			fileCounts[lang] = len(languageFiles[lang])
			for _, f := range languageFiles[lang] {
				if !engineapi.IsSymbolicLink(f) {
					collected[lang] = append(collected[lang], f)
				}
			}
			collectedCounts[lang] = len(collected[lang])
		}
	}
	progress := newProgressReporter(runLanguages, fileCounts, func(percent float64) {
		emitProgress(10 + 80*(percent/100))
	})
	progress.totals = collectedCounts
	var pmdViolations []pmdViolation
	var processingErrors []processingError
	for _, lang := range runLanguages {
		e.EmitLogEvent(engineapi.LogLevelFine, "Running PMD rules for language '"+toPmdLanguageID(lang)+"' with "+strconv.Itoa(len(languageFiles[lang]))+" file(s) to scan.")
		violations, errs := runLanguage(ctx, collected[lang], rulesByLanguage[lang], runnerFor(lang), func(fileCount int) {
			progress.fileStarted(lang, fileCount)
		})
		sortPMDViolations(violations)
		pmdViolations = append(pmdViolations, violations...)
		processingErrors = append(processingErrors, errs...)
	}
	if err := ctx.Err(); err != nil {
		return empty, err
	}
	emitProgress(95)
	emitProgress(100)

	violations := make([]engineapi.Violation, 0, len(pmdViolations))
	for _, v := range pmdViolations {
		violations = append(violations, e.toViolation(v))
	}
	for _, pe := range processingErrors {
		e.EmitLogEvent(engineapi.LogLevelError, getMessage("ProcessingErrorForFile", "PMD", pe.File, engineapi.Indent(pe.Message, "    ")))
	}
	e.EmitRunRulesProgressEvent(100, "")
	return engineapi.EngineRunResults{Violations: violations}, nil
}

// fileRunner runs rules on one file of a language and returns the
// violations PMD reports and the processing errors.
type fileRunner func(file string, rules []*rule) ([]pmdViolation, []processingError)

// languageRunners are the file runners of the languages whose rules are
// ported.
var languageRunners = map[string]fileRunner{
	LanguageApex:       runApexFile,
	LanguageXML:        runXMLFile,
	LanguageJavaScript: runJSFile,
	LanguageHTML:       runHTMLFile,
}

// runnerFor returns the file runner of a language. The Visualforce runner
// keeps the Apex classes it parses for the files of the run.
func runnerFor(lang string) fileRunner {
	if lang == LanguageVisualforce {
		classes := vf.NewClassCache()
		return func(file string, rules []*rule) ([]pmdViolation, []processingError) {
			return runVFFile(file, rules, classes)
		}
	}
	return languageRunners[lang]
}

// rulesForFile returns the rules whose ruleset applies to the file, by
// its exclude and include patterns.
func rulesForFile(file string, rules []*rule) []*rule {
	var out []*rule
	for _, r := range rules {
		if r.info.TopRuleSet.applies(file) {
			out = append(out, r)
		}
	}
	return out
}

// sourceBudget is the number of bytes of source files that the workers of
// runLanguage analyze at the same time; a larger file is analyzed alone.
// The syntax tree and XPath document of a file take about 250 times its
// size: 2 GB for a minified JavaScript bundle of 8 MB.
var sourceBudget int64 = 16 << 20

// runLanguage runs the rules on the files in parallel, holding at most
// sourceBudget bytes of source at a time.  started receives the number of
// files started so far each time a file starts.  The processing errors
// are in the order of the files.  A file to which no rule applies is not
// read.
func runLanguage(ctx context.Context, files []string, rules []*rule, runFile fileRunner, started func(fileCount int)) ([]pmdViolation, []processingError) {
	type result struct {
		violations []pmdViolation
		errs       []processingError
	}
	results := make([]result, len(files))
	jobs := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	count := 0
	budget := engineapi.NewByteBudget(sourceBudget)
	workers := min(runtime.GOMAXPROCS(0), len(files))
	for range workers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := range jobs {
				mu.Lock()
				count++
				started(count)
				mu.Unlock()
				fileRules := rulesForFile(files[i], rules)
				if len(fileRules) == 0 {
					continue
				}
				size := int64(0)
				if info, err := os.Stat(files[i]); err == nil {
					size = info.Size()
				}
				budget.Acquire(size)
				violations, errs := runFile(files[i], fileRules)
				budget.Release(size)
				results[i] = result{violations, errs}
			}
		}()
	}
	for i := range files {
		if ctx.Err() != nil {
			break
		}
		jobs <- i
	}
	close(jobs)
	wg.Wait()
	var violations []pmdViolation
	var errs []processingError
	for _, r := range results {
		violations = append(violations, r.violations...)
		errs = append(errs, r.errs...)
	}
	return violations, errs
}

// sortPMDViolations sorts as PMD's report keeps violations
// (RuleViolation.DEFAULT_COMPARATOR): by file, begin line, begin column,
// message, end line, end column and rule name.  Strings compare as Java
// compares them, by UTF-16 code units.
func sortPMDViolations(violations []pmdViolation) {
	slices.SortStableFunc(violations, func(a, b pmdViolation) int {
		if c := engineapi.CompareUTF16(a.File, b.File); c != 0 {
			return c
		}
		if c := cmp.Compare(a.BeginLine, b.BeginLine); c != 0 {
			return c
		}
		if c := cmp.Compare(a.BeginColumn, b.BeginColumn); c != 0 {
			return c
		}
		if c := engineapi.CompareUTF16(a.Message, b.Message); c != 0 {
			return c
		}
		if c := cmp.Compare(a.EndLine, b.EndLine); c != 0 {
			return c
		}
		if c := cmp.Compare(a.EndColumn, b.EndColumn); c != 0 {
			return c
		}
		return engineapi.CompareUTF16(a.Rule, b.Rule)
	})
}

func (e *Engine) toViolation(v pmdViolation) engineapi.Violation {
	lang := e.extToLanguage[strings.ToLower(nodeExtname(v.File))]
	return engineapi.Violation{
		RuleName: toUniqueRuleName(v.Rule, lang),
		Message:  v.Message,
		CodeLocations: []engineapi.CodeLocation{{
			File:        v.File,
			StartLine:   v.BeginLine,
			StartColumn: v.BeginColumn,
			EndLine:     engineapi.Int(v.EndLine),
			EndColumn:   engineapi.Int(v.EndColumn),
		}},
		PrimaryLocationIndex: 0,
	}
}

// progressReporter is the ProgressReporter of the wrapper jar: the share
// of the files started, weighted by each language's share of the files,
// reported when it grew by at least one percent.  It computes with
// float32 as the Java code does.
type progressReporter struct {
	languages []string
	weights   map[string]float32
	totals    map[string]int
	perLang   map[string]float32
	last      float32
	report    func(percent float64)
}

func newProgressReporter(languages []string, fileCounts map[string]int, report func(float64)) *progressReporter {
	p := &progressReporter{languages: languages, weights: map[string]float32{}, totals: fileCounts, perLang: map[string]float32{}, report: report}
	total := 0
	for _, n := range fileCounts {
		total += n
	}
	for _, l := range languages {
		p.weights[l] = float32(fileCounts[l]) / float32(total)
		p.perLang[l] = 0
	}
	return p
}

func (p *progressReporter) fileStarted(language string, fileCount int) {
	p.perLang[language] = 100 * (float32(fileCount) / float32(p.totals[language]))
	var current float32
	for _, l := range p.languages {
		current += p.perLang[l] * p.weights[l]
	}
	if current >= p.last+1 {
		// The value goes through Float.toString and parseFloat.
		value, _ := strconv.ParseFloat(strconv.FormatFloat(float64(current), 'g', -1, 32), 64)
		p.report(value)
		p.last = current
	}
}
