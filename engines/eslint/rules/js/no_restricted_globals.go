package js

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var restrictedGlobalsTypeNodes = map[string]bool{"TSTypeReference": true, "TSInterfaceHeritage": true, "TSClassImplements": true, "TSTypeQuery": true, "TSQualifiedName": true}

// noRestrictedGlobals ports no-restricted-globals.
func noRestrictedGlobals(ctx *linter.RuleContext) linter.Listeners {
	restrictedGlobals := ctx.Options
	checkGlobalObject := false
	globalObjects := []string{"globalThis", "self", "window"}
	if first, ok := ctx.Option(0).(map[string]any); ok {
		if globals, ok := first["globals"]; ok {
			restrictedGlobals, _ = globals.([]any)
			checkGlobalObject, _ = first["checkGlobalObject"].(bool)
			if list, ok := first["globalObjects"].([]any); ok {
				for _, g := range list {
					if s, ok := g.(string); ok {
						globalObjects = append(globalObjects, s)
					}
				}
			}
		}
	}
	if len(restrictedGlobals) == 0 {
		return linter.Listeners{}
	}
	// messages maps each restricted name to its custom message, or "".
	messages := map[string]string{}
	for _, option := range restrictedGlobals {
		switch o := option.(type) {
		case string:
			messages[o] = ""
		case map[string]any:
			name, _ := o["name"].(string)
			messages[name], _ = o["message"].(string)
		}
	}
	isRestricted := func(name string) bool { _, ok := messages[name]; return ok }
	report := func(node ast.Node, name string) {
		customMessage := messages[name]
		messageID := "defaultMessage"
		if customMessage != "" {
			messageID = "customMessage"
		}
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: map[string]any{"name": name, "customMessage": customMessage}})
	}
	isInTypeContext := func(reference *scope.Reference) bool {
		return restrictedGlobalsTypeNodes[reference.Identifier.GetParent().Type()]
	}
	sc := ctx.SourceCode
	return linter.Listeners{
		"Program": func(node ast.Node) {
			s := sc.GetScope(node)
			for _, variable := range s.Variables {
				if len(variable.Defs) == 0 && isRestricted(variable.Name) {
					for _, reference := range variable.References {
						if !isInTypeContext(reference) {
							report(reference.Identifier, identName(reference.Identifier))
						}
					}
				}
			}
			for _, reference := range s.Through {
				if name := identName(reference.Identifier); isRestricted(name) && !isInTypeContext(reference) {
					report(reference.Identifier, name)
				}
			}
		},
		"Program:exit": func(node ast.Node) {
			if !checkGlobalObject {
				return
			}
			globalScope := sc.GetScope(node)
			seen := map[string]bool{}
			for _, globalObjectName := range globalObjects {
				if seen[globalObjectName] {
					continue
				}
				seen[globalObjectName] = true
				variable := astutils.GetVariableByName(globalScope, globalObjectName)
				if variable == nil {
					continue
				}
				for _, reference := range variable.References {
					parent := reference.Identifier.GetParent()
					for astutils.IsSpecificMemberAccess(parent, "", globalObjectName) {
						parent = parent.GetParent()
					}
					propertyName, ok := astutils.GetStaticPropertyName(parent)
					if member, isMember := parent.(*ast.MemberExpression); isMember && ok && propertyName != "" && isRestricted(propertyName) {
						report(member.Property, propertyName)
					}
				}
			}
		},
	}
}
