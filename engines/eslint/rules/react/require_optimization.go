package react

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/require-optimization"] = detect(requireOptimization)
}

// requireOptimization ports require-optimization: a component without
// shouldComponentUpdate, PureRenderMixin, PureComponent or an allowed
// decorator.
func requireOptimization(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	var allowDecorators []any
	if list, ok := ctx.ObjectOption(0)["allowDecorators"].([]any); ok {
		allowDecorators = list
	}
	hasPureRenderDecorator := func(node ast.Node) bool {
		for _, decorator := range reactutil.Children(node, "decorators") {
			expression := reactutil.Child(decorator, "expression")
			callee := reactutil.Child(expression, "callee")
			object := reactutil.Child(callee, "object")
			property := reactutil.Child(callee, "property")
			args := reactutil.Children(expression, "arguments")
			if object != nil && nameOf(object) == "reactMixin" && property != nil && nameOf(property) == "decorate" &&
				len(args) > 0 && nameOf(args[0]) == "PureRenderMixin" {
				return true
			}
		}
		return false
	}
	hasCustomDecorator := func(node ast.Node) bool {
		decorators := reactutil.Children(node, "decorators")
		for _, allowed := range allowDecorators {
			for _, decorator := range decorators {
				expression := reactutil.Child(decorator, "expression")
				if name, ok := reactutil.Name(expression); ok && any(name) == allowed {
					return true
				}
			}
		}
		return false
	}
	isSCUDeclared := func(node ast.Node) bool {
		return node != nil && nameOf(node) == "shouldComponentUpdate"
	}
	isPureRenderDeclared := func(node ast.Node) bool {
		hasPR := false
		for _, el := range reactutil.Children(reactutil.Child(node, "value"), "elements") {
			if el != nil && nameOf(el) == "PureRenderMixin" {
				hasPR = true
				break
			}
		}
		return nameOf(reactutil.Child(node, "key")) == "mixins" && hasPR
	}
	markSCUAsDeclared := func(node ast.Node) {
		setFlag(comps, node, "hasSCU", true)
	}
	isFunctionInClass := func(node ast.Node) bool {
		for s := ctx.SourceCode.GetScope(node); s != nil; s = s.Upper {
			if s.Block != nil && s.Block.Type() == "ClassDeclaration" {
				return true
			}
		}
		return false
	}
	markFunction := func(n ast.Node) {
		if !isFunctionInClass(n) {
			markSCUAsDeclared(n)
		}
	}
	return linter.Listeners{
		"ArrowFunctionExpression": markFunction,
		"FunctionDeclaration":     markFunction,
		"FunctionExpression":      markFunction,
		"ClassDeclaration": func(n ast.Node) {
			if hasPureRenderDecorator(n) || hasCustomDecorator(n) || reactutil.IsPureComponent(ctx, n) {
				markSCUAsDeclared(n)
			}
		},
		"MethodDefinition": func(n ast.Node) {
			if isSCUDeclared(n.(*ast.MethodDefinition).Key) {
				markSCUAsDeclared(n)
			}
		},
		"ObjectExpression": func(n ast.Node) {
			for _, property := range n.(*ast.ObjectExpression).Properties {
				key := reactutil.Child(property, "key")
				if key != nil && (isSCUDeclared(key) || isPureRenderDeclared(property)) {
					markSCUAsDeclared(n)
					return
				}
			}
		},
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				if !c.flag("hasSCU") {
					ctx.Report(linter.ReportDescriptor{Node: c.node, MessageID: "noShouldComponentUpdate"})
				}
			}
		},
	}
}
