package uibundle

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

const (
	uiBundleTag          = "UIBundle"
	uiBundleIntegrityTag = "UIBundleIntegrity"
)

const (
	missingSourcemapRule          = "missing-sourcemap"
	pathLeakageRule               = "path-leakage"
	invalidSourceReferencesRule   = "invalid-source-references"
	vlqIntegrityRule              = "vlq-integrity"
	sourceContentVerificationRule = "source-content-verification"
	coverageAnalysisRule          = "coverage-analysis"
	structuralCoherenceRule       = "structural-coherence"
	tokenConsistencyRule          = "token-consistency"
)

func rules() []engineapi.RuleDescription {
	tags := func() []string { return []string{uiBundleTag, uiBundleIntegrityTag} }
	return []engineapi.RuleDescription{
		{
			Name:          missingSourcemapRule,
			SeverityLevel: engineapi.SeverityHigh,
			Tags:          tags(),
			Description:   getMessage("MissingSourcemapRuleDescription"),
			ResourceURLs:  []string{"https://developer.mozilla.org/en-US/docs/Tools/Debugger/How_to/Use_a_source_map"},
		},
		{
			Name:          pathLeakageRule,
			SeverityLevel: engineapi.SeverityModerate,
			Tags:          tags(),
			Description:   getMessage("PathLeakageRuleDescription"),
			ResourceURLs:  []string{},
		},
		{
			Name:          invalidSourceReferencesRule,
			SeverityLevel: engineapi.SeverityHigh,
			Tags:          tags(),
			Description:   getMessage("InvalidSourceReferencesRuleDescription"),
			ResourceURLs:  []string{},
		},
		{
			Name:          vlqIntegrityRule,
			SeverityLevel: engineapi.SeverityHigh,
			Tags:          tags(),
			Description:   getMessage("VlqIntegrityRuleDescription"),
			ResourceURLs:  []string{"https://tc39.es/ecma426/#sec-mapping-groups"},
		},
		{
			Name:          sourceContentVerificationRule,
			SeverityLevel: engineapi.SeverityHigh,
			Tags:          tags(),
			Description:   getMessage("SourceContentVerificationRuleDescription"),
			ResourceURLs:  []string{"https://tc39.es/source-map/"},
		},
		{
			Name:          coverageAnalysisRule,
			SeverityLevel: engineapi.SeverityInfo,
			Tags:          tags(),
			Description:   getMessage("CoverageAnalysisRuleDescription"),
			ResourceURLs:  []string{},
		},
		{
			Name:          structuralCoherenceRule,
			SeverityLevel: engineapi.SeverityInfo,
			Tags:          tags(),
			Description:   getMessage("StructuralCoherenceRuleDescription"),
			ResourceURLs:  []string{},
		},
		{
			Name:          tokenConsistencyRule,
			SeverityLevel: engineapi.SeverityInfo,
			Tags:          tags(),
			Description:   getMessage("TokenConsistencyRuleDescription"),
			ResourceURLs:  []string{},
		},
	}
}

func isRuleName(name string) bool {
	for _, r := range rules() {
		if r.Name == name {
			return true
		}
	}
	return false
}
