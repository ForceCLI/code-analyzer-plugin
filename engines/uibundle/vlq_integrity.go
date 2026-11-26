package uibundle

import (
	"errors"

	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsjson"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/jsstr"
	"github.com/ForceCLI/code-analyzer-plugin/engines/uibundle/internal/sourcemap"
)

func validateVlqIntegrity(distPath string) (validatorResult, error) {
	findings := []validatorFinding{}
	err := walk(distPath, func(file string) error {
		if !isSourcemap(file) {
			return nil
		}
		raw, err := jsstr.ReadFile(file)
		if err != nil {
			return nil
		}
		parsed, err := jsjson.Parse(raw)
		if err != nil {
			findings = append(findings, validatorFinding{
				RuleName: vlqIntegrityRule,
				Message:  getMessage("SourcemapNotValidJson", err.Error()),
				File:     file,
			})
			return nil
		}
		if parsed == nil {
			return errors.New("Cannot read properties of null (reading 'mappings')")
		}
		object, _ := parsed.(*jsjson.Object)
		var mappingsValue, sourcesValue, namesValue any
		if object != nil {
			mappingsValue, _ = object.Get("mappings")
			sourcesValue, _ = object.Get("sources")
			namesValue, _ = object.Get("names")
		}
		mappings, ok := mappingsValue.(string)
		if !ok {
			findings = append(findings, validatorFinding{
				RuleName: vlqIntegrityRule,
				Message:  getMessage("SourcemapMissingMappings"),
				File:     file,
			})
			return nil
		}
		sources, ok := sourcesValue.([]any)
		if !ok {
			findings = append(findings, validatorFinding{
				RuleName: vlqIntegrityRule,
				Message:  getMessage("SourcemapMissingSourcesArray"),
				File:     file,
			})
			return nil
		}
		// The JavaScript decoder never throws, so the VlqDecodingFailed
		// message is not produced.
		decoded := sourcemap.Decode(mappings)
		sourcesLen := int64(len(sources))
		var namesLen int64
		if names, ok := namesValue.([]any); ok {
			namesLen = int64(len(names))
		}
		for lineIdx, segments := range decoded {
			for segIdx, seg := range segments {
				if seg.Len >= 4 {
					srcIdx := seg.Values[1]
					if srcIdx < 0 || srcIdx >= sourcesLen {
						findings = append(findings, validatorFinding{
							RuleName: vlqIntegrityRule,
							Message:  getMessage("SegmentSourceIndexOutOfRange", lineIdx+1, segIdx+1, srcIdx, sourcesLen),
							File:     file,
						})
					}
				}
				if seg.Len == 5 {
					nameIdx := seg.Values[4]
					if nameIdx < 0 || nameIdx >= namesLen {
						findings = append(findings, validatorFinding{
							RuleName: vlqIntegrityRule,
							Message:  getMessage("SegmentNameIndexOutOfRange", lineIdx+1, segIdx+1, nameIdx, namesLen),
							File:     file,
						})
					}
				}
			}
		}
		return nil
	})
	if err != nil {
		return validatorResult{}, err
	}
	return validatorResult{Findings: findings}, nil
}
