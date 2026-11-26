package regex

import (
	"errors"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// Rule is a rule of the regex engine.
type Rule struct {
	// Regex is the regular expression in the /pattern/flags form that
	// JavaScript's RegExp.prototype.toString produces.
	Regex string
	// RegexIgnore, when not empty, is an expression in the same form;
	// matches of Regex whose text also matches it are not violations.
	RegexIgnore string
	// FileExtensions are the lower case extensions of the files the rule
	// applies to; nil when the rule applies to all text files.
	FileExtensions   []string
	Description      string
	ViolationMessage string
	Tags             []string
	Severity         engineapi.SeverityLevel
	// IncludeMetadata appends the contents of the file's -meta.xml file to
	// the contents that are matched.  Only built-in rules set it.
	IncludeMetadata bool
}

// Rules holds rules in the order they are described.
type Rules struct {
	names []string
	rules map[string]*Rule
}

// NewRules returns an empty rule list.
func NewRules() *Rules {
	return &Rules{rules: map[string]*Rule{}}
}

// Set adds a rule, or replaces the rule of the same name in its position.
func (r *Rules) Set(name string, rule *Rule) {
	if _, ok := r.rules[name]; !ok {
		r.names = append(r.names, name)
	}
	r.rules[name] = rule
}

// Get returns the named rule.
func (r *Rules) Get(name string) (*Rule, bool) {
	rule, ok := r.rules[name]
	return rule, ok
}

// Names returns the rule names in order.
func (r *Rules) Names() []string {
	return append([]string(nil), r.names...)
}

const (
	fileExtPatternString    = `/^([.][a-zA-Z0-9-_]+)+$/`
	ruleNamePatternString   = `/^[A-Za-z@][A-Za-z_0-9@\-/]*$/`
	regexStringPatternLabel = `/^\/(.*)\/(.*)$/`
)

var (
	fileExtPattern  = regexp.MustCompile(`^([.][a-zA-Z0-9-_]+)+$`)
	ruleNamePattern = regexp.MustCompile(`^[A-Za-z@][A-Za-z_0-9@\-/]*$`)
)

// DefaultSeverityLevel is the severity of a custom rule that does not set
// one.
const DefaultSeverityLevel = engineapi.SeverityModerate

// ConfigDescription describes the configuration of the regex engine.
func ConfigDescription() engineapi.ConfigDescription {
	return engineapi.ConfigDescription{
		Overview: getMessage("ConfigOverview"),
		FieldDescriptions: []engineapi.ConfigFieldDescription{{
			Field:           "custom_rules",
			DescriptionText: getMessage("ConfigFieldDescription_custom_rules"),
			ValueType:       "object",
			DefaultValue:    engineapi.NewConfigObject(),
		}},
	}
}

// validateAndNormalizeConfig validates the user's configuration and
// returns {custom_rules: {name: rule}} with every default filled in.
func validateAndNormalizeConfig(extractor *engineapi.ConfigValueExtractor) (*engineapi.ConfigObject, error) {
	if err := extractor.ValidateContainsOnlySpecifiedKeys([]string{"custom_rules"}); err != nil {
		return nil, err
	}
	customRulesExtractor, err := extractor.ExtractObjectAsExtractor("custom_rules", nil)
	if err != nil {
		return nil, err
	}
	customRules := engineapi.NewConfigObject()
	for _, ruleName := range customRulesExtractor.Keys() {
		if !ruleNamePattern.MatchString(ruleName) {
			return nil, errors.New(getMessage("InvalidRuleName", ruleName, customRulesExtractor.FieldPath(""), ruleNamePatternString))
		}
		ruleExtractor, err := customRulesExtractor.ExtractRequiredObjectAsExtractor(ruleName)
		if err != nil {
			return nil, err
		}
		description, err := ruleExtractor.ExtractRequiredString("description", nil)
		if err != nil {
			return nil, err
		}
		rawRegex, err := ruleExtractor.ExtractRequiredString("regex", nil)
		if err != nil {
			return nil, err
		}
		regexString, err := validateRegexString(rawRegex, ruleExtractor.FieldPath("regex"))
		if err != nil {
			return nil, err
		}
		rawIgnore, err := ruleExtractor.ExtractString("regex_ignore", "", nil)
		if err != nil {
			return nil, err
		}
		ignoreString := ""
		if rawIgnore != "" {
			if ignoreString, err = validateRegexString(rawIgnore, ruleExtractor.FieldPath("regex_ignore")); err != nil {
				return nil, err
			}
		}
		rawExtensions, err := ruleExtractor.ExtractArray("file_extensions", func(element any, fieldPath string) (any, error) {
			return engineapi.ValidateString(element, fieldPath, fileExtPattern)
		}, nil)
		if err != nil {
			return nil, err
		}
		violationMessage, err := ruleExtractor.ExtractString("violation_message",
			getMessage("RuleViolationMessage", regexString, ruleName, description), nil)
		if err != nil {
			return nil, err
		}
		severity, err := ruleExtractor.ExtractSeverityLevel("severity", DefaultSeverityLevel)
		if err != nil {
			return nil, err
		}
		tags, err := ruleExtractor.ExtractArray("tags", func(element any, fieldPath string) (any, error) {
			return engineapi.ValidateString(element, fieldPath, nil)
		}, []any{engineapi.TagRecommended, engineapi.TagCustom})
		if err != nil {
			return nil, err
		}
		rule := engineapi.ObjectOf(
			"regex", regexString,
			"description", description,
			"violation_message", violationMessage,
			"severity", float64(severity),
			"tags", tags,
		)
		if rawExtensions != nil {
			rule.Set("file_extensions", normalizeFileExtensions(rawExtensions))
		}
		if ignoreString != "" {
			rule.Set("regex_ignore", ignoreString)
		}
		customRules.Set(ruleName, rule)
	}
	return engineapi.ObjectOf("custom_rules", customRules), nil
}

func normalizeFileExtensions(raw []any) []any {
	seen := map[string]bool{}
	normalized := []any{}
	for _, ext := range raw {
		lower := jsToLowerCase(ext.(string))
		if !seen[lower] {
			seen[lower] = true
			normalized = append(normalized, lower)
		}
	}
	return normalized
}

// jsToLowerCase is String.prototype.toLowerCase for the strings this
// engine lowers: file names and extensions.
func jsToLowerCase(s string) string {
	return strings.ToLower(s)
}

// convertToRegex parses a /pattern/flags string.  The g flag is required.
func convertToRegex(value string) (*jsregex.RegExp, error) {
	pattern, modifiers, ok := splitRegexString(value)
	if !ok {
		return nil, errors.New(getMessage("InvalidRegexDueToBadPattern", value, regexStringPatternLabel))
	}
	if !strings.Contains(modifiers, "g") {
		return nil, errors.New(getMessage("InvalidRegexDueToGlobalModifierNotProvided", value, "/"+pattern+"/g"+modifiers))
	}
	re, err := jsregex.New(pattern, modifiers)
	if err != nil {
		return nil, errors.New(getMessage("InvalidRegexDueToError", value, err.Error()))
	}
	return re, nil
}

// splitRegexString matches value against /^\/(.*)\/(.*)$/: the pattern is
// the text between the first character, which must be '/', and the last
// '/'.  Line terminators never match '.', so a value containing one does
// not match.
func splitRegexString(value string) (string, string, bool) {
	if strings.ContainsAny(value, "\n\r  ") || !strings.HasPrefix(value, "/") {
		return "", "", false
	}
	last := strings.LastIndex(value, "/")
	if last < 1 {
		return "", "", false
	}
	return value[1:last], value[last+1:], true
}

func validateRegexString(value, fieldName string) (string, error) {
	re, err := convertToRegex(value)
	if err != nil {
		return "", errors.New(getMessage("InvalidConfigurationValueWithReason", fieldName, err.Error()))
	}
	return re.String(), nil
}

// rulesFromConfig reads the custom rules of a resolved configuration.
func rulesFromConfig(resolvedConfig *engineapi.ConfigObject) (*Rules, error) {
	rules := NewRules()
	value, ok := resolvedConfig.Get("custom_rules")
	if !ok || value == nil {
		return rules, nil
	}
	customRules, ok := value.(*engineapi.ConfigObject)
	if !ok {
		return nil, errors.New("custom_rules of the resolved regex engine configuration is not an object")
	}
	for _, name := range customRules.Keys() {
		raw, _ := customRules.Get(name)
		object, ok := raw.(*engineapi.ConfigObject)
		if !ok {
			return nil, errors.New("custom rule " + name + " of the resolved regex engine configuration is not an object")
		}
		rule := &Rule{
			Regex:            stringValue(object, "regex"),
			RegexIgnore:      stringValue(object, "regex_ignore"),
			Description:      stringValue(object, "description"),
			ViolationMessage: stringValue(object, "violation_message"),
			Tags:             stringsValue(object, "tags"),
			Severity:         DefaultSeverityLevel,
		}
		if severity, ok := object.Get("severity"); ok {
			if f, ok := engineapi.ToFloat(severity); ok {
				rule.Severity = engineapi.SeverityLevel(int(f))
			}
		}
		if object.Has("file_extensions") {
			rule.FileExtensions = stringsValue(object, "file_extensions")
		}
		if include, ok := object.Get("include_metadata"); ok {
			rule.IncludeMetadata, _ = include.(bool)
		}
		rules.Set(name, rule)
	}
	return rules, nil
}

func stringValue(object *engineapi.ConfigObject, key string) string {
	v, _ := object.Get(key)
	s, _ := v.(string)
	return s
}

func stringsValue(object *engineapi.ConfigObject, key string) []string {
	v, _ := object.Get(key)
	switch values := v.(type) {
	case []string:
		return append([]string{}, values...)
	case []any:
		out := make([]string, 0, len(values))
		for _, value := range values {
			if s, ok := value.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
