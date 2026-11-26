package uibundle

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsjson"
)

var (
	absoluteUnixRoot = regexp.MustCompile(`^/(?:Users|home|root|app|build|opt|tmp|var)/`)
	absoluteWinDrive = regexp.MustCompile(`^[A-Za-z]:[\\/]`)
	winUNC           = regexp.MustCompile(`^\\\\`)
	fileURL          = regexp.MustCompile(`(?i)^file://`)
)

func validatePathLeakage(distPath string) (validatorResult, error) {
	maps, parseErrors := collectSourceMaps(distPath)
	findings := []validatorFinding{}
	for _, e := range parseErrors {
		findings = append(findings, validatorFinding{
			RuleName: pathLeakageRule,
			Message:  getMessage("SourcemapNotValidJson", e.message),
			File:     e.path,
		})
	}
	for _, m := range maps {
		sources, _ := m.m.Get("sources")
		for _, source := range sources.([]any) {
			if !truthy(source) {
				continue
			}
			s := jsjson.ToString(source)
			if isLeaking(s) {
				findings = append(findings, validatorFinding{
					RuleName:    pathLeakageRule,
					Message:     getMessage("PathLeakageFinding", s),
					File:        m.path,
					StartLine:   intPtr(1),
					StartColumn: intPtr(1),
				})
			}
		}
	}
	return validatorResult{Findings: findings}, nil
}

func isLeaking(source string) bool {
	return absoluteUnixRoot.MatchString(source) ||
		absoluteWinDrive.MatchString(source) ||
		winUNC.MatchString(source) ||
		fileURL.MatchString(source)
}

// truthy reports whether a parsed JSON value is truthy in JavaScript.
func truthy(v any) bool {
	switch t := v.(type) {
	case nil:
		return false
	case bool:
		return t
	case float64:
		return t != 0 && t == t
	case string:
		return t != ""
	}
	return true
}
