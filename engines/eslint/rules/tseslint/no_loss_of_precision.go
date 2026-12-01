package tseslint

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/js"
)

func init() { register("no-loss-of-precision", noLossOfPrecision) }

// noLossOfPrecision ports the deprecated no-loss-of-precision, which runs
// ESLint's no-loss-of-precision unchanged.
func noLossOfPrecision(ctx *linter.RuleContext) linter.Listeners {
	return js.Rules["no-loss-of-precision"](ctx)
}
