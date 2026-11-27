package js

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/astutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// noRestrictedExports ports no-restricted-exports.
func noRestrictedExports(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	restrictedNames := map[string]bool{}
	if list, ok := stringList(options["restrictedNamedExports"]); ok {
		for _, n := range list {
			restrictedNames[n] = true
		}
	}
	// ESLint compiles the pattern each time it checks a name other than
	// "default", so an invalid pattern stops the run only then.
	restrictedNamePattern, _ := options["restrictedNamedExportsPattern"].(string)
	restrictDefault, hasRestrictDefault := options["restrictDefaultExports"].(map[string]any)
	flag := func(name string) bool { v, _ := restrictDefault[name].(bool); return v }
	sc := ctx.SourceCode
	checkExportedName := func(node ast.Node) {
		name := astutils.GetModuleExportName(node)
		matches := false
		if restrictedNamePattern != "" && name != "default" {
			matches = jsTest(optionRegExp(restrictedNamePattern, "u"), name)
		}
		if matches || restrictedNames[name] {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restrictedNamed", Data: map[string]any{"name": name}})
			return
		}
		if name != "default" {
			return
		}
		parent := node.GetParent()
		if parent.Type() == "ExportAllDeclaration" {
			if flag("namespaceFrom") {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restrictedDefault"})
			}
			return
		}
		isSourceSpecified := propNodeOf(parent.GetParent(), "source") != nil
		localName := astutils.GetModuleExportName(propNodeOf(parent, "local"))
		if !isSourceSpecified && flag("named") {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restrictedDefault"})
			return
		}
		if isSourceSpecified && hasRestrictDefault {
			if (localName == "default" && flag("defaultFrom")) || (localName != "default" && flag("namedFrom")) {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restrictedDefault"})
			}
		}
	}
	return linter.Listeners{
		"ExportAllDeclaration": func(n ast.Node) {
			if exported := propNodeOf(n, "exported"); exported != nil {
				checkExportedName(exported)
			}
		},
		"ExportDefaultDeclaration": func(n ast.Node) {
			if flag("direct") {
				ctx.Report(linter.ReportDescriptor{Node: n, MessageID: "restrictedDefault"})
			}
		},
		"ExportNamedDeclaration": func(n ast.Node) {
			node := n.(*ast.ExportNamedDeclaration)
			switch d := node.Declaration.(type) {
			case nil:
				for _, s := range node.Specifiers {
					checkExportedName(propNodeOf(s, "exported"))
				}
			case *ast.FunctionDeclaration:
				checkExportedName(d.ID)
			case *ast.ClassDeclaration:
				checkExportedName(d.ID)
			case *ast.VariableDeclaration:
				for _, v := range sc.GetDeclaredVariables(d) {
					var def *scope.Definition
					for _, x := range v.Defs {
						if x.Parent == ast.Node(d) {
							def = x
							break
						}
					}
					if def != nil {
						checkExportedName(def.Name)
					}
				}
			}
		},
	}
}

type restrictedProperty struct {
	message  string
	allowed  []string
	hasAllow bool
}

// noRestrictedProperties ports no-restricted-properties.
func noRestrictedProperties(ctx *linter.RuleContext) linter.Listeners {
	if len(ctx.Options) == 0 {
		return linter.Listeners{}
	}
	restrictedProperties := map[string]map[string]restrictedProperty{}
	globallyRestrictedObjects := map[string]restrictedProperty{}
	globallyRestrictedProperties := map[string]restrictedProperty{}
	for _, o := range ctx.Options {
		option, _ := o.(map[string]any)
		objectName, hasObject := option["object"].(string)
		propertyName, hasProperty := option["property"].(string)
		message, _ := option["message"].(string)
		switch {
		case !hasObject:
			allowed, has := stringList(option["allowObjects"])
			globallyRestrictedProperties[propertyName] = restrictedProperty{message, allowed, has}
		case !hasProperty:
			allowed, has := stringList(option["allowProperties"])
			globallyRestrictedObjects[objectName] = restrictedProperty{message, allowed, has}
		default:
			if restrictedProperties[objectName] == nil {
				restrictedProperties[objectName] = map[string]restrictedProperty{}
			}
			restrictedProperties[objectName][propertyName] = restrictedProperty{message: message}
		}
	}
	check := func(node ast.Node, objectName *string, propertyName string, hasProperty bool) {
		if !hasProperty {
			return
		}
		var matched restrictedProperty
		found := false
		if objectName != nil {
			if m, ok := restrictedProperties[*objectName]; ok {
				matched, found = m[propertyName]
			} else {
				matched, found = globallyRestrictedObjects[*objectName]
			}
		}
		global, globalFound := globallyRestrictedProperties[propertyName]
		if found && !(matched.hasAllow && containsString(matched.allowed, propertyName)) {
			message, allowedMessage := "", ""
			if matched.message != "" {
				message = " " + matched.message
			}
			if matched.hasAllow {
				allowedMessage = " Only these properties are allowed: " + strings.Join(matched.allowed, ", ") + "."
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restrictedObjectProperty", Data: map[string]any{"objectName": *objectName, "propertyName": propertyName, "message": message, "allowedPropertiesMessage": allowedMessage}})
		} else if globalFound && !(global.hasAllow && objectName != nil && containsString(global.allowed, *objectName)) {
			message, allowedMessage := "", ""
			if global.message != "" {
				message = " " + global.message
			}
			if global.hasAllow {
				allowedMessage = " Property '" + propertyName + "' is only allowed on these objects: " + strings.Join(global.allowed, ", ") + "."
			}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restrictedProperty", Data: map[string]any{"propertyName": propertyName, "message": message, "allowedObjectsMessage": allowedMessage}})
		}
	}
	identifierNamePtr := func(n ast.Node) *string {
		if id, ok := n.(*ast.Identifier); ok {
			return &id.Name
		}
		return nil
	}
	return linter.Listeners{
		"MemberExpression": func(n ast.Node) {
			node := n.(*ast.MemberExpression)
			name, ok := astutils.GetStaticPropertyName(node)
			check(node, identifierNamePtr(node.Object), name, ok)
		},
		"ObjectPattern": func(n ast.Node) {
			node := n.(*ast.ObjectPattern)
			var objectName *string
			switch p := node.GetParent().(type) {
			case *ast.VariableDeclarator:
				if p.Init != nil {
					objectName = identifierNamePtr(p.Init)
				}
			case *ast.AssignmentExpression:
				objectName = identifierNamePtr(p.Right)
			case *ast.AssignmentPattern:
				objectName = identifierNamePtr(p.Right)
			}
			for _, property := range node.Properties {
				name, ok := astutils.GetStaticPropertyName(property)
				check(node, objectName, name, ok)
			}
		},
	}
}

// noRestrictedSyntax ports no-restricted-syntax.
func noRestrictedSyntax(ctx *linter.RuleContext) linter.Listeners {
	listeners := linter.Listeners{}
	for _, o := range ctx.Options {
		var selector, message string
		switch v := o.(type) {
		case string:
			selector = v
		case map[string]any:
			selector, _ = v["selector"].(string)
			message, _ = v["message"].(string)
		}
		if message == "" {
			message = "Using '" + selector + "' is not allowed."
		}
		msg := message
		listeners[selector] = func(node ast.Node) {
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "restrictedSyntax", Data: map[string]any{"message": msg}})
		}
	}
	return listeners
}
