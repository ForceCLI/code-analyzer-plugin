package pmd

import (
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// Languages of the engine (constants.ts).  PMD calls JavaScript
// "ecmascript"; the engine converts between the two names.
const (
	LanguageApex        = "apex"
	LanguageHTML        = "html"
	LanguageJavaScript  = "javascript"
	LanguageTypeScript  = "typescript"
	LanguageVisualforce = "visualforce"
	LanguageXML         = "xml"
)

// allLanguages lists the languages of the Language enum in its order.
var allLanguages = []string{LanguageApex, LanguageHTML, LanguageJavaScript, LanguageTypeScript, LanguageVisualforce, LanguageXML}

// pmdAvailableLanguages are the languages PMD rules exist for; TypeScript
// is only available in CPD.
var pmdAvailableLanguages = []string{LanguageApex, LanguageHTML, LanguageJavaScript, LanguageVisualforce, LanguageXML}

// languageToStandardRulesets is PmdRuleDescriber.LANGUAGE_TO_STANDARD_RULESETS
// for the languages the engine describes.
var languageToStandardRulesets = map[string][]string{
	"apex": {
		"category/apex/bestpractices.xml",
		"category/apex/codestyle.xml",
		"category/apex/design.xml",
		"category/apex/documentation.xml",
		"category/apex/errorprone.xml",
		"category/apex/performance.xml",
		"category/apex/security.xml",
	},
	"ecmascript": {
		"category/ecmascript/bestpractices.xml",
		"category/ecmascript/codestyle.xml",
		"category/ecmascript/errorprone.xml",
		"category/ecmascript/performance.xml",
	},
	"html":        {"category/html/bestpractices.xml"},
	"visualforce": {"category/visualforce/security.xml"},
	"xml":         {"category/xml/bestpractices.xml", "category/xml/errorprone.xml"},
}

// sfcaRulesetsToMakeAvailable are the rulesets of sfca-pmd-rules that the
// engine adds to every describe (SFCA_RULESETS_TO_MAKE_AVAILABLE).
var sfcaRulesetsToMakeAvailable = []string{
	"sfca/rulesets/AppExchange_apex.xml",
	"sfca/rulesets/AppExchange_html.xml",
	"sfca/rulesets/AppExchange_javascript.xml",
	"sfca/rulesets/AppExchange_visualforce.xml",
	"sfca/rulesets/AppExchange_xml.xml",
}

// sharedRuleNames lists the PMD rule names that several languages use
// (SHARED_RULE_NAMES); the first language keeps the plain name.
var sharedRuleNames = map[string][]string{
	"ForLoopsMustUseBraces":    {LanguageApex, LanguageJavaScript},
	"IfElseStmtsMustUseBraces": {LanguageApex, LanguageJavaScript},
	"IfStmtsMustUseBraces":     {LanguageApex, LanguageJavaScript},
	"WhileLoopsMustUseBraces":  {LanguageApex, LanguageJavaScript},
}

type ruleMapping struct {
	name     string
	severity engineapi.SeverityLevel
	tags     []string
}

var ruleMappingsByName = sync.OnceValue(func() map[string]ruleMapping {
	m := make(map[string]ruleMapping, len(ruleMappings))
	for _, rm := range ruleMappings {
		m[rm.name] = rm
	}
	return m
})

// ruleInfo is PmdRuleInfo, what the describe command of the wrapper jar
// reports for a rule.
type ruleInfo struct {
	Name string
	// LanguageID is PMD's language id.
	LanguageID      string
	Description     string
	ExternalInfoURL string
	RuleSets        []string
	Priority        string
	RuleSetFile     string
	Def             *ruleDef
}

var loadedRulesets struct {
	sync.Mutex
	byFile map[string]*ruleset
}

// rulesetFor returns the vendored ruleset file, read once.
func rulesetFor(file string) (*ruleset, error) {
	loadedRulesets.Lock()
	defer loadedRulesets.Unlock()
	if rs, ok := loadedRulesets.byFile[file]; ok {
		return rs, nil
	}
	rs, err := loadRuleset(file)
	if err != nil {
		return nil, err
	}
	if loadedRulesets.byFile == nil {
		loadedRulesets.byFile = map[string]*ruleset{}
	}
	loadedRulesets.byFile[file] = rs
	return rs, nil
}

// describeRulesFor is PmdRuleDescriber.describeRulesFor with the vendored
// rulesets: the rules of the given rulesets, then of the standard rulesets
// of the languages, that belong to one of the languages (PMD language
// ids).  A rule whose language and name were seen before is not added
// again; the name of its ruleset is added to the first one's.
func describeRulesFor(rulesetFileNames []string, languages []string) ([]*ruleInfo, error) {
	files := append([]string{}, rulesetFileNames...)
	for _, lang := range languages {
		files = append(files, languageToStandardRulesets[lang]...)
	}
	var infos []*ruleInfo
	byKey := map[string]*ruleInfo{}
	for _, file := range files {
		rs, err := rulesetFor(file)
		if err != nil {
			return nil, err
		}
		for _, r := range rs.Rules {
			if !slices.Contains(languages, r.Language) {
				continue
			}
			key := r.Language + "::" + r.Name
			if existing, ok := byKey[key]; ok {
				existing.RuleSets = append(existing.RuleSets, rs.Name)
				continue
			}
			info := &ruleInfo{
				Name:            r.Name,
				LanguageID:      r.Language,
				Description:     limitedDescription(r),
				ExternalInfoURL: r.ExternalInfoURL,
				RuleSets:        []string{rs.Name},
				Priority:        r.PriorityName(),
				RuleSetFile:     rs.File,
				Def:             r,
			}
			byKey[key] = info
			infos = append(infos, info)
		}
	}
	return infos, nil
}

var (
	javaWhitespace = regexp.MustCompile(`[ \t\n\x0B\f\r]+`)
	markdownLink   = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
)

// limitedDescription is PmdRuleDescriber.getLimitedDescription: the
// description with white space collapsed and markdown links replaced by
// their text, clipped near 500 characters (UTF-16 units) with a link to
// the rule's documentation.
func limitedDescription(r *ruleDef) string {
	d := javaTrim(r.Description)
	d = javaWhitespace.ReplaceAllString(d, " ")
	d = markdownLink.ReplaceAllString(d, "$1")
	units := utf16.Encode([]rune(d))
	if len(units) <= 500 {
		return d
	}
	url := r.ExternalInfoURL
	if url == "" {
		url = "null"
	}
	clipText := "... Learn more: " + url
	clipLocation := 500 - len(utf16.Encode([]rune(clipText)))
	for i := 0; i < 10; i++ {
		if units[clipLocation-i] == ' ' {
			clipLocation -= i
			break
		}
	}
	return string(utf16.Decode(units[:clipLocation])) + clipText
}

// javaTrim removes the leading and trailing characters up to U+0020, as
// String.trim does.
func javaTrim(s string) string {
	return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' })
}

// toPmdLanguageID converts a language of the engine to PMD's id.
func toPmdLanguageID(language string) string {
	if language == LanguageJavaScript {
		return "ecmascript"
	}
	return language
}

// toLanguage converts PMD's language id to the engine's language.
func toLanguage(pmdLanguageID string) string {
	if pmdLanguageID == "ecmascript" {
		return LanguageJavaScript
	}
	return pmdLanguageID
}

// toUniqueRuleName gives the rules of shared names in languages other than
// Apex a "-<language>" suffix.
func toUniqueRuleName(ruleName, language string) string {
	if _, shared := sharedRuleNames[ruleName]; shared && language != LanguageApex {
		return ruleName + "-" + language
	}
	return ruleName
}

var categoryTags = []string{
	engineapi.TagBestPractices, engineapi.TagCodeStyle, engineapi.TagDesign, engineapi.TagDocumentation,
	engineapi.TagErrorProne, engineapi.TagSecurity, engineapi.TagPerformance,
}

// toRuleDescription converts a rule info as the engine does.  The rules
// of RULE_MAPPINGS take its severity and tags; the names of other
// rulesets that list the rule are added as tags.  A rule that is not in
// RULE_MAPPINGS is a custom rule.
func toRuleDescription(info *ruleInfo) engineapi.RuleDescription {
	language := toLanguage(info.LanguageID)
	name := toUniqueRuleName(info.Name, language)
	var customRulesetNameTags []string
	for _, rs := range info.RuleSets {
		tag := strings.ReplaceAll(rs, " ", "")
		if slices.Contains(categoryTags, tag) || strings.HasPrefix(tag, "AppExchange_") {
			continue
		}
		customRulesetNameTags = append(customRulesetNameTags, tag)
	}
	var severity engineapi.SeverityLevel
	var tags []string
	if mapping, ok := ruleMappingsByName()[name]; ok {
		severity = mapping.severity
		if len(customRulesetNameTags) > 0 {
			severity = toSeverityLevel(info.Priority)
		}
		tags = append(append([]string{}, mapping.tags...), customRulesetNameTags...)
	} else {
		severity = toSeverityLevel(info.Priority)
		languageTag := strings.ToUpper(language[:1]) + language[1:]
		tags = append([]string{engineapi.TagRecommended}, customRulesetNameTags...)
		tags = append(tags, languageTag, engineapi.TagCustom)
	}
	urls := []string{}
	if info.ExternalInfoURL != "" {
		urls = []string{info.ExternalInfoURL}
	}
	return engineapi.RuleDescription{
		Name:          name,
		SeverityLevel: severity,
		Tags:          tags,
		Description:   info.Description,
		ResourceURLs:  urls,
	}
}

// toSeverityLevel maps PMD's priority names to severity levels.
func toSeverityLevel(priority string) engineapi.SeverityLevel {
	switch priority {
	case "High":
		return engineapi.SeverityHigh
	case "Medium", "Medium High":
		return engineapi.SeverityModerate
	}
	return engineapi.SeverityLow
}

// fetchRuleInfoByRuleName finds the rule of a unique rule name.  A name
// with a "-<language>" suffix names the rule of that language; a shared
// name without suffix names the rule of its first language.
func fetchRuleInfoByRuleName(infos []*ruleInfo, uniqueRuleName string) *ruleInfo {
	pmdRuleName := uniqueRuleName
	language := ""
	if i := strings.Index(uniqueRuleName, "-"); i > 0 {
		pmdRuleName = uniqueRuleName[:i]
		language = uniqueRuleName[i+1:]
	} else if languages, shared := sharedRuleNames[pmdRuleName]; shared {
		language = languages[0]
	}
	for _, info := range infos {
		if info.Name == pmdRuleName && (language == "" || toLanguage(info.LanguageID) == language) {
			return info
		}
	}
	return nil
}
