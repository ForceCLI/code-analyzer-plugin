package jsxa11y

import (
	"math"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["jsx-a11y/anchor-is-valid"] = anchorIsValid
	Rules["jsx-a11y/aria-proptypes"] = ariaProptypes
	Rules["jsx-a11y/aria-role"] = ariaRole
	Rules["jsx-a11y/img-redundant-alt"] = imgRedundantAlt
	Rules["jsx-a11y/media-has-caption"] = mediaHasCaption
	Rules["jsx-a11y/mouse-events-have-key-events"] = mouseEventsHaveKeyEvents
}

const (
	preferButtonErrorMessage = "Anchor used as a button. Anchors are primarily expected to navigate. Use the button element instead. Learn more: https://github.com/jsx-eslint/eslint-plugin-jsx-a11y/blob/HEAD/docs/rules/anchor-is-valid.md"
	noHrefErrorMessage       = "The href attribute is required for an anchor to be keyboard accessible. Provide a valid, navigable address as the href value. If you cannot provide an href, but still need the element to resemble a link, use a button and change it with appropriate styles. Learn more: https://github.com/jsx-eslint/eslint-plugin-jsx-a11y/blob/HEAD/docs/rules/anchor-is-valid.md"
	invalidHrefErrorMessage  = "The href attribute requires a valid value to be accessible. Provide a valid, navigable address as the href value. If you cannot provide a valid href, but still need the element to resemble a link, use a button and change it with appropriate styles. Learn more: https://github.com/jsx-eslint/eslint-plugin-jsx-a11y/blob/HEAD/docs/rules/anchor-is-valid.md"
)

var jsHrefPattern = regexp.MustCompile(`^\W*?javascript:`)

func anchorIsValid(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			options := ctx.ObjectOption(0)
			components, _ := stringListOption(options, "components")
			if !contains(append([]string{"a"}, components...), elementType(node)) {
				return
			}
			aspects, ok := stringListOption(options, "aspects")
			if !ok {
				aspects = []string{"noHref", "invalidHref", "preferButton"}
			}
			noHref, invalidHref, preferButton := contains(aspects, "noHref"), contains(aspects, "invalidHref"), contains(aspects, "preferButton")
			specialLink, _ := stringListOption(options, "specialLink")
			var values []any
			for _, prop := range append([]string{"href"}, specialLink...) {
				values = append(values, propValue(node.Attributes, prop))
			}
			hasAnyHref := false
			for _, v := range values {
				if !isNullish(v) {
					hasAnyHref = true
				}
			}
			hasSpread := false
			for _, a := range node.Attributes {
				if _, ok := a.(*ast.JSXSpreadAttribute); ok {
					hasSpread = true
				}
			}
			onClick := getProp(node.Attributes, "onClick") != nil
			if !hasAnyHref {
				if !hasSpread && noHref && (!onClick || !preferButton) {
					reportNode(ctx, node, noHrefErrorMessage)
				}
				if !hasSpread && onClick && preferButton {
					reportNode(ctx, node, preferButtonErrorMessage)
				}
				return
			}
			invalid := false
			for _, v := range values {
				if s, ok := v.(string); ok && (s == "" || s == "#" || jsHrefPattern.MatchString(s)) {
					invalid = true
				}
			}
			if invalid {
				if onClick && preferButton {
					reportNode(ctx, node, preferButtonErrorMessage)
				} else if invalidHref {
					reportNode(ctx, node, invalidHrefErrorMessage)
				}
			}
		},
	}
}

func joinValues(values []any) string {
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = jsvalue.ToString(v)
	}
	return strings.Join(parts, ",")
}

func ariaPropTypeMessage(name, typ string, permitted []any) string {
	switch typ {
	case "tristate":
		return "The value for " + name + ` must be a boolean or the string "mixed".`
	case "token":
		return "The value for " + name + " must be a single token from the following: " + joinValues(permitted) + "."
	case "tokenlist":
		return "The value for " + name + " must be a list of one or more tokens from the following: " + joinValues(permitted) + "."
	case "idlist":
		return "The value for " + name + " must be a list of strings that represent DOM element IDs (idlist)"
	case "id":
		return "The value for " + name + " must be a string that represents a DOM element ID"
	}
	return "The value for " + name + " must be a " + typ + "."
}

func ariaValidityCheck(value any, typ string, permitted []any) bool {
	switch typ {
	case "boolean":
		_, ok := value.(bool)
		return ok
	case "string", "id":
		_, ok := value.(string)
		return ok
	case "tristate":
		_, ok := value.(bool)
		return ok || value == "mixed"
	case "integer", "number":
		_, isBool := value.(bool)
		return !isBool && !math.IsNaN(jsxastutils.ToNumber(value))
	case "token":
		if s, ok := value.(string); ok {
			value = strings.ToLower(s)
		}
		for _, p := range permitted {
			if jsxastutils.StrictEquals(p, value) {
				return true
			}
		}
		return false
	case "idlist":
		_, ok := value.(string)
		return ok
	case "tokenlist":
		s, ok := value.(string)
		if !ok {
			return false
		}
		for _, token := range strings.Split(s, " ") {
			found := false
			for _, p := range permitted {
				if p == any(strings.ToLower(token)) {
					found = true
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	return false
}

func ariaProptypes(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			name := jsxastutils.PropName(n)
			normalized := strings.ToLower(name)
			property, ok := ariaProperties[normalized]
			if !strings.HasPrefix(normalized, "aria-") || !ok {
				return
			}
			if isNullish(jsxastutils.GetPropValue(n)) {
				return
			}
			value := jsxastutils.GetLiteralPropValue(n)
			if value == nil {
				return
			}
			if ariaValidityCheck(value, property.Type, property.Values) {
				return
			}
			reportNode(ctx, n, ariaPropTypeMessage(name, property.Type, property.Values))
		},
	}
}

func ariaRole(ctx *linter.RuleContext) linter.Listeners {
	options := ctx.ObjectOption(0)
	ignoreNonDOM := jsxastutils.Truthy(options["ignoreNonDOM"])
	allowedInvalidRoles, _ := stringListOption(options, "allowedInvalidRoles")
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			if ignoreNonDOM && !isDOM(elementType(n.GetParent().(*ast.JSXOpeningElement))) {
				return
			}
			if strings.ToUpper(jsxastutils.PropName(n)) != "ROLE" {
				return
			}
			value := jsxastutils.GetLiteralPropValue(n)
			if isNullish(value) {
				return
			}
			for _, val := range strings.Split(jsxastutils.ToString(value), " ") {
				if contains(allowedInvalidRoles, val) {
					continue
				}
				if def, ok := roleDefinitions[val]; ok && !def.Abstract {
					continue
				}
				reportNode(ctx, n, "Elements with ARIA roles must use a valid, non-abstract ARIA role.")
				return
			}
		},
	}
}

var (
	asciiPattern   = regexp.MustCompile(`[\x20-\x7F]+`)
	jsSpacePattern = regexp.MustCompile(`[\t\n\v\f\r \x{a0}\x{1680}\x{2000}-\x{200a}\x{2028}\x{2029}\x{202f}\x{205f}\x{3000}\x{feff}]+`)
)

func containsRedundantWord(value string, words []string) bool {
	lower := make([]string, len(words))
	for i, w := range words {
		lower[i] = strings.ToLower(w)
	}
	if asciiPattern.MatchString(value) {
		for _, word := range jsSpacePattern.Split(value, -1) {
			if contains(lower, strings.ToLower(word)) {
				return true
			}
		}
		return false
	}
	for _, w := range lower {
		if strings.Contains(strings.ToLower(value), w) {
			return true
		}
	}
	return false
}

func imgRedundantAlt(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			options := ctx.ObjectOption(0)
			components, _ := stringListOption(options, "components")
			nodeType := elementType(node)
			if !contains(append([]string{"img"}, components...), nodeType) {
				return
			}
			altProp := getProp(node.Attributes, "alt")
			if altProp == nil {
				return
			}
			value, isString := jsxastutils.GetLiteralPropValue(altProp).(string)
			isVisible := !isHiddenFromScreenReader(nodeType, node.Attributes)
			words, _ := stringListOption(options, "words")
			if isString && isVisible && containsRedundantWord(value, append([]string{"image", "photo", "picture"}, words...)) {
				reportNode(ctx, node, "Redundant alt attribute. Screen-readers already announce `img` tags as an image. You don’t need to use the words `image`, `photo,` or `picture` (or any specified custom words) in the alt prop.")
			}
		},
	}
}

func mediaHasCaption(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	options := ctx.ObjectOption(0)
	mediaTypes := []string{"audio", "video"}
	for _, t := range []string{"audio", "video"} {
		custom, _ := stringListOption(options, t)
		mediaTypes = append(mediaTypes, custom...)
	}
	trackTypes := []string{"track"}
	if custom, ok := stringListOption(options, "track"); ok {
		trackTypes = append(trackTypes, custom...)
	}
	return linter.Listeners{
		"JSXElement": func(n ast.Node) {
			node := n.(*ast.JSXElement)
			element := openingElementOf(node)
			if !contains(mediaTypes, elementType(element)) {
				return
			}
			if literalPropValue(element.Attributes, "muted") == true {
				return
			}
			var tracks []*ast.JSXOpeningElement
			for _, child := range node.Children {
				if o := openingElementOf(child); o != nil && contains(trackTypes, elementType(o)) {
					tracks = append(tracks, o)
				}
			}
			hasCaption := false
			for _, track := range tracks {
				// Upstream calls toLowerCase on the kind value, which throws
				// for values that are not strings ("true", a number); such
				// a kind is not "captions".
				if kind, ok := literalPropValue(track.Attributes, "kind").(string); ok && strings.ToLower(kind) == "captions" {
					hasCaption = true
				}
			}
			if !hasCaption {
				reportNode(ctx, element, "Media elements such as <audio> and <video> must have a <track> for captions.")
			}
		},
	}
}

func mouseEventsHaveKeyEvents(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			id, ok := node.Name.(*ast.JSXIdentifier)
			if !ok || !isDOM(id.Name) {
				return
			}
			options := ctx.ObjectOption(0)
			hoverIn, ok := stringListOption(options, "hoverInHandlers")
			if !ok {
				hoverIn = []string{"onMouseOver"}
			}
			hoverOut, ok := stringListOption(options, "hoverOutHandlers")
			if !ok {
				hoverOut = []string{"onMouseOut"}
			}
			check := func(handlers []string, required string) {
				for _, handler := range handlers {
					if isNullish(propValue(node.Attributes, handler)) {
						continue
					}
					if isNullish(propValue(node.Attributes, required)) {
						reportNode(ctx, getProp(node.Attributes, handler), handler+" must be accompanied by "+required+" for accessibility.")
					}
					return
				}
			}
			check(hoverIn, "onFocus")
			check(hoverOut, "onBlur")
		},
	}
}
