package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noUnderscoreDangle ports no-underscore-dangle.
func noUnderscoreDangle(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	flag := func(key string) bool { b, _ := options[key].(bool); return b }
	allowAfterSuper := flag("allowAfterSuper")
	allowAfterThis := flag("allowAfterThis")
	allowAfterThisConstructor := flag("allowAfterThisConstructor")
	allowFunctionParams := flag("allowFunctionParams")
	allowInArrayDestructuring := flag("allowInArrayDestructuring")
	allowInObjectDestructuring := flag("allowInObjectDestructuring")
	enforceInClassFields := flag("enforceInClassFields")
	enforceInMethodNames := flag("enforceInMethodNames")
	allow := map[string]bool{}
	if list, ok := options["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow[s] = true
			}
		}
	}
	sc := ctx.SourceCode
	hasDanglingUnderscore := func(identifier string) bool {
		return identifier != "_" && (strings.HasPrefix(identifier, "_") || strings.HasSuffix(identifier, "_"))
	}
	report := func(node ast.Node, identifier string) {
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "unexpectedUnderscore", Data: map[string]any{"identifier": identifier}})
	}
	checkFunction := func(node ast.Node) {
		if fn, ok := node.(*ast.FunctionDeclaration); ok && fn.ID != nil {
			if identifier := nameOf(fn.ID); identifier.defined && hasDanglingUnderscore(identifier.name) && !allow[identifier.name] {
				report(node, identifier.name)
			}
		}
		if allowFunctionParams {
			return
		}
		for _, param := range astutils.FunctionParams(node) {
			nodeToCheck := param
			switch p := param.(type) {
			case *ast.RestElement:
				nodeToCheck = p.Argument
			case *ast.AssignmentPattern:
				nodeToCheck = p.Left
			}
			if id, ok := nodeToCheck.(*ast.Identifier); ok && hasDanglingUnderscore(id.Name) && !allow[id.Name] {
				report(param, id.Name)
			}
		}
	}
	checkVariable := func(node ast.Node) {
		for _, variable := range sc.GetDeclaredVariables(node) {
			for _, def := range variable.Defs {
				if def.Node != node {
					continue
				}
				identifier := nameOf(def.Name).name
				parent := def.Name.GetParent()
				for t := parent.Type(); t != "VariableDeclarator" && t != "ArrayPattern" && t != "ObjectPattern"; t = parent.Type() {
					parent = parent.GetParent()
				}
				if hasDanglingUnderscore(identifier) && identifier != "_" && !allow[identifier] &&
					!(allowInArrayDestructuring && parent.Type() == "ArrayPattern") &&
					!(allowInObjectDestructuring && parent.Type() == "ObjectPattern") {
					report(node, identifier)
				}
				break
			}
		}
	}
	checkMember := func(n ast.Node) {
		node := n.(*ast.MemberExpression)
		identifier := nameOf(node.Property)
		isMemberOfThis := node.Object.Type() == "ThisExpression"
		isMemberOfSuper := node.Object.Type() == "Super"
		isMemberOfThisConstructor := false
		if object, ok := node.Object.(*ast.MemberExpression); ok {
			isMemberOfThisConstructor = nameOf(object.Property) == jsName{"constructor", true} && object.Object.Type() == "ThisExpression"
		}
		if identifier.defined && hasDanglingUnderscore(identifier.name) &&
			!(isMemberOfThis && allowAfterThis) && !(isMemberOfSuper && allowAfterSuper) &&
			!(isMemberOfThisConstructor && allowAfterThisConstructor) &&
			identifier.name != "__proto__" && !allow[identifier.name] {
			report(node, identifier.name)
		}
	}
	keyIdentifier := func(key ast.Node, name string) string {
		if key.Type() == "PrivateIdentifier" {
			return "#" + name
		}
		return name
	}
	checkMethod := func(node ast.Node) {
		key := nodeProp(node, "key")
		identifier := nameOf(key)
		isMethod := node.Type() == "MethodDefinition" || (node.Type() == "Property" && boolProp(node, "method"))
		if identifier.defined && enforceInMethodNames && isMethod && hasDanglingUnderscore(identifier.name) && !allow[identifier.name] {
			report(node, keyIdentifier(key, identifier.name))
		}
	}
	checkClassField := func(node ast.Node) {
		key := nodeProp(node, "key")
		identifier := nameOf(key)
		if identifier.defined && hasDanglingUnderscore(identifier.name) && enforceInClassFields && !allow[identifier.name] {
			report(node, keyIdentifier(key, identifier.name))
		}
	}
	return linter.Listeners{
		"FunctionDeclaration":     checkFunction,
		"VariableDeclarator":      checkVariable,
		"MemberExpression":        checkMember,
		"MethodDefinition":        checkMethod,
		"PropertyDefinition":      checkClassField,
		"Property":                checkMethod,
		"FunctionExpression":      checkFunction,
		"ArrowFunctionExpression": checkFunction,
	}
}
