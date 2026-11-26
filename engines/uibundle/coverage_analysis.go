package uibundle

import (
	"os"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/sourcemap"
)

const (
	unmappedThreshold    = 50
	excessiveUnmappedPct = 5.0
	line1ExemptChars     = 2000
	// A line of at least denseLineMinLength characters is the output of a
	// minifier that maps each token; the small gaps between its mappings
	// are not a sign of tampering, so such a line needs a gap of
	// denseLineUnmappedThreshold characters to count as an unmapped
	// region.  source-content-verification still checks smaller
	// injections at the AST level.
	denseLineMinLength         = 5000
	denseLineUnmappedThreshold = 2000
	// Only the largest regions of a file are reported.  The cumulative
	// finding still counts all of them.
	maxRegionsEmittedPerFile = 5
)

type unmappedRegion struct {
	line     int
	startCol int64
	endCol   int64
	length   int64
}

type coverageReport struct {
	totalChars         int64
	mappedChars        int64
	coveragePct        float64
	unmappedRegions    []unmappedRegion
	excessiveUnmapped  bool
	unmappedCountedPct float64
}

func validateCoverageAnalysis(distPath string) (validatorResult, error) {
	info, err := os.Stat(distPath)
	if err != nil {
		return skipped("dist path not found: " + distPath), nil
	}
	if !info.IsDir() {
		return skipped("dist path is not a directory: " + distPath), nil
	}
	findings := []validatorFinding{}
	_ = walk(distPath, func(jsPath string) error {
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
		report := analyzeCoverage(tracer, compiledJS)
		regions := append([]unmappedRegion(nil), report.unmappedRegions...)
		sort.SliceStable(regions, func(i, j int) bool { return regions[i].length > regions[j].length })
		if len(regions) > maxRegionsEmittedPerFile {
			regions = regions[:maxRegionsEmittedPerFile]
		}
		for _, region := range regions {
			findings = append(findings, validatorFinding{
				RuleName:    coverageAnalysisRule,
				Message:     getMessage("CoverageUnmappedRegion", region.line, region.startCol, region.endCol, region.length),
				File:        jsPath,
				StartLine:   intPtr(region.line),
				StartColumn: intPtr(int(region.startCol + 1)),
			})
		}
		if report.excessiveUnmapped {
			findings = append(findings, validatorFinding{
				RuleName: coverageAnalysisRule,
				Message:  getMessage("CoverageExcessiveCumulative", toFixed(report.unmappedCountedPct, 2), report.totalChars, engineapi.JSONNumber(excessiveUnmappedPct)),
				File:     jsPath,
			})
		}
		return nil
	})
	return validatorResult{Findings: findings}, nil
}

func analyzeCoverage(tracer *sourcemap.TraceMap, compiledJS string) coverageReport {
	lines := strings.Split(compiledJS, "\n")
	lineCount := len(lines)
	lineCols := make([][]int64, lineCount)
	tracer.EachMapping(func(m sourcemap.Mapping) {
		dstLine := m.GeneratedLine - 1
		if dstLine >= 0 && dstLine < lineCount {
			lineCols[dstLine] = append(lineCols[dstLine], m.GeneratedColumn)
		}
	})
	for i, cols := range lineCols {
		sort.Slice(cols, func(a, b int) bool { return cols[a] < cols[b] })
		write := 0
		for _, col := range cols {
			if write == 0 || col != cols[write-1] {
				cols[write] = col
				write++
			}
		}
		lineCols[i] = cols[:write]
	}

	var totalChars, mappedChars int64
	regions := []unmappedRegion{}
	// Gaps on a dense line that are too small to be reported as regions
	// still count toward the cumulative finding, less the exempt start of
	// line 1.
	var subThresholdCounted int64
	addSubThreshold := func(lineIdx int, startCol, endCol int64) {
		if lineIdx == 0 {
			countableStart := max(startCol, line1ExemptChars)
			if endCol > countableStart {
				subThresholdCounted += endCol - countableStart
			}
		} else {
			subThresholdCounted += endCol - startCol
		}
	}

	for i := 0; i < lineCount; i++ {
		lineLen := int64(jsstr.Len(lines[i]))
		totalChars += lineLen
		if lineLen == 0 {
			continue
		}
		isDense := lineLen >= denseLineMinLength
		var regionThreshold int64 = unmappedThreshold
		if isDense {
			regionThreshold = denseLineUnmappedThreshold
		}
		cols := lineCols[i]
		if len(cols) == 0 {
			if lineLen >= regionThreshold {
				regions = append(regions, unmappedRegion{line: i + 1, startCol: 0, endCol: lineLen, length: lineLen})
			} else if isDense && lineLen >= unmappedThreshold {
				addSubThreshold(i, 0, lineLen)
			}
			continue
		}
		// A mapping covers the characters up to the next mapping, but at
		// most unmappedThreshold of them, so that one mapping cannot cover
		// an arbitrarily long minified tail.
		var prevBoundary int64
		for k := 0; k <= len(cols); k++ {
			boundary := lineLen
			if k < len(cols) {
				boundary = cols[k]
			}
			gap := boundary - prevBoundary
			if k == 0 {
				if gap >= regionThreshold {
					regions = append(regions, unmappedRegion{line: i + 1, startCol: prevBoundary, endCol: boundary, length: gap})
				} else if isDense && gap >= unmappedThreshold {
					addSubThreshold(i, prevBoundary, boundary)
				}
			} else {
				covered := min(gap, unmappedThreshold)
				mappedChars += covered
				uncovered := gap - covered
				if uncovered >= regionThreshold {
					regions = append(regions, unmappedRegion{line: i + 1, startCol: prevBoundary + covered, endCol: boundary, length: uncovered})
				} else if isDense && uncovered >= unmappedThreshold {
					addSubThreshold(i, prevBoundary+covered, boundary)
				}
			}
			prevBoundary = boundary
		}
	}

	coveragePct := 100.0
	if totalChars > 0 {
		coveragePct = float64(mappedChars) / float64(totalChars) * 100
	}
	totalUnmappedCounted := subThresholdCounted
	for _, region := range regions {
		if region.line == 1 {
			if region.endCol > line1ExemptChars {
				countableStart := max(region.startCol, line1ExemptChars)
				totalUnmappedCounted += region.endCol - countableStart
			}
		} else {
			totalUnmappedCounted += region.length
		}
	}
	var unmappedCountedPct float64
	if totalChars > 0 {
		unmappedCountedPct = float64(totalUnmappedCounted) / float64(totalChars) * 100
	}
	return coverageReport{
		totalChars:         totalChars,
		mappedChars:        mappedChars,
		coveragePct:        coveragePct,
		unmappedRegions:    regions,
		excessiveUnmapped:  unmappedCountedPct > excessiveUnmappedPct,
		unmappedCountedPct: unmappedCountedPct,
	}
}
