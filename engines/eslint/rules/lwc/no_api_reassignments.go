package lwc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// publicProperty is a class member with an @api decorator; kind is
// "getter", "setter", "method", or "" for fields.
type publicProperty struct {
	name string
	kind string
}

func isAPIDecorator(node ast.Node) bool {
	d, ok := node.(*ast.Decorator)
	if !ok {
		return false
	}
	id, ok := d.Expression.(*ast.Identifier)
	return ok && id.Name == "api"
}

// getPublicProperties ports getPublicProperties of the plugin's
// util/decorator.js.
func getPublicProperties(body *ast.ClassBody) []publicProperty {
	var result []publicProperty
	for _, member := range body.Body {
		var key ast.Node
		var decorators []ast.Node
		switch m := member.(type) {
		case *ast.MethodDefinition:
			key, decorators = m.Key, m.Decorators
		case *ast.PropertyDefinition:
			key, decorators = m.Key, m.Decorators
		case *ast.AccessorProperty:
			key, decorators = m.Key, m.Decorators
		case *ast.TSAbstractMethodDefinition:
			key = m.Key
		case *ast.TSAbstractPropertyDefinition:
			key, decorators = m.Key, m.Decorators
		case *ast.TSIndexSignature:
		default:
			// Upstream reads node.key.type of every member, which throws
			// for members without a key, such as static blocks.
			panic(linter.TypeError("Cannot read properties of undefined (reading 'type')"))
		}
		if key == nil {
			panic(linter.TypeError("Cannot read properties of undefined (reading 'type')"))
		}
		id, ok := key.(*ast.Identifier)
		if !ok {
			continue
		}
		isPublic := false
		for _, d := range decorators {
			if isAPIDecorator(d) {
				isPublic = true
				break
			}
		}
		if !isPublic {
			continue
		}
		kind := ""
		if m, ok := member.(*ast.MethodDefinition); ok {
			switch m.Kind {
			case "get":
				kind = "getter"
			case "set":
				kind = "setter"
			default:
				kind = "method"
			}
		}
		result = append(result, publicProperty{name: id.Name, kind: kind})
	}
	return result
}

// noAPIReassignments ports no-api-reassignments.
func noAPIReassignments(ctx *linter.RuleContext) linter.Listeners {
	type classScope struct {
		upper            *classScope
		publicProperties []publicProperty
	}
	var scope *classScope
	enterFunction := func(node ast.Node) {
		if node.GetParent().Type() != "MethodDefinition" {
			scope = &classScope{upper: scope}
		}
	}
	exitFunction := func(node ast.Node) {
		if node.GetParent().Type() != "MethodDefinition" {
			scope = scope.upper
		}
	}
	return linter.Listeners{
		"AssignmentExpression": func(n ast.Node) {
			node := n.(*ast.AssignmentExpression)
			left, ok := node.Left.(*ast.MemberExpression)
			if !ok || left.Object.Type() != "ThisExpression" {
				return
			}
			property, ok := left.Property.(*ast.Identifier)
			if !ok || scope == nil {
				return
			}
			for _, p := range scope.publicProperties {
				if p.name == property.Name && p.kind != "method" {
					ctx.Report(linter.ReportDescriptor{
						Message: `Invalid reassignment of public property "` + property.Name + `"`,
						Node:    node,
					})
					return
				}
			}
		},
		"ClassBody": func(n ast.Node) {
			scope = &classScope{upper: scope, publicProperties: getPublicProperties(n.(*ast.ClassBody))}
		},
		"ClassBody:exit": func(ast.Node) {
			scope = scope.upper
		},
		"FunctionDeclaration":      enterFunction,
		"FunctionDeclaration:exit": exitFunction,
		"FunctionExpression":       enterFunction,
		"FunctionExpression:exit":  exitFunction,
	}
}
