package reactmisc

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-render-return-value"] = noRenderReturnValue
}

// noRenderReturnValue ports no-render-return-value.
func noRenderReturnValue(ctx *linter.RuleContext) linter.Listeners {
	calleeObjectName := regexp.MustCompile(`^ReactDOM$`)
	switch {
	case reactutil.TestReactVersion(ctx, ">= 15.0.0"):
	case reactutil.TestReactVersion(ctx, "^0.14.0"):
		calleeObjectName = regexp.MustCompile(`^React(DOM)?$`)
	case reactutil.TestReactVersion(ctx, "^0.13.0"):
		calleeObjectName = regexp.MustCompile(`^React$`)
	}
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			callee, ok := n.(*ast.CallExpression).Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			object, ok := callee.Object.(*ast.Identifier)
			if !ok || !calleeObjectName.MatchString(object.Name) || !reactutil.NameIs(callee.Property, "render") {
				return
			}
			switch n.GetParent().Type() {
			case "VariableDeclarator", "Property", "ReturnStatement", "ArrowFunctionExpression", "AssignmentExpression":
				ctx.Report(linter.ReportDescriptor{Node: callee, MessageID: "noReturnValue", Data: map[string]any{"node": object.Name}})
			}
		},
	}
}
