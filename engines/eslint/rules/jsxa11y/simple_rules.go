package jsxa11y

import (
	"math"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["jsx-a11y/anchor-has-content"] = anchorHasContent
	Rules["jsx-a11y/aria-activedescendant-has-tabindex"] = ariaActivedescendantHasTabindex
	Rules["jsx-a11y/aria-props"] = ariaProps
	Rules["jsx-a11y/aria-unsupported-elements"] = ariaUnsupportedElements
	Rules["jsx-a11y/click-events-have-key-events"] = clickEventsHaveKeyEvents
	Rules["jsx-a11y/heading-has-content"] = headingHasContent
	Rules["jsx-a11y/html-has-lang"] = htmlHasLang
	Rules["jsx-a11y/iframe-has-title"] = iframeHasTitle
	Rules["jsx-a11y/no-access-key"] = noAccessKey
	Rules["jsx-a11y/no-autofocus"] = noAutofocus
	Rules["jsx-a11y/no-distracting-elements"] = noDistractingElements
	Rules["jsx-a11y/scope"] = scopeRule
	Rules["jsx-a11y/tabindex-no-positive"] = tabindexNoPositive
}

// stringListOption returns a list option of strings; other items are
// left out.
func stringListOption(option map[string]any, key string) ([]string, bool) {
	v, ok := option[key]
	if !ok || v == nil {
		return nil, false
	}
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := []string{}
	for _, item := range list {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out, true
}

func reportNode(ctx *linter.RuleContext, node ast.Node, message string) {
	ctx.Report(linter.ReportDescriptor{Node: node, Message: message})
}

func anchorHasContent(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			components, _ := stringListOption(ctx.ObjectOption(0), "components")
			if !contains(append([]string{"a"}, components...), elementType(node)) {
				return
			}
			if hasAccessibleChild(node.GetParent(), elementType) {
				return
			}
			if hasAnyProp(node.Attributes, []string{"title", "aria-label"}) {
				return
			}
			reportNode(ctx, node, "Anchors must have content and the content must be accessible by a screen reader.")
		},
	}
}

func ariaActivedescendantHasTabindex(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if getProp(node.Attributes, "aria-activedescendant") == nil {
				return
			}
			typ := elementType(node)
			if !isDOM(typ) {
				return
			}
			tabIndex := getTabIndex(getProp(node.Attributes, "tabIndex"))
			if isInteractiveElement(typ, node.Attributes) && tabIndex == jsvalue.Undefined {
				return
			}
			if greaterOrEqual(tabIndex, -1) {
				return
			}
			reportNode(ctx, node, "An element that manages focus with `aria-activedescendant` must have a tabindex")
		},
	}
}

func ariaProps(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			name := jsxastutils.PropName(n)
			if !strings.HasPrefix(name, "aria-") || isAria(name) {
				return
			}
			message := name + ": This attribute is an invalid ARIA attribute."
			if suggestions := getSuggestion(name, ariaNames); len(suggestions) > 0 {
				message += " Did you mean to use " + strings.Join(suggestions, ",") + "?"
			}
			reportNode(ctx, n, message)
		},
	}
}

func ariaUnsupportedElements(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if !domReserved[elementType(node)] {
				return
			}
			for _, prop := range node.Attributes {
				if _, ok := prop.(*ast.JSXSpreadAttribute); ok {
					continue
				}
				name := strings.ToLower(jsxastutils.PropName(prop))
				if isAria(name) || name == "role" {
					reportNode(ctx, node, "This element does not support ARIA roles, states and properties. Try removing the prop '"+name+"'.")
				}
			}
		},
	}
}

func clickEventsHaveKeyEvents(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			props := node.Attributes
			if getProp(props, "onclick") == nil {
				return
			}
			typ := elementType(node)
			if !isDOM(typ) {
				return
			}
			if isHiddenFromScreenReader(typ, props) || isPresentationRole(props) {
				return
			}
			if isInteractiveElement(typ, props) {
				return
			}
			if hasAnyProp(props, []string{"onkeydown", "onkeyup", "onkeypress"}) {
				return
			}
			reportNode(ctx, node, "Visible, non-interactive elements with click handlers must have at least one keyboard listener.")
		},
	}
}

func headingHasContent(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			components, _ := stringListOption(ctx.ObjectOption(0), "components")
			typ := elementType(node)
			if !contains(append([]string{"h1", "h2", "h3", "h4", "h5", "h6"}, components...), typ) {
				return
			}
			if hasAccessibleChild(node.GetParent(), elementType) {
				return
			}
			if isHiddenFromScreenReader(typ, node.Attributes) {
				return
			}
			reportNode(ctx, node, "Headings must have content and the content must be accessible by a screen reader.")
		},
	}
}

func htmlHasLang(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if typ := elementType(node); typ != "" && typ != "html" {
				return
			}
			if jsxastutils.Truthy(propValue(node.Attributes, "lang")) {
				return
			}
			reportNode(ctx, node, "<html> elements must have the lang prop.")
		},
	}
}

func iframeHasTitle(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if typ := elementType(node); typ != "" && typ != "iframe" {
				return
			}
			if title, ok := propValue(node.Attributes, "title").(string); ok && title != "" {
				return
			}
			reportNode(ctx, node, "<iframe> elements must have a unique title property.")
		},
	}
}

func noAccessKey(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			accessKey := getProp(node.Attributes, "accesskey")
			if accessKey != nil && jsxastutils.Truthy(jsxastutils.GetPropValue(accessKey)) {
				reportNode(ctx, node, "No access key attribute allowed. Inconsistencies between keyboard shortcuts and keyboard commands used by screen readers and keyboard-only users create a11y complications.")
			}
		},
	}
}

func noAutofocus(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			if jsxastutils.Truthy(ctx.ObjectOption(0)["ignoreNonDOM"]) {
				if !isDOM(elementType(n.GetParent().(*ast.JSXOpeningElement))) {
					return
				}
			}
			if jsxastutils.PropName(n) == "autoFocus" {
				reportNode(ctx, n, "The autoFocus prop should not be used, as it can reduce usability and accessibility for users.")
			}
		},
	}
}

func noDistractingElements(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			elements, ok := stringListOption(ctx.ObjectOption(0), "elements")
			if !ok {
				elements = []string{"marquee", "blink"}
			}
			typ := elementType(node)
			for _, element := range elements {
				if element == typ && element != "" {
					reportNode(ctx, node, "Do not use <"+element+"> elements as they can create visual accessibility issues and are deprecated.")
					return
				}
			}
		},
	}
}

func scopeRule(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			name := jsxastutils.PropName(n)
			if name != "" && strings.ToUpper(name) != "SCOPE" {
				return
			}
			tagName := elementType(n.GetParent().(*ast.JSXOpeningElement))
			if !isDOM(tagName) {
				return
			}
			if strings.ToUpper(tagName) == "TH" {
				return
			}
			reportNode(ctx, n, "The scope prop can only be used on <th> elements.")
		},
	}
}

func tabindexNoPositive(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			if strings.ToUpper(jsxastutils.PropName(n)) != "TABINDEX" {
				return
			}
			value := jsxastutils.ToNumber(jsxastutils.GetLiteralPropValue(n))
			if math.IsNaN(value) || value <= 0 {
				return
			}
			reportNode(ctx, n, "Avoid positive integer values for tabIndex.")
		},
	}
}
