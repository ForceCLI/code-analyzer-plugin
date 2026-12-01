package reacthooks

import "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"

func init() {
	Rules["react-hooks/component-hook-factories"] = componentHookFactories
}

// componentHookFactories is the deprecated rule that
// eslint-plugin-react-hooks 7.1.1 keeps so that configurations naming it
// still load (makeDeprecatedRule('7.1.0') in its index.ts): its create
// function returns no listeners, so it reports nothing.
func componentHookFactories(*linter.RuleContext) linter.Listeners {
	return linter.Listeners{}
}
