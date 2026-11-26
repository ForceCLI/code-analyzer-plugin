package uibundle

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
)

func validateMissingSourcemaps(distPath string) (validatorResult, error) {
	info, err := os.Stat(distPath)
	if err != nil {
		return skipped("dist path not found: " + distPath), nil
	}
	if !info.IsDir() {
		return skipped("dist path is not a directory: " + distPath), nil
	}
	jsFiles, err := collectJSFiles(distPath)
	if err != nil {
		return validatorResult{}, err
	}
	findings := []validatorFinding{}
	for _, jsFile := range jsFiles {
		if hasSourcemap(jsFile, distPath) {
			continue
		}
		rel, _ := filepath.Rel(distPath, jsFile)
		findings = append(findings, validatorFinding{
			RuleName:    missingSourcemapRule,
			Message:     getMessage("MissingSourcemapForFile", rel),
			File:        jsFile,
			StartLine:   intPtr(1),
			StartColumn: intPtr(1),
		})
		content, err := jsstr.ReadFile(jsFile)
		if err != nil {
			continue
		}
		if containsDangerousAPI(content) {
			var hits []string
			for _, p := range dangerousAPIPatterns {
				if strings.Contains(content, p) {
					hits = append(hits, p)
				}
			}
			findings = append(findings, validatorFinding{
				RuleName:    missingSourcemapRule,
				Message:     getMessage("OrphanJsWithDangerousApi", strings.Join(hits, ", ")),
				File:        jsFile,
				StartLine:   intPtr(1),
				StartColumn: intPtr(1),
			})
		}
	}
	return validatorResult{Findings: findings}, nil
}

// collectJSFiles lists the compiled JavaScript files under root.  Unlike
// walk, it fails when a folder cannot be read, as upstream does.
func collectJSFiles(root string) ([]string, error) {
	var out []string
	var visit func(dir string) error
	visit = func(dir string) error {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return err
		}
		for _, entry := range entries {
			full := filepath.Join(dir, entry.Name())
			if entry.IsDir() {
				if err := visit(full); err != nil {
					return err
				}
			} else if entry.Type().IsRegular() && isCompiledJS(entry.Name()) {
				out = append(out, full)
			}
		}
		return nil
	}
	err := visit(root)
	return out, err
}

var (
	urlSuffix    = regexp.MustCompile(`[?#].*$`)
	remoteScheme = regexp.MustCompile(`(?i)^[a-z]+://`)
)

// hasSourcemap reports whether jsFile has a co-located .map file or a
// sourceMappingURL comment naming a source map file inside distPath.  It
// uses lstat, as the walkers skip symbolic links: a linked map would
// otherwise pass here and be scanned by no rule.
func hasSourcemap(jsFile, distPath string) bool {
	if info, err := os.Lstat(jsFile + ".map"); err == nil && info.Mode().IsRegular() {
		return true
	}
	contents, err := jsstr.ReadFile(jsFile)
	if err != nil {
		return false
	}
	url, ok := findSourceMappingURL(contents)
	if !ok {
		return false
	}
	url = urlSuffix.ReplaceAllString(url, "")
	if strings.HasPrefix(url, "data:") {
		return false
	}
	if remoteScheme.MatchString(url) {
		return false
	}
	resolved := url
	if !filepath.IsAbs(resolved) {
		resolved = filepath.Join(filepath.Dir(jsFile), url)
	}
	resolved = filepath.Clean(resolved)
	relToDist, err := filepath.Rel(distPath, resolved)
	if err != nil || strings.HasPrefix(relToDist, "..") || filepath.IsAbs(relToDist) {
		return false
	}
	if !isSourcemap(resolved) {
		return false
	}
	info, err := os.Lstat(resolved)
	return err == nil && info.Mode().IsRegular()
}

// findSourceMappingURL matches
// /^[/\s]*[#@]\s*sourceMappingURL\s*=\s*(\S+)/m with JavaScript's
// definitions of \s and of line starts, and returns the first group.
func findSourceMappingURL(contents string) (string, bool) {
	runes := []rune(contents)
	for start := 0; start <= len(runes); start++ {
		if start > 0 && !isLineTerminator(runes[start-1]) {
			continue
		}
		if url, ok := matchSourceMappingURLAt(runes, start); ok {
			return url, true
		}
	}
	return "", false
}

func isLineTerminator(r rune) bool {
	return r == '\n' || r == '\r' || r == 0x2028 || r == 0x2029
}

func matchSourceMappingURLAt(runes []rune, i int) (string, bool) {
	for i < len(runes) && (runes[i] == '/' || jsstr.IsWhiteSpace(runes[i])) {
		i++
	}
	if i >= len(runes) || (runes[i] != '#' && runes[i] != '@') {
		return "", false
	}
	i++
	for i < len(runes) && jsstr.IsWhiteSpace(runes[i]) {
		i++
	}
	const keyword = "sourceMappingURL"
	if i+len(keyword) > len(runes) || string(runes[i:i+len(keyword)]) != keyword {
		return "", false
	}
	i += len(keyword)
	for i < len(runes) && jsstr.IsWhiteSpace(runes[i]) {
		i++
	}
	if i >= len(runes) || runes[i] != '=' {
		return "", false
	}
	i++
	for i < len(runes) && jsstr.IsWhiteSpace(runes[i]) {
		i++
	}
	start := i
	for i < len(runes) && !jsstr.IsWhiteSpace(runes[i]) {
		i++
	}
	if i == start {
		return "", false
	}
	return string(runes[start:i]), true
}
