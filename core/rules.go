package core

import (
	"errors"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// SeverityLevel is the severity of a rule: 1 (Critical) is the most severe
// and 5 (Info) the least.
type SeverityLevel = engineapi.SeverityLevel

const (
	SeverityCritical = engineapi.SeverityCritical
	SeverityHigh     = engineapi.SeverityHigh
	SeverityModerate = engineapi.SeverityModerate
	SeverityLow      = engineapi.SeverityLow
	SeverityInfo     = engineapi.SeverityInfo
)

// AllSeverityLevels lists the severity levels from Critical to Info.
var AllSeverityLevels = []SeverityLevel{SeverityCritical, SeverityHigh, SeverityModerate, SeverityLow, SeverityInfo}

// Rule describes one rule of an engine.  Besides the rules that engines
// describe, code analyzer uses rules named UnexpectedEngineError and
// UninstantiableEngineError for the violations it reports when an engine
// fails.
type Rule struct {
	engineName string
	desc       engineapi.RuleDescription
}

// NewRule returns the rule of engineName described by desc.
func NewRule(engineName string, desc engineapi.RuleDescription) *Rule {
	return &Rule{engineName: engineName, desc: desc}
}

func newUnexpectedEngineErrorRule(engineName string) *Rule {
	return &Rule{
		engineName: engineName,
		desc: engineapi.RuleDescription{
			Name:          "UnexpectedEngineError",
			SeverityLevel: SeverityCritical,
			Tags:          []string{},
			Description:   getMessage("UnexpectedEngineErrorRuleDescription", engineName),
			ResourceURLs:  []string{},
		},
	}
}

func newUninstantiableEngineErrorRule(engineName string) *Rule {
	return &Rule{
		engineName: engineName,
		desc: engineapi.RuleDescription{
			Name:          "UninstantiableEngineError",
			SeverityLevel: SeverityCritical,
			Tags:          []string{},
			Description:   getMessage("UninstantiableEngineErrorRuleDescription", engineName),
			ResourceURLs:  []string{},
		},
	}
}

// Name returns the name of the rule.
func (r *Rule) Name() string { return r.desc.Name }

// EngineName returns the name of the engine the rule belongs to.
func (r *Rule) EngineName() string { return r.engineName }

// SeverityLevel returns the severity of the rule.
func (r *Rule) SeverityLevel() SeverityLevel { return r.desc.SeverityLevel }

// Tags returns the tags used to select the rule.  The result is never nil.
func (r *Rule) Tags() []string {
	if r.desc.Tags == nil {
		return []string{}
	}
	return r.desc.Tags
}

// Description returns what the rule checks.
func (r *Rule) Description() string { return r.desc.Description }

// ResourceURLs returns links to learn more about the rule.  The result is
// never nil.
func (r *Rule) ResourceURLs() []string {
	if r.desc.ResourceURLs == nil {
		return []string{}
	}
	return r.desc.ResourceURLs
}

// selectables returns the lowercase names a selector can match the rule by.
// Rules tagged apex-guru or uibundle are left out of "all" and the severity
// selectors.
func (r *Rule) selectables(optInFamilies bool) []string {
	sevNumber := int(r.SeverityLevel())
	tags := make([]string, len(r.Tags()))
	for i, t := range r.Tags() {
		tags[i] = strings.ToLower(t)
	}
	if optInFamilies && (containsString(tags, "apex-guru") || containsString(tags, "uibundle")) {
		return append([]string{strings.ToLower(r.EngineName()), strings.ToLower(r.Name())}, tags...)
	}
	return append([]string{
		"all",
		strings.ToLower(r.EngineName()),
		strings.ToLower(r.Name()),
		strings.ToLower(r.SeverityLevel().String()),
		strconv.Itoa(sevNumber),
	}, tags...)
}

func (r *Rule) matchesRuleSelector(selector Selector) bool {
	return selector.MatchesSelectables(r.selectables(true))
}

// RuleSelection is a set of selected rules grouped by engine.
type RuleSelection struct {
	engineNames []string
	rules       map[string][]*Rule
}

// NewRuleSelection returns an empty selection.
func NewRuleSelection() *RuleSelection {
	return &RuleSelection{rules: map[string][]*Rule{}}
}

// AddRule adds a rule to the selection.
func (s *RuleSelection) AddRule(rule *Rule) {
	engineName := rule.EngineName()
	if _, ok := s.rules[engineName]; !ok {
		s.engineNames = append(s.engineNames, engineName)
	}
	s.rules[engineName] = append(s.rules[engineName], rule)
}

// Count returns the number of selected rules.
func (s *RuleSelection) Count() int {
	count := 0
	for _, rules := range s.rules {
		count += len(rules)
	}
	return count
}

// EngineNames returns the names of the engines with at least one selected
// rule, in the order their rules were added.
func (s *RuleSelection) EngineNames() []string {
	return append([]string{}, s.engineNames...)
}

// RulesFor returns the selected rules of an engine.
func (s *RuleSelection) RulesFor(engineName string) []*Rule {
	return s.rules[engineName]
}

// Rule returns the selected rule with the given engine and name.
func (s *RuleSelection) Rule(engineName, ruleName string) (*Rule, error) {
	for _, rule := range s.RulesFor(engineName) {
		if rule.Name() == ruleName {
			return rule, nil
		}
	}
	return nil, errors.New(getMessage("RuleDoesNotExistInSelection", ruleName, engineName))
}

// ToFormattedOutput writes the selected rules in the given format, which
// must be OutputFormatJSON or OutputFormatCSV.
func (s *RuleSelection) ToFormattedOutput(format OutputFormat) (string, error) {
	switch format {
	case OutputFormatJSON:
		return formatRulesJSON(s), nil
	case OutputFormatCSV:
		return formatRulesCSV(s), nil
	}
	return "", unsupportedOutputFormat(format)
}

func containsString(values []string, value string) bool {
	for _, v := range values {
		if v == value {
			return true
		}
	}
	return false
}
