// Package rules is the registry of the ESLint rules that are ported to Go.
// The packages below it hold the rules of each ESLint plugin.
package rules

import (
	"sort"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/css"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/importplugin"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jest"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxa11y"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lightning"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lwc"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/lwcplatform"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/react"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactcompiler"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reacthooks"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactjsx"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactlayout"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactmisc"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/slds"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint"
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
	for name, create := range tseslint.Rules {
		all[name] = create
	}
	for _, plugin := range []map[string]CreateFunc{react.Rules, reactjsx.Rules, reactlayout.Rules, reactmisc.Rules, reacthooks.Rules, reactcompiler.Rules, jsxa11y.Rules, slds.Rules, css.Rules} {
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
