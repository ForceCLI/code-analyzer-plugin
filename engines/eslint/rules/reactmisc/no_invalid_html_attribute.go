package reactmisc

import (
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/no-invalid-html-attribute"] = noInvalidHTMLAttribute
}

// relValues are the valid values of the rel attribute and the tags each
// is valid for, in upstream's order.
var relValues = []struct {
	value string
	tags  []string
}{
	{"alternate", []string{"link", "area", "a"}},
	{"apple-touch-icon", []string{"link"}},
	{"apple-touch-startup-image", []string{"link"}},
	{"author", []string{"link", "area", "a"}},
	{"bookmark", []string{"area", "a"}},
	{"canonical", []string{"link"}},
	{"dns-prefetch", []string{"link"}},
	{"external", []string{"area", "a", "form"}},
	{"help", []string{"link", "area", "a", "form"}},
	{"icon", []string{"link"}},
	{"license", []string{"link", "area", "a", "form"}},
	{"manifest", []string{"link"}},
	{"mask-icon", []string{"link"}},
	{"modulepreload", []string{"link"}},
	{"next", []string{"link", "area", "a", "form"}},
	{"nofollow", []string{"area", "a", "form"}},
	{"noopener", []string{"area", "a", "form"}},
	{"noreferrer", []string{"area", "a", "form"}},
	{"opener", []string{"area", "a", "form"}},
	{"pingback", []string{"link"}},
	{"preconnect", []string{"link"}},
	{"prefetch", []string{"link"}},
	{"preload", []string{"link"}},
	{"prerender", []string{"link"}},
	{"prev", []string{"link", "area", "a", "form"}},
	{"search", []string{"link", "area", "a", "form"}},
	{"shortcut", []string{"link"}},
	{"shortcut icon", []string{"link"}},
	{"stylesheet", []string{"link"}},
	{"tag", []string{"area", "a"}},
}

func relTags(value string) ([]string, bool) {
	for _, r := range relValues {
		if r.value == value {
			return r.tags, true
		}
	}
	return nil, false
}

// relPairs: "shortcut" must be followed by "icon".
var relPairs = []struct {
	value    string
	siblings []string
}{{"shortcut", []string{"icon"}}}

var htmlElements = map[string]bool{
	"a": true, "abbr": true, "acronym": true, "address": true, "applet": true, "area": true, "article": true,
	"aside": true, "audio": true, "b": true, "base": true, "basefont": true, "bdi": true, "bdo": true,
	"bgsound": true, "big": true, "blink": true, "blockquote": true, "body": true, "br": true, "button": true,
	"canvas": true, "caption": true, "center": true, "cite": true, "code": true, "col": true, "colgroup": true,
	"content": true, "data": true, "datalist": true, "dd": true, "del": true, "details": true, "dfn": true,
	"dialog": true, "dir": true, "div": true, "dl": true, "dt": true, "em": true, "embed": true,
	"fieldset": true, "figcaption": true, "figure": true, "font": true, "footer": true, "form": true,
	"frame": true, "frameset": true, "h1": true, "h2": true, "h3": true, "h4": true, "h5": true, "h6": true,
	"head": true, "header": true, "hgroup": true, "hr": true, "html": true, "i": true, "iframe": true,
	"image": true, "img": true, "input": true, "ins": true, "kbd": true, "keygen": true, "label": true,
	"legend": true, "li": true, "link": true, "main": true, "map": true, "mark": true, "marquee": true,
	"math": true, "menu": true, "menuitem": true, "meta": true, "meter": true, "nav": true, "nobr": true,
	"noembed": true, "noframes": true, "noscript": true, "object": true, "ol": true, "optgroup": true,
	"option": true, "output": true, "p": true, "param": true, "picture": true, "plaintext": true,
	"portal": true, "pre": true, "progress": true, "q": true, "rb": true, "rp": true, "rt": true, "rtc": true,
	"ruby": true, "s": true, "samp": true, "script": true, "section": true, "select": true, "shadow": true,
	"slot": true, "small": true, "source": true, "spacer": true, "span": true, "strike": true, "strong": true,
	"style": true, "sub": true, "summary": true, "sup": true, "svg": true, "table": true, "tbody": true,
	"td": true, "template": true, "textarea": true, "tfoot": true, "th": true, "thead": true, "time": true,
	"title": true, "tr": true, "track": true, "tt": true, "u": true, "ul": true, "var": true, "video": true,
	"wbr": true, "xmp": true,
}

// relComponents are the elements rel has meaning on.
var relComponents = []string{"link", "a", "area", "form"}

func relTagNames() string {
	parts := make([]string, len(relComponents))
	for i, t := range relComponents {
		parts[i] = "\"<" + t + ">\""
	}
	return strings.Join(parts, ", ")
}

// jsSpaceECMAScript is JavaScript's \s in regexp2's ECMAScript syntax.
const jsSpaceECMAScript = `\t\n\v\f\r \u00a0\u1680\u2000-\u200a\u2028\u2029\u202f\u205f\u3000\ufeff`

const jsNonSpace = "[^" + jsSpaceECMAScript + "]"

var (
	singlePartPattern = regexp2.MustCompile("("+jsNonSpace+"+)", regexp2.ECMAScript)
	pairPartPattern   = regexp2.MustCompile("(?=(\\b"+jsNonSpace+"+["+jsSpaceECMAScript+"]*"+jsNonSpace+"+))", regexp2.ECMAScript)
	whitespacePattern = regexp2.MustCompile("(["+jsSpaceECMAScript+"]+)", regexp2.ECMAScript)
)

type rangedPart struct {
	value string
	rng   ast.Range
}

func utf16Length(runes []rune) int {
	return len(utf16.Encode(runes))
}

// splitIntoRangedParts returns the first group of each match of pattern
// in a literal's value, with its range in the source: the literal's start
// plus one for the quote plus the match's offset in the value.
func splitIntoRangedParts(node *ast.Literal, value string, pattern *regexp2.Regexp) []rangedPart {
	start := node.Range[0] + 1
	runes := []rune(value)
	var parts []rangedPart
	m, _ := pattern.FindRunesMatch(runes)
	for m != nil {
		matchStart := start + utf16Length(runes[:m.Index])
		matchEnd := matchStart + utf16Length(runes[m.Index:m.Index+m.Length])
		parts = append(parts, rangedPart{value: m.GroupByNumber(1).String(), rng: ast.Range{matchStart, matchEnd}})
		m, _ = pattern.FindNextMatch(m)
	}
	return parts
}

// noInvalidHTMLAttribute ports no-invalid-html-attribute.
func noInvalidHTMLAttribute(ctx *linter.RuleContext) linter.Listeners {
	attributes := []string{"rel"}
	if list, ok := ctx.Option(0).([]any); ok {
		attributes = stringList(list)
	}
	checkLiteralValueNode := func(attributeName string, node *ast.Literal, parentNode ast.Node, parentNodeName string) {
		value, isString := literalValue(node).(string)
		if !isString {
			data := map[string]any{"attributeName": attributeName, "reportingValue": literalValue(node)}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "onlyStrings", Data: data, Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemoveNonString", Data: data,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix { return linter.Fixes(fixer.Remove(parentNode)) },
			}}})
			return
		}
		if jsvalue.Trim(value) == "" {
			data := map[string]any{"attributeName": attributeName, "reportingValue": value}
			ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "noEmpty", Data: data, Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemoveEmpty", Data: data,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix { return linter.Fixes(fixer.Remove(node.GetParent())) },
			}}})
			return
		}
		for _, part := range splitIntoRangedParts(node, value, singlePartPattern) {
			part := part
			tags, known := relTags(part.value)
			removePart := func(fixer *linter.RuleFixer) []linter.Fix { return linter.Fixes(fixer.RemoveRange(part.rng)) }
			if !known {
				data := map[string]any{"attributeName": attributeName, "reportingValue": part.value}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "neverValid", Data: data, Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestRemoveInvalid", Data: data, Fix: removePart,
				}}})
			} else if !contains(tags, parentNodeName) {
				data := map[string]any{"attributeName": attributeName, "reportingValue": part.value, "elementName": parentNodeName}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "notValidFor", Data: data, Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestRemoveInvalid", Data: data, Fix: removePart,
				}}})
			}
		}
		for _, part := range splitIntoRangedParts(node, value, pairPartPattern) {
			for _, pair := range relPairs {
				values := strings.Split(part.value, " ")
				if values[0] != pair.value || contains(pair.siblings, values[len(values)-1]) {
					continue
				}
				data := map[string]any{"reportingValue": values[0], "missingValue": strings.Join(pair.siblings, ", ")}
				messageID := "notAlone"
				if len(values) > 1 {
					data["secondValue"] = values[1]
					if values[1] != "" {
						messageID = "notPaired"
					}
				}
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data})
			}
		}
		for _, part := range splitIntoRangedParts(node, value, whitespacePattern) {
			part := part
			data := map[string]any{"attributeName": attributeName}
			if part.rng[0] == node.Range[0]+1 || part.rng[1] == node.Range[1]-1 {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "spaceDelimited", Data: data, Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestRemoveWhitespaces", Data: data,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix { return linter.Fixes(fixer.RemoveRange(part.rng)) },
				}}})
			} else if part.value != " " {
				ctx.Report(linter.ReportDescriptor{Node: node, MessageID: "spaceDelimited", Data: data, Suggest: []linter.SuggestionDescriptor{{
					MessageID: "suggestRemoveWhitespaces", Data: data,
					Fix: func(fixer *linter.RuleFixer) []linter.Fix { return linter.Fixes(fixer.ReplaceTextRange(part.rng, " ")) },
				}}})
			}
		}
	}
	checkAttribute := func(node *ast.JSXAttribute, attribute, parentNodeName string) {
		removeNode := func(fixer *linter.RuleFixer) []linter.Fix { return linter.Fixes(fixer.Remove(node)) }
		if attribute != "rel" || !contains(relComponents, parentNodeName) {
			data := map[string]any{"attributeName": attribute, "tagNames": relTagNames()}
			ctx.Report(linter.ReportDescriptor{Node: node.Name, MessageID: "onlyMeaningfulFor", Data: data, Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemoveDefault", Data: data, Fix: removeNode,
			}}})
			return
		}
		if node.Value == nil {
			data := map[string]any{"attributeName": attribute}
			ctx.Report(linter.ReportDescriptor{Node: node.Name, MessageID: "emptyIsMeaningless", Data: data, Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemoveEmpty", Data: data, Fix: removeNode,
			}}})
			return
		}
		if lit, ok := node.Value.(*ast.Literal); ok {
			checkLiteralValueNode(attribute, lit, node, parentNodeName)
			return
		}
		container, ok := node.Value.(*ast.JSXExpressionContainer)
		if !ok {
			// An element or fragment value without braces: upstream reads
			// the expression of the value, which is undefined, and throws.
			// The port does not report.
			return
		}
		onlyStrings := func() {
			data := map[string]any{"attributeName": attribute}
			ctx.Report(linter.ReportDescriptor{Node: node.Value, MessageID: "onlyStrings", Data: data, Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemoveDefault", Data: data, Fix: removeNode,
			}}})
		}
		switch e := container.Expression.(type) {
		case *ast.Literal:
			checkLiteralValueNode(attribute, e, node, parentNodeName)
		case *ast.ObjectExpression:
			onlyStrings()
		case *ast.Identifier:
			if e.Name == "undefined" {
				onlyStrings()
			}
		}
	}
	checkPropValidValue := func(call *ast.CallExpression, value ast.Node, attribute string) {
		lit, ok := value.(*ast.Literal)
		if !ok {
			return
		}
		v := literalValue(lit)
		s, isString := v.(string)
		var tags []string
		known := false
		if isString {
			tags, known = relTags(s)
		}
		if !known {
			data := map[string]any{"attributeName": attribute, "reportingValue": v}
			ctx.Report(linter.ReportDescriptor{Node: value, MessageID: "neverValid", Data: data, Suggest: []linter.SuggestionDescriptor{{
				MessageID: "suggestRemoveInvalid", Data: data,
				Fix: func(fixer *linter.RuleFixer) []linter.Fix {
					return linter.Fixes(fixer.ReplaceText(value, replaceFirst(lit.Raw, v)))
				},
			}}})
			return
		}
		elementName := literalValue(call.Arguments[0].(*ast.Literal))
		if name, ok := elementName.(string); !ok || !contains(tags, name) {
			ctx.Report(linter.ReportDescriptor{Node: value, MessageID: "notValidFor", Data: map[string]any{
				"attributeName": attribute, "reportingValue": lit.Raw, "elementName": elementName,
			}})
		}
	}
	checkCreateProps := func(call *ast.CallExpression, attribute string) {
		if len(call.Arguments) < 2 {
			return
		}
		props, ok := call.Arguments[1].(*ast.ObjectExpression)
		if !ok {
			return
		}
		elementName := literalValue(call.Arguments[0].(*ast.Literal))
		for _, p := range props.Properties {
			prop, ok := p.(*ast.Property)
			if !ok {
				continue
			}
			key, ok := prop.Key.(*ast.Identifier)
			if !ok || key.Name != attribute {
				continue
			}
			if name, ok := elementName.(string); attribute != "rel" || !ok || !contains(relComponents, name) {
				ctx.Report(linter.ReportDescriptor{Node: key, MessageID: "onlyMeaningfulFor", Data: map[string]any{
					"attributeName": attribute, "tagNames": relTagNames(),
				}})
				continue
			}
			if prop.Method {
				ctx.Report(linter.ReportDescriptor{Node: prop, MessageID: "noMethod", Data: map[string]any{"attributeName": attribute}})
				continue
			}
			if prop.Shorthand || prop.Computed {
				continue
			}
			if arr, ok := prop.Value.(*ast.ArrayExpression); ok {
				for _, e := range arr.Elements {
					// Upstream throws for a hole of the array; the port
					// skips it.
					if e != nil {
						checkPropValidValue(call, e, attribute)
					}
				}
				continue
			}
			checkPropValidValue(call, prop.Value, attribute)
		}
	}
	return linter.Listeners{
		"JSXAttribute": func(n ast.Node) {
			attr := n.(*ast.JSXAttribute)
			name, ok := attr.Name.(*ast.JSXIdentifier)
			if !ok || !contains(attributes, name.Name) {
				return
			}
			parent, ok := n.GetParent().(*ast.JSXOpeningElement).Name.(*ast.JSXIdentifier)
			if !ok || !htmlElements[parent.Name] {
				return
			}
			checkAttribute(attr, name.Name, parent.Name)
		},
		"CallExpression": func(n ast.Node) {
			call := n.(*ast.CallExpression)
			m, ok := call.Callee.(*ast.MemberExpression)
			if !ok || !reactutil.NameIs(m.Object, "React") || !reactutil.NameIs(m.Property, "createElement") || len(call.Arguments) == 0 {
				return
			}
			lit, ok := call.Arguments[0].(*ast.Literal)
			if !ok {
				return
			}
			if s, isString := literalValue(lit).(string); isString && !htmlElements[s] {
				return
			}
			for _, attribute := range attributes {
				checkCreateProps(call, attribute)
			}
		},
	}
}

// replaceFirst is raw.replace(value, ”): the first occurrence of the
// value's string (or the first match of a regular expression value, every
// match with the g flag) removed from the raw text.
func replaceFirst(raw string, value any) string {
	if re, ok := value.(*jsvalue.RegExp); ok {
		options := regexp2.RegexOptions(regexp2.ECMAScript)
		if strings.Contains(re.Flags, "i") {
			options |= regexp2.IgnoreCase
		}
		if strings.Contains(re.Flags, "m") {
			options |= regexp2.Multiline
		}
		compiled, err := regexp2.Compile(re.Pattern, options)
		if err != nil {
			return raw
		}
		count := 1
		if strings.Contains(re.Flags, "g") {
			count = -1
		}
		out, err := compiled.Replace(raw, "", -1, count)
		if err != nil {
			return raw
		}
		return out
	}
	return strings.Replace(raw, jsvalue.ToString(value), "", 1)
}
