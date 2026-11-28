// Package reactmisc ports the rules of eslint-plugin-react 7.37.5 that
// neither detect components nor are jsx-* rules: rules of DOM elements and
// attributes, deprecated APIs and lifecycle methods.
package reactmisc

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
