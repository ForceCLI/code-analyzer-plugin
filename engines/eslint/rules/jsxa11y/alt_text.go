package jsxa11y

import (
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["jsx-a11y/alt-text"] = altText
}

const inputImage = `input[type="image"]`

func ariaLabelHasValue(prop ast.Node) bool {
	value := jsxastutils.GetPropValue(prop)
	if value == jsvalue.Undefined {
		return false
	}
	if s, ok := value.(string); ok && s == "" {
		return false
	}
	return true
}

// altHasValue reports whether an alt attribute has a value other than
// the one of an attribute without a value (<img alt />), or is "".
func altHasValue(altProp ast.Node) bool {
	altValue := jsxastutils.GetPropValue(altProp)
	attr, _ := altProp.(*ast.JSXAttribute)
	isNullValued := attr != nil && attr.Value == nil
	return (jsxastutils.Truthy(altValue) && !isNullValued) || altValue == ""
}

func hasLabel(attributes []ast.Node) bool {
	return ariaLabelHasValue(getProp(attributes, "aria-label")) || ariaLabelHasValue(getProp(attributes, "aria-labelledby"))
}

var altTextRules = map[string]func(ctx *linter.RuleContext, node *ast.JSXOpeningElement, nodeType string, elementType func(*ast.JSXOpeningElement) string){
	"img": func(ctx *linter.RuleContext, node *ast.JSXOpeningElement, nodeType string, _ func(*ast.JSXOpeningElement) string) {
		altProp := getProp(node.Attributes, "alt")
		if altProp == nil {
			if isPresentationRole(node.Attributes) {
				reportNode(ctx, node, `Prefer alt="" over a presentational role. First rule of aria is to not use aria if it can be achieved via native HTML.`)
				return
			}
			if ariaLabel := getProp(node.Attributes, "aria-label"); ariaLabel != nil {
				if !ariaLabelHasValue(ariaLabel) {
					reportNode(ctx, node, "The aria-label attribute must have a value. The alt attribute is preferred over aria-label for images.")
				}
				return
			}
			if labelledBy := getProp(node.Attributes, "aria-labelledby"); labelledBy != nil {
				if !ariaLabelHasValue(labelledBy) {
					reportNode(ctx, node, "The aria-labelledby attribute must have a value. The alt attribute is preferred over aria-labelledby for images.")
				}
				return
			}
			reportNode(ctx, node, nodeType+" elements must have an alt prop, either with meaningful text, or an empty string for decorative images.")
			return
		}
		if altHasValue(altProp) {
			return
		}
		reportNode(ctx, node, "Invalid alt value for "+nodeType+`. Use alt="" for presentational images.`)
	},
	"object": func(ctx *linter.RuleContext, node *ast.JSXOpeningElement, _ string, elementType func(*ast.JSXOpeningElement) string) {
		hasTitle := jsxastutils.Truthy(literalPropValue(node.Attributes, "title"))
		if hasLabel(node.Attributes) || hasTitle || hasAccessibleChild(node.GetParent(), elementType) {
			return
		}
		reportNode(ctx, node, "Embedded <object> elements must have alternative text by providing inner text, aria-label or aria-labelledby props.")
	},
	"area": func(ctx *linter.RuleContext, node *ast.JSXOpeningElement, _ string, _ func(*ast.JSXOpeningElement) string) {
		if hasLabel(node.Attributes) {
			return
		}
		altProp := getProp(node.Attributes, "alt")
		if altProp != nil && altHasValue(altProp) {
			return
		}
		reportNode(ctx, node, "Each area of an image map must have a text alternative through the `alt`, `aria-label`, or `aria-labelledby` prop.")
	},
	inputImage: func(ctx *linter.RuleContext, node *ast.JSXOpeningElement, nodeType string, _ func(*ast.JSXOpeningElement) string) {
		if nodeType == "input" && propValue(node.Attributes, "type") != "image" {
			return
		}
		if hasLabel(node.Attributes) {
			return
		}
		altProp := getProp(node.Attributes, "alt")
		if altProp != nil && altHasValue(altProp) {
			return
		}
		reportNode(ctx, node, `<input> elements with type="image" must have a text alternative through the `+"`alt`, `aria-label`, or `aria-labelledby` prop.")
	},
}

func altText(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	elementOptions, ok := stringListOption(options, "elements")
	if !ok {
		elementOptions = []string{"img", "object", "area", inputImage}
	}
	typesToValidate := map[string]bool{}
	for _, element := range elementOptions {
		custom, _ := stringListOption(options, element)
		for _, c := range custom {
			typesToValidate[c] = true
		}
	}
	for _, element := range elementOptions {
		if element == inputImage {
			element = "input"
		}
		typesToValidate[element] = true
	}
	for t := range typesToValidate {
		if t == inputImage {
			delete(typesToValidate, t)
			typesToValidate["input"] = true
		}
	}
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			nodeType := elementType(node)
			if !typesToValidate[nodeType] {
				return
			}
			domElement := nodeType
			if domElement == "input" {
				domElement = inputImage
			}
			if !contains(elementOptions, domElement) {
				domElement = ""
				for _, element := range elementOptions {
					custom, _ := stringListOption(options, element)
					if contains(custom, nodeType) {
						domElement = element
						break
					}
				}
			}
			// Upstream throws when the element has no check (an element
			// of the elements option that is not img, object, area or
			// input[type="image"]); this port checks nothing.
			if check, ok := altTextRules[domElement]; ok {
				check(ctx, node, nodeType, elementType)
			}
		},
	}
}
