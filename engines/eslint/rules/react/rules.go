// Package react ports the rules of eslint-plugin-react 7.37.5 that detect
// components (Components.detect) and the rules of prop types, with the
// plugin's component and prop type detection.
package react

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
