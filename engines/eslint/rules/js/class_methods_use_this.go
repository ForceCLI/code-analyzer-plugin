package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// classMethodsUseThis ports class-methods-use-this.
func classMethodsUseThis(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	enforceForClassFields := jsTruthy(optionProperty(options, "enforceForClassFields"))
	ignoreOverrideMethods := jsTruthy(optionProperty(options, "ignoreOverrideMethods"))
	ignoreClassesWithImplements := optionProperty(options, "ignoreClassesWithImplements")
	exceptMethods := map[string]bool{}
	if list, ok := options["exceptMethods"].([]any); ok {
		for _, m := range list {
			if s, ok := m.(string); ok {
				exceptMethods[s] = true
			}
		}
	}
	var stack []bool
	push := func(ast.Node) { stack = append(stack, false) }
	pop := func() bool {
		if len(stack) == 0 {
			return false
		}
		v := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		return v
	}
	isInstanceMethod := func(node ast.Node) bool {
		static := jsTruthy(propOf(node, "static"))
		switch n := node.(type) {
		case *ast.MethodDefinition:
			return !static && n.Kind != "constructor"
		case *ast.AccessorProperty, *ast.PropertyDefinition:
			return !static && enforceForClassFields
		}
		return false
	}
	hasImplements := func(node ast.Node) bool {
		class, ok := node.GetParent().GetParent().(*ast.ClassDeclaration)
		return ok && len(class.Implements) > 0
	}
	isIncludedInstanceMethod := func(node ast.Node) bool {
		if node == nil || !isInstanceMethod(node) {
			return false
		}
		if jsTruthy(propOf(node, "computed")) {
			return true
		}
		if ignoreOverrideMethods && jsTruthy(propOf(node, "override")) {
			return false
		}
		key, _ := propOf(node, "key").(ast.Node)
		if jsTruthy(ignoreClassesWithImplements) && hasImplements(node) {
			accessibility, _ := propOf(node, "accessibility").(string)
			if ignoreClassesWithImplements == "all" ||
				(ignoreClassesWithImplements == "public-fields" && key.Type() != "PrivateIdentifier" && (accessibility == "" || accessibility == "public")) {
				return false
			}
		}
		hash := ""
		if key.Type() == "PrivateIdentifier" {
			hash = "#"
		}
		name := ""
		if key.Type() == "Literal" {
			name, _ = astutils.GetStaticStringValue(key)
		} else if s, ok := propOf(key, "name").(string); ok {
			name = s
		}
		return !exceptMethods[hash+name]
	}
	exit := func(node ast.Node) {
		usesThis := pop()
		if isIncludedInstanceMethod(node.GetParent()) && !usesThis {
			ctx.Report(linter.ReportDescriptor{
				Node:      node,
				Loc:       linter.LocOf(astutils.GetFunctionHeadLoc(node, ctx.SourceCode)),
				MessageID: "missingThis",
				Data:      map[string]any{"name": astutils.GetFunctionNameWithKind(node)},
			})
		}
	}
	markThisUsed := func(ast.Node) {
		if len(stack) > 0 {
			stack[len(stack)-1] = true
		}
	}
	l := linter.Listeners{
		"FunctionDeclaration":      push,
		"FunctionDeclaration:exit": exit,
		"FunctionExpression":       push,
		"FunctionExpression:exit":  exit,
		// A field initializer is a context of its own for this.
		"AccessorProperty > *.key:exit":   push,
		"AccessorProperty:exit":           func(ast.Node) { pop() },
		"PropertyDefinition > *.key:exit": push,
		"PropertyDefinition:exit":         func(ast.Node) { pop() },
		"StaticBlock":                     push,
		"StaticBlock:exit":                func(ast.Node) { pop() },
		"ThisExpression":                  markThisUsed,
		"Super":                           markThisUsed,
	}
	if enforceForClassFields {
		l["AccessorProperty > ArrowFunctionExpression.value"] = push
		l["AccessorProperty > ArrowFunctionExpression.value:exit"] = exit
		l["PropertyDefinition > ArrowFunctionExpression.value"] = push
		l["PropertyDefinition > ArrowFunctionExpression.value:exit"] = exit
	}
	return l
}
