// Package jsxa11y ports the rules of eslint-plugin-jsx-a11y 6.10.2: those
// that code analyzer's React configuration turns on (its strict
// configuration) and those a user's configuration can turn on, with the
// aria-query, axobject-query, emoji-regex and language-tags data they use.
package jsxa11y

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
