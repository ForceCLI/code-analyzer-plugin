package uibundle

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"

	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsjson"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
)

var (
	virtualSchemes = regexp.MustCompile(`^(?:webpack|rollup|vite|esbuild|node):`)
	dataURL        = regexp.MustCompile(`(?i)^data:`)
	httpURL        = regexp.MustCompile(`(?i)^https?://`)
)

func validateInvalidSourceReferences(distPath string) (validatorResult, error) {
	maps, parseErrors := collectSourceMaps(distPath)
	findings := []validatorFinding{}
	for _, e := range parseErrors {
		findings = append(findings, validatorFinding{
			RuleName: invalidSourceReferencesRule,
			Message:  getMessage("SourcemapNotValidJson", e.message),
			File:     e.path,
		})
	}
	for _, m := range maps {
		mapDir := filepath.Dir(m.path)
		sourcesValue, _ := m.m.Get("sources")
		sources := sourcesValue.([]any)
		contents, _ := m.m.Get("sourcesContent")
		sourceRoot, hasSourceRoot := m.m.Get("sourceRoot")
		if !hasSourceRoot || sourceRoot == nil {
			sourceRoot = ""
		}
		for i, source := range sources {
			if !truthy(source) {
				continue
			}
			if isVirtualOrRemote(jsjson.ToString(source)) {
				continue
			}
			if elementAt(contents, i) != nil {
				continue
			}
			s, ok := source.(string)
			if !ok {
				return validatorResult{}, nodeTypeError("path", source)
			}
			resolved, err := resolveSourcePath(s, sourceRoot, mapDir)
			if err != nil {
				return validatorResult{}, err
			}
			if _, err := os.Stat(resolved); err != nil {
				findings = append(findings, validatorFinding{
					RuleName:    invalidSourceReferencesRule,
					Message:     getMessage("SourceFileDoesNotExist", s, resolved),
					File:        m.path,
					StartLine:   intPtr(1),
					StartColumn: intPtr(1),
				})
			}
		}
	}
	return validatorResult{Findings: findings}, nil
}

// elementAt returns value[i] as JavaScript evaluates it for a parsed JSON
// value: an array element, a character of a string, or a property of an
// object; nil when there is none.
func elementAt(value any, i int) any {
	switch v := value.(type) {
	case []any:
		if i < len(v) {
			return v[i]
		}
	case string:
		if u := jsstr.ToUTF16(v); i < len(u) {
			return jsstr.FromUTF16(u[i : i+1])
		}
	case *jsjson.Object:
		e, _ := v.Get(strconv.Itoa(i))
		return e
	}
	return nil
}

func isVirtualOrRemote(source string) bool {
	return virtualSchemes.MatchString(source) || dataURL.MatchString(source) || httpURL.MatchString(source)
}

func resolveSourcePath(source string, sourceRoot any, mapDir string) (string, error) {
	if filepath.IsAbs(source) {
		return source, nil
	}
	withRoot := source
	if truthy(sourceRoot) {
		root, ok := sourceRoot.(string)
		if !ok {
			return "", nodeTypeError("path", sourceRoot)
		}
		withRoot = filepath.Join(root, source)
	}
	if filepath.IsAbs(withRoot) {
		return withRoot, nil
	}
	return filepath.Join(mapDir, withRoot), nil
}
