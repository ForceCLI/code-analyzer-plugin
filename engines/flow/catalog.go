package flow

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

// ruleNames lists the rules in the order of the RuleName enum of
// hardcoded-catalog.ts.  The names are the Flow Scanner query IDs.
var ruleNames = []string{
	"CyclicSubflow",
	"DbInLoop",
	"DefaultCopy",
	"HardcodedId",
	"MissingDescription",
	"MissingFaultHandler",
	"MissingNextValueConnector",
	"PreventPassingUserDataIntoElementWithoutSharing",
	"PreventPassingUserDataIntoElementWithSharing",
	"SameRecordUpdate",
	"TriggerCallout",
	"TriggerEntryCriteria",
	"TriggerWaitEvent",
	"UnreachableElement",
	"UnusedResource",
}

func tags(recommended bool, category string) []string {
	if recommended {
		return []string{engineapi.TagRecommended, category, engineapi.TagXML}
	}
	return []string{category, engineapi.TagXML}
}

func ruleDescriptions() []engineapi.RuleDescription {
	return []engineapi.RuleDescription{
		{Name: "CyclicSubflow", Description: getMessage("CyclicSubflowRuleDescription"), SeverityLevel: engineapi.SeverityCritical,
			Tags: tags(true, engineapi.TagPerformance), ResourceURLs: []string{}},
		{Name: "DbInLoop", Description: getMessage("DbInLoopRuleDescription"), SeverityLevel: engineapi.SeverityHigh,
			Tags: tags(true, engineapi.TagPerformance), ResourceURLs: []string{}},
		{Name: "DefaultCopy", Description: getMessage("DefaultCopyRuleDescription"), SeverityLevel: engineapi.SeverityModerate,
			Tags: tags(true, engineapi.TagCodeStyle), ResourceURLs: []string{}},
		{Name: "HardcodedId", Description: getMessage("HardcodedIdRuleDescription"), SeverityLevel: engineapi.SeverityModerate,
			Tags: tags(true, engineapi.TagBestPractices), ResourceURLs: []string{}},
		{Name: "MissingDescription", Description: getMessage("MissingDescriptionRuleDescription"), SeverityLevel: engineapi.SeverityLow,
			Tags: tags(false, engineapi.TagCodeStyle), ResourceURLs: []string{}},
		{Name: "MissingFaultHandler", Description: getMessage("MissingFaultHandlerRuleDescription"), SeverityLevel: engineapi.SeverityHigh,
			Tags: tags(false, engineapi.TagBestPractices), ResourceURLs: []string{}},
		{Name: "MissingNextValueConnector", Description: getMessage("MissingNextValueConnectorRuleDescription"), SeverityLevel: engineapi.SeverityCritical,
			Tags: tags(true, engineapi.TagBestPractices), ResourceURLs: []string{}},
		{Name: "PreventPassingUserDataIntoElementWithoutSharing",
			Description:   getMessage("PreventPassingUserDataIntoElementRuleDescription", "Without Sharing"),
			SeverityLevel: engineapi.SeverityHigh, Tags: tags(true, engineapi.TagSecurity),
			ResourceURLs: []string{"https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-flow.html#preventpassinguserdataintoelementwithoutsharing"}},
		{Name: "PreventPassingUserDataIntoElementWithSharing",
			Description:   getMessage("PreventPassingUserDataIntoElementRuleDescription", "With Sharing"),
			SeverityLevel: engineapi.SeverityLow, Tags: tags(true, engineapi.TagSecurity),
			ResourceURLs: []string{"https://developer.salesforce.com/docs/platform/salesforce-code-analyzer/guide/rules-flow.html#preventpassinguserdataintoelementwithsharing"}},
		{Name: "SameRecordUpdate", Description: getMessage("SameRecordUpdateRuleDescription"), SeverityLevel: engineapi.SeverityModerate,
			Tags: tags(true, engineapi.TagSecurity), ResourceURLs: []string{}},
		{Name: "TriggerCallout", Description: getMessage("TriggerCalloutRuleDescription"), SeverityLevel: engineapi.SeverityHigh,
			Tags: tags(true, engineapi.TagPerformance), ResourceURLs: []string{}},
		{Name: "TriggerEntryCriteria", Description: getMessage("TriggerEntryCriteriaRuleDescription"), SeverityLevel: engineapi.SeverityHigh,
			Tags: tags(true, engineapi.TagPerformance), ResourceURLs: []string{}},
		{Name: "TriggerWaitEvent", Description: getMessage("TriggerWaitEventRuleDescription"), SeverityLevel: engineapi.SeverityHigh,
			Tags: tags(true, engineapi.TagPerformance), ResourceURLs: []string{}},
		{Name: "UnreachableElement", Description: getMessage("UnreachableElementRuleDescription"), SeverityLevel: engineapi.SeverityLow,
			Tags: tags(false, engineapi.TagBestPractices), ResourceURLs: []string{}},
		{Name: "UnusedResource", Description: getMessage("UnusedResourceRuleDescription"), SeverityLevel: engineapi.SeverityModerate,
			Tags: tags(false, engineapi.TagBestPractices), ResourceURLs: []string{}},
	}
}

// AllRuleNames returns the rule names in catalog order.
func AllRuleNames() []string {
	return append([]string(nil), ruleNames...)
}

// DescriptionForRule returns the description of a rule.
func DescriptionForRule(name string) (engineapi.RuleDescription, error) {
	for _, d := range ruleDescriptions() {
		if d.Name == name {
			return d, nil
		}
	}
	return engineapi.RuleDescription{}, fmt.Errorf("Developer error: No rule with name %s", name)
}
