package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
)

func init() {
	Rules["react/no-did-mount-set-state"] = reactutil.MakeNoMethodSetStateRule("componentDidMount", nil)
	Rules["react/no-did-update-set-state"] = reactutil.MakeNoMethodSetStateRule("componentDidUpdate", nil)
	Rules["react/no-will-update-set-state"] = reactutil.MakeNoMethodSetStateRule("componentWillUpdate", func(ctx *linter.RuleContext) bool {
		return reactutil.TestReactVersion(ctx, ">= 16.3.0")
	})
}
