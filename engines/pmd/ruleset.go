package pmd

import (
	"embed"
	"slices"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/rules"
)

// rulesetFiles holds the ruleset files of the jars that the wrapper of
// code-analyzer-pmd-engine 0.46.0 puts on the Java classpath: PMD 7.26.0's
// category rulesets and other rulesets, and the rulesets of sfca-pmd-rules
// 1.0.0, copied from the jar files by generate/vendor-rulesets.sh. They are
// the classpath resources that rulesets can name.
//
//go:embed rulesets
var rulesetFiles embed.FS

// Rule classes that rulesets name.
const (
	// xpathRuleClass is the class of PMD's XPath rules.
	xpathRuleClass = "net.sourceforge.pmd.lang.rule.xpath.XPathRule"
	// domXPathRuleClass evaluates XPath on the DOM of an XML file; the
	// port does not run it.
	domXPathRuleClass = "net.sourceforge.pmd.lang.xml.rule.DomXPathRule"
	// unnecessaryPmdSuppressionRuleClass reports suppressions that
	// suppress nothing; the port does not run it.
	unnecessaryPmdSuppressionRuleClass = "net.sourceforge.pmd.lang.rule.impl.UnnecessaryPmdSuppressionRule"
)

// The properties that every rule declares (AbstractRule).
const (
	violationSuppressRegexProperty = "violationSuppressRegex"
	violationSuppressXPathProperty = "violationSuppressXPath"
)

// ruleset is a ruleset in PMD's ruleset format 2.0.0, as RuleSetFactory
// builds it.
type ruleset struct {
	// Name is the name attribute of the ruleset, such as "Best Practices".
	Name string
	// File is the reference the ruleset was loaded with, such as
	// "category/apex/bestpractices.xml" or the absolute path of a file
	// (RuleSet.getFileName).
	File        string
	Description string
	Rules       []*ruleDef
	// ExcludePatterns and IncludePatterns are the exclude-pattern and
	// include-pattern elements: the rules of the ruleset do not apply to a
	// file whose path an exclude pattern matches, unless an include
	// pattern matches it too.
	ExcludePatterns []*rules.Regex
	IncludePatterns []*rules.Regex
}

// applies is RuleSet.applies: whether the rules of the ruleset run on the
// file, by the patterns, which match the whole absolute path with '/' as
// separator.
func (rs *ruleset) applies(path string) bool {
	if rs == nil {
		return true
	}
	path = strings.ReplaceAll(path, `\`, "/")
	for _, re := range rs.IncludePatterns {
		if re.Matches(path) {
			return true
		}
	}
	for _, re := range rs.ExcludePatterns {
		if re.Matches(path) {
			return false
		}
	}
	return true
}

// ruleByName is RuleSet.getRuleByName: the first rule with the name, of
// any language.
func (rs *ruleset) ruleByName(name string) *ruleDef {
	for _, r := range rs.Rules {
		if r.Name == name {
			return r
		}
	}
	return nil
}

// existingRule is RuleSetBuilder.getExistingRule: the rule with the name
// and language of r.
func (rs *ruleset) existingRule(r *ruleDef) *ruleDef {
	for _, e := range rs.Rules {
		if e.Name == r.Name && e.Language == r.Language {
			return e
		}
	}
	return nil
}

// addRuleReplaceIfExists is RuleSetBuilder.addRuleReplaceIfExists: the
// rules with the name and language of r are removed and r is added at the
// end.
func (rs *ruleset) addRuleReplaceIfExists(r *ruleDef) {
	rs.Rules = slices.DeleteFunc(rs.Rules, func(e *ruleDef) bool {
		return e.Name == r.Name && e.Language == r.Language
	})
	rs.Rules = append(rs.Rules, r)
}

// addRuleIfNotExists is RuleSetBuilder.addRuleIfNotExists: r is added
// unless the ruleset has a rule with the name and language of the rule r
// refers to.
func (rs *ruleset) addRuleIfNotExists(r *ruleDef) {
	underlying := r
	for underlying.Reference != nil {
		underlying = underlying.Reference.Rule
	}
	if rs.existingRule(underlying) == nil {
		rs.Rules = append(rs.Rules, r)
	}
}

// ruleDef is a rule of a ruleset: a rule defined by a rule element, or a
// reference to a rule of another ruleset (Reference is set) with the
// attributes the reference overrides applied.
type ruleDef struct {
	Name string
	// Language is PMD's language id, such as "apex" or "ecmascript".
	Language string
	Class    string
	// JarClass is set for a class from a jar of java_classpath_entries,
	// which the port cannot run.
	JarClass bool
	// Message is the message attribute; HasMessage is false without one
	// (PMD's null message, which fails when the rule reports a violation).
	Message         string
	HasMessage      bool
	ExternalInfoURL string
	// Description is the text of the description element, as PMD reads
	// it; an empty string when the element is missing.
	Description string
	// Priority is from 1 (High) to 5 (Low); PMD uses 5 when the ruleset
	// gives none.
	Priority int
	// Deprecated is the deprecated attribute of the rule, or of the
	// reference for a rule reference (RuleReference.isDeprecated does not
	// look at the referenced rule).
	Deprecated bool
	// MinimumLanguageVersion and MaximumLanguageVersion are the versions
	// of the language the rule applies to, "" for no bound.
	MinimumLanguageVersion string
	MaximumLanguageVersion string
	// Properties are the properties the ruleset defines (Defined, with a
	// type) and the values it sets for properties the rule class declares,
	// in the order of the ruleset.
	Properties []ruleProperty
	// XPath is the value of the xpath property of an XPath rule.
	XPath string
	// SuppressRegex and SuppressXPath are the values of the properties
	// violationSuppressRegex and violationSuppressXPath; "" for none.
	SuppressRegex string
	SuppressXPath string
	// RuleSet is the ruleset that defines the rule.
	RuleSet *ruleset
	// Reference is set for a rule reference.
	Reference *ruleReference
}

// ruleReference is what a RuleReference adds to the rule it refers to.
type ruleReference struct {
	// Rule is the rule referred to, itself a rule or a reference.
	Rule *ruleDef
	// RuleSetFileName is the file of the ruleset the rule was loaded from.
	RuleSetFileName string
	// Overridden is hasOverriddenAttributes: the reference sets an
	// attribute to another value than the rule's.
	Overridden bool
}

// ruleProperty is a property of a rule. Defined properties come from a
// property element with a type; the others set a property the rule class
// declares, and Type is the type the class gives it, "" when the port does
// not know the class.
type ruleProperty struct {
	Name    string
	Type    string
	Value   string
	Defined bool
	// Min and Max are the min and max attributes of a defined numeric
	// property, "" for none.
	Min, Max string
}

// IsXPath reports whether the rule is an XPath rule.
func (r *ruleDef) IsXPath() bool {
	return r.Class == xpathRuleClass
}

// originalName is RuleReference.getOriginalName: the name of the rule a
// reference refers to.
func (r *ruleDef) originalName() string {
	if r.Reference != nil {
		return r.Reference.Rule.Name
	}
	return r.Name
}

// reference returns a reference to r, as new RuleReference(r, ...) gives
// it: the attributes of r, which the reference may override, and not its
// deprecation.
func (r *ruleDef) reference(ruleSetFileName string) *ruleDef {
	c := *r
	c.Properties = slices.Clone(r.Properties)
	c.Deprecated = false
	c.Reference = &ruleReference{Rule: r, RuleSetFileName: ruleSetFileName}
	return &c
}

// property returns the property of the name, or nil.
func (r *ruleDef) property(name string) *ruleProperty {
	for i := range r.Properties {
		if r.Properties[i].Name == name {
			return &r.Properties[i]
		}
	}
	return nil
}

// priorityNames are the names of RulePriority, as RulePriority.toString
// gives them.
var priorityNames = []string{"", "High", "Medium High", "Medium", "Medium Low", "Low"}

// PriorityName returns the name of the rule's priority, such as "Medium".
func (r *ruleDef) PriorityName() string {
	if r.Priority >= 1 && r.Priority < len(priorityNames) {
		return priorityNames[r.Priority]
	}
	return priorityNames[5]
}
