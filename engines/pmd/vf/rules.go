package vf

import (
	"regexp"
	"strings"
)

// Finding is a node a Java rule reports, with the message it gives
// (RuleContext.addViolationWithMessage) or "" for the rule's message.
type Finding struct {
	Node    *Node
	Message string
}

// Elements returns the Element nodes of the tree in document order.
func Elements(root *Node) []*Node { return root.Descendants(Element) }

// VfCsrf is VfCsrfRule: an apex:page element (any case) with a controller
// attribute whose action attribute holds an EL expression with an
// identifier; the first EL expression of the last such action attribute
// is reported.
func VfCsrf(root *Node) []Finding {
	var out []Finding
	for _, n := range Elements(root) {
		if !strings.EqualFold(n.Name, "apex:page") {
			continue
		}
		controller := false
		var report *Node
		for _, attr := range n.ChildrenOf(Attribute) {
			switch javaLowerCase(attr.Name) {
			case "action":
				if value := attr.FirstDescendant(ElExpression); value != nil && value.FirstDescendant(Identifier) != nil {
					report = value
				}
			case "controller":
				controller = true
			}
		}
		if controller && report != nil {
			out = append(out, Finding{Node: report})
		}
	}
	return out
}

// urlMethodPattern is VfHtmlStyleTagXssRule.URL_METHOD_PATTERN,
// "url\s*\([^)]*$" with CASE_INSENSITIVE, which folds ASCII letters only.
var urlMethodPattern = regexp.MustCompile(`[uU][rR][lL][ \t\n\x0B\f\r]*\([^)]*$`)

// VfHtmlStyleTagXss is VfHtmlStyleTagXssRule: an EL expression in the
// content of a style element (local name "style" in any case, not in the
// apex namespace) that does not start with a safe resource and has an
// identifier that is not escaped: within url( only URLENCODE and
// JSINHTMLENCODE count, elsewhere any escaping function.
func VfHtmlStyleTagXss(root *Node) []Finding {
	var out []Finding
	for _, el := range root.Descendants(ElExpression) {
		content := el.Parent
		if content == nil || content.Kind != Content {
			continue
		}
		element := content.Parent
		if element == nil || element.Kind != Element {
			continue
		}
		if element.HasNamespacePrefix() && strings.EqualFold(element.NamespacePrefix(), "apex") {
			continue
		}
		if !strings.EqualFold(element.LocalName(), "style") || StartsWithSafeResource(el) {
			continue
		}
		previous := ""
		if i := el.index; i > 0 && content.Children[i-1].Kind == Text {
			previous = content.Children[i-1].Image
		}
		if urlMethodPattern.MatchString(previous) {
			if ContainsUnescapedIdentifiers(el, EscapeURL, EscapeJSInHTML) {
				out = append(out, Finding{Node: el, Message: "Dynamic EL content within URL in style tag should be URLENCODED or JSINHTMLENCODED as appropriate"})
			}
		} else if ContainsUnescapedIdentifiers(el, EscapeAny) {
			out = append(out, Finding{Node: el, Message: "Dynamic EL content in style tag should be appropriately encoded"})
		}
	}
	return out
}

var (
	onEventPattern     = regexp.MustCompile(`^on[0-9A-Za-z_]+$`)
	placeholderPattern = regexp.MustCompile(`^\{([0-9A-Za-z_]|,|\.|'|:|[ \t\n\x0B\f\r])*\}$`)
)

// VfUnescapeEl is VfUnescapeElRule: EL expressions in script content that
// are not escaped with JSENCODE or JSINHTMLENCODE; in the value of
// apex:outputText, apex:pageMessage, apex:pageMessages and
// apex:selectOption with escape or itemEscaped "false", EL expressions
// whose identifiers are not escaped with HTMLENCODE, and, when the value
// is a placeholder pattern, those of the apex:param elements in the
// content; in the href and src of a, iframe and apex:iframe, unescaped EL
// expressions that do not start a URL; and in on* attributes of the other
// elements, EL expressions whose identifiers are not escaped.
func VfUnescapeEl(root *Node) []Finding {
	var out []Finding
	var walk func(n *Node)
	walk = func(n *Node) {
		switch n.Kind {
		case HtmlScript:
			for _, c := range n.Children {
				if c.Kind == ElExpression {
					if e := c.FirstChild(Expression); e != nil && !ExpressionRecursivelyValid(e, EscapeJS, EscapeJSInHTML) {
						out = append(out, Finding{Node: c})
					}
				}
			}
		case Element:
			if supportsEscaping(n) {
				out = append(out, checkApexTagsThatSupportEscaping(n)...)
			} else {
				out = append(out, checkLimitedFlags(n)...)
				out = append(out, checkAllOnEventTags(n)...)
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(root)
	return out
}

func supportsEscaping(n *Node) bool {
	switch javaLowerCase(n.Name) {
	case "apex:outputtext", "apex:pagemessage", "apex:pagemessages", "apex:selectoption":
		return true
	}
	return false
}

func checkLimitedFlags(n *Node) []Finding {
	switch javaLowerCase(n.Name) {
	case "iframe", "apex:iframe", "a":
	default:
		return nil
	}
	var out []Finding
	for _, attr := range n.ChildrenOf(Attribute) {
		name := javaLowerCase(attr.Name)
		if name != "href" && name != "src" {
			continue
		}
		if text := attr.FirstDescendant(Text); text != nil && text.index == 0 {
			lower := javaLowerCase(text.Image)
			if strings.HasPrefix(lower, "/") || strings.HasPrefix(lower, "http") || strings.HasPrefix(lower, "mailto") {
				continue
			}
		}
		for _, el := range attr.Descendants(ElExpression) {
			if startsWithSlashLiteral(el) || StartsWithSafeResource(el) {
				break
			}
			if ContainsUnescapedIdentifiers(el, EscapeURL) {
				out = append(out, Finding{Node: el})
			}
		}
	}
	return out
}

func checkAllOnEventTags(n *Node) []Finding {
	var out []Finding
	for _, attr := range n.ChildrenOf(Attribute) {
		if !onEventPattern.MatchString(javaLowerCase(attr.Name)) {
			continue
		}
		for _, el := range attr.Descendants(ElExpression) {
			if StartsWithSafeResource(el) {
				continue
			}
			if ContainsUnescapedIdentifiers(el, EscapeAny) {
				out = append(out, Finding{Node: el})
			}
		}
	}
	return out
}

func startsWithSlashLiteral(el *Node) bool {
	e := el.FirstChild(Expression)
	if e == nil {
		return false
	}
	literal := e.FirstChild(Literal)
	if literal == nil || literal.index != 0 {
		return false
	}
	lower := javaLowerCase(literal.Image)
	for _, prefix := range []string{"'/", `"/`, "'http", `"http`} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

func checkApexTagsThatSupportEscaping(n *Node) []Finding {
	var report []Finding
	unescaped, hasEL, hasPlaceholders := false, false, false
	for _, attr := range n.ChildrenOf(Attribute) {
		switch javaLowerCase(attr.Name) {
		case "escape", "itemescaped":
			if text := attr.FirstDescendant(Text); text != nil && strings.EqualFold(text.Image, "false") {
				unescaped = true
			}
		case "value", "itemvalue":
			for _, el := range attr.Descendants(ElExpression) {
				if StartsWithSafeResource(el) {
					continue
				}
				if ContainsUnescapedIdentifiers(el, EscapeHTML) {
					hasEL = true
					report = append(report, Finding{Node: el})
				}
			}
			if text := attr.FirstDescendant(Text); text != nil && placeholderPattern.MatchString(text.Image) {
				hasPlaceholders = true
			}
		}
	}
	var out []Finding
	if hasPlaceholders && unescaped {
		if content := n.FirstChild(Content); content != nil {
			for _, param := range content.ChildrenOf(Element) {
				if !strings.EqualFold(param.Name, "apex:param") {
					continue
				}
				for _, attr := range param.ChildrenOf(Attribute) {
					for _, el := range attr.Descendants(ElExpression) {
						if StartsWithSafeResource(el) {
							continue
						}
						if ContainsUnescapedIdentifiers(el, EscapeHTML) {
							out = append(out, Finding{Node: el})
						}
					}
				}
			}
		}
	}
	if hasEL && unescaped {
		out = append(out, report...)
	}
	return out
}
