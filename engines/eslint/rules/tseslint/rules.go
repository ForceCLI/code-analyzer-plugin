// Package tseslint ports the rules of @typescript-eslint/eslint-plugin
// 8.68.0 that do not require type information (docs.requiresTypeChecking),
// and four that do (await-thenable, no-floating-promises,
// no-misused-promises, no-unnecessary-type-assertion), as code analyzer's
// typescript-eslint configuration runs them. The typed rules get the
// program and checker of the file's project from the parser services of
// the typeinfo package (typeutil.GetParserServices). Each
// rule's metadata (messages, default options, fixable, hasSuggestions)
// comes from the engine's rule catalog. Rules that typescript-eslint
// builds on an ESLint core rule call the core rule's Go implementation
// (rules/js).
package tseslint

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

// CreateFunc creates the listeners of a rule for a file.
type CreateFunc = func(*linter.RuleContext) linter.Listeners

// Rules maps the names of the ported rules to their create functions.
var Rules = map[string]CreateFunc{}

// register adds a rule; each rule's file calls it from init.
func register(name string, create CreateFunc) {
	Rules["@typescript-eslint/"+name] = create
}
