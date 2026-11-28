package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/state-in-constructor"] = stateInConstructor
}

// stateInConstructor ports state-in-constructor.
func stateInConstructor(ctx *linter.RuleContext) linter.Listeners {
	option := "always"
	if s, ok := ctx.Option(0).(string); ok && s != "" {
		option = s
	}
	return linter.Listeners{
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			static, _ := n.Prop("static")
			if option == "always" && static != true && reactutil.NameIs(reactutil.Child(n, "key"), "state") &&
				reactutil.GetParentES6Component(ctx, n) != nil {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "stateInitConstructor"})
			}
		},
		"AssignmentExpression": func(n ast.Node) {
			a := n.(*ast.AssignmentExpression)
			if option == "never" && reactutil.IsStateMemberExpression(a.Left) && reactutil.InConstructor(ctx.SourceCode, n) &&
				reactutil.GetParentES6Component(ctx, n) != nil {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "stateInitClassProp"})
			}
		},
	}
}
