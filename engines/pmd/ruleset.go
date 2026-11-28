package pmd

import (
	"embed"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"
)

// rulesetFiles holds PMD 7.26.0's category rulesets of the languages the
// engine describes and the rulesets of sfca-pmd-rules 1.0.0, copied from
// the jar files by generate/vendor-rulesets.sh.
//
//go:embed rulesets
var rulesetFiles embed.FS

// xpathRuleClass is the class of PMD's XPath rules.
const xpathRuleClass = "net.sourceforge.pmd.lang.rule.xpath.XPathRule"

// ruleset is a ruleset file in PMD's ruleset format 2.0.0.
type ruleset struct {
	// Name is the name attribute of the ruleset, such as "Best Practices".
	Name string
	// File is the reference the ruleset was loaded with, such as
	// "category/apex/bestpractices.xml" (RuleSet.getFileName).
	File  string
	Rules []*ruleDef
}

// ruleDef is a rule defined in a ruleset file.
type ruleDef struct {
	Name string
	// Language is PMD's language id, such as "apex" or "ecmascript".
	Language        string
	Message         string
	Class           string
	ExternalInfoURL string
	// Description is the text of the description element, as PMD reads
	// it; an empty string when the element is missing.
	Description string
	// Priority is from 1 (High) to 5 (Low); PMD uses 5 when the ruleset
	// gives none.
	Priority   int
	Deprecated bool
	Properties []ruleProperty
	// XPath is the value of the xpath property of an XPath rule.
	XPath string
	// RuleSet is the ruleset that defines the rule.
	RuleSet *ruleset
}

// ruleProperty is a property element of a rule.  Type is empty for a
// property that sets the value of a property the rule class declares.
type ruleProperty struct {
	Name  string
	Type  string
	Value string
}

// IsXPath reports whether the rule is an XPath rule.
func (r *ruleDef) IsXPath() bool {
	return r.Class == xpathRuleClass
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

type xmlRuleset struct {
	Name  string    `xml:"name,attr"`
	Rules []xmlRule `xml:"rule"`
}

type xmlRule struct {
	Name            string  `xml:"name,attr"`
	Ref             string  `xml:"ref,attr"`
	Language        string  `xml:"language,attr"`
	Message         *string `xml:"message,attr"`
	Class           string  `xml:"class,attr"`
	ExternalInfoURL string  `xml:"externalInfoUrl,attr"`
	Deprecated      string  `xml:"deprecated,attr"`
	Description     *struct {
		Text string `xml:",chardata"`
	} `xml:"description"`
	Priority   *string `xml:"priority"`
	Properties []struct {
		Name      string  `xml:"name,attr"`
		Type      string  `xml:"type,attr"`
		Value     *string `xml:"value,attr"`
		ValueElem *struct {
			Text string `xml:",chardata"`
		} `xml:"value"`
	} `xml:"properties>property"`
}

// loadRuleset reads a ruleset file of rulesetFiles.  file is the
// reference PMD loads it with, such as "category/apex/bestpractices.xml".
//
// The files define every rule they list, except for references marked
// deprecated, which keep old rule names working and which PMD leaves out
// when it loads a whole ruleset file.  Other rule references are not
// supported.
func loadRuleset(file string) (*ruleset, error) {
	data, err := rulesetFiles.ReadFile("rulesets/" + file)
	if err != nil {
		return nil, err
	}
	return parseRuleset(data, file)
}

func parseRuleset(data []byte, file string) (*ruleset, error) {
	var x xmlRuleset
	if err := xml.Unmarshal(data, &x); err != nil {
		return nil, fmt.Errorf("ruleset %s: %w", file, err)
	}
	rs := &ruleset{Name: x.Name, File: file}
	for _, xr := range x.Rules {
		if xr.Ref != "" {
			if xr.Deprecated == "true" {
				continue
			}
			return nil, fmt.Errorf("ruleset %s: rule reference %q is not supported", file, xr.Ref)
		}
		if xr.Name == "" || xr.Class == "" {
			return nil, fmt.Errorf("ruleset %s: rule without a name or class", file)
		}
		r := &ruleDef{
			Name:            xr.Name,
			Language:        xr.Language,
			Class:           xr.Class,
			ExternalInfoURL: xr.ExternalInfoURL,
			Priority:        5,
			Deprecated:      xr.Deprecated == "true",
			RuleSet:         rs,
		}
		if xr.Message != nil {
			r.Message = *xr.Message
		}
		if xr.Description != nil {
			r.Description = xr.Description.Text
		}
		if xr.Priority != nil {
			p, err := strconv.Atoi(strings.TrimSpace(*xr.Priority))
			if err != nil || p < 1 || p > 5 {
				return nil, fmt.Errorf("ruleset %s: rule %s: invalid priority %q", file, xr.Name, *xr.Priority)
			}
			r.Priority = p
		}
		for _, xp := range xr.Properties {
			value := ""
			if xp.Value != nil {
				value = *xp.Value
			} else if xp.ValueElem != nil {
				value = xp.ValueElem.Text
			}
			if xp.Name == "xpath" && r.IsXPath() {
				r.XPath = value
				continue
			}
			r.Properties = append(r.Properties, ruleProperty{Name: xp.Name, Type: xp.Type, Value: value})
		}
		rs.Rules = append(rs.Rules, r)
	}
	return rs, nil
}
