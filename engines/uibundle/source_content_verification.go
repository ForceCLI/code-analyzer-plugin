package uibundle

import (
	"errors"
	"fmt"
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsjson"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsnodes"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/sourcemap"
)

const (
	coverageThresholdLarge = 95
	coverageThresholdSmall = 70
	smallFileNodeCount     = 500
	typeMismatchThreshold  = 0.2
	astMatchToleranceBytes = 5

	virtualSourceRatioThresholdPct = 20
	// Minified Vite and webpack bundles put all code on line 1, starting
	// with a short unmapped bundler runtime.  Unmapped nodes with dangerous
	// patterns are reported from this column of line 1 on, the same
	// column coverage-analysis exempts, so that injected code cannot sit
	// between the exemptions of the two rules.
	line1BannerExemptChars = 2000
)

var significantNodeTypes = map[string]bool{
	"FunctionDeclaration":      true,
	"FunctionExpression":       true,
	"ArrowFunctionExpression":  true,
	"ClassDeclaration":         true,
	"ClassExpression":          true,
	"ClassMethod":              true,
	"ClassProperty":            true,
	"JSXElement":               true,
	"JSXFragment":              true,
	"CallExpression":           true,
	"NewExpression":            true,
	"MemberExpression":         true,
	"OptionalMemberExpression": true,
	"AssignmentExpression":     true,
	"VariableDeclaration":      true,
	"ImportDeclaration":        true,
	"ExportNamedDeclaration":   true,
	"ExportDefaultDeclaration": true,
	"ExportAllDeclaration":     true,
	"ReturnStatement":          true,
	"ThrowStatement":           true,
	"AwaitExpression":          true,
	"YieldExpression":          true,
}

func normalizeNodeType(t string) string {
	if t == "ExportNamedDeclaration" || t == "ExportDefaultDeclaration" || t == "ExportAllDeclaration" {
		return "ExportDeclaration"
	}
	return t
}

type significantNode struct {
	nodeType   string
	line       int
	column     int
	byteOffset int
	snippet    string
}

func validateSourceContent(sourcePath, distPath string, index sourceIndex) (validatorResult, error) {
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
		rawMap, err := jsjson.Parse(mapRaw)
		if err != nil {
			findings = append(findings, validatorFinding{
				RuleName: sourceContentVerificationRule,
				Message:  getMessage("SourceContentSourcemapNotJson", err.Error()),
				File:     mapPath,
			})
			return nil
		}
		tracer, err := sourcemap.NewTraceMap(mapRaw)
		if err != nil {
			findings = append(findings, validatorFinding{
				RuleName: sourceContentVerificationRule,
				Message:  getMessage("SourceContentSourcemapUnloadable", err.Error()),
				File:     mapPath,
			})
			return nil
		}
		if findings, err = runByteEqualAndRatioChecks(rawMap.(*jsjson.Object), mapPath, index, findings); err != nil {
			return err
		}
		compiledJS, err := jsstr.ReadFile(jsPath)
		if err != nil {
			return nil
		}
		findings = runASTChecks(jsPath, compiledJS, tracer, index, findings)
		return nil
	})
	if err != nil {
		return validatorResult{}, err
	}
	return validatorResult{Findings: findings}, nil
}

func runByteEqualAndRatioChecks(m *jsjson.Object, mapPath string, index sourceIndex, findings []validatorFinding) ([]validatorFinding, error) {
	sourcesValue, _ := m.Get("sources")
	sources, _ := sourcesValue.([]any)
	if len(sources) == 0 {
		return findings, nil
	}
	sourcesContent, _ := m.Get("sourcesContent")
	virtualCount, total := 0, 0
	for i, raw := range sources {
		if raw == nil {
			continue
		}
		total++
		rawString, ok := raw.(string)
		if !ok {
			return nil, errors.New("s.startsWith is not a function")
		}
		normalized := normalizeSourcePath(rawString)
		if isVirtualSource(normalized) {
			virtualCount++
			continue
		}
		if isDependency(normalized) || isAsset(normalized) {
			continue
		}
		submitted, hasSubmitted := index[normalized]
		embedded := elementAt(sourcesContent, i)
		if !hasSubmitted {
			findings = append(findings, validatorFinding{
				RuleName: sourceContentVerificationRule,
				Message:  getMessage("SourceContentReferencesUnknownSource", rawString, normalized),
				File:     mapPath,
			})
			continue
		}
		if embedded == nil {
			findings = append(findings, validatorFinding{
				RuleName: sourceContentVerificationRule,
				Message:  getMessage("SourceContentMissingInline", normalized),
				File:     mapPath,
			})
			continue
		}
		embeddedString, ok := embedded.(string)
		if !ok {
			return nil, errors.New("s.replace is not a function")
		}
		if jsstr.Trim(normalizeLineEndings(embeddedString)) != jsstr.Trim(normalizeLineEndings(submitted)) {
			findings = append(findings, validatorFinding{
				RuleName: sourceContentVerificationRule,
				Message:  getMessage("SourceContentBytewiseMismatch", normalized),
				File:     mapPath,
			})
		}
	}
	if total > 0 {
		virtualPct := float64(virtualCount) / float64(total) * 100
		if virtualPct > virtualSourceRatioThresholdPct {
			findings = append(findings, validatorFinding{
				RuleName: sourceContentVerificationRule,
				Message:  getMessage("SourceContentExcessiveVirtualSources", toFixed(virtualPct, 0), total, virtualSourceRatioThresholdPct),
				File:     mapPath,
			})
		}
	}
	return findings, nil
}

type sourceAST struct {
	nodes       []significantNode
	lineOffsets []int
}

func runASTChecks(jsPath, compiledJS string, tracer *sourcemap.TraceMap, index sourceIndex, findings []validatorFinding) []validatorFinding {
	nodes, err := collectSignificantNodes(compiledJS, true)
	if err != nil {
		return append(findings, validatorFinding{
			RuleName: sourceContentVerificationRule,
			Message:  getMessage("SourceContentCompiledParseFailed", err.Error()),
			File:     jsPath,
		})
	}
	if len(nodes) == 0 {
		return findings
	}
	sourceASTCache := map[string]*sourceAST{}
	mappedCount, typeMismatchCount := 0, 0
	var unmapped []significantNode
	var typeMismatches []string
	var orphanSources []string
	orphanSeen := map[string]bool{}

	for _, node := range nodes {
		orig := tracer.OriginalPositionFor(node.line, node.column)
		if !orig.HasSource {
			unmapped = append(unmapped, node)
			continue
		}
		mappedCount++
		normalized := normalizeSourcePath(orig.Source)
		if isVirtualSource(normalized) || isDependency(normalized) || isAsset(normalized) {
			continue
		}
		submittedContent, ok := index[normalized]
		if !ok {
			if !orphanSeen[normalized] {
				orphanSeen[normalized] = true
				orphanSources = append(orphanSources, normalized)
			}
			continue
		}
		ast := getSourceAST(normalized, submittedContent, sourceASTCache)
		if ast == nil {
			continue
		}
		srcOffset := lineColToByteOffset(ast.lineOffsets, orig.Line, orig.Column)
		srcNode := findNodeAtOffset(ast.nodes, srcOffset)
		if srcNode != nil && !nodeTypesCompatible(node.nodeType, srcNode.nodeType) {
			typeMismatchCount++
			if len(typeMismatches) < 5 {
				typeMismatches = append(typeMismatches, fmt.Sprintf("%s at %d:%d → %s at %s:%d:%d",
					node.nodeType, node.line, node.column, srcNode.nodeType, normalized, orig.Line, orig.Column))
			}
		}
	}

	total := len(nodes)
	coverage := float64(mappedCount) / float64(total) * 100
	threshold := coverageThresholdSmall
	if total >= smallFileNodeCount {
		threshold = coverageThresholdLarge
	}
	typeMismatchRatio := 0.0
	if mappedCount > 0 {
		typeMismatchRatio = float64(typeMismatchCount) / float64(mappedCount)
	}

	if coverage < float64(threshold) {
		findings = append(findings, validatorFinding{
			RuleName: sourceContentVerificationRule,
			Message:  getMessage("SourceContentCoverageBelowThreshold", toFixed(coverage, 1), threshold, mappedCount, total),
			File:     jsPath,
		})
		for _, node := range unmapped[:min(5, len(unmapped))] {
			findings = append(findings, validatorFinding{
				RuleName:    sourceContentVerificationRule,
				Message:     getMessage("SourceContentUnmappedNode", node.nodeType, node.line, node.column, truncate(node.snippet, 80)),
				File:        jsPath,
				StartLine:   intPtr(node.line),
				StartColumn: intPtr(node.column + 1),
			})
		}
	}

	if typeMismatchRatio >= typeMismatchThreshold {
		findings = append(findings, validatorFinding{
			RuleName: sourceContentVerificationRule,
			Message: getMessage("SourceContentTypeMismatchRatio", toFixed(typeMismatchRatio*100, 1),
				engineapi.JSONNumber(typeMismatchThreshold*100), typeMismatchCount, mappedCount),
			File: jsPath,
		})
		for _, mm := range typeMismatches {
			findings = append(findings, validatorFinding{
				RuleName: sourceContentVerificationRule,
				Message:  getMessage("SourceContentTypeMismatchDetail", mm),
				File:     jsPath,
			})
		}
	}

	dangerousCount := 0
	for _, n := range unmapped {
		if dangerousCount >= 10 {
			break
		}
		if (n.line > 1 || n.column >= line1BannerExemptChars) && containsDangerousPattern(n.snippet) {
			dangerousCount++
			findings = append(findings, validatorFinding{
				RuleName:    sourceContentVerificationRule,
				Message:     getMessage("SourceContentDangerousUnmapped", n.nodeType, n.line, n.column, truncate(n.snippet, 100)),
				File:        jsPath,
				StartLine:   intPtr(n.line),
				StartColumn: intPtr(n.column + 1),
			})
		}
	}

	if len(orphanSources) > 0 {
		listed := strings.Join(orphanSources[:min(5, len(orphanSources))], ", ")
		if len(orphanSources) > 5 {
			listed += ", …"
		}
		findings = append(findings, validatorFinding{
			RuleName: sourceContentVerificationRule,
			Message:  getMessage("SourceContentOrphanSources", len(orphanSources), listed),
			File:     jsPath,
		})
	}
	return findings
}

// collectSignificantNodes parses code and returns its significant nodes in
// traversal order, with snippets when withSnippets is set.
func collectSignificantNodes(code string, withSnippets bool) ([]significantNode, error) {
	parsed, err := jsnodes.Parse(code)
	if err != nil {
		return nil, err
	}
	var units []uint16
	ascii := jsstr.IsASCII(code)
	if withSnippets && !ascii {
		units = jsstr.ToUTF16(code)
	}
	var out []significantNode
	for _, n := range parsed {
		if !significantNodeTypes[n.Type] {
			continue
		}
		node := significantNode{
			nodeType:   normalizeNodeType(n.Type),
			line:       n.Line,
			column:     n.Column,
			byteOffset: n.Start,
		}
		if withSnippets {
			node.snippet = extractSnippet(code, units, ascii, n.Start, 60)
		}
		out = append(out, node)
	}
	return out, nil
}

func getSourceAST(normalized, content string, cache map[string]*sourceAST) *sourceAST {
	if ast, ok := cache[normalized]; ok {
		return ast
	}
	nodes, err := collectSignificantNodes(content, false)
	if err != nil {
		cache[normalized] = nil
		return nil
	}
	ast := &sourceAST{nodes: nodes, lineOffsets: buildLineOffsets(content)}
	cache[normalized] = ast
	return ast
}

// buildLineOffsets returns the UTF-16 offset of the start of each line,
// splitting at "\n" only.
func buildLineOffsets(text string) []int {
	offsets := []int{0}
	position := 0
	for _, r := range text {
		if r == '\n' {
			offsets = append(offsets, position+1)
		}
		if r >= 0x10000 {
			position += 2
		} else {
			position++
		}
	}
	return offsets
}

func lineColToByteOffset(lineOffsets []int, line1, col0 int64) int64 {
	line := max(0, line1-1)
	if line < int64(len(lineOffsets)) {
		return int64(lineOffsets[line]) + col0
	}
	return int64(lineOffsets[len(lineOffsets)-1]) + col0
}

// findNodeAtOffset returns the node whose offset is closest to offset,
// within astMatchToleranceBytes.  Traversal produces the nodes in document
// order, so a binary search finds the first candidate and a short scan
// covers the tolerance window.
func findNodeAtOffset(nodes []significantNode, offset int64) *significantNode {
	lowerTarget := offset - astMatchToleranceBytes
	lo, hi := 0, len(nodes)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if int64(nodes[mid].byteOffset) < lowerTarget {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	var best *significantNode
	bestDist := int64(math.MaxInt64)
	for i := lo; i < len(nodes); i++ {
		n := &nodes[i]
		if int64(n.byteOffset) > offset+astMatchToleranceBytes {
			break
		}
		dist := int64(n.byteOffset) - offset
		if dist < 0 {
			dist = -dist
		}
		if dist < bestDist {
			bestDist = dist
			best = n
		}
	}
	return best
}

var (
	functionTypes    = map[string]bool{"FunctionDeclaration": true, "FunctionExpression": true, "ArrowFunctionExpression": true}
	declarationTypes = map[string]bool{
		"FunctionDeclaration":     true,
		"ClassDeclaration":        true,
		"VariableDeclaration":     true,
		"FunctionExpression":      true,
		"ArrowFunctionExpression": true,
	}
)

func nodeTypesCompatible(generated, source string) bool {
	if generated == source {
		return true
	}
	if functionTypes[generated] && functionTypes[source] {
		return true
	}
	isCallOrNew := func(t string) bool { return t == "CallExpression" || t == "NewExpression" }
	if isCallOrNew(generated) && isCallOrNew(source) {
		return true
	}
	if (generated == "AssignmentExpression" && source == "VariableDeclaration") ||
		(generated == "VariableDeclaration" && source == "AssignmentExpression") {
		return true
	}
	if (generated == "MemberExpression" && source == "CallExpression") ||
		(generated == "CallExpression" && source == "MemberExpression") {
		return true
	}
	if generated == "ExportDeclaration" && declarationTypes[source] {
		return true
	}
	if source == "ExportDeclaration" && declarationTypes[generated] {
		return true
	}
	return false
}

// extractSnippet returns up to maxLen UTF-16 code units of text from
// offset, with "\n" replaced by a space and "\r" removed.
func extractSnippet(text string, units []uint16, ascii bool, offset, maxLen int) string {
	if ascii {
		if offset >= len(text) {
			return ""
		}
		s := text[offset:min(len(text), offset+maxLen)]
		return strings.ReplaceAll(strings.ReplaceAll(s, "\n", " "), "\r", "")
	}
	if offset >= len(units) {
		return ""
	}
	slice := units[offset:min(len(units), offset+maxLen)]
	out := make([]uint16, 0, len(slice))
	for _, c := range slice {
		switch c {
		case '\n':
			out = append(out, ' ')
		case '\r':
		default:
			out = append(out, c)
		}
	}
	return jsstr.FromUTF16(out)
}

// truncate shortens s to n UTF-16 code units followed by "…".
func truncate(s string, n int) string {
	if jsstr.Len(s) <= n {
		return s
	}
	return jsstr.Slice(s, 0, int64(n)) + "…"
}
