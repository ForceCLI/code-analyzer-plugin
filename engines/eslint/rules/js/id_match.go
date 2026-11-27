package js

import (
	"fmt"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// idMatch ports id-match.
func idMatch(ctx *linter.RuleContext) linter.Listeners {
	pattern, _ := ctx.Option(0).(string)
	options := ctx.ObjectOption(1)
	checkClassFields, _ := options["classFields"].(bool)
	ignoreDestructuring, _ := options["ignoreDestructuring"].(bool)
	onlyDeclarations, _ := options["onlyDeclarations"].(bool)
	checkProperties, _ := options["properties"].(bool)
	regexp := newJSPattern(pattern)
	sc := ctx.SourceCode
	var globalScope *scope.Scope
	reported := map[string]bool{}
	isInvalid := func(name string) bool { return !regexp.test(name) }
	isInsideObjectPattern := func(node ast.Node) bool {
		for parent := node.GetParent(); parent != nil; parent = parent.GetParent() {
			if parent.Type() == "ObjectPattern" {
				return true
			}
		}
		return false
	}
	shouldReport := func(effectiveParent ast.Node, name string) bool {
		t := effectiveParent.Type()
		return (!onlyDeclarations || t == "FunctionDeclaration" || t == "VariableDeclarator") &&
			t != "CallExpression" && t != "NewExpression" && isInvalid(name)
	}
	report := func(node ast.Node) {
		// Shorthand properties and similar nodes appear twice in the
		// tree; they are reported once.
		key := fmt.Sprint(node.GetRange())
		if reported[key] {
			return
		}
		reported[key] = true
		messageID := "notMatch"
		if node.Type() == "PrivateIdentifier" {
			messageID = "notMatchPrivate"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"name": nameOf(node).name, "pattern": pattern}})
	}
	return linter.Listeners{
		"Program": func(node ast.Node) { globalScope = sc.GetScope(node) },
		"Identifier": func(n ast.Node) {
			node := n.(*ast.Identifier)
			name := node.Name
			parent := node.GetParent()
			effectiveParent := parent
			if parent.Type() == "MemberExpression" {
				effectiveParent = parent.GetParent()
			}
			if isReferenceToUndeclaredGlobal(globalScope, node) || astutils.IsImportAttributeKey(node) {
				return
			}
			switch p := parent.(type) {
			case *ast.MemberExpression:
				if !checkProperties {
					return
				}
				assignment, isAssignment := effectiveParent.(*ast.AssignmentExpression)
				switch {
				case astutils.IsSpecificID(p.Object, name):
					if isInvalid(name) {
						report(node)
					}
				case isAssignment && assignment.Left.Type() == "MemberExpression" && nameOf(assignment.Left.(*ast.MemberExpression).Property) == jsName{name, true}:
					if isInvalid(name) {
						report(node)
					}
				case isAssignment && assignment.Right.Type() != "MemberExpression":
					if isInvalid(name) {
						report(node)
					}
				}
				return
			case *ast.Property:
				if p.GetParent().Type() == "ObjectExpression" && p.Key == ast.Node(node) && !p.Computed {
					if checkProperties && isInvalid(name) {
						report(node)
					}
					return
				}
			}
			switch parent.Type() {
			case "Property", "AssignmentPattern":
				if parent.GetParent() != nil && parent.GetParent().Type() == "ObjectPattern" {
					p := parent.(*ast.Property)
					if !ignoreDestructuring && p.Shorthand && nodeProp(p.Value, "left") != nil && isInvalid(name) {
						report(node)
					}
					assignmentKeyEqualsValue := nameOf(p.Key) == nameOf(p.Value)
					// The key of a renamed property is not checked.
					if !assignmentKeyEqualsValue && p.Key == ast.Node(node) {
						return
					}
					valueIsInvalid := nameOf(p.Value).name != "" && isInvalid(name)
					if valueIsInvalid && !(assignmentKeyEqualsValue && ignoreDestructuring) {
						report(node)
					}
				}
				if (!checkProperties && !boolProp(parent, "computed")) || (ignoreDestructuring && isInsideObjectPattern(node)) {
					return
				}
				if nodeProp(parent, "right") != ast.Node(node) && shouldReport(effectiveParent, name) {
					report(node)
				}
			case "ImportSpecifier", "ImportNamespaceSpecifier", "ImportDefaultSpecifier":
				if local := nodeProp(parent, "local"); local != nil && nameOf(local) == (jsName{name, true}) && isInvalid(name) {
					report(node)
				}
			case "PropertyDefinition":
				if checkClassFields && isInvalid(name) {
					report(node)
				}
			default:
				if shouldReport(effectiveParent, name) {
					report(node)
				}
			}
		},
		"PrivateIdentifier": func(n ast.Node) {
			node := n.(*ast.PrivateIdentifier)
			if node.GetParent().Type() == "PropertyDefinition" && !checkClassFields {
				return
			}
			if isInvalid(node.Name) {
				report(node)
			}
		},
	}
}
