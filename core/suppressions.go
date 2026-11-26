package core

import (
	"fmt"
	"math"
	"os"
	"regexp"
	"strings"
	"sync"
)

// SuppressionMarkerType is "suppress" or "unsuppress".
type SuppressionMarkerType string

const (
	SuppressionMarkerSuppress   SuppressionMarkerType = "suppress"
	SuppressionMarkerUnsuppress SuppressionMarkerType = "unsuppress"
)

// SuppressionMarker is a code-analyzer-suppress or code-analyzer-unsuppress
// marker found in a source file.
type SuppressionMarker struct {
	Type SuppressionMarkerType
	// RuleSelector is the parsed selector of the marker.
	RuleSelector Selector
	// RuleSelectorString is the selector as written, trimmed; "all" when the
	// marker has none.
	RuleSelectorString string
	// LineNumber is the line of the marker, starting at 1.
	LineNumber int
}

// SuppressionRange is a range of lines in which the selected rules are
// suppressed or, for an exception inside a suppressed range, unsuppressed.
type SuppressionRange struct {
	StartLine int
	// EndLine is nil when the range extends to the end of the file.
	EndLine            *int
	RuleSelector       Selector
	RuleSelectorString string
	IsSuppressed       bool
}

// FileSuppressions holds the suppression ranges of one file.
type FileSuppressions struct {
	FilePath string
	Ranges   []SuppressionRange
}

// SuppressionsMap maps absolute file paths to their suppression ranges.  It
// is safe for concurrent use.
type SuppressionsMap struct {
	mu    sync.Mutex
	files map[string]FileSuppressions
}

// NewSuppressionsMap returns an empty map.
func NewSuppressionsMap() *SuppressionsMap {
	return &SuppressionsMap{files: map[string]FileSuppressions{}}
}

// Get returns the suppressions of a file.
func (m *SuppressionsMap) Get(filePath string) (FileSuppressions, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	fs, ok := m.files[filePath]
	return fs, ok
}

// Has reports whether the file has been processed.
func (m *SuppressionsMap) Has(filePath string) bool {
	_, ok := m.Get(filePath)
	return ok
}

// Set stores the suppressions of a file.
func (m *SuppressionsMap) Set(filePath string, suppressions FileSuppressions) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files[filePath] = suppressions
}

// Len returns the number of files.
func (m *SuppressionsMap) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.files)
}

func (m *SuppressionsMap) clear() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.files = map[string]FileSuppressions{}
}

// SuppressionLogger receives the error, warning and debug messages of
// suppression processing.  level is "error", "warn" or "debug".
type SuppressionLogger func(level string, message string)

var (
	suppressPattern   = regexp.MustCompile(`(?i)code-analyzer-suppress(?:\(([^()]*(?:\([^)]*\)[^()]*)*)\))?`)
	unsuppressPattern = regexp.MustCompile(`(?i)code-analyzer-unsuppress(?:\(([^()]*(?:\([^)]*\)[^()]*)*)\))?`)
)

// ParseSuppressionMarkers finds the suppression markers in a file's content.
// A marker with an invalid selector is skipped with a warning to logger,
// which may be nil.
func ParseSuppressionMarkers(fileContent, filePath string, logger SuppressionLogger) []SuppressionMarker {
	markers := []SuppressionMarker{}
	for i, line := range strings.Split(fileContent, "\n") {
		lineNumber := i + 1
		for _, kind := range []struct {
			markerType SuppressionMarkerType
			pattern    *regexp.Regexp
		}{{SuppressionMarkerSuppress, suppressPattern}, {SuppressionMarkerUnsuppress, unsuppressPattern}} {
			for _, match := range kind.pattern.FindAllStringSubmatchIndex(line, -1) {
				group := ""
				if match[2] >= 0 {
					group = line[match[2]:match[3]]
				}
				selectorString := normalizeRuleSelectorString(group)
				selector, err := ToSelector(selectorString)
				if err != nil {
					if logger != nil {
						logger("warn", fmt.Sprintf("Invalid rule selector '%s' in %s marker at %s:%d. Error: %s",
							selectorString, kind.markerType, filePath, lineNumber, err.Error()))
					}
					continue
				}
				markers = append(markers, SuppressionMarker{
					Type:               kind.markerType,
					RuleSelector:       selector,
					RuleSelectorString: selectorString,
					LineNumber:         lineNumber,
				})
			}
		}
	}
	return markers
}

// normalizeRuleSelectorString trims the selector and returns "all" for an
// empty one.
func normalizeRuleSelectorString(selector string) string {
	trimmed := trimJSWhitespace(selector)
	if trimmed == "" {
		return "all"
	}
	return trimmed
}

// trimJSWhitespace trims the characters JavaScript's String.prototype.trim
// removes.
func trimJSWhitespace(s string) string {
	return strings.TrimFunc(s, func(r rune) bool {
		switch r {
		case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
			return true
		}
		return r >= 0x2000 && r <= 0x200a
	})
}

type parsedSelectorScope struct {
	scope  string
	engine string
}

// parseSelectorScope splits a selector into the scope "all", "engine" or
// "specific" (engine:rest).
func parseSelectorScope(selector string) parsedSelectorScope {
	if selector == "all" {
		return parsedSelectorScope{scope: "all"}
	}
	colonIndex := strings.Index(selector, ":")
	if colonIndex == -1 {
		return parsedSelectorScope{scope: "engine", engine: selector}
	}
	return parsedSelectorScope{scope: "specific", engine: selector[:colonIndex]}
}

// canUnsuppressEndSuppress reports whether an unsuppress marker ends an
// active suppression: unsuppress(all) ends any suppression and
// unsuppress(engine) ends suppressions of that engine.
func canUnsuppressEndSuppress(suppressSelector, unsuppressSelector string) bool {
	if suppressSelector == unsuppressSelector {
		return true
	}
	suppressParsed := parseSelectorScope(suppressSelector)
	unsuppressParsed := parseSelectorScope(unsuppressSelector)
	if unsuppressParsed.scope == "all" {
		return true
	}
	if unsuppressParsed.scope == "engine" {
		if (suppressParsed.scope == "engine" || suppressParsed.scope == "specific") && suppressParsed.engine == unsuppressParsed.engine {
			return true
		}
	}
	return false
}

// canSuppressCloseUnsuppress reports whether a suppress marker closes an
// active unsuppression: suppress(all) closes any unsuppression and
// suppress(engine) closes unsuppressions of that engine.
func canSuppressCloseUnsuppress(suppressSelector, unsuppressSelector string) bool {
	if suppressSelector == unsuppressSelector {
		return true
	}
	suppressParsed := parseSelectorScope(suppressSelector)
	unsuppressParsed := parseSelectorScope(unsuppressSelector)
	if suppressParsed.scope == "all" {
		return true
	}
	if suppressParsed.scope == "engine" {
		if (unsuppressParsed.scope == "engine" || unsuppressParsed.scope == "specific") && suppressParsed.engine == unsuppressParsed.engine {
			return true
		}
	}
	return false
}

type activeSuppressionState struct {
	isSuppressed bool
	startLine    int
	ruleSelector Selector
}

// activeStates is a map that keeps the insertion order of its keys, as a
// JavaScript Map does.
type activeStates struct {
	keys   []string
	states map[string]activeSuppressionState
}

func (a *activeStates) get(key string) (activeSuppressionState, bool) {
	state, ok := a.states[key]
	return state, ok
}

func (a *activeStates) set(key string, state activeSuppressionState) {
	if _, ok := a.states[key]; !ok {
		a.keys = append(a.keys, key)
	}
	a.states[key] = state
}

func (a *activeStates) delete(key string) {
	if _, ok := a.states[key]; !ok {
		return
	}
	delete(a.states, key)
	for i, k := range a.keys {
		if k == key {
			a.keys = append(a.keys[:i], a.keys[i+1:]...)
			return
		}
	}
}

// BuildSuppressionRanges converts markers, in line order, into ranges.  A
// more specific unsuppress inside a broader suppression creates an
// overlapping unsuppressed range; when ranges overlap, the one that starts
// last applies.
func BuildSuppressionRanges(markers []SuppressionMarker, filePath string) []SuppressionRange {
	ranges := []SuppressionRange{}
	active := &activeStates{states: map[string]activeSuppressionState{}}
	endAt := func(line int) *int {
		end := line
		return &end
	}

	for _, marker := range markers {
		switch marker.Type {
		case SuppressionMarkerSuppress:
			currentState, hasCurrent := active.get(marker.RuleSelectorString)
			if hasCurrent && currentState.isSuppressed {
				continue
			}
			statesToEnd := []string{}
			for _, activeSelector := range append([]string{}, active.keys...) {
				state := active.states[activeSelector]
				if !state.isSuppressed && activeSelector != marker.RuleSelectorString &&
					canSuppressCloseUnsuppress(marker.RuleSelectorString, activeSelector) {
					ranges = append(ranges, SuppressionRange{
						StartLine:          state.startLine,
						EndLine:            endAt(marker.LineNumber - 1),
						RuleSelector:       state.ruleSelector,
						RuleSelectorString: activeSelector,
						IsSuppressed:       false,
					})
					statesToEnd = append(statesToEnd, activeSelector)
				}
			}
			for _, s := range statesToEnd {
				active.delete(s)
			}
			if hasCurrent && !currentState.isSuppressed {
				ranges = append(ranges, SuppressionRange{
					StartLine:          currentState.startLine,
					EndLine:            endAt(marker.LineNumber - 1),
					RuleSelector:       marker.RuleSelector,
					RuleSelectorString: marker.RuleSelectorString,
					IsSuppressed:       false,
				})
			}
			active.set(marker.RuleSelectorString, activeSuppressionState{
				isSuppressed: true,
				startLine:    marker.LineNumber,
				ruleSelector: marker.RuleSelector,
			})
		case SuppressionMarkerUnsuppress:
			statesToEnd := []string{}
			for _, suppressSelector := range append([]string{}, active.keys...) {
				state := active.states[suppressSelector]
				if state.isSuppressed && canUnsuppressEndSuppress(suppressSelector, marker.RuleSelectorString) {
					ranges = append(ranges, SuppressionRange{
						StartLine:          state.startLine,
						EndLine:            endAt(marker.LineNumber - 1),
						RuleSelector:       state.ruleSelector,
						RuleSelectorString: suppressSelector,
						IsSuppressed:       true,
					})
					statesToEnd = append(statesToEnd, suppressSelector)
				}
			}
			for _, s := range statesToEnd {
				active.delete(s)
			}
			if len(statesToEnd) > 0 || marker.RuleSelectorString != "all" {
				active.set(marker.RuleSelectorString, activeSuppressionState{
					isSuppressed: false,
					startLine:    marker.LineNumber,
					ruleSelector: marker.RuleSelector,
				})
			}
		}
	}

	for _, selectorString := range active.keys {
		state := active.states[selectorString]
		ranges = append(ranges, SuppressionRange{
			StartLine:          state.startLine,
			EndLine:            nil,
			RuleSelector:       state.ruleSelector,
			RuleSelectorString: selectorString,
			IsSuppressed:       state.isSuppressed,
		})
	}
	return ranges
}

// ParseFileSuppressions parses the markers of a file's content into ranges.
func ParseFileSuppressions(fileContent, filePath string, logger SuppressionLogger) FileSuppressions {
	markers := ParseSuppressionMarkers(fileContent, filePath, logger)
	return FileSuppressions{FilePath: filePath, Ranges: BuildSuppressionRanges(markers, filePath)}
}

// IsTextFile reports whether a file looks like text rather than binary
// data.  A file that cannot be read is not text.
func IsTextFile(filePath string) bool {
	binary, err := isBinaryFile(filePath)
	return err == nil && !binary
}

// ExtractSuppressionsFromFiles parses the files that are not yet in
// suppressionsMap and stores their ranges.  Binary and unreadable files are
// stored with no ranges.
func ExtractSuppressionsFromFiles(filePaths []string, suppressionsMap *SuppressionsMap, logger SuppressionLogger) *SuppressionsMap {
	if suppressionsMap == nil {
		suppressionsMap = NewSuppressionsMap()
	}
	for _, filePath := range filePaths {
		if suppressionsMap.Has(filePath) {
			continue
		}
		if !IsTextFile(filePath) {
			suppressionsMap.Set(filePath, FileSuppressions{FilePath: filePath, Ranges: []SuppressionRange{}})
			continue
		}
		content, err := os.ReadFile(filePath)
		if err != nil {
			if logger != nil {
				logger("error", fmt.Sprintf("Failed to read file for suppression parsing: %s. Error: %s", filePath, err.Error()))
			}
			suppressionsMap.Set(filePath, FileSuppressions{FilePath: filePath, Ranges: []SuppressionRange{}})
			continue
		}
		suppressionsMap.Set(filePath, ParseFileSuppressions(string(content), filePath, logger))
	}
	return suppressionsMap
}

// IsViolationSuppressed reports whether the ranges of the violation's file
// suppress it.  Of the ranges that overlap the violation's primary location
// and select its rule, the one that starts last decides.
func IsViolationSuppressed(violation *Violation, fileSuppressions *FileSuppressions) bool {
	if fileSuppressions == nil || len(fileSuppressions.Ranges) == 0 {
		return false
	}
	primary := violation.PrimaryLocation()
	if primary.File() == "" || primary.StartLine() == nil {
		return false
	}
	startLine := *primary.StartLine()
	endLine := primary.EndLine()

	var selected *SuppressionRange
	highestStartLine := 0
	for i := range fileSuppressions.Ranges {
		r := &fileSuppressions.Ranges[i]
		if !doesRangeOverlapViolation(*r, startLine, endLine) || !violationMatchesSelector(r.RuleSelector, violation) {
			continue
		}
		if r.StartLine >= highestStartLine {
			selected = r
			highestStartLine = r.StartLine
		}
	}
	return selected != nil && selected.IsSuppressed
}

func doesRangeOverlapViolation(r SuppressionRange, violationStartLine int, violationEndLine *int) bool {
	violationEnd := violationStartLine
	if violationEndLine != nil {
		violationEnd = *violationEndLine
	}
	rangeEnd := math.MaxInt
	if r.EndLine != nil {
		rangeEnd = *r.EndLine
	}
	return violationStartLine <= rangeEnd && violationEnd >= r.StartLine
}

// violationMatchesSelector matches a selector against the violation's rule
// with the same names as rule selection, including "all" and the severity
// for every rule.
func violationMatchesSelector(selector Selector, violation *Violation) bool {
	return selector.MatchesSelectables(violation.Rule().selectables(false))
}

// FilterSuppressedViolations returns the violations that are not
// suppressed.
func FilterSuppressedViolations(violations []*Violation, suppressionsMap *SuppressionsMap) []*Violation {
	kept := []*Violation{}
	for _, violation := range violations {
		file := violation.PrimaryLocation().File()
		if file == "" {
			kept = append(kept, violation)
			continue
		}
		var fileSuppressions *FileSuppressions
		if fs, ok := suppressionsMap.Get(file); ok {
			fileSuppressions = &fs
		}
		if !IsViolationSuppressed(violation, fileSuppressions) {
			kept = append(kept, violation)
		}
	}
	return kept
}

// ProcessSuppressions reads the suppression markers of the violations' files
// and returns the violations that are not suppressed.  existing caches the
// files' ranges across calls; it may be nil.
func ProcessSuppressions(violations []*Violation, logger SuppressionLogger, existing *SuppressionsMap) []*Violation {
	if len(violations) == 0 {
		return violations
	}
	filePaths := uniqueViolationFiles(violations)
	if len(filePaths) == 0 {
		return violations
	}
	suppressionsMap := ExtractSuppressionsFromFiles(filePaths, existing, logger)
	return FilterSuppressedViolations(violations, suppressionsMap)
}

// uniqueViolationFiles returns the files of the violations' primary
// locations in the order they first appear.
func uniqueViolationFiles(violations []*Violation) []string {
	seen := map[string]bool{}
	files := []string{}
	for _, v := range violations {
		if file := v.PrimaryLocation().File(); file != "" && !seen[file] {
			seen[file] = true
			files = append(files, file)
		}
	}
	return files
}
