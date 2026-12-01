// Package reacthooks ports the two classic rules of
// eslint-plugin-react-hooks 7.1.1, rules-of-hooks and exhaustive-deps, and
// its deprecated rule component-hook-factories, which reports nothing. The
// port of the plugin's React Compiler rules is planned in
// ../reactcompiler/CHECKLIST.md.
package reacthooks

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]func(*linter.RuleContext) linter.Listeners{}
