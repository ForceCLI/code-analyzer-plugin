// Package reactjsx ports the jsx-* rules of eslint-plugin-react 7.37.5
// other than the layout rules (package reactlayout).
package reactjsx

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
