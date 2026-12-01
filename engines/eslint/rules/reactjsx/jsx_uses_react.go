package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-uses-react"] = jsxUsesReact
}

// jsxUsesReact ports jsx-uses-react: it marks the React pragma as used at
// each JSX opening element and fragment, and the Fragment pragma at each
// fragment, for no-unused-vars.
func jsxUsesReact(ctx *linter.RuleContext) linter.Listeners {
	pragma := reactutil.GetFromContext(ctx)
	fragment := reactutil.GetFragmentFromContext(ctx)
	handleOpeningElement := func(node ast.Node) {
		ctx.SourceCode.MarkVariableAsUsed(pragma, node)
	}
	return linter.Listeners{
		"JSXOpeningElement":  handleOpeningElement,
		"JSXOpeningFragment": handleOpeningElement,
		"JSXFragment": func(node ast.Node) {
			ctx.SourceCode.MarkVariableAsUsed(fragment, node)
		},
	}
}
