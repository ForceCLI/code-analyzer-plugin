package regex

import (
	"testing"

	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

func TestConvertToRegex(t *testing.T) {
	cases := []struct {
		input          string
		pattern, flags string
	}{
		{`/[a-zA-Z]{2,5}\d?/gi`, `[a-zA-Z]{2,5}\d?`, "gi"},
		{`/\d{1,3}\s?[A-Z]*/g`, `\d{1,3}\s?[A-Z]*`, "g"},
		{`/[^aeiou]{4,}\W?/gm`, `[^aeiou]{4,}\W?`, "gm"},
		{`/(foo|bar){2,3}\d*/g`, `(foo|bar){2,3}\d*`, "g"},
		{`/\d{2,4}-[a-z]{3,}/g`, `\d{2,4}-[a-z]{3,}`, "g"},
		{`/(cat|dog)?\s+[1-9]/g`, `(cat|dog)?\s+[1-9]`, "g"},
		{`/\w{3,5}\.?\d?/g`, `\w{3,5}\.?\d?`, "g"},
		{"/[A-Z]{1,4}@[a-z]{2,4}/g", "[A-Z]{1,4}@[a-z]{2,4}", "g"},
		{"/\\d{3,5}[^\\d\\s]/g", "\\d{3,5}[^\\d\\s]", "g"},
		{"/[a-zA-Z]+\\d{1,2}/g", "[a-zA-Z]+\\d{1,2}", "g"},
		{"/[0-9]{2,}[A-Z]{2,}?/g", "[0-9]{2,}[A-Z]{2,}?", "g"},
		{"/[^a-zA-Z0-9]{3,6}/g", "[^a-zA-Z0-9]{3,6}", "g"},
		{"/(alpha|beta)\\d{2,4}?/gi", "(alpha|beta)\\d{2,4}?", "gi"},
		{"/\\/\\/[ \\t]*TODO/gi", "\\/\\/[ \\t]*TODO", "gi"},
	}
	for _, tc := range cases {
		got, err := convertToRegex(tc.input)
		if err != nil {
			t.Errorf("%s: %v", tc.input, err)
			continue
		}
		expected := jsregex.MustNew(tc.pattern, tc.flags)
		if got.String() != expected.String() || got.Source() != expected.Source() || got.Flags() != expected.Flags() {
			t.Errorf("%s: got %s, expected %s", tc.input, got, expected)
		}
	}
}
