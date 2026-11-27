// Package js ports rules of ESLint 9.39.5 (@eslint/js, lib/rules). Each
// rule's metadata (messages, default options, fixable, hasSuggestions)
// comes from the engine's rule catalog, which was extracted from the
// rules themselves.
package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
)

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{
	"no-compare-neg-zero": noCompareNegZero,
	"no-debugger":         noDebugger,
	"no-dupe-else-if":     noDupeElseIf,
	"no-dupe-keys":        noDupeKeys,
	"no-empty":            noEmpty,
	"no-lonely-if":        noLonelyIf,
	"no-undef":            noUndef,
	"use-isnan":           useIsNaN,
}
