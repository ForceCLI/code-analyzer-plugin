// Package reacthooks ports the two classic rules of
// eslint-plugin-react-hooks 7.1.1: rules-of-hooks and exhaustive-deps.
package reacthooks

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
