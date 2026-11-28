package reactmisc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-string-refs"] = noStringRefs
}

// noStringRefs ports no-string-refs.
func noStringRefs(ctx *linter.RuleContext) linter.Listeners {
	// this.refs is writable in React 18.3.0 and later.
	checkRefsUsage := reactutil.TestReactVersion(ctx, "< 18.3.0")
	detectTemplateLiterals := false
	if option, ok := ctx.Option(0).(map[string]any); ok {
		detectTemplateLiterals = truthy(option["noTemplateLiterals"])
	}
	isRefsUsage := func(node *ast.MemberExpression) bool {
		return (reactutil.GetParentES6Component(ctx, node) != nil || reactutil.GetParentES5Component(ctx, node) != nil) &&
			reactutil.Is(node.Object, "ThisExpression") && reactutil.NameIs(node.Property, "refs")
	}
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			if checkRefsUsage && isRefsUsage(n.(*ast.MemberExpression)) {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "thisRefsDeprecated"})
			}
		},
		"JSXAttribute": func(n ast.Node) {
			node := n.(*ast.JSXAttribute)
			if !reactutil.NameIs(node.Name, "ref") {
				return
			}
			report := false
			if _, ok := stringValue(node.Value); ok {
				report = true
			}
			if c, ok := node.Value.(*ast.JSXExpressionContainer); ok && c.Expression != nil {
				if _, ok := stringValue(c.Expression); ok {
					report = true
				}
				if reactutil.Is(c.Expression, "TemplateLiteral") && detectTemplateLiterals {
					report = true
				}
			}
			if report {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "stringInRefDeprecated"})
			}
		},
	}
}
