package js

import (
	"regexp"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var paramReassignStopNodePattern = regexp.MustCompile(`(?:Statement|Declaration|Function(?:Expression)?|Program)$`)

// noParamReassign ports no-param-reassign.
func noParamReassign(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	props, _ := options["props"].(bool)
	ignored := map[string]bool{}
	if list, ok := options["ignorePropertyModificationsFor"].([]any); ok {
		for _, s := range list {
			if name, ok := s.(string); ok {
				ignored[name] = true
			}
		}
	}
	var ignoredPatterns []*jsPattern
	if list, ok := options["ignorePropertyModificationsForRegex"].([]any); ok {
		for _, s := range list {
			if source, ok := s.(string); ok {
				ignoredPatterns = append(ignoredPatterns, newJSPattern(source))
			}
		}
	}
	sc := ctx.SourceCode
	isModifyingProp := func(reference *scope.Reference) bool {
		node := reference.Identifier
		parent := node.GetParent()
		for parent != nil && (!paramReassignStopNodePattern.MatchString(parent.Type()) || parent.Type() == "ForInStatement" || parent.Type() == "ForOfStatement") {
			switch p := parent.(type) {
			case *ast.AssignmentExpression:
				return p.Left == node
			case *ast.UpdateExpression:
				return true
			case *ast.UnaryExpression:
				if p.Operator == "delete" {
					return true
				}
			case *ast.ForInStatement:
				return p.Left == node
			case *ast.ForOfStatement:
				return p.Left == node
			case *ast.CallExpression:
				if p.Callee != node {
					return false
				}
			case *ast.MemberExpression:
				if p.Property == node {
					return false
				}
			case *ast.Property:
				if p.Key == node {
					return false
				}
			case *ast.ConditionalExpression:
				if p.Test == node {
					return false
				}
			}
			node = parent
			parent = node.GetParent()
		}
		return false
	}
	isIgnoredPropertyAssignment := func(name string) bool {
		if ignored[name] {
			return true
		}
		for _, p := range ignoredPatterns {
			if p.test(name) {
				return true
			}
		}
		return false
	}
	checkForFunction := func(node ast.Node) {
		for _, variable := range sc.GetDeclaredVariables(node) {
			if variable.Defs[0].Type != scope.DefParameter {
				continue
			}
			for i, reference := range variable.References {
				identifier := reference.Identifier
				// A destructuring default can write the same identifier
				// twice.
				if identifier == nil || reference.Init || (i > 0 && variable.References[i-1].Identifier == identifier) {
					continue
				}
				name := identName(identifier)
				if reference.IsWrite() {
					ctx.Report(linter.ReportDescriptor{Node: identifier, MessageID: "assignmentToFunctionParam", Data: map[string]any{"name": name}})
				} else if props && isModifyingProp(reference) && !isIgnoredPropertyAssignment(name) {
					ctx.Report(linter.ReportDescriptor{Node: identifier, MessageID: "assignmentToFunctionParamProp", Data: map[string]any{"name": name}})
				}
			}
		}
	}
	return linter.Listeners{
		"FunctionDeclaration:exit":     checkForFunction,
		"FunctionExpression:exit":      checkForFunction,
		"ArrowFunctionExpression:exit": checkForFunction,
	}
}
