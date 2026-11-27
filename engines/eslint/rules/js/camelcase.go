package js

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var surroundingUnderscores = regexp.MustCompile(`^_+|_+$`)

// camelcase ports camelcase.
func camelcase(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	ignoreDestructuring, _ := options["ignoreDestructuring"].(bool)
	ignoreGlobals, _ := options["ignoreGlobals"].(bool)
	ignoreImports, _ := options["ignoreImports"].(bool)
	properties, _ := options["properties"].(string)
	var allow []string
	if list, ok := options["allow"].([]any); ok {
		for _, a := range list {
			if s, ok := a.(string); ok {
				allow = append(allow, s)
			}
		}
	}
	sc := ctx.SourceCode
	reported := map[int]bool{}
	isUnderscored := func(name string) bool {
		body := surroundingUnderscores.ReplaceAllString(name, "")
		return strings.Contains(body, "_") && body != strings.ToUpper(body)
	}
	isAllowed := func(name string) bool {
		// ESLint compiles each entry when a name differs from it, so an
		// invalid entry stops the run only then.
		for _, entry := range allow {
			if name == entry || newJSPattern(entry).test(name) {
				return true
			}
		}
		return false
	}
	isGoodName := func(name string) bool { return !isUnderscored(name) || isAllowed(name) }
	isAssignmentTarget := func(node ast.Node) bool {
		switch parent := node.GetParent().(type) {
		case *ast.AssignmentExpression:
			return parent.Left == node
		case *ast.AssignmentPattern:
			return parent.Left == node
		case *ast.Property:
			return parent.GetParent().Type() == "ObjectPattern" && parent.Value == node
		case *ast.ArrayPattern, *ast.RestElement:
			return true
		}
		return false
	}
	equalsToOriginalName := func(node ast.Node) bool {
		localName := nameOf(node).name
		valueNode := node
		if node.GetParent().Type() == "AssignmentPattern" {
			valueNode = node.GetParent()
		}
		switch parent := valueNode.GetParent().(type) {
		case *ast.Property:
			t := parent.GetParent().Type()
			return (t == "ObjectPattern" || t == "ObjectExpression") && parent.Value == valueNode && !parent.Computed && astutils.IsSpecificID(parent.Key, localName)
		case *ast.ImportSpecifier:
			return parent.Local == node && astutils.GetModuleExportName(parent.Imported) == localName
		}
		return false
	}
	report := func(node ast.Node) {
		if reported[node.GetRange()[0]] {
			return
		}
		reported[node.GetRange()[0]] = true
		messageID := "notCamelCase"
		if node.Type() == "PrivateIdentifier" {
			messageID = "notCamelCasePrivate"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"name": nameOf(node).name}})
	}
	reportReferenceId := func(node ast.Node) {
		// Callees and default values are not the code's own names, and
		// renamed destructuring keeps the original name.
		parent := node.GetParent()
		if parent.Type() == "CallExpression" || parent.Type() == "NewExpression" {
			return
		}
		if ap, ok := parent.(*ast.AssignmentPattern); ok && ap.Right == node {
			return
		}
		if ignoreDestructuring && equalsToOriginalName(node) {
			return
		}
		if astutils.IsImportAttributeKey(node) {
			return
		}
		report(node)
	}
	checkName := func(node ast.Node) {
		if !isGoodName(nameOf(node).name) {
			report(node)
		}
	}
	return linter.Listeners{
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			if !ignoreGlobals {
				// Variables of /* global */ comments and the
				// configuration.
				for _, variable := range s.Variables {
					if len(variable.Identifiers) > 0 || isGoodName(variable.Name) {
						continue
					}
					for _, reference := range variable.References {
						reportReferenceId(reference.Identifier)
					}
				}
			}
			for _, reference := range s.Through {
				id := reference.Identifier
				if isGoodName(nameOf(id).name) || astutils.IsImportAttributeKey(id) {
					continue
				}
				reportReferenceId(id)
			}
		},
		"VariableDeclaration,FunctionDeclaration,FunctionExpression,ArrowFunctionExpression,ClassDeclaration,ClassExpression,CatchClause": func(node ast.Node) {
			for _, variable := range sc.GetDeclaredVariables(node) {
				if isGoodName(variable.Name) {
					continue
				}
				id := variable.Identifiers[0]
				if !(ignoreDestructuring && equalsToOriginalName(id)) {
					report(id)
				}
				for _, reference := range variable.References {
					if reference.Init {
						continue
					}
					reportReferenceId(reference.Identifier)
				}
			}
		},
		"ObjectExpression > Property[computed!=true] > Identifier.key,MethodDefinition[computed!=true] > Identifier.key,PropertyDefinition[computed!=true] > Identifier.key,MethodDefinition > PrivateIdentifier.key,PropertyDefinition > PrivateIdentifier.key": func(node ast.Node) {
			if properties == "never" || astutils.IsImportAttributeKey(node) || isGoodName(nameOf(node).name) {
				return
			}
			report(node)
		},
		"MemberExpression[computed!=true] > Identifier.property": func(node ast.Node) {
			if properties == "never" || !isAssignmentTarget(node.GetParent()) || isGoodName(nameOf(node).name) {
				return
			}
			report(node)
		},
		"ImportDeclaration": func(node ast.Node) {
			for _, variable := range sc.GetDeclaredVariables(node) {
				if isGoodName(variable.Name) {
					continue
				}
				id := variable.Identifiers[0]
				if !(ignoreImports && equalsToOriginalName(id)) {
					report(id)
				}
				for _, reference := range variable.References {
					reportReferenceId(reference.Identifier)
				}
			}
		},
		"ExportAllDeclaration > Identifier.exported,ExportSpecifier > Identifier.exported":                           checkName,
		"LabeledStatement > Identifier.label,BreakStatement > Identifier.label,ContinueStatement > Identifier.label": checkName,
	}
}
