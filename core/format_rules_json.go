package core

import "github.com/ForceCLI/code-analyzer-plugin/engineapi"

func formatRulesJSON(selection *RuleSelection) string {
	rules := []any{}
	for _, engineName := range selection.EngineNames() {
		for _, rule := range selection.RulesFor(engineName) {
			rules = append(rules, engineapi.ObjectOf(
				"name", rule.Name(),
				"description", rule.Description(),
				"engine", rule.EngineName(),
				"severity", float64(rule.SeverityLevel()),
				"tags", stringsToAny(rule.Tags()),
				"resources", stringsToAny(rule.ResourceURLs()),
			))
		}
	}
	return jsonStringify(engineapi.ObjectOf("rules", rules), "  ")
}
