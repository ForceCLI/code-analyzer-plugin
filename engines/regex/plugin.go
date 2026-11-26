package regex

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// EngineName is the name of the regex engine.
const EngineName = "regex"

// RuleResourceURLs are the resource URLs of the built-in rules that have
// them.
var RuleResourceURLs = map[string][]string{
	"AvoidTermsWithImplicitBias": {"https://www.salesforce.com/news/stories/salesforce-updates-technical-language-in-ongoing-effort-to-address-implicit-bias/"},
}

// TermsWithImplicitBias are the terms the AvoidTermsWithImplicitBias rule
// reports.
var TermsWithImplicitBias = []string{"whitelist", "blacklist", "brownout", "blackout", "slave"}

// Plugin creates the regex engine.
type Plugin struct {
	clock engineapi.Clock
}

// NewPlugin returns the regex engine plugin.
func NewPlugin() engineapi.EnginePlugin {
	return &Plugin{clock: engineapi.RealClock{}}
}

// SetClock replaces the clock that decides which API versions the
// AvoidOldSalesforceApiVersions rule reports.  Tests use it.
func (p *Plugin) SetClock(clock engineapi.Clock) {
	p.clock = clock
}

// AvailableEngineNames returns ["regex"].
func (p *Plugin) AvailableEngineNames() []string {
	return []string{EngineName}
}

// DescribeEngineConfig describes the configuration of the regex engine.
// It panics for another engine name, as the upstream method throws.
func (p *Plugin) DescribeEngineConfig(engineName string) engineapi.ConfigDescription {
	if err := validateEngineName(engineName); err != nil {
		panic(err)
	}
	return ConfigDescription()
}

// CreateEngineConfig validates the configuration of the regex engine.
func (p *Plugin) CreateEngineConfig(_ context.Context, engineName string, extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	return validateAndNormalizeConfig(extractor)
}

// CreateEngine creates the regex engine with the built-in rules followed by
// the custom rules of resolvedConfig.
func (p *Plugin) CreateEngine(_ context.Context, engineName string, resolvedConfig *engineapi.ConfigObject) (engineapi.Engine, error) {
	if err := validateEngineName(engineName); err != nil {
		return nil, err
	}
	rules, err := CreateBaseRules(p.clock.Now())
	if err != nil {
		return nil, err
	}
	custom, err := rulesFromConfig(resolvedConfig)
	if err != nil {
		return nil, err
	}
	for _, name := range custom.Names() {
		rule, _ := custom.Get(name)
		rules.Set(name, rule)
	}
	return NewEngine(rules, RuleResourceURLs), nil
}

func validateEngineName(engineName string) error {
	if engineName != EngineName {
		return errors.New(getMessage("UnsupportedEngineName", engineName))
	}
	return nil
}

// CreateBaseRules returns the built-in rules for the date now.  If a rule
// contains a group named "target", the violation covers that group instead
// of the whole match.
func CreateBaseRules(now time.Time) (*Rules, error) {
	rules := NewRules()
	rules.Set("NoTrailingWhitespace", &Rule{
		Regex:            `/(?<target>((?<=\S.*)[ \t]+(?=\r?\n|$))|((?<=([ \t]*\r?\n)([ \t]*\r?\n))[ \t]*\r?\n))/g`,
		FileExtensions:   []string{".cls", ".trigger"},
		Description:      getMessage("TrailingWhitespaceRuleDescription"),
		ViolationMessage: getMessage("TrailingWhitespaceRuleMessage"),
		Severity:         engineapi.SeverityInfo,
		Tags:             []string{engineapi.TagRecommended, engineapi.TagCodeStyle, engineapi.TagApex},
	})
	rules.Set("NoMixedIndentation", &Rule{
		Regex:            `/^(?<target>[ \t]*(\t[ ]+|[ ]+\t)[ \t]*)/gm`,
		FileExtensions:   []string{".cls", ".trigger"},
		Description:      getMessage("MixedIndentationRuleDescription"),
		ViolationMessage: getMessage("MixedIndentationRuleMessage"),
		Severity:         engineapi.SeverityModerate,
		Tags:             []string{engineapi.TagRecommended, engineapi.TagCodeStyle, engineapi.TagApex},
	})
	terms, _ := engineapi.MarshalJSONNoEscape(TermsWithImplicitBias)
	rules.Set("AvoidTermsWithImplicitBias", &Rule{
		Regex:            `/\b(((black|white)\s*list\w*)|((black|brown)\s*out\w*)|(slaves?\b))/gi`,
		Description:      getMessage("AvoidTermsWithImplicitBiasRuleDescription"),
		ViolationMessage: getMessage("AvoidTermsWithImplicitBiasRuleMessage", string(terms)),
		Severity:         engineapi.SeverityInfo,
		Tags:             []string{engineapi.TagRecommended, engineapi.TagBestPractices},
	})
	apiVersionRule, err := createAvoidOldSalesforceApiVersionsRule(now)
	if err != nil {
		return nil, err
	}
	rules.Set("AvoidOldSalesforceApiVersions", apiVersionRule)
	rules.Set("AvoidGetHeapSizeInLoop", &Rule{
		Regex:            `/(((for|while)\s*\([^)]*\))|(do))\s*\{[^}]*\b(?<target>Limits\.getHeapSize\(\))/gi`,
		FileExtensions:   []string{".cls", ".trigger"},
		Description:      getMessage("AvoidGetHeapSizeInLoopRuleDescription"),
		ViolationMessage: getMessage("AvoidGetHeapSizeInLoopRuleMessage"),
		Severity:         engineapi.SeverityHigh,
		Tags:             []string{engineapi.TagRecommended, engineapi.TagPerformance, engineapi.TagApex},
	})
	// The expression matches, in order: that the method is in an abstract
	// or virtual class, a private method signature (the target), and an
	// apiVersion below 61.0 in the -meta.xml contents appended to the file.
	rules.Set("MinVersionForAbstractVirtualClassesWithPrivateMethod", &Rule{
		Regex:            `/(^|\s+)(virtual|abstract)[^{]*\s+class\s+.*\n\s*(?<target>private [^{]+\([^)]*\)\s*{).*<apiVersion>\s*([1-9]|[1-5][0-9]|60)(\.[0-9])?\s*<\/apiVersion>/gis`,
		FileExtensions:   []string{".cls", ".trigger"},
		Description:      getMessage("MinVersionForAbstractVirtualClassesWithPrivateMethodRuleDescription"),
		ViolationMessage: getMessage("MinVersionForAbstractVirtualClassesWithPrivateMethodRuleMessage"),
		Severity:         engineapi.SeverityHigh,
		Tags:             []string{engineapi.TagRecommended, engineapi.TagBestPractices, engineapi.TagApex},
		IncludeMetadata:  true,
	})
	return rules, nil
}

func createAvoidOldSalesforceApiVersionsRule(now time.Time) (*Rule, error) {
	version := salesforceAPIVersionFor(now.Local().AddDate(-3, 0, 0))
	regex, err := avoidOldSalesforceApiVersionsRegex(version)
	if err != nil {
		return nil, err
	}
	return &Rule{
		Regex:            regex,
		FileExtensions:   []string{".xml"},
		Description:      getMessage("AvoidOldSalesforceApiVersionsRuleDescription"),
		ViolationMessage: getMessage("AvoidOldSalesforceApiVersionsRuleMessage", version),
		Tags:             []string{engineapi.TagRecommended, engineapi.TagSecurity, engineapi.TagXML},
		Severity:         engineapi.SeverityHigh,
	}, nil
}

func avoidOldSalesforceApiVersionsRegex(version int) (string, error) {
	if version < 20 || version >= 100 {
		return "", errors.New("This method only works for API versions that are >= 20.0 and < 100.0. Please contact Salesforce to fix this method.")
	}
	tens, ones := version/10, version%10
	forbidden := fmt.Sprintf(`([1-9]|[1-%d][0-9]|%d[0-%d])(\.[0-9])?`, tens-1, tens, ones)
	return `/<apiVersion>(?<target>` + forbidden + `)<\/apiVersion>/g`, nil
}

// salesforceAPIVersionFor returns the API version of the release that was
// current at date: Spring from February, Summer from June, Winter from
// October.
func salesforceAPIVersionFor(date time.Time) int {
	date = date.UTC()
	year, month := date.Year(), int(date.Month())-1
	switch {
	case month >= 1 && month < 5:
		return (year - 2004) * 3
	case month >= 5 && month < 9:
		return (year-2004)*3 + 1
	}
	return (year-2004)*3 + 2
}
