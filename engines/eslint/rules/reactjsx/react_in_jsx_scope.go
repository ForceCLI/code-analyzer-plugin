package reactjsx

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/react-in-jsx-scope"] = reactInJSXScope
}

// reactInJSXScope ports react-in-jsx-scope: a JSX opening element or
// fragment where no variable has the name of the React pragma.
func reactInJSXScope(ctx *linter.RuleContext) linter.Listeners {
	pragma := reactutil.GetFromContext(ctx)
	check := func(node ast.Node) {
		if reactutil.GetVariableFromContext(ctx, node, pragma) != nil {
			return
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "notInScope", Data: map[string]any{"name": pragma}})
	}
	return linter.Listeners{
		"JSXOpeningElement":  check,
		"JSXOpeningFragment": check,
	}
}
