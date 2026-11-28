package slds

// The HTML visitors: enforce-bem-usage.js, no-deprecated-classes-slds2.js
// and modal-close-button-issue.js, with utils/node.js.

import (
	"strings"
	"unicode"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/octoberswimmer/skyfire/eshtml"
)

// findAttr is findAttr of utils/node.js: the first attribute whose key is
// the name, ignoring case.
func findAttr(tag *eshtml.Tag, name string) *eshtml.Attribute {
	for _, a := range tag.Attributes {
		if a.Key != nil && strings.ToLower(a.Key.Value) == name {
			return a
		}
	}
	return nil
}

// classToken is a class name of an attribute value with its offset in
// UTF-16 code units from the start of the value.
type classToken struct {
	name   string
	offset int
}

// isJSWhiteSpace is the \s of JavaScript regular expressions.
func isJSWhiteSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xa0, 0x1680, 0x2028, 0x2029, 0x202f, 0x205f, 0x3000, 0xfeff:
		return true
	}
	return r >= 0x2000 && r <= 0x200a || unicode.Is(unicode.Zs, r)
}

// classTokens splits a class attribute value at white space, as
// value.split(/\s+/) does, keeping where each name is.
func classTokens(value string) []classToken {
	var tokens []classToken
	offset, start := 0, -1
	var current strings.Builder
	for _, r := range value {
		width := 1
		if r >= 0x10000 {
			width = 2
		}
		if isJSWhiteSpace(r) {
			if start >= 0 {
				tokens = append(tokens, classToken{current.String(), start})
				current.Reset()
				start = -1
			}
		} else {
			if start < 0 {
				start = offset
			}
			current.WriteRune(r)
		}
		offset += width
	}
	if start >= 0 {
		tokens = append(tokens, classToken{current.String(), start})
	}
	return tokens
}

func classNames(value string) []string {
	var names []string
	for _, t := range classTokens(value) {
		names = append(names, t.name)
	}
	return names
}

// reportClass reports a class name of a class attribute at its location:
// the offset of the name in the attribute value. Upstream computes the
// column as the column of the attribute plus the index of the first
// occurrence of the name in the value plus 7, the length of `class="`, on
// the line where the attribute starts.
func reportClass(ctx *linter.RuleContext, attr *eshtml.Attribute, token classToken, messageID string, data map[string]any, fix func() []linter.Fix) {
	start := attr.Value.GetRange()[0] + token.offset
	end := start + u16Len(token.name)
	endPos := ctx.SourceCode.GetLocFromIndex(end)
	d := linter.ReportDescriptor{
		Loc:       &linter.ReportLoc{Start: ctx.SourceCode.GetLocFromIndex(start), End: &endPos},
		MessageID: messageID,
		Data:      data,
	}
	if fix != nil {
		d.Fix = func(*linter.RuleFixer) []linter.Fix { return fix() }
	}
	ctx.Report(d)
}

func classAttribute(n eshtml.Node) (*eshtml.Attribute, bool) {
	tag, ok := n.(*eshtml.Tag)
	if !ok || len(tag.Attributes) == 0 {
		return nil, false
	}
	attr := findAttr(tag, "class")
	if attr == nil || attr.Value == nil {
		return nil, false
	}
	return attr, true
}

// enforce-bem-usage

func enforceBemUsage(ctx *linter.RuleContext) linter.Listeners {
	if isCSSFile(ctx) {
		// The CSS visitor of build/rules/v9/enforce-bem-usage.js, which code
		// analyzer does not configure for CSS files.
		return linter.Listeners{}
	}
	m := loadMetadata()
	isDeprecated := func(className string) bool {
		return m.deprecatedClassSet[className] || m.deprecatedClassSet[m.bemNaming[className]]
	}
	return linter.Listeners{
		"Tag": func(n eshtml.Node) {
			attr, ok := classAttribute(n)
			if !ok {
				return
			}
			value := attr.Value.Value
			for _, token := range classTokens(value) {
				newValue, ok := m.bemNaming[token.name]
				if !ok || isDeprecated(token.name) {
					continue
				}
				token := token
				reportClass(ctx, attr, token, "bemDoubleDash", map[string]any{"actual": token.name, "newValue": newValue}, func() []linter.Fix {
					fixed := u16Slice(value, 0, token.offset) + newValue + u16Slice(value, token.offset+u16Len(token.name), u16Len(value))
					return replace(linter.HTMLRange(attr.Value), fixed)
				})
			}
		},
	}
}

// no-deprecated-classes-slds2

func noDeprecatedClassesSlds2(ctx *linter.RuleContext) linter.Listeners {
	if isCSSFile(ctx) {
		return deprecatedClassesCSSVisitor(ctx)
	}
	deprecated := loadMetadata().deprecatedClassSet
	return linter.Listeners{
		"Tag": func(n eshtml.Node) {
			attr, ok := classAttribute(n)
			if !ok {
				return
			}
			for _, token := range classTokens(attr.Value.Value) {
				if deprecated[token.name] {
					reportClass(ctx, attr, token, "deprecatedClass", map[string]any{"className": token.name}, nil)
				}
			}
		},
	}
}

// modal-close-button-issue

const (
	iconInverse       = "slds-button_icon-inverse"
	iconInverseLegacy = "slds-button--icon-inverse"
)

func reportAt(ctx *linter.RuleContext, loc eshtml.SourceLocation, messageID string, fix []linter.Fix) {
	d := linter.ReportDescriptor{Loc: linter.HTMLReportLoc(loc), MessageID: messageID}
	if fix != nil {
		d.Fix = func(*linter.RuleFixer) []linter.Fix { return fix }
	}
	ctx.Report(d)
}

func without(list []string, remove ...string) []string {
	var result []string
	for _, s := range list {
		if !contains(remove, s) {
			result = append(result, s)
		}
	}
	return result
}

func hasClass(attr *eshtml.Attribute, name string) bool {
	return attr != nil && attr.Value != nil && contains(classNames(attr.Value.Value), name)
}

func modalCloseButtonIssue(ctx *linter.RuleContext) linter.Listeners {
	return linter.Listeners{
		"Tag": func(n eshtml.Node) {
			tag, ok := n.(*eshtml.Tag)
			if !ok || len(tag.Attributes) == 0 {
				return
			}
			switch tag.Name {
			case "button":
				classAttr := findAttr(tag, "class")
				if classAttr == nil || classAttr.Value == nil {
					break
				}
				list := classNames(classAttr.Value.Value)
				if !contains(list, "slds-modal__close") {
					return
				}
				if contains(list, iconInverse) || contains(list, iconInverseLegacy) {
					text := `class="` + strings.Join(without(list, iconInverse, iconInverseLegacy), " ") + `"`
					reportAt(ctx, classAttr.Loc, "removeClass", replace(linter.HTMLRange(classAttr), text))
				}
			case "lightning-button-icon", "lightning:buttonicon":
				// es-html-parser lowercases tag names, so upstream's
				// comparison with "lightning:buttonIcon" never matches.
				variantAttr := findAttr(tag, "variant")
				classAttr := findAttr(tag, "class")
				if !hasClass(classAttr, "slds-modal__close") {
					break
				}
				reportedVariant := false
				validate := func(attr *eshtml.Attribute, attrName string) {
					if attr == nil || attr.Value == nil {
						return
					}
					list := classNames(attr.Value.Value)
					if contains(list, iconInverse) || contains(list, iconInverseLegacy) {
						text := attrName + `="` + strings.Join(without(list, iconInverse, iconInverseLegacy), " ") + `"`
						reportAt(ctx, attr.Loc, "removeClass", replace(linter.HTMLRange(attr), text))
					}
					if !contains(list, "slds-button") || !contains(list, "slds-button_icon") {
						var newList []string
						if attrName == "icon-class" {
							newList = without(list, iconInverse)
						} else {
							newList = append([]string{"slds-button", "slds-button_icon"}, without(list, iconInverse)...)
						}
						reportAt(ctx, attr.Value.Loc, "ensureButtonClasses", replace(linter.HTMLRange(attr.Value), strings.Join(newList, " ")))
					}
					if !reportedVariant && variantAttr != nil && variantAttr.Value != nil && variantAttr.Value.Value == "bare-inverse" {
						reportedVariant = true
						reportAt(ctx, variantAttr.Value.Loc, "changeVariant", replace(linter.HTMLRange(variantAttr.Value), "bare"))
					}
				}
				validate(classAttr, "class")
				validate(findAttr(tag, "icon-class"), "icon-class")
			}
			if tag.Name == "lightning-icon" || tag.Name == "lightning:icon" {
				parent, ok := tag.GetParent().(*eshtml.Tag)
				if !ok || parent.Name != "button" {
					return
				}
				parentClass := findAttr(parent, "class")
				if parentClass == nil || parentClass.Value == nil || !contains(classNames(parentClass.Value.Value), "slds-modal__close") {
					return
				}
				variantAttr := findAttr(tag, "variant")
				if variantAttr != nil && variantAttr.Value != nil && variantAttr.Value.Value == "bare-inverse" {
					reportAt(ctx, variantAttr.Value.Loc, "changeVariant", replace(linter.HTMLRange(variantAttr.Value), "bare"))
				}
			}
		},
	}
}
