// Package regex is a port of the regex engine of Salesforce Code Analyzer
// (@salesforce/code-analyzer-regex-engine 0.40.0).  Its rules are
// JavaScript regular expressions matched against the contents of text
// files; see the jsregex package for how JavaScript semantics are kept.
package regex

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/isbinaryfile"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// Version is the version of the upstream package this engine ports.
const Version = "0.40.0"

var textBasedFileExtensions = map[string]bool{
	".cjs": true, ".cls": true, ".cmp": true, ".css": true, ".csv": true, ".htm": true, ".html": true,
	".js": true, ".json": true, ".jsx": true, ".md": true, ".mdt": true, ".mjs": true, ".page": true,
	".rtf": true, ".trigger": true, ".ts": true, ".tsx": true, ".txt": true, ".xml": true, ".xsl": true,
	".xslt": true, ".yaml": true, ".yml": true,
}

// Engine is the regex engine.
type Engine struct {
	engineapi.EventEmitter
	rules            *Rules
	ruleResourceURLs map[string][]string

	mu             sync.Mutex
	regexValues    map[string]*jsregex.RegExp
	textFilesCache map[string][]string
}

// NewEngine creates an engine with the given rules.
func NewEngine(rules *Rules, ruleResourceURLs map[string][]string) *Engine {
	return &Engine{
		rules:            rules,
		ruleResourceURLs: ruleResourceURLs,
		regexValues:      map[string]*jsregex.RegExp{},
		textFilesCache:   map[string][]string{},
	}
}

// Name returns "regex".
func (e *Engine) Name() string {
	return EngineName
}

// EngineVersion returns the version of the upstream package.
func (e *Engine) EngineVersion(context.Context) (string, error) {
	return Version, nil
}

// Rules returns the rules of the engine.
func (e *Engine) Rules() *Rules {
	return e.rules
}

// DescribeRules describes the rules.  With a workspace, only the rules that
// apply to at least one of its text files are described.
func (e *Engine) DescribeRules(ctx context.Context, options engineapi.DescribeOptions) ([]engineapi.RuleDescription, error) {
	var textFiles []string
	if options.Workspace != nil {
		var err error
		if textFiles, err = e.getTextFiles(ctx, options.Workspace); err != nil {
			return nil, err
		}
	}
	descriptions := []engineapi.RuleDescription{}
	for _, name := range e.rules.Names() {
		rule, _ := e.rules.Get(name)
		applies := options.Workspace == nil
		for _, file := range textFiles {
			if shouldScanFile(file, rule) {
				applies = true
				break
			}
		}
		if applies {
			descriptions = append(descriptions, e.toRuleDescription(name, rule))
		}
	}
	return descriptions, nil
}

func (e *Engine) toRuleDescription(name string, rule *Rule) engineapi.RuleDescription {
	urls := e.ruleResourceURLs[name]
	if urls == nil {
		urls = []string{}
	}
	return engineapi.RuleDescription{
		Name:          name,
		SeverityLevel: rule.Severity,
		Tags:          append([]string{}, rule.Tags...),
		Description:   rule.Description,
		ResourceURLs:  append([]string{}, urls...),
	}
}

func (e *Engine) getTextFiles(ctx context.Context, workspace *engineapi.Workspace) ([]string, error) {
	e.mu.Lock()
	cached, ok := e.textFilesCache[workspace.ID()]
	e.mu.Unlock()
	if ok {
		return cached, nil
	}
	files, err := workspace.TargetedFiles()
	if err != nil {
		return nil, err
	}
	mask := make([]bool, len(files))
	err = forEachConcurrently(ctx, len(files), func(i int) error {
		isText, err := isTextFile(files[i])
		mask[i] = isText
		return err
	})
	if err != nil {
		return nil, err
	}
	textFiles := []string{}
	for i, f := range files {
		if mask[i] {
			textFiles = append(textFiles, f)
		}
	}
	e.mu.Lock()
	e.textFilesCache[workspace.ID()] = textFiles
	e.mu.Unlock()
	return textFiles, nil
}

// RunRules matches the named rules against the text files of the
// workspace.  Violations are ordered by file, then by rule in the order of
// ruleNames, then by position.
func (e *Engine) RunRules(ctx context.Context, ruleNames []string, options engineapi.RunOptions) (engineapi.EngineRunResults, error) {
	textFiles, err := e.getTextFiles(ctx, options.Workspace)
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	perFile := make([][]engineapi.Violation, len(textFiles))
	err = forEachConcurrently(ctx, len(textFiles), func(i int) error {
		violations, err := e.runRulesForFile(textFiles[i], ruleNames)
		perFile[i] = violations
		return err
	})
	if err != nil {
		return engineapi.EngineRunResults{}, err
	}
	violations := []engineapi.Violation{}
	for _, v := range perFile {
		violations = append(violations, v...)
	}
	return engineapi.EngineRunResults{Violations: violations}, nil
}

func (e *Engine) runRulesForFile(fileName string, ruleNames []string) ([]engineapi.Violation, error) {
	var rulesToRun []string
	includeMetadata := false
	for _, name := range ruleNames {
		rule, ok := e.rules.Get(name)
		if !ok {
			return nil, &unknownRuleError{}
		}
		if shouldScanFile(fileName, rule) {
			rulesToRun = append(rulesToRun, name)
			includeMetadata = includeMetadata || rule.IncludeMetadata
		}
	}
	if len(rulesToRun) == 0 {
		return nil, nil
	}
	data, err := os.ReadFile(fileName)
	if err != nil {
		return nil, err
	}
	contents := jsregex.NewText(jsregex.DecodeUTF8(data))
	// When the -meta.xml file does not exist or cannot be read, rules that
	// include metadata match against empty contents, as upstream does.
	contentsPlusMetadata := jsregex.NewText(nil)
	if includeMetadata {
		if meta, err := os.ReadFile(fileName + "-meta.xml"); err == nil {
			units := append(append([]uint16{}, contents.Units()...), jsregex.DecodeUTF8(meta)...)
			contentsPlusMetadata = jsregex.NewText(units)
		}
	}
	var violations []engineapi.Violation
	for _, name := range rulesToRun {
		rule, _ := e.rules.Get(name)
		text := contents
		if rule.IncludeMetadata {
			text = contentsPlusMetadata
		}
		v, err := e.scanFileContents(fileName, text, name, rule)
		if err != nil {
			return nil, err
		}
		violations = append(violations, v...)
	}
	return violations, nil
}

type unknownRuleError struct{}

func (*unknownRuleError) Error() string {
	return "Cannot read properties of undefined (reading 'file_extensions')"
}

func shouldScanFile(fileName string, rule *Rule) bool {
	if rule.FileExtensions == nil {
		return true
	}
	lower := jsToLowerCase(fileName)
	for _, ext := range rule.FileExtensions {
		if strings.HasSuffix(lower, ext) {
			return true
		}
	}
	return false
}

func (e *Engine) regExpFor(name string, rule *Rule) (*jsregex.RegExp, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if re, ok := e.regexValues[name]; ok {
		return re, nil
	}
	re, err := convertToRegex(rule.Regex)
	if err != nil {
		return nil, err
	}
	e.regexValues[name] = re
	return re, nil
}

func (e *Engine) scanFileContents(fileName string, contents *jsregex.Text, name string, rule *Rule) ([]engineapi.Violation, error) {
	re, err := e.regExpFor(name, rule)
	if err != nil {
		return nil, err
	}
	eol := contextuallyDeriveEol(contents.Units())
	newlineIndexes := getNewlineIndices(contents.Units(), eol)
	var ignore *jsregex.RegExp
	if rule.RegexIgnore != "" {
		if ignore, err = convertToRegex(rule.RegexIgnore); err != nil {
			return nil, err
		}
	}
	matches, err := re.MatchAll(contents)
	if err != nil {
		return nil, err
	}
	var violations []engineapi.Violation
	for _, m := range matches {
		startIndex := m.Index()
		matchLength := m.End() - m.Index()
		// A non-empty group named "target" narrows the violation to the
		// first occurrence of its text within the match.
		if re.HasNamedGroups() {
			if target, ok := m.NamedGroup("target"); ok && len(target) > 0 {
				whole, _ := m.Group(0)
				startIndex += jsregex.IndexOfUnits(whole, target)
				matchLength = len(target)
			}
		}
		if ignore != nil {
			matched := jsregex.NewText(contents.Slice(startIndex, startIndex+matchLength))
			skip, err := ignore.Test(matched)
			if err != nil {
				return nil, err
			}
			if skip {
				continue
			}
		}
		endIndex := startIndex + matchLength
		violations = append(violations, engineapi.Violation{
			RuleName: name,
			Message:  rule.ViolationMessage,
			CodeLocations: []engineapi.CodeLocation{{
				File:        fileName,
				StartLine:   getLineNumber(startIndex, newlineIndexes),
				StartColumn: getColumnNumber(startIndex, newlineIndexes, eol),
				EndLine:     engineapi.Int(getLineNumber(endIndex, newlineIndexes)),
				EndColumn:   engineapi.Int(getColumnNumber(endIndex, newlineIndexes, eol)),
			}},
			PrimaryLocationIndex: 0,
		})
	}
	return violations, nil
}

func findIndexAtOrAfter(newlineIndexes []int, charIndex int) int {
	for i, n := range newlineIndexes {
		if n >= charIndex {
			return i
		}
	}
	return -1
}

func getColumnNumber(charIndex int, newlineIndexes []int, eol []uint16) int {
	next := findIndexAtOrAfter(newlineIndexes, charIndex)
	current := next - 1
	if next == -1 {
		current = len(newlineIndexes) - 1
	}
	if current == 0 {
		return charIndex + 1
	}
	return charIndex - newlineIndexes[current] - (len(eol) - 1)
}

func getLineNumber(charIndex int, newlineIndexes []int) int {
	next := findIndexAtOrAfter(newlineIndexes, charIndex)
	if next == -1 {
		return len(newlineIndexes)
	}
	return next
}

// getNewlineIndices returns -1 followed by the index of each
// non-overlapping occurrence of eol.
func getNewlineIndices(contents, eol []uint16) []int {
	indexes := []int{-1}
	for i := 0; i+len(eol) <= len(contents); {
		if contents[i] == eol[0] && (len(eol) == 1 || contents[i+1] == eol[1]) {
			indexes = append(indexes, i)
			i += len(eol)
			continue
		}
		i++
	}
	return indexes
}

// contextuallyDeriveEol returns "\r\n" when the contents contain it and
// "\n" otherwise, instead of the operating system's line ending.
func contextuallyDeriveEol(contents []uint16) []uint16 {
	for i := 0; i+1 < len(contents); i++ {
		if contents[i] == '\r' && contents[i+1] == '\n' {
			return []uint16{'\r', '\n'}
		}
	}
	return []uint16{'\n'}
}

func isTextFile(fileName string) (bool, error) {
	if textBasedFileExtensions[jsToLowerCase(nodeExtname(fileName))] {
		return true, nil
	}
	binary, err := isbinaryfile.File(fileName)
	if err != nil {
		return false, err
	}
	return !binary, nil
}

// nodeExtname returns the extension of a path as Node's path.extname does:
// from the last '.' of the base name, or "" when the base name has no '.'
// other than a leading one.
func nodeExtname(path string) string {
	base := filepath.Base(path)
	i := strings.LastIndex(base, ".")
	if i <= 0 || base == ".." {
		return ""
	}
	return base[i:]
}

// forEachConcurrently calls f for each index from 0 to n-1 on a limited
// number of goroutines and returns the first error.
func forEachConcurrently(ctx context.Context, n int, f func(i int) error) error {
	workers := runtime.GOMAXPROCS(0)
	if workers > n {
		workers = n
	}
	var (
		wg       sync.WaitGroup
		mu       sync.Mutex
		firstErr error
		next     int
	)
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				mu.Lock()
				if firstErr != nil || next >= n {
					mu.Unlock()
					return
				}
				i := next
				next++
				mu.Unlock()
				if err := ctx.Err(); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
				if err := f(i); err != nil {
					mu.Lock()
					if firstErr == nil {
						firstErr = err
					}
					mu.Unlock()
					return
				}
			}
		}()
	}
	wg.Wait()
	return firstErr
}
