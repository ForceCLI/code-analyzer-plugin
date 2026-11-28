package jsxa11y

import (
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["jsx-a11y/autocomplete-valid"] = autocompleteValid
	Rules["jsx-a11y/interactive-supports-focus"] = interactiveSupportsFocus
	Rules["jsx-a11y/label-has-associated-control"] = labelHasAssociatedControl
	Rules["jsx-a11y/no-interactive-element-to-noninteractive-role"] = noInteractiveElementToNoninteractiveRole
	Rules["jsx-a11y/no-noninteractive-element-interactions"] = noNoninteractiveElementInteractions
	Rules["jsx-a11y/no-noninteractive-element-to-interactive-role"] = noNoninteractiveElementToInteractiveRole
	Rules["jsx-a11y/no-noninteractive-tabindex"] = noNoninteractiveTabindex
	Rules["jsx-a11y/no-redundant-roles"] = noRedundantRoles
	Rules["jsx-a11y/no-static-element-interactions"] = noStaticElementInteractions
	Rules["jsx-a11y/role-has-required-aria-props"] = roleHasRequiredAriaProps
	Rules["jsx-a11y/role-supports-aria-props"] = roleSupportsAriaProps
}

func autocompleteValid(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			inputComponents, _ := stringListOption(ctx.ObjectOption(0), "inputComponents")
			autocomplete, ok := literalPropValue(node.Attributes, "autocomplete").(string)
			if !ok || !contains(append([]string{"input"}, inputComponents...), elementType(node)) {
				return
			}
			typ := literalPropValue(node.Attributes, "type")
			if typ == nil {
				typ = jsvalue.Undefined
			}
			if autocompleteViolates(autocomplete, typ) {
				reportNode(ctx, node, "the autocomplete attribute is incorrectly formatted")
			}
		},
	}
}

func interactiveSupportsFocus(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	interactiveProps := append(append([]string{}, jsxastutils.EventHandlersByType["mouse"]...), jsxastutils.EventHandlersByType["keyboard"]...)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			tabbable, _ := stringListOption(ctx.ObjectOption(0), "tabbable")
			attributes := node.Attributes
			typ := elementType(node)
			hasInteractiveProps := hasAnyProp(attributes, interactiveProps)
			hasTabindex := getTabIndex(getProp(attributes, "tabIndex")) != jsvalue.Undefined
			if !isDOM(typ) {
				return
			}
			if !hasInteractiveProps || isDisabledElement(attributes) || isHiddenFromScreenReader(typ, attributes) || isPresentationRole(attributes) {
				return
			}
			if isInteractiveRole(attributes) && !isInteractiveElement(typ, attributes) && !isNonInteractiveElement(typ, attributes) &&
				!isNonInteractiveRole(typ, attributes) && !hasTabindex {
				role := literalPropValue(attributes, "role")
				kind := "focusable"
				if containsValue(tabbable, role) {
					kind = "tabbable"
				}
				reportNode(ctx, node, "Elements with the '"+jsxastutils.ToString(role)+"' interactive role must be "+kind+".")
			}
		},
	}
}

// validateID ports validateID of label-has-associated-control.
func validateID(ctx *linter.RuleContext, node *ast.JSXOpeningElement) bool {
	htmlForAttributes := []string{"htmlFor"}
	if attributes, ok := a11ySettings(ctx)["attributes"].(map[string]any); ok {
		if list, ok := attributes["for"].([]any); ok {
			htmlForAttributes = nil
			for _, item := range list {
				htmlForAttributes = append(htmlForAttributes, jsvalue.ToString(item))
			}
		}
	}
	for _, attribute := range htmlForAttributes {
		if hasProp(node.Attributes, attribute) {
			return jsxastutils.Truthy(propValue(node.Attributes, attribute))
		}
	}
	return false
}

func labelHasAssociatedControl(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	labelComponents, _ := stringListOption(options, "labelComponents")
	assertType := "either"
	if s, ok := options["assert"].(string); ok && s != "" {
		assertType = s
	}
	componentNames := append([]string{"label"}, labelComponents...)
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			opening := openingElementOf(n)
			if !contains(componentNames, elementType(opening)) {
				return
			}
			controlOptions, _ := stringListOption(options, "controlComponents")
			controlComponents := append([]string{"input", "meter", "output", "progress", "select", "textarea"}, controlOptions...)
			depth := 2
			if d, ok := options["depth"].(float64); ok {
				depth = int(d)
			}
			if depth > 25 {
				depth = 25
			}
			hasLabelID := validateID(ctx, opening)
			hasNestedControl := false
			for _, name := range controlComponents {
				if mayContainChildComponent(n, name, depth, elementType) {
					hasNestedControl = true
					break
				}
			}
			labelAttributes, _ := stringListOption(options, "labelAttributes")
			if !mayHaveAccessibleLabel(n, depth, labelAttributes, elementType, controlComponents) {
				reportNode(ctx, opening, "A form label must have accessible text.")
				return
			}
			switch assertType {
			case "htmlFor":
				if hasLabelID {
					return
				}
			case "nesting":
				if hasNestedControl {
					return
				}
			case "both":
				if hasLabelID && hasNestedControl {
					return
				}
			case "either":
				if hasLabelID || hasNestedControl {
					return
				}
			}
			reportNode(ctx, opening, "A form label must be associated with a control.")
		},
	}
}

// allowedRolesFor returns options[0][type] as a list of strings, and
// whether the option has the type as an own property.
func allowedRolesFor(ctx *linter.RuleContext, typ string) ([]string, bool) {
	option := ctx.ObjectOption(0)
	if _, ok := option[typ]; !ok {
		return nil, false
	}
	list, _ := stringListOption(option, typ)
	return list, true
}

func noInteractiveElementToNoninteractiveRole(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			if jsxastutils.PropName(n) != "role" {
				return
			}
			node := n.GetParent().(*ast.JSXOpeningElement)
			typ := elementType(node)
			role := literalPropValue(node.Attributes, "role")
			if !isDOM(typ) {
				return
			}
			if allowed, ok := allowedRolesFor(ctx, typ); ok && containsValue(allowed, role) {
				return
			}
			if isInteractiveElement(typ, node.Attributes) && (isNonInteractiveRole(typ, node.Attributes) || isPresentationRole(node.Attributes)) {
				reportNode(ctx, n, "Interactive elements should not be assigned non-interactive roles.")
			}
		},
	}
}

func noNoninteractiveElementToInteractiveRole(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			if jsxastutils.PropName(n) != "role" {
				return
			}
			node := n.GetParent().(*ast.JSXOpeningElement)
			typ := elementType(node)
			role := getExplicitRole(node.Attributes)
			if !isDOM(typ) {
				return
			}
			if allowed, ok := allowedRolesFor(ctx, typ); ok && role != "" && contains(allowed, role) {
				return
			}
			if isNonInteractiveElement(typ, node.Attributes) && isInteractiveRole(node.Attributes) {
				reportNode(ctx, n, "Non-interactive elements should not be assigned interactive roles.")
			}
		},
	}
}

func hasInteractiveHandler(attributes []ast.Node, handlers []string) bool {
	for _, prop := range handlers {
		if hasProp(attributes, prop) && !isNullish(propValue(attributes, prop)) {
			return true
		}
	}
	return false
}

func noNoninteractiveElementInteractions(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	defaultHandlers := []string{}
	for _, t := range []string{"focus", "image", "keyboard", "mouse"} {
		defaultHandlers = append(defaultHandlers, jsxastutils.EventHandlersByType[t]...)
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			attributes := node.Attributes
			typ := elementType(node)
			config := ctx.ObjectOption(0)
			handlers, ok := stringListOption(config, "handlers")
			if !ok {
				handlers = defaultHandlers
			}
			if _, ok := config[typ]; ok {
				excluded, _ := stringListOption(config, typ)
				var filtered []ast.Node
				for _, attr := range attributes {
					if _, spread := attr.(*ast.JSXSpreadAttribute); spread {
						continue
					}
					if contains(excluded, jsxastutils.PropName(attr)) {
						continue
					}
					filtered = append(filtered, attr)
				}
				attributes = filtered
			}
			hasInteractiveProps := hasInteractiveHandler(attributes, handlers)
			if !isDOM(typ) {
				return
			}
			if !hasInteractiveProps || isContentEditable(attributes) || isHiddenFromScreenReader(typ, attributes) || isPresentationRole(attributes) {
				return
			}
			if isInteractiveElement(typ, attributes) || isInteractiveRole(attributes) ||
				(!isNonInteractiveElement(typ, attributes) && !isNonInteractiveRole(typ, attributes)) ||
				isAbstractRole(typ, attributes) {
				return
			}
			reportNode(ctx, node, "Non-interactive elements should not be assigned mouse or keyboard event listeners.")
		},
	}
}

// roleExpressionAllowed is the allowExpressionValues check of
// no-noninteractive-tabindex and no-static-element-interactions: a role
// whose value is not a literal.
func roleExpressionAllowed(ctx *linter.RuleContext, attributes []ast.Node) bool {
	return ctx.ObjectOption(0)["allowExpressionValues"] == true && isNonLiteralProperty(attributes, "role")
}

func noNoninteractiveTabindex(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			typ := elementType(node)
			tabIndexProp := getProp(node.Attributes, "tabIndex")
			tabIndex := getTabIndex(tabIndexProp)
			if tabIndex == jsvalue.Undefined {
				return
			}
			role := literalPropValue(node.Attributes, "role")
			if !isDOM(typ) {
				return
			}
			option := ctx.ObjectOption(0)
			if tags, ok := stringListOption(option, "tags"); ok && contains(tags, typ) {
				return
			}
			if roles, ok := stringListOption(option, "roles"); ok && containsValue(roles, role) {
				return
			}
			if roleExpressionAllowed(ctx, node.Attributes) {
				return
			}
			if isInteractiveElement(typ, node.Attributes) || isInteractiveRole(node.Attributes) {
				return
			}
			if greaterOrEqual(tabIndex, 0) {
				reportNode(ctx, tabIndexProp, "`tabIndex` should only be declared on interactive elements.")
			}
		},
	}
}

var defaultRoleExceptions = map[string][]string{"nav": {"navigation"}}

func noRedundantRoles(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			typ := elementType(node)
			implicitRole := getImplicitRole(typ, node.Attributes)
			explicitRole := getExplicitRole(node.Attributes)
			if implicitRole == "" || explicitRole == "" || implicitRole != explicitRole {
				return
			}
			allowed, ok := allowedRolesFor(ctx, typ)
			if !ok {
				allowed = defaultRoleExceptions[typ]
			}
			if contains(allowed, implicitRole) {
				return
			}
			reportNode(ctx, node, "The element "+typ+" has an implicit role of "+strings.ToLower(implicitRole)+". Defining this explicitly is redundant and should be avoided.")
		},
	}
}

func noStaticElementInteractions(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	defaultHandlers := []string{}
	for _, t := range []string{"focus", "keyboard", "mouse"} {
		defaultHandlers = append(defaultHandlers, jsxastutils.EventHandlersByType[t]...)
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			attributes := node.Attributes
			typ := elementType(node)
			handlers, ok := stringListOption(ctx.ObjectOption(0), "handlers")
			if !ok {
				handlers = defaultHandlers
			}
			hasInteractiveProps := hasInteractiveHandler(attributes, handlers)
			if !isDOM(typ) {
				return
			}
			if !hasInteractiveProps || isHiddenFromScreenReader(typ, attributes) || isPresentationRole(attributes) {
				return
			}
			if isInteractiveElement(typ, attributes) || isInteractiveRole(attributes) || isNonInteractiveElement(typ, attributes) ||
				isNonInteractiveRole(typ, attributes) || isAbstractRole(typ, attributes) {
				return
			}
			if roleExpressionAllowed(ctx, attributes) {
				return
			}
			reportNode(ctx, node, "Avoid non-native interactive elements. If using native HTML is not possible, add an appropriate role and support for tabbing, mouse, keyboard, and touch inputs to an interactive content element.")
		},
	}
}

func roleHasRequiredAriaProps(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			if strings.ToLower(jsxastutils.PropName(n)) != "role" {
				return
			}
			parent := n.GetParent().(*ast.JSXOpeningElement)
			typ := elementType(parent)
			if !isDOM(typ) {
				return
			}
			roleAttrValue := jsxastutils.GetLiteralPropValue(n)
			if isNullish(roleAttrValue) {
				return
			}
			var validRoles []string
			for _, val := range strings.Split(strings.ToLower(jsxastutils.ToString(roleAttrValue)), " ") {
				if isRole(val) {
					validRoles = append(validRoles, val)
				}
			}
			if isSemanticRoleElement(typ, parent.Attributes) {
				return
			}
			for _, role := range validRoles {
				required := roleDefinitions[role].RequiredProps
				if len(required) == 0 {
					continue
				}
				for _, prop := range required {
					if getProp(parent.Attributes, prop) == nil {
						reportNode(ctx, n, `Elements with the ARIA role "`+role+`" must have the following attributes defined: `+strings.ToLower(strings.Join(required, ",")))
						break
					}
				}
			}
		},
	}
}

func roleSupportsAriaProps(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			typ := elementType(node)
			roleProp := getProp(node.Attributes, "role")
			var roleValue any
			if roleProp != nil {
				roleValue = jsxastutils.GetLiteralPropValue(roleProp)
			} else {
				roleValue = getImplicitRole(typ, node.Attributes)
			}
			role, ok := roleValue.(string)
			if !ok {
				return
			}
			def, ok := roleDefinitions[role]
			if !ok {
				return
			}
			isImplicit := role != "" && roleProp == nil
			for _, prop := range node.Attributes {
				if _, spread := prop.(*ast.JSXSpreadAttribute); spread {
					continue
				}
				if isNullish(jsxastutils.GetPropValue(prop)) {
					continue
				}
				name := jsxastutils.PropName(prop)
				if !isAria(name) || contains(def.Props, name) {
					continue
				}
				message := "The attribute " + name + " is not supported by the role " + role + "."
				if isImplicit {
					message += " This role is implicit on the element " + typ + "."
				}
				reportNode(ctx, node, message)
			}
		},
	}
}
