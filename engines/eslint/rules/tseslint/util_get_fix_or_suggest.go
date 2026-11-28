package tseslint

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// getFixOrSuggest ports getFixOrSuggest: it sets the suggestion's fix as
// the report's fix ("fix"), as its only suggestion ("suggest"), or neither
// ("none").
func getFixOrSuggest(d linter.ReportDescriptor, fixOrSuggest string, suggestion linter.SuggestionDescriptor) linter.ReportDescriptor {
	switch fixOrSuggest {
	case "fix":
		d.Fix = suggestion.Fix
	case "suggest":
		d.Suggest = []linter.SuggestionDescriptor{suggestion}
	}
	return d
}
