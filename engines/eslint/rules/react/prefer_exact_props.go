package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/prefer-exact-props"] = detect(preferExactProps)
}

// preferExactProps ports prefer-exact-props: prop types that are not
// wrapped in one of the exact prop wrapper functions of
// settings.propWrapperFunctions. The rule's Flow checks are left out: no
// parser of code analyzer produces Flow types.
func preferExactProps(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	exactWrappers := reactutil.ExactPropWrapperFunctions(ctx)
	formatted := reactutil.FormatPropWrapperFunctions(exactWrappers)
	if len(exactWrappers) > 1 {
		formatted = "one of " + formatted
	}
	isNonEmptyObjectExpression := func(node ast.Node) bool {
		obj, ok := node.(*ast.ObjectExpression)
		return ok && len(obj.Properties) > 0
	}
	isNonExactPropWrapperFunction := func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpression)
		return ok && !reactutil.IsExactPropWrapperFunction(ctx, ctx.SourceCode.GetText(call.Callee))
	}
	reportPropTypesError := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "propTypes", Data: map[string]any{"exactPropWrappers": formatted}})
	}
	return linter.Listeners{
		"ClassProperty, PropertyDefinition": func(n ast.Node) {
			if !reactutil.IsPropTypesDeclaration(n) || len(exactWrappers) == 0 {
				return
			}
			value := reactutil.Child(n, "value")
			if isNonEmptyObjectExpression(value) || isNonExactPropWrapperFunction(value) {
				reportPropTypesError(n)
			}
		},
		"MemberExpression": func(n ast.Node) {
			if !reactutil.IsPropTypesDeclaration(n) || len(exactWrappers) == 0 {
				return
			}
			// Upstream reads the type of node.parent.right, which a
			// member expression that is not assigned (const x =
			// Foo.propTypes) does not have, and throws a TypeError; the
			// port reports nothing for it.
			right := reactutil.Child(n.GetParent(), "right")
			if right == nil {
				return
			}
			switch {
			case isNonEmptyObjectExpression(right), isNonExactPropWrapperFunction(right):
				reportPropTypesError(n)
			case right.Type() == "Identifier":
				definition := reactutil.FindVariableByName(ctx, n, nameOf(right))
				if isNonEmptyObjectExpression(definition) || isNonExactPropWrapperFunction(definition) {
					reportPropTypesError(n)
				}
			}
		},
	}
}
