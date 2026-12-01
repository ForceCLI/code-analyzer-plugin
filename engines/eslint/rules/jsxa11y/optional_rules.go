package jsxa11y

import (
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// The rules of this file are the ones that no configuration of the
// plugin's recommended or strict configurations turns on in code
// analyzer's base configuration: four that a user's configuration can turn
// on, and the deprecated accessible-emoji and no-onchange.
func init() {
	Rules["jsx-a11y/accessible-emoji"] = accessibleEmoji
	Rules["jsx-a11y/anchor-ambiguous-text"] = anchorAmbiguousText
	Rules["jsx-a11y/lang"] = langRule
	Rules["jsx-a11y/no-aria-hidden-on-focusable"] = noAriaHiddenOnFocusable
	Rules["jsx-a11y/no-onchange"] = noOnchange
	Rules["jsx-a11y/prefer-tag-over-role"] = preferTagOverRole
}

// roleElementsEntry is an entry of aria-query's roleElements.
type roleElementsEntry struct {
	Role      string
	Names     []string
	Formatted []string
}

var emojiRegexp = regexp.MustCompile(emojiPattern)

// accessibleEmoji ports accessible-emoji. Upstream tests the text with
// emoji-regex's global regular expression through safe-regex-test, so a
// match leaves the expression's lastIndex after the emoji and the next
// test in the file starts there; the port tests each text from its start
// (PORT_NOTES.md, Upstream Rule Bugs the Port Does Not Reproduce).
func accessibleEmoji(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			var text *string
			for _, child := range jsxChildren(node.GetParent()) {
				switch c := child.(type) {
				case *ast.JSXText:
					text = &c.Value
				case *ast.Literal:
					s := jsvalue.ToString(c.Value)
					text = &s
				}
				if text != nil {
					break
				}
			}
			if text == nil || !emojiRegexp.MatchString(*text) {
				return
			}
			typ := elementType(node)
			if isHiddenFromScreenReader(typ, node.Attributes) {
				return
			}
			role := literalPropValue(node.Attributes, "role")
			hasLabel := getProp(node.Attributes, "aria-label") != nil || getProp(node.Attributes, "aria-labelledby") != nil
			if !hasLabel || role != "img" || typ != "span" {
				reportNode(ctx, node, `Emojis should be wrapped in <span>, have role="img", and have an accessible description with aria-label or aria-labelledby.`)
			}
		},
	}
}

var defaultAmbiguousWords = []string{"click here", "here", "link", "a link", "learn more"}

// anchorAmbiguousText ports anchor-ambiguous-text.
func anchorAmbiguousText(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	words, ok := stringListOption(ctx.ObjectOption(0), "words")
	if !ok {
		words = defaultAmbiguousWords
	}
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if elementType(node) != "a" {
				return
			}
			if !contains(words, accessibleChildText(node.GetParent(), elementType)) {
				return
			}
			ctx.Report(linter.ReportDescriptor{
				Node:    node,
				Message: `Ambiguous text within anchor. Screen reader users rely on link text for context; the words "{{wordsList}}" are ambiguous and do not provide enough context.`,
				Data:    map[string]any{"wordsList": strings.Join(words, `", "`)},
			})
		},
	}
}

// accessibleChildText ports util/getAccessibleChildText. Upstream calls
// trim on a literal aria-label or alt value that is not a string, which
// throws; the port converts the value to a string.
func accessibleChildText(node ast.Node, elementType func(*ast.JSXOpeningElement) string) string {
	opening := openingElementOf(node)
	if ariaLabel := literalPropValue(opening.Attributes, "aria-label"); jsxastutils.Truthy(ariaLabel) {
		return standardizeSpaceAndCase(jsvalue.ToString(ariaLabel))
	}
	typ := elementType(opening)
	if alt := literalPropValue(opening.Attributes, "alt"); typ == "img" && jsxastutils.Truthy(alt) {
		return standardizeSpaceAndCase(jsvalue.ToString(alt))
	}
	if isHiddenFromScreenReader(typ, opening.Attributes) {
		return ""
	}
	var parts []string
	for _, child := range jsxChildren(node) {
		switch c := child.(type) {
		case *ast.JSXText:
			parts = append(parts, c.Value)
		case *ast.Literal:
			parts = append(parts, jsvalue.ToString(c.Value))
		case *ast.JSXElement:
			parts = append(parts, accessibleChildText(c, elementType))
		default:
			parts = append(parts, "")
		}
	}
	return standardizeSpaceAndCase(strings.Join(parts, " "))
}

// standardizeSpaceAndCase trims the text, removes the punctuation
// [,.?¿!‽¡;:], replaces each run of two or more white space characters
// with one space and lowercases it.
func standardizeSpaceAndCase(input string) string {
	s := strings.Map(func(r rune) rune {
		if strings.ContainsRune(",.?¿!‽¡;:", r) {
			return -1
		}
		return r
	}, jsvalue.Trim(input))
	runes := []rune(s)
	var b strings.Builder
	for i := 0; i < len(runes); i++ {
		if jsvalue.IsWhiteSpaceOrLineTerminator(runes[i]) && i+1 < len(runes) && jsvalue.IsWhiteSpaceOrLineTerminator(runes[i+1]) {
			for i+1 < len(runes) && jsvalue.IsWhiteSpaceOrLineTerminator(runes[i+1]) {
				i++
			}
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(runes[i])
	}
	return jsToLowerCase(b.String())
}

const langMessage = "lang attribute must have a valid value."

// langRule ports lang. Upstream calls trim on a literal value that is not
// a string (a number, or true for an attribute without a value), which
// throws; the port reports the value as not a valid language tag.
func langRule(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			name := jsxastutils.PropName(n)
			if name != "" && jsToUpperCase(name) != "LANG" {
				return
			}
			parent, ok := n.GetParent().(*ast.JSXOpeningElement)
			if !ok {
				return
			}
			if typ := elementType(parent); typ != "" && typ != "html" {
				return
			}
			value := jsxastutils.GetLiteralPropValue(n)
			if value == nil {
				return
			}
			if s, ok := value.(string); ok && languageTagValid(s) {
				return
			}
			reportNode(ctx, n, langMessage)
		},
	}
}

// noAriaHiddenOnFocusable ports no-aria-hidden-on-focusable.
func noAriaHiddenOnFocusable(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if propValue(node.Attributes, "aria-hidden") == true && isFocusable(elementType(node), node.Attributes) {
				reportNode(ctx, node, `aria-hidden="true" must not be set on focusable elements.`)
			}
		},
	}
}

// isFocusable ports util/isFocusable.
func isFocusable(typ string, attributes []ast.Node) bool {
	tabIndex := getTabIndex(getProp(attributes, "tabIndex"))
	if isInteractiveElement(typ, attributes) {
		return tabIndex == jsvalue.Undefined || greaterOrEqual(tabIndex, 0)
	}
	return greaterOrEqual(tabIndex, 0)
}

var onchangeElements = []string{"select", "option"}

// noOnchange ports no-onchange.
func noOnchange(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			if !contains(onchangeElements, elementType(node)) {
				return
			}
			if getProp(node.Attributes, "onChange") != nil && getProp(node.Attributes, "onBlur") == nil {
				reportNode(ctx, node, "onBlur must be used instead of onchange, unless absolutely necessary and it causes no negative consequences for keyboard only or screen reader users.")
			}
		},
	}
}

// preferTagOverRole ports prefer-tag-over-role. Upstream calls
// lastIndexOf on a truthy role value that is not a string, which throws
// for numbers, true (an attribute without a value) and objects; the port
// leaves such values unchecked, as upstream does for arrays without a
// " " item, which no role matches.
func preferTagOverRole(ctx *linter.RuleContext) linter.Listeners {
	elementType := getElementType(ctx)
	return linter.Listeners{
		"JSXOpeningElement": func(n ast.Node) {
			node := n.(*ast.JSXOpeningElement)
			role, ok := propValue(node.Attributes, "role").(string)
			if !ok || role == "" {
				return
			}
			if i := strings.LastIndexByte(role, ' '); i != -1 {
				role = role[i+1:]
			}
			var entry *roleElementsEntry
			for i := range roleElements {
				if roleElements[i].Role == role {
					entry = &roleElements[i]
					break
				}
			}
			if entry == nil || contains(entry.Names, elementType(node)) {
				return
			}
			tag := entry.Formatted[0]
			if last := len(entry.Formatted) - 1; last > 0 {
				tag = strings.Join(entry.Formatted[:last], ", ") + ", or " + entry.Formatted[last]
			}
			ctx.Report(linter.ReportDescriptor{
				Node:    node,
				Message: `Use {{tag}} instead of the "{{role}}" role to ensure accessibility across all devices.`,
				Data:    map[string]any{"tag": tag, "role": role},
			})
		},
	}
}
