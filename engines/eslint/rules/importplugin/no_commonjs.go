package importplugin

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// importNoCommonjs ports rules/no-commonjs.js.
func importNoCommonjs(ctx *linter.RuleContext) linter.Listeners {
	const exportMessage = `Expected "export" or "export default"`
	const importMessage = `Expected "import" instead of "require()"`
	// normalizeLegacyOptions: the string option "allow-primitive-modules",
	// or the object option.
	options := ctx.ObjectOption(0)
	for _, o := range ctx.Options {
		if o == "allow-primitive-modules" {
			options = map[string]any{"allowPrimitiveModules": true}
			break
		}
	}
	allowPrimitive := func(node *ast.MemberExpression) bool {
		if !jsTruthy(options["allowPrimitiveModules"]) {
			return false
		}
		assignment, ok := node.GetParent().(*ast.AssignmentExpression)
		if !ok {
			return false
		}
		return assignment.Right.Type() != "ObjectExpression"
	}
	isConditional := func(n ast.Node) bool {
		for ; n != nil; n = n.GetParent() {
			switch n.Type() {
			case "IfStatement", "TryStatement", "LogicalExpression", "ConditionalExpression":
				return true
			}
		}
		return false
	}
	isLiteralString := func(n ast.Node) bool {
		if _, ok := literalValue(n); ok {
			return true
		}
		template, ok := n.(*ast.TemplateLiteral)
		return ok && len(template.Expressions) == 0
	}
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			objectName, isIdentifier := identifierName(node.Object)
			if isIdentifier && objectName == "module" && idName(node.Property) == "exports" {
				if !allowPrimitive(node) {
					ctx.Report(linter.ReportDescriptor{Node: n, Message: exportMessage})
				}
			}
			if isIdentifier && objectName == "exports" {
				inScope := false
				for _, variable := range ctx.SourceCode.GetScope(n).Variables {
					if variable.Name == "exports" {
						inScope = true
						break
					}
				}
				if !inScope {
					ctx.Report(linter.ReportDescriptor{Node: n, Message: exportMessage})
				}
			}
		},
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			if ctx.SourceCode.GetScope(n).VariableScope.Type != "module" {
				return
			}
			callee, ok := call.Callee.(*ast.Identifier)
			if !ok || callee.Name != "require" || len(call.Arguments) != 1 {
				return
			}
			if !isLiteralString(call.Arguments[0]) {
				return
			}
			if jsTruthy(options["allowRequire"]) {
				return
			}
			if options["allowConditionalRequire"] != false && isConditional(call.GetParent()) {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: call.Callee, Message: importMessage})
		},
	}
}

// importNoAmd ports rules/no-amd.js.
func importNoAmd(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			if ctx.SourceCode.GetScope(n).Type != "module" {
				return
			}
			call := n.(*ast.CallExpression)
			callee, ok := call.Callee.(*ast.Identifier)
			if !ok || (callee.Name != "require" && callee.Name != "define") {
				return
			}
			if len(call.Arguments) != 2 || call.Arguments[0].Type() != "ArrayExpression" {
				return
			}
			ctx.Report(linter.ReportDescriptor{Node: n, Message: "Expected imports instead of AMD " + callee.Name + "()."})
		},
	}
}
