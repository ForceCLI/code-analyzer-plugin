package reactjsx

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/jsx-curly-brace-presence"] = jsxCurlyBracePresence
}

var (
	cbpHTMLEntity        = regexp.MustCompile(`&[A-Za-z\d#]+;`)
	cbpLineTerminators   = regexp.MustCompile("[\n\r  ]")
	cbpDisallowedJSXText = regexp.MustCompile(`[{<>}]`)
	cbpQuote             = regexp.MustCompile(`['"]`)
	cbpTrailingSpace     = regexp.MustCompile(`^[` + jsWhitespace + `]|[` + jsWhitespace + `]$`)
	cbpNonSpace          = regexp.MustCompile(`[^` + jsWhitespace + `]`)
)

func cbpContainsOnlyHTMLEntities(raw string) bool {
	return jsvalue.Trim(cbpHTMLEntity.ReplaceAllString(raw, "")) == ""
}

func cbpIsLineBreak(text string) bool {
	return cbpLineTerminators.MatchString(text) && jsvalue.Trim(text) == ""
}

func cbpEscapeDoubleQuotes(s string) string {
	return strings.ReplaceAll(strings.ReplaceAll(s, `\"`, `"`), `"`, `\"`)
}

func cbpNeedToEscapeCharacterForJSX(raw string, node ast.Node) bool {
	return strings.Contains(raw, `\`) || cbpHTMLEntity.MatchString(raw) ||
		(node.GetParent().Type() != "JSXAttribute" && cbpDisallowedJSXText.MatchString(raw))
}

// literalString returns the value of a Literal or JSXText when it is a
// string.
func literalString(n ast.Node) (string, bool) {
	switch x := n.(type) {
	case *ast.Literal:
		if x.Regex != nil || x.Bigint != "" {
			return "", false
		}
		s, ok := x.Value.(string)
		return s, ok
	case *ast.JSXText:
		return x.Value, true
	}
	return "", false
}

func cbpRaw(n ast.Node) string {
	switch x := n.(type) {
	case *ast.Literal:
		return x.Raw
	case *ast.JSXText:
		return x.Raw
	}
	return ""
}

// cbpContainsWhitespaceExpression reports whether a child is an
// expression container whose expression's value is a string of white
// space.
func cbpContainsWhitespaceExpression(child ast.Node) bool {
	c, ok := child.(*ast.JSXExpressionContainer)
	if !ok {
		return false
	}
	v, _ := c.Expression.Prop("value")
	if lit, ok := c.Expression.(*ast.Literal); ok {
		v = lit.Value
	}
	return reactutilTruthy(v) && reactutil.IsWhiteSpaces(v)
}

// cbpIsWhiteSpaceLiteral is isWhiteSpaceLiteral: a Literal whose value is
// a non-empty string of white space.
func cbpIsWhiteSpaceLiteral(n ast.Node) bool {
	lit, ok := n.(*ast.Literal)
	return ok && reactutilTruthy(lit.Value) && reactutil.IsWhiteSpaces(lit.Value)
}

// jsonStringify is JSON.stringify of a string.
func jsonStringify(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch r {
		case '"':
			b.WriteString(`\"`)
		case '\\':
			b.WriteString(`\\`)
		case '\b':
			b.WriteString(`\b`)
		case '\f':
			b.WriteString(`\f`)
		case '\n':
			b.WriteString(`\n`)
		case '\r':
			b.WriteString(`\r`)
		case '\t':
			b.WriteString(`\t`)
		default:
			if r < 0x20 || (r >= 0xD800 && r <= 0xDFFF) {
				fmt.Fprintf(&b, `\u%04x`, r)
			} else {
				b.WriteRune(r)
			}
		}
	}
	b.WriteByte('"')
	return b.String()
}

func cbpWrapNonHTMLEntities(text string) string {
	const placeholder = "<HTML_ENTITY>"
	words := cbpHTMLEntity.Split(text, -1)
	for i, w := range words {
		if w != "" {
			words[i] = "{" + jsonStringify(w) + "}"
		}
	}
	out := strings.Join(words, placeholder)
	for _, entity := range cbpHTMLEntity.FindAllString(text, -1) {
		out = strings.Replace(out, placeholder, entity, 1)
	}
	return out
}

func cbpWrapWithCurlyBraces(raw string) string {
	if !cbpLineTerminators.MatchString(raw) {
		return "{" + jsonStringify(raw) + "}"
	}
	lines := strings.Split(raw, "\n")
	for i, line := range lines {
		if jsvalue.Trim(line) == "" {
			continue
		}
		first := 0
		if loc := cbpNonSpace.FindStringIndex(line); loc != nil {
			first = loc[0]
		} else {
			// search gives -1: slice(0, -1) and slice(-1).
			units := utf16.Encode([]rune(line))
			left := string(utf16.Decode(units[:len(units)-1]))
			text := string(utf16.Decode(units[len(units)-1:]))
			lines[i] = left + "{" + jsonStringify(text) + "}"
			continue
		}
		left, text := line[:first], line[first:]
		if cbpHTMLEntity.MatchString(line) {
			lines[i] = left + cbpWrapNonHTMLEntities(text)
		} else {
			lines[i] = left + "{" + jsonStringify(text) + "}"
		}
	}
	return strings.Join(lines, "\n")
}

// jsxCurlyBracePresence ports jsx-curly-brace-presence.
func jsxCurlyBracePresence(ctx *linter.RuleContext) linter.Listeners {
	config := map[string]any{"props": "never", "children": "never", "propElementValues": "ignore"}
	switch o := ctx.Option(0).(type) {
	case string:
		config = map[string]any{"props": o, "children": o, "propElementValues": "ignore"}
	case map[string]any:
		for k, v := range o {
			config[k] = v
		}
	}
	sc := ctx.SourceCode
	is := func(key, value string) bool {
		s, ok := config[key].(string)
		return ok && s == value
	}
	areRuleConditionsSatisfied := func(parent ast.Node, condition string) bool {
		return (parent.Type() == "JSXAttribute" && is("props", condition)) || (reactutil.IsJSX(parent) && is("children", condition))
	}
	reportUnnecessaryCurly := func(container ast.Node, expression ast.Node, parentType string) {
		ctx.Report(linter.ReportDescriptor{
			Node:      container,
			MessageID: "unnecessaryCurly",
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				var text string
				switch {
				case reactutil.IsJSX(expression):
					text = sc.GetText(expression)
				case parentType == "JSXAttribute":
					if tl, ok := expression.(*ast.TemplateLiteral); ok {
						text = `"` + tl.Quasis[0].(*ast.TemplateElement).Value.Raw + `"`
					} else {
						raw := cbpRaw(expression)
						inner := sliceQuotes(raw)
						if strings.Contains(inner, `"`) {
							text = raw
						} else {
							text = `"` + inner + `"`
						}
					}
				default:
					if tl, ok := expression.(*ast.TemplateLiteral); ok {
						if cooked := tl.Quasis[0].(*ast.TemplateElement).Value.Cooked; cooked != nil {
							text = *cooked
						} else {
							text = "null"
						}
					} else {
						v, _ := literalString(expression)
						text = v
					}
				}
				return linter.Fixes(fixer.ReplaceText(container, text))
			},
		})
	}
	reportMissingCurly := func(node ast.Node) {
		ctx.Report(linter.ReportDescriptor{
			Node:      node,
			MessageID: "missingCurly",
			Fix: func(fixer *linter.RuleFixer) []linter.Fix {
				if reactutil.IsJSX(node) {
					return linter.Fixes(fixer.ReplaceText(node, "{"+sc.GetText(node)+"}"))
				}
				raw := cbpRaw(node)
				inAttribute := node.GetParent().Type() == "JSXAttribute"
				if cbpContainsOnlyHTMLEntities(raw) || (inAttribute && cbpLineTerminators.MatchString(raw)) || cbpIsLineBreak(raw) {
					return nil
				}
				if inAttribute {
					inner := strings.ReplaceAll(sliceQuotes(raw), `\`, `\\`)
					return linter.Fixes(fixer.ReplaceText(node, `{"`+cbpEscapeDoubleQuotes(inner)+`"}`))
				}
				return linter.Fixes(fixer.ReplaceText(node, cbpWrapWithCurlyBraces(raw)))
			},
		})
	}
	lintUnnecessaryCurly := func(container *ast.JSXExpressionContainer) {
		if len(sc.GetCommentsInside(container)) > 0 {
			return
		}
		expression := container.Expression
		parent := container.GetParent()
		if value, ok := literalString(expression); ok {
			_, isLiteral := expression.(*ast.Literal)
			whiteSpaceLiteral := isLiteral && value != "" && reactutil.IsWhiteSpaces(value)
			trailing := isLiteral && value != "" && cbpTrailingSpace.MatchString(value)
			if ((parent.Type() == "JSXAttribute" && !whiteSpaceLiteral) || !trailing) &&
				!strings.Contains(value, "/*") && !cbpNeedToEscapeCharacterForJSX(cbpRaw(expression), container) {
				reportUnnecessaryCurly(container, expression, parent.Type())
			}
			return
		}
		if tl, ok := expression.(*ast.TemplateLiteral); ok {
			raw := tl.Quasis[0].(*ast.TemplateElement).Value.Raw
			cooked := ""
			if c := tl.Quasis[0].(*ast.TemplateElement).Value.Cooked; c != nil {
				cooked = *c
			}
			if len(tl.Expressions) == 0 && !strings.Contains(raw, "\n") && !cbpTrailingSpace.MatchString(raw) &&
				!cbpNeedToEscapeCharacterForJSX(raw, container) && !cbpQuote.MatchString(cooked) {
				reportUnnecessaryCurly(container, expression, parent.Type())
			}
			return
		}
		if reactutil.IsJSX(expression) {
			reportUnnecessaryCurly(container, expression, parent.Type())
		}
	}
	adjacentSiblings := func(node ast.Node, children []ast.Node) []ast.Node {
		for i := 1; i < len(children)-1; i++ {
			if children[i] == node {
				return []ast.Node{children[i-1], children[i+1]}
			}
		}
		if len(children) > 1 && node == children[0] {
			return []ast.Node{children[1]}
		}
		if len(children) > 1 && node == children[len(children)-1] {
			return []ast.Node{children[len(children)-2]}
		}
		return nil
	}
	hasAdjacent := func(node ast.Node, children []ast.Node, types ...string) bool {
		var filtered []ast.Node
		for _, c := range children {
			if !cbpIsWhiteSpaceLiteral(c) {
				filtered = append(filtered, c)
			}
		}
		for _, s := range adjacentSiblings(node, filtered) {
			for _, t := range types {
				if s.Type() == t {
					return true
				}
			}
		}
		return false
	}
	shouldCheckForUnnecessaryCurly := func(node *ast.JSXExpressionContainer) bool {
		parent := node.GetParent()
		if parent.Type() == "JSXAttribute" && node.Expression != nil {
			switch node.Expression.Type() {
			case "Literal", "StringLiteral", "TemplateLiteral":
			default:
				return false
			}
		}
		children := reactutil.Children(parent, "children")
		if reactutil.IsJSX(parent) && hasAdjacent(node, children, "JSXExpressionContainer") {
			return false
		}
		if cbpContainsWhitespaceExpression(node) && hasAdjacent(node, children, "JSXExpressionContainer", "JSXElement") {
			return false
		}
		if len(children) == 1 && cbpContainsWhitespaceExpression(node) {
			return false
		}
		return areRuleConditionsSatisfied(parent, "never")
	}
	shouldCheckForMissingCurly := func(node ast.Node) bool {
		if reactutil.IsJSX(node) {
			return !is("propElementValues", "ignore")
		}
		raw := cbpRaw(node)
		if cbpIsLineBreak(raw) || cbpContainsOnlyHTMLEntities(raw) {
			return false
		}
		parent := node.GetParent()
		children := reactutil.Children(parent, "children")
		if len(children) == 1 && cbpContainsWhitespaceExpression(children[0]) {
			return false
		}
		return areRuleConditionsSatisfied(parent, "always")
	}
	missingCurly := func(n ast.Node) {
		if shouldCheckForMissingCurly(n) {
			reportMissingCurly(n)
		}
	}
	return linter.Listeners{
		"JSXAttribute > JSXExpressionContainer > JSXElement": func(n ast.Node) {
			if is("propElementValues", "never") {
				reportUnnecessaryCurly(n.GetParent(), n, "JSXAttribute")
			}
		},
		"JSXAttribute > JSXElement": missingCurly,
		"JSXExpressionContainer": func(n ast.Node) {
			if shouldCheckForUnnecessaryCurly(n.(*ast.JSXExpressionContainer)) {
				lintUnnecessaryCurly(n.(*ast.JSXExpressionContainer))
			}
		},
		"Literal, JSXText": missingCurly,
	}
}

// sliceQuotes is raw.slice(1, -1) in UTF-16 code units.
func sliceQuotes(raw string) string {
	units := utf16.Encode([]rune(raw))
	if len(units) < 2 {
		return ""
	}
	return string(utf16.Decode(units[1 : len(units)-1]))
}
