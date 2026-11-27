package lwc

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

var restrictedAsyncOperations = map[string]bool{"setTimeout": true, "setInterval": true, "requestAnimationFrame": true}

// noAsyncOperation ports no-async-operation.
func noAsyncOperation(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"CallExpression": func(n ast.Node) {
			node := n.(*ast.CallExpression)
			s := ctx.SourceCode.GetScope(node)
			if id, ok := node.Callee.(*ast.Identifier); ok && restrictedAsyncOperations[id.Name] && isGlobalIdentifier(id, s) {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `Restricted async operation "` + id.Name + `"`})
			}
			callee, ok := node.Callee.(*ast.MemberExpression)
			if !ok {
				return
			}
			object, ok := callee.Object.(*ast.Identifier)
			isGlobalObject := ok && object.Name == "window" && isGlobalIdentifier(object, s)
			name := ""
			switch property := callee.Property.(type) {
			case *ast.Identifier:
				name = property.Name
			case *ast.Literal:
				name, _ = property.Value.(string)
			}
			if isGlobalObject && restrictedAsyncOperations[name] {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `Restricted async operation "` + name + `"`})
			}
		},
	}
}

// preferCustomEvent ports prefer-custom-event.
func preferCustomEvent(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"NewExpression": func(n ast.Node) {
			node := n.(*ast.NewExpression)
			s := ctx.SourceCode.GetScope(node)
			if id, ok := node.Callee.(*ast.Identifier); ok && id.Name == "Event" && isGlobalIdentifier(id, s) {
				ctx.Report(linter.ReportDescriptor{Node: node, Message: `Prefer using "CustomEvent" constructor over "Event" for dispatching events.`})
			}
		},
	}
}

const deprecatedSuggestedFix = "Use getter/setter on the global HTML attributes to observe attribute changes."

// keyName returns node.key.name of a class field or method, false when
// the key has no name.
func keyName(member ast.Node) (string, bool) {
	return nameProp(nodeProp(member, "key"))
}

// noDeprecated ports no-deprecated.
func noDeprecated(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ClassDeclaration": func(n ast.Node) {
			node := n.(*ast.ClassDeclaration)
			if !isComponent(node, ctx.SourceCode) {
				return
			}
			for _, property := range node.Body.(*ast.ClassBody).Body {
				observed := false
				if isClassField(property) && boolProp(property, "static") && !boolProp(property, "computed") {
					name, ok := keyName(property)
					observed = ok && name == "observedAttributes"
				}
				if m, ok := property.(*ast.MethodDefinition); ok && m.Kind == "get" && m.Static && !m.Computed {
					name, ok := keyName(property)
					observed = observed || (ok && name == "observedAttributes")
				}
				if observed {
					ctx.Report(linter.ReportDescriptor{Node: node, Message: `"observedAttributes" has been deprecated. ` + deprecatedSuggestedFix})
				}
				if m, ok := property.(*ast.MethodDefinition); ok && m.Kind == "method" && !m.Static && !m.Computed {
					if name, ok := keyName(property); ok && name == "attributeChangedCallback" {
						ctx.Report(linter.ReportDescriptor{Node: node, Message: `"attributeChangedCallback" has been deprecated. ` + deprecatedSuggestedFix})
					}
				}
			}
		},
	}
}

var templateChildProperties = map[string]bool{
	"children":          true,
	"childNodes":        true,
	"firstChild":        true,
	"firstElementChild": true,
	"lastChild":         true,
	"lastElementChild":  true,
}

func isThisDotTemplateExpression(n ast.Node) bool {
	m, ok := n.(*ast.MemberExpression)
	if !ok || m.Computed || m.Object.Type() != "ThisExpression" {
		return false
	}
	name, ok := identifierName(m.Property)
	return ok && name == "template"
}

// patternKey returns prop.key of an object pattern property, or nil for a
// rest element. Upstream reads key.type and throws for a rest element;
// the port treats it as a property that is not disallowed, since it
// names no property of this.template.
func patternKey(prop ast.Node) ast.Node {
	return nodeProp(prop, "key")
}

func propertyIsDisallowedForThisDotTemplate(prop ast.Node) bool {
	name, ok := identifierName(patternKey(prop))
	return ok && templateChildProperties[name]
}

func propertyIsDisallowedForThis(prop ast.Node) bool {
	name, ok := identifierName(patternKey(prop))
	if !ok || name != "template" {
		return false
	}
	value, ok := nodeProp(prop, "value").(*ast.ObjectPattern)
	if !ok {
		return false
	}
	for _, p := range value.Properties {
		if propertyIsDisallowedForThisDotTemplate(p) {
			return true
		}
	}
	return false
}

func findProperty(properties []ast.Node, test func(ast.Node) bool) ast.Node {
	for _, p := range properties {
		if test(p) {
			return p
		}
	}
	return nil
}

// noTemplateChildren ports no-template-children.
func noTemplateChildren(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"ThisExpression": func(node ast.Node) {
			parent := node.GetParent()
			grandparent := parent.GetParent()
			if isThisDotTemplateExpression(parent) {
				if gp, ok := grandparent.(*ast.MemberExpression); ok {
					if name, ok := identifierName(gp.Property); ok && templateChildProperties[name] {
						ctx.Report(linter.ReportDescriptor{Message: "Accessing " + name + " on this.template is unsafe", Node: gp.Property})
						return
					}
				}
				if gp, ok := grandparent.(*ast.VariableDeclarator); ok {
					if pattern, ok := gp.ID.(*ast.ObjectPattern); ok && gp.Init == parent {
						if property := findProperty(pattern.Properties, propertyIsDisallowedForThisDotTemplate); property != nil {
							name, _ := identifierName(nodeProp(property, "key"))
							ctx.Report(linter.ReportDescriptor{Message: "Accessing " + name + " on this.template is unsafe", Node: property})
							return
						}
					}
				}
			}
			declarator, ok := parent.(*ast.VariableDeclarator)
			if !ok || declarator.Init != node {
				return
			}
			pattern, ok := declarator.ID.(*ast.ObjectPattern)
			if !ok {
				return
			}
			thisProperty := findProperty(pattern.Properties, propertyIsDisallowedForThis)
			if thisProperty == nil {
				return
			}
			templateProperty := findProperty(nodeProp(thisProperty, "value").(*ast.ObjectPattern).Properties, propertyIsDisallowedForThisDotTemplate)
			name, _ := identifierName(nodeProp(templateProperty, "key"))
			ctx.Report(linter.ReportDescriptor{Message: "Accessing " + name + " on this.template is unsafe", Node: templateProperty})
		},
	}
}

var propertiesThatReflect = func() map[string]bool {
	names := []string{
		"ariaActiveDescendant", "ariaAtomic", "ariaAutoComplete", "ariaBusy", "ariaChecked", "ariaColCount",
		"ariaColIndex", "ariaColSpan", "ariaControls", "ariaCurrent", "ariaDescribedBy", "ariaDetails",
		"ariaDisabled", "ariaErrorMessage", "ariaExpanded", "ariaFlowTo", "ariaHasPopup", "ariaHidden",
		"ariaInvalid", "ariaKeyShortcuts", "ariaLabel", "ariaLabelledBy", "ariaLevel", "ariaLive", "ariaModal",
		"ariaMultiLine", "ariaMultiSelectable", "ariaOrientation", "ariaOwns", "ariaPlaceholder", "ariaPosInSet",
		"ariaPressed", "ariaReadOnly", "ariaRelevant", "ariaRequired", "ariaRoleDescription", "ariaRowCount",
		"ariaRowIndex", "ariaRowSpan", "ariaSelected", "ariaSetSize", "ariaSort", "ariaValueMax", "ariaValueMin",
		"ariaValueNow", "ariaValueText", "role",
		"accessKey", "dir", "draggable", "hidden", "id", "lang", "spellcheck", "tabIndex", "title",
	}
	m := map[string]bool{}
	for _, n := range names {
		m[n] = true
	}
	return m
}()

// noAttributesDuringConstruction ports no-attributes-during-construction.
func noAttributesDuringConstruction(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"MethodDefinition[kind=constructor]": func(n ast.Node) {
			ctor := n.(*ast.MethodDefinition)
			classBody := ctor.GetParent().(*ast.ClassBody)
			if !isComponent(classBody.GetParent(), ctx.SourceCode) {
				return
			}
			body, ok := nodeProp(ctor.Value, "body").(*ast.BlockStatement)
			if !ok {
				return
			}
			var assignments []*ast.AssignmentExpression
			for _, statement := range body.Body {
				if es, ok := statement.(*ast.ExpressionStatement); ok {
					if a, ok := es.Expression.(*ast.AssignmentExpression); ok {
						assignments = append(assignments, a)
					}
				}
			}
			if len(assignments) == 0 {
				return
			}
			// Names of fields and accessors; members whose key has no name
			// add undefined, which matches no property name.
			declared := map[string]bool{}
			for _, member := range classBody.Body {
				if isClassField(member) && !boolProp(member, "computed") {
					if name, ok := nameProp(nodeProp(member, "key")); ok {
						declared[name] = true
					}
				}
			}
			accessors := map[string]bool{}
			for _, member := range classBody.Body {
				if m, ok := member.(*ast.MethodDefinition); ok && (m.Kind == "get" || m.Kind == "set") && !m.Computed {
					if name, ok := nameProp(m.Key); ok {
						accessors[name] = true
					}
				}
			}
			for _, expression := range assignments {
				left, ok := expression.Left.(*ast.MemberExpression)
				if !ok || left.Object.Type() != "ThisExpression" || left.Computed {
					continue
				}
				name, ok := nameProp(left.Property)
				if ok && propertiesThatReflect[name] && !declared[name] && !accessors[name] {
					ctx.Report(linter.ReportDescriptor{
						Message: `Invariant violation: Setting "` + name + `" in the constructor results in a rendered attribute during construction. Change the name of this property, move this assignment to another lifecycle method, or override the default behavior by defining "` + name + `" as a property on the class.`,
						Node:    expression,
					})
				}
			}
		},
	}
}
