// Package reactlayout ports the jsx-* rules of eslint-plugin-react 7.37.5
// that check the layout of JSX: white space, line breaks, indentation and
// the placement of brackets, braces and attributes.
package reactlayout

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
