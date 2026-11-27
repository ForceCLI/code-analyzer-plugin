// Package rules is the registry of the ESLint rules that are ported to Go.
// The packages below it hold the rules of each ESLint plugin.
package rules

import (
	"sort"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/importplugin"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jest"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lightning"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lwc"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lwcplatform"
)

// CreateFunc creates the listeners of a rule for a file.
type CreateFunc = func(*linter.RuleContext) linter.Listeners

var registry = func() map[string]CreateFunc {
	all := map[string]CreateFunc{}
	for _, plugin := range []map[string]CreateFunc{js.Rules, lwc.Rules, lightning.Rules, lwcplatform.Rules, importplugin.Rules, jest.Rules} {
		for name, create := range plugin {
			all[name] = create
		}
	}
	return all
}()

// Lookup returns the create function of a ported rule.
func Lookup(name string) (CreateFunc, bool) {
	create, ok := registry[name]
	return create, ok
}

// Names returns the names of the ported rules, sorted.
func Names() []string {
	names := make([]string, 0, len(registry))
	for name := range registry {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
