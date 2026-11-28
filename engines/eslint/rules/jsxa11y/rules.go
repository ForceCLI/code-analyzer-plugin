// Package jsxa11y ports the rules of eslint-plugin-jsx-a11y 6.10.2 that
// code analyzer's React configuration turns on (its strict configuration),
// with the aria-query and axobject-query data they use.
package jsxa11y

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
