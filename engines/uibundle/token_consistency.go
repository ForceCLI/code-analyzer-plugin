package uibundle

import (
	"errors"
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsjson"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/sourcemap"
)

const (
	tokenSampleInterval   = 20
	nameWindowTolerance   = 3
	verdictSuspicious     = 0.7
	verdictWarning        = 0.85
	maxListedMismatches   = 3
	categoryString        = "StringLiteral"
	categoryNumber        = "NumericLiteral"
	categoryIdentifier    = "Identifier"
	categoryPunctuation   = "Punctuation"
	categoryOther         = "Other"
	unknownExpectedLength = -1
)

// JSX runtimes write these names into the "names" array of a map.  The
// .tsx or .jsx source holds JSX syntax at the mapped position, not the
// name, so a mismatch for them on a JSX source is expected.  The same name
// on another kind of source is still reported.
var (
	jsxSyntheticNames = map[string]bool{"jsx": true, "jsxs": true, "jsxDEV": true, "Fragment": true}
	jsxSourcePattern  = regexp.MustCompile(`(?i)\.(tsx|jsx)$`)
)

type nameMismatch struct {
	expectedName string
	sourceFile   string
	line         int64
	col          int64
	foundText    string
}

type tokenReport struct {
	totalSampled     int
	consistent       int
	inconsistent     int
	nameMismatches   []nameMismatch
	consistencyScore float64
}

func validateTokenConsistency(sourcePath, distPath string, index sourceIndex) (validatorResult, error) {
	if reason, ok := sourceValidatorStat(sourcePath, distPath); !ok {
		return skipped(reason), nil
	}
	if index == nil {
		index = buildSourceIndex(sourcePath)
	}
	findings := []validatorFinding{}
	err := walk(distPath, func(jsPath string) error {
		if !isCompiledJS(jsPath) {
			return nil
		}
		mapPath := jsPath + ".map"
		mapRaw, err := jsstr.ReadFile(mapPath)
		if err != nil {
			return nil
		}
		tracer, err := sourcemap.NewTraceMap(mapRaw)
		if err != nil {
			return nil
		}
		compiledJS, err := jsstr.ReadFile(jsPath)
		if err != nil {
			return nil
		}
		report, err := analyzeTokenConsistency(tracer, compiledJS, index)
		if err != nil {
			return err
		}
		if report.totalSampled == 0 {
			return nil
		}
		score := toFixed(report.consistencyScore*100, 1)
		if report.consistencyScore < verdictSuspicious {
			findings = append(findings, validatorFinding{
				RuleName: tokenConsistencyRule,
				Message:  getMessage("TokenConsistencySuspicious", score, engineapi.JSONNumber(verdictSuspicious*100), report.consistent, report.totalSampled),
				File:     mapPath,
			})
		} else if report.consistencyScore < verdictWarning {
			findings = append(findings, validatorFinding{
				RuleName: tokenConsistencyRule,
				Message:  getMessage("TokenConsistencyBelowWarning", score, engineapi.JSONNumber(verdictWarning*100), report.consistent, report.totalSampled),
				File:     mapPath,
			})
		}
		if len(report.nameMismatches) > 0 {
			findings = append(findings, validatorFinding{
				RuleName: tokenConsistencyRule,
				Message:  getMessage("TokenNameMismatchSummary", len(report.nameMismatches), nameWindowTolerance),
				File:     mapPath,
			})
			listed := report.nameMismatches
			if len(listed) > maxListedMismatches {
				listed = listed[:maxListedMismatches]
			}
			for _, m := range listed {
				findings = append(findings, validatorFinding{
					RuleName: tokenConsistencyRule,
					Message:  getMessage("TokenNameMismatchDetail", m.expectedName, m.sourceFile, m.line+1, m.col+1, m.foundText),
					File:     mapPath,
				})
			}
		}
		return nil
	})
	if err != nil {
		return validatorResult{}, err
	}
	return validatorResult{Findings: findings}, nil
}

func analyzeTokenConsistency(tracer *sourcemap.TraceMap, compiledJS string, sourceContents map[string]string) (tokenReport, error) {
	compiledLines := splitLines(compiledJS)
	linesCache := map[string]*textLines{}
	lookupSubmitted := func(key string) *textLines {
		if lines, ok := linesCache[key]; ok {
			return lines
		}
		content, ok := sourceContents[key]
		if !ok {
			return nil
		}
		lines := splitLines(content)
		linesCache[key] = lines
		return lines
	}
	embeddedLinesCache := map[string]*textLines{}

	report := tokenReport{nameMismatches: []nameMismatch{}}
	idx := -1
	var failure error
	tracer.EachMapping(func(m sourcemap.Mapping) {
		idx++
		if failure != nil || idx%tokenSampleInterval != 0 {
			return
		}
		if !m.HasSource || !m.HasOriginal {
			return
		}
		srcRaw := m.Source
		normalized := normalizeSourcePath(srcRaw)
		if isDependency(normalized) || isAsset(normalized) || isVirtualSource(normalized) {
			return
		}
		sourceLines := lookupSubmitted(normalized)
		if sourceLines == nil {
			cached, ok := embeddedLinesCache[srcRaw]
			if ok {
				sourceLines = cached
			} else {
				if content, isString := tracer.SourceContentFor(srcRaw).(string); isString {
					sourceLines = splitLines(content)
				}
				embeddedLinesCache[srcRaw] = sourceLines
			}
		}
		if sourceLines == nil {
			return
		}
		srcLine := m.OriginalLine - 1
		srcCol := m.OriginalColumn
		dstLine := int64(m.GeneratedLine - 1)
		dstCol := m.GeneratedColumn

		// A JSX runtime call in the output maps to JSX syntax in the source,
		// so both the name and the token category differ.  Such samples
		// are left out of the score.
		if name, ok := m.Name.(string); ok && jsxSyntheticNames[name] && jsxSourcePattern.MatchString(normalized) {
			return
		}
		report.totalSampled++

		if srcLine < 0 {
			// lines[srcLine] is undefined for a negative index, and both
			// the name check and the classification read its length.
			failure = errors.New(errReadingUndefinedLength)
			return
		}
		if m.Name != nil {
			found, foundText := nameExistsNearInLines(sourceLines, srcLine, srcCol, m.Name)
			if !found && !isNamespacePrefixMatch(m.Name, foundText) {
				report.nameMismatches = append(report.nameMismatches, nameMismatch{
					expectedName: jsjson.ToString(m.Name),
					sourceFile:   normalized,
					line:         srcLine,
					col:          srcCol,
					foundText:    foundText,
				})
			}
		}
		genCat := classifyTokenAtInLines(compiledLines, dstLine, dstCol)
		srcCat := classifyTokenAtInLines(sourceLines, srcLine, srcCol)
		if categoriesAreConsistent(genCat, srcCat) {
			report.consistent++
		} else {
			report.inconsistent++
		}
	})
	if failure != nil {
		return tokenReport{}, failure
	}
	report.consistencyScore = 1.0
	if report.totalSampled > 0 {
		report.consistencyScore = float64(report.consistent) / float64(report.totalSampled)
	}
	return report, nil
}

func classifyTokenAt(text string, line0, col0 int64) string {
	return classifyTokenAtInLines(splitLines(text), line0, col0)
}

func classifyTokenAtInLines(lines *textLines, line0, col0 int64) string {
	if line0 >= lines.count() {
		return categoryOther
	}
	if col0 >= lines.length(line0) {
		return categoryOther
	}
	c := lines.unitAt(line0, col0)
	switch {
	case c == '"' || c == '\'' || c == '`':
		return categoryString
	case c >= '0' && c <= '9':
		return categoryNumber
	case (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '_' || c == '$':
		return categoryIdentifier
	case c >= 0 && jsstr.IsWhiteSpace(rune(c)):
		return categoryOther
	}
	return categoryPunctuation
}

func categoriesAreConsistent(gen, src string) bool {
	if gen == src {
		return true
	}
	if gen == categoryOther || src == categoryOther {
		return true
	}
	return (gen == categoryNumber && src == categoryIdentifier) || (gen == categoryIdentifier && src == categoryNumber)
}

// expectedLength returns expected.length for a name of any JSON type, or
// unknownExpectedLength when JavaScript would read undefined.
func expectedLength(expected any) int64 {
	switch v := expected.(type) {
	case string:
		return int64(jsstr.Len(v))
	case []any:
		return int64(len(v))
	}
	return unknownExpectedLength
}

func nameExistsNearInLines(lines *textLines, line0, col0 int64, expected any) (bool, string) {
	if line0 >= lines.count() {
		return false, ""
	}
	expectedString, isString := expected.(string)
	length := expectedLength(expected)
	for offset := int64(0); offset <= nameWindowTolerance; offset++ {
		for _, dir := range []int64{1, -1} {
			checkCol := col0 + offset*dir
			if checkCol < 0 {
				continue
			}
			word := extractWordAt(lines, line0, checkCol, length, 5)
			if isString && word == expectedString {
				return true, word
			}
			if offset == 0 {
				break
			}
		}
	}
	return false, extractWordAt(lines, line0, col0, length, 10)
}

// isNamespacePrefixMatch recognizes a qualified name such as
// "SelectPrimitive.Viewport" whose mapping points at the container
// identifier "SelectPrimitive", which bundlers produce for namespace
// imports.  It applies only when the expected name is qualified and the
// found text is exactly its first segment.
func isNamespacePrefixMatch(expected any, foundText string) bool {
	if foundText == "" {
		return false
	}
	s, ok := expected.(string)
	if !ok {
		return false
	}
	u := jsstr.ToUTF16(s)
	dot := -1
	for i, c := range u {
		if c == '.' {
			dot = i
			break
		}
	}
	if dot <= 0 {
		return false
	}
	return jsstr.FromUTF16(u[:dot]) == foundText
}

// extractWordAt returns the run of [A-Za-z0-9_$] characters starting at
// col, at most expectedLen+extra of them.  An unknown expected length
// makes the limit NaN in JavaScript, which yields "".
func extractWordAt(lines *textLines, line, col, expectedLen, extra int64) string {
	if col >= lines.length(line) || expectedLen == unknownExpectedLength {
		return ""
	}
	end := min(lines.length(line), col+expectedLen+extra)
	var out []byte
	for i := col; i < end; i++ {
		c := lines.unitAt(line, i)
		if (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '$' {
			out = append(out, byte(c))
		} else {
			break
		}
	}
	return string(out)
}
