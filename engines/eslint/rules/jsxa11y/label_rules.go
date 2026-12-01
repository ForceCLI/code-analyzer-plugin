package jsxa11y

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["jsx-a11y/control-has-associated-label"] = controlHasAssociatedLabel
	Rules["jsx-a11y/label-has-for"] = labelHasFor
}

// controlHasAssociatedLabel ports control-has-associated-label: an
// interactive element, a DOM element with an interactive role or one of
// the controlComponents that may not have a text label within depth
// levels of its children.
func controlHasAssociatedLabel(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	options := ctx.ObjectOption(0)
	labelAttributes, _ := stringListOption(options, "labelAttributes")
	controlComponents, _ := stringListOption(options, "controlComponents")
	ignoreElements, _ := stringListOption(options, "ignoreElements")
	ignoreRoles, _ := stringListOption(options, "ignoreRoles")
	ignoreElements = append(ignoreElements, "link")
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			opening := openingElementOf(n)
			tag := elementType(opening)
			if contains(ignoreElements, tag) {
				return
			}
			if containsValue(ignoreRoles, literalPropValue(opening.Attributes, "role")) {
				return
			}
			props := opening.Attributes
			if isHiddenFromScreenReader(tag, props) {
				return
			}
			if !isInteractiveElement(tag, props) && !(isDOM(tag) && isInteractiveRole(props)) && !contains(controlComponents, tag) {
				return
			}
			depth := 2
			if d, ok := options["depth"].(float64); ok {
				depth = int(math.Min(d, 25))
			}
			if !mayHaveAccessibleLabel(n, depth, labelAttributes, elementType, controlComponents) {
				reportNode(ctx, opening, "A control must be associated with a text label.")
			}
		},
	}
}

// labelHasFor ports label-has-for: a label, or an element of the
// components option, without the associated control that the required
// option asks for (nesting, id, or both by default).
func labelHasFor(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			options := ctx.ObjectOption(0)
			components, _ := stringListOption(options, "components")
			if !contains(append([]string{"label"}, components...), elementType(node)) {
				return
			}
			allowChildren := options["allowChildren"] == true
			validate := func(required string) bool {
				if allowChildren {
					return hasAccessibleChild(node.GetParent(), elementType)
				}
				if required == "nesting" {
					return validateNesting(node)
				}
				return validateID(ctx, node)
			}
			var message string
			switch required := options["required"].(type) {
			case string:
				if !validate(required) {
					message = "Form label must have the following type of associated control: " + required
				}
			case map[string]any:
				if some, ok := required["some"].([]any); ok {
					rules := requiredRules(some)
					valid := false
					for _, rule := range rules {
						if validate(rule) {
							valid = true
							break
						}
					}
					if !valid {
						message = "Form label must have ANY of the following types of associated control: " + strings.Join(rules, ", ")
					}
					break
				}
				if every, ok := required["every"].([]any); ok {
					message = labelHasForEvery(requiredRules(every), validate)
					break
				}
				// The schema rejects other objects; upstream validates
				// them as an id requirement and prints them with String.
				if !validate("") {
					message = "Form label must have the following type of associated control: [object Object]"
				}
			default:
				message = labelHasForEvery([]string{"nesting", "id"}, validate)
			}
			if message != "" {
				reportNode(ctx, node, message)
			}
		},
	}
}

// labelHasForEvery returns the message of a required.every list that a
// rule of the list does not validate, or "".
func labelHasForEvery(rules []string, validate func(string) bool) string {
	for _, rule := range rules {
		if !validate(rule) {
			return "Form label must have ALL of the following types of associated control: " + strings.Join(rules, ", ")
		}
	}
	return ""
}

func requiredRules(list []any) []string {
	rules := make([]string, 0, len(list))
	for _, item := range list {
		rules = append(rules, jsxastutils.ToString(item))
	}
	return rules
}

// validateNesting reports whether the label's element has an input,
// textarea or select element among its descendants, searched breadth
// first.
func validateNesting(node *ast.JSXOpeningElement) bool {
	queue := append([]ast.Node{}, jsxChildren(node.GetParent())...)
	for len(queue) > 0 {
		child := queue[0]
		queue = queue[1:]
		if opener := openingElementOf(child); opener != nil {
			if name, ok := opener.Name.(*ast.JSXIdentifier); ok && (name.Name == "input" || name.Name == "textarea" || name.Name == "select") {
				return true
			}
		}
		queue = append(queue, jsxChildren(child)...)
	}
	return false
}
