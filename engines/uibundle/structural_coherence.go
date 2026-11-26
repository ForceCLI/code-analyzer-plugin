package uibundle

import (
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/sourcemap"
)

const (
	whitespaceSampleInterval     = 10
	whitespaceSuspicionThreshold = 0.8
	jumpRatioWarn                = 0.5
	maxListedBounds              = 10
	errReadingUndefinedLength    = "Cannot read properties of undefined (reading 'length')"
)

type boundsViolation struct {
	sourceFile  string
	claimedLine int64
	claimedCol  int64
	actualLines int64
}

type coherenceReport struct {
	totalMappingsChecked   int
	boundsViolations       []boundsViolation
	whitespaceOnlyMappings int
	whitespaceSampleCount  int
	suspiciousJumpRatio    float64
}

// sourceValidatorStat checks the folders of the validators that compare
// the build output with the source tree.
func sourceValidatorStat(sourcePath, distPath string) (string, bool) {
	sourceInfo, err := statPath(sourcePath)
	if err != nil {
		return "source path not found: " + sourcePath, false
	}
	distInfo, err := statPath(distPath)
	if err != nil {
		return "dist path not found: " + distPath, false
	}
	if !sourceInfo || !distInfo {
		return "source and dist must both be directories", false
	}
	return "", true
}

func validateStructuralCoherence(sourcePath, distPath string, index sourceIndex) (validatorResult, error) {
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
		report, err := analyzeCoherence(tracer, index)
		if err != nil {
			return err
		}
		if report.totalMappingsChecked == 0 {
			return nil
		}
		if len(report.boundsViolations) > 0 {
			findings = append(findings, validatorFinding{
				RuleName: structuralCoherenceRule,
				Message:  getMessage("CoherenceBoundsSummary", len(report.boundsViolations)),
				File:     mapPath,
			})
			listed := report.boundsViolations
			if len(listed) > maxListedBounds {
				listed = listed[:maxListedBounds]
			}
			for _, v := range listed {
				findings = append(findings, validatorFinding{
					RuleName: structuralCoherenceRule,
					Message:  getMessage("CoherenceBoundsDetail", v.sourceFile, v.claimedLine+1, v.claimedCol+1, v.actualLines),
					File:     mapPath,
				})
			}
		}
		if report.whitespaceSampleCount > 0 {
			wsRatio := float64(report.whitespaceOnlyMappings) / float64(report.whitespaceSampleCount)
			if wsRatio > whitespaceSuspicionThreshold {
				findings = append(findings, validatorFinding{
					RuleName: structuralCoherenceRule,
					Message: getMessage("CoherenceWhitespaceSuspicious", toFixed(wsRatio*100, 1), report.whitespaceOnlyMappings,
						report.whitespaceSampleCount, engineapi.JSONNumber(whitespaceSuspicionThreshold*100)),
					File: mapPath,
				})
			}
		}
		if report.suspiciousJumpRatio > jumpRatioWarn {
			findings = append(findings, validatorFinding{
				RuleName: structuralCoherenceRule,
				Message:  getMessage("CoherenceCrossFileJumpsSuspicious", toFixed(report.suspiciousJumpRatio, 2), engineapi.JSONNumber(jumpRatioWarn)),
				File:     mapPath,
			})
		}
		return nil
	})
	if err != nil {
		return validatorResult{}, err
	}
	return validatorResult{Findings: findings}, nil
}

func analyzeCoherence(tracer *sourcemap.TraceMap, sourceContents map[string]string) (coherenceReport, error) {
	submittedLines := map[string]*textLines{}
	lookupSubmitted := func(key string) (*textLines, bool) {
		if lines, ok := submittedLines[key]; ok {
			return lines, true
		}
		content, ok := sourceContents[key]
		if !ok {
			return nil, false
		}
		lines := splitLines(content)
		submittedLines[key] = lines
		return lines, true
	}
	embeddedLines := map[string]*textLines{}

	report := coherenceReport{boundsViolations: []boundsViolation{}}
	var prevSource string
	hasPrevSource := false
	var prevDstLine int
	hasPrevDstLine := false
	consecutivePairs, crossFileJumps, sampleIndex := 0, 0, 0
	var failure error

	tracer.EachMapping(func(m sourcemap.Mapping) {
		if failure != nil || !m.HasSource || !m.HasOriginal {
			return
		}
		srcRaw := m.Source
		normalized := normalizeSourcePath(srcRaw)
		if isAsset(normalized) || isDependency(normalized) {
			return
		}
		srcLine := m.OriginalLine - 1
		srcCol := m.OriginalColumn
		dstLine := m.GeneratedLine - 1

		lines, ok := lookupSubmitted(normalized)
		if !ok {
			lines, ok = embeddedLines[srcRaw]
			if !ok {
				if content, isString := tracer.SourceContentFor(srcRaw).(string); isString {
					lines = splitLines(content)
					embeddedLines[srcRaw] = lines
					ok = true
				}
			}
			if !ok {
				return
			}
		}

		report.totalMappingsChecked++
		actualLines := lines.count()
		if srcLine >= actualLines {
			report.boundsViolations = append(report.boundsViolations, boundsViolation{normalized, srcLine, srcCol, actualLines})
		} else {
			if srcLine < 0 {
				// lines[srcLine] is undefined for a negative index, and
				// reading its length throws in JavaScript.
				failure = errors.New(errReadingUndefinedLength)
				return
			}
			if srcCol > lines.length(srcLine) {
				report.boundsViolations = append(report.boundsViolations, boundsViolation{normalized, srcLine, srcCol, actualLines})
			}
		}

		if sampleIndex%whitespaceSampleInterval == 0 && srcLine < actualLines {
			report.whitespaceSampleCount++
			if pointsToWhitespaceOrCommentInLines(lines, srcLine, srcCol) {
				report.whitespaceOnlyMappings++
			}
		}
		sampleIndex++

		if hasPrevDstLine && dstLine == prevDstLine && hasPrevSource {
			consecutivePairs++
			if prevSource != srcRaw {
				crossFileJumps++
			}
		}
		prevSource, hasPrevSource = srcRaw, true
		prevDstLine, hasPrevDstLine = dstLine, true
	})
	if failure != nil {
		return coherenceReport{}, failure
	}
	if consecutivePairs > 0 {
		report.suspiciousJumpRatio = float64(crossFileJumps) / float64(consecutivePairs)
	}
	return report, nil
}

func pointsToWhitespaceOrComment(source string, line0, col0 int64) bool {
	return pointsToWhitespaceOrCommentInLines(splitLines(source), line0, col0)
}

func pointsToWhitespaceOrCommentInLines(lines *textLines, line0, col0 int64) bool {
	if line0 >= lines.count() {
		return false
	}
	lineLen := lines.length(line0)
	if col0 >= lineLen {
		return true
	}
	start := col0
	if start < 0 {
		start = max(lineLen+start, 0)
	}
	i := start
	for i < lineLen && jsstr.IsWhiteSpace(rune(lines.unitAt(line0, i))) {
		i++
	}
	if i == lineLen {
		return true
	}
	if startsWithComment(lines, line0, i, lineLen) {
		return true
	}
	first := int64(0)
	for first < lineLen && jsstr.IsWhiteSpace(rune(lines.unitAt(line0, first))) {
		first++
	}
	last := lineLen
	for last > first && jsstr.IsWhiteSpace(rune(lines.unitAt(line0, last-1))) {
		last--
	}
	if startsWithComment(lines, line0, first, last) {
		return true
	}
	return last-first >= 2 && lines.unitAt(line0, last-2) == '*' && lines.unitAt(line0, last-1) == '/'
}

// startsWithComment reports whether the text of line from i to end
// starts with "//", "/*" or "*".
func startsWithComment(lines *textLines, line, i, end int64) bool {
	if i >= end {
		return false
	}
	c := lines.unitAt(line, i)
	if c == '*' {
		return true
	}
	if c == '/' && i+1 < end {
		next := lines.unitAt(line, i+1)
		return next == '/' || next == '*'
	}
	return false
}
