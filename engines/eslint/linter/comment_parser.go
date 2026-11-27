package linter

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// This file ports ConfigCommentParser of @eslint/plugin-kit 0.4.1, which
// parses directive comments such as /* eslint-disable */ and
// /* eslint rule: "off" */, and the part of levn 0.4.1 it uses.

// DirectiveComment is a parsed directive comment.
type DirectiveComment struct {
	Label         string
	Value         string
	Justification string
}

// Entry is a key and value of an object, kept in insertion order.
type Entry struct {
	Key   string
	Value any
}

// OrderedObject is a JavaScript object whose keys keep their insertion
// order.
type OrderedObject []Entry

// Get returns the value of key.
func (o OrderedObject) Get(key string) (any, bool) {
	for _, e := range o {
		if e.Key == key {
			return e.Value, true
		}
	}
	return nil, false
}

func (o *OrderedObject) set(key string, value any) {
	for i, e := range *o {
		if e.Key == key {
			(*o)[i].Value = value
			return
		}
	}
	*o = append(*o, Entry{Key: key, Value: value})
}

// Keys returns the keys in order.
func (o OrderedObject) Keys() []string {
	keys := make([]string, len(o))
	for i, e := range o {
		keys[i] = e.Key
	}
	return keys
}

var directiveLabelPattern = regexp.MustCompile(`^([a-z]+(?:-[a-z]+)*)`)

// justificationSeparator finds /\s-{2,}\s/u.
func justificationSeparator(value string) (int, int, bool) {
	r := []rune(value)
	for i := 0; i < len(r); i++ {
		if !isJSWhitespace(r[i]) {
			continue
		}
		j := i + 1
		for j < len(r) && r[j] == '-' {
			j++
		}
		if j-(i+1) >= 2 && j < len(r) && isJSWhitespace(r[j]) {
			return len(string(r[:i])), len(string(r[:j+1])), true
		}
	}
	return 0, 0, false
}

// ParseDirective parses a directive comment's text into its label, value
// and justification, or returns false when the text does not start with a
// label.
func ParseDirective(text string) (DirectiveComment, bool) {
	directivePart, justificationPart := jsvalue.Trim(text), ""
	if start, end, ok := justificationSeparator(text); ok {
		directivePart = jsvalue.Trim(text[:start])
		justificationPart = jsvalue.Trim(text[end:])
	}
	m := directiveLabelPattern.FindString(directivePart)
	if m == "" {
		return DirectiveComment{}, false
	}
	rest := directivePart[len(m):]
	if rest != "" {
		r := []rune(rest)
		if !isJSWhitespace(r[0]) {
			return DirectiveComment{}, false
		}
	}
	return DirectiveComment{Label: m, Value: jsvalue.Trim(rest), Justification: justificationPart}, true
}

// ParseListConfig parses a comma-separated list of names, which may be
// quoted, as in /* eslint-disable rule-a, "rule-b" */.
func ParseListConfig(s string) []string {
	var names []string
	seen := map[string]bool{}
	for _, name := range strings.Split(s, ",") {
		trimmed := jsvalue.Trim(name)
		if len(trimmed) >= 2 && (trimmed[0] == '"' || trimmed[0] == '\'') && trimmed[len(trimmed)-1] == trimmed[0] {
			trimmed = trimmed[1 : len(trimmed)-1]
		}
		if trimmed != "" && !seen[trimmed] {
			seen[trimmed] = true
			names = append(names, trimmed)
		}
	}
	return names
}

// StringConfigEntry is a name of a /* global */ comment and its value; Set
// is false when the name has no ":value".
type StringConfigEntry struct {
	Name  string
	Value string
	Set   bool
}

// ParseStringConfig parses the names of /* global */ and /* exported */
// comments, each with an optional ":value".
func ParseStringConfig(s string) []StringConfigEntry {
	r := []rune(jsvalue.Trim(s))
	// Remove the white space around ':' and ',' (the replacement
	// /(?<!\s)\s*([:,])\s*/gu → "$1").
	var compact []rune
	for i := 0; i < len(r); {
		if i == 0 || !isJSWhitespace(r[i-1]) {
			j := i
			for j < len(r) && isJSWhitespace(r[j]) {
				j++
			}
			if j < len(r) && (r[j] == ':' || r[j] == ',') {
				k := j + 1
				for k < len(r) && isJSWhitespace(r[k]) {
					k++
				}
				compact = append(compact, r[j])
				i = k
				continue
			}
		}
		compact = append(compact, r[i])
		i++
	}
	// Split at /\s|,+/u.
	var parts []string
	start := 0
	for i := 0; i < len(compact); {
		switch {
		case isJSWhitespace(compact[i]):
			parts = append(parts, string(compact[start:i]))
			i++
			start = i
		case compact[i] == ',':
			parts = append(parts, string(compact[start:i]))
			for i < len(compact) && compact[i] == ',' {
				i++
			}
			start = i
		default:
			i++
		}
	}
	parts = append(parts, string(compact[start:]))
	var items []StringConfigEntry
	for _, name := range parts {
		if name == "" {
			continue
		}
		fields := strings.Split(name, ":")
		entry := StringConfigEntry{Name: fields[0]}
		if len(fields) > 1 {
			entry.Value, entry.Set = fields[1], true
		}
		replaced := false
		for i := range items {
			if items[i].Name == entry.Name {
				items[i] = entry
				replaced = true
			}
		}
		if !replaced {
			items = append(items, entry)
		}
	}
	return items
}

// IsValidSeverity reports whether v is a rule severity: 0, 1, 2, "off",
// "warn" or "error".
func IsValidSeverity(v any) bool {
	switch x := v.(type) {
	case float64:
		return x == 0 || x == 1 || x == 2
	case int:
		return x == 0 || x == 1 || x == 2
	case string:
		return x == "off" || x == "warn" || x == "error"
	}
	return false
}

func ruleConfigSeverity(v any) any {
	if list, ok := v.([]any); ok {
		if len(list) == 0 {
			return jsvalue.Undefined
		}
		return list[0]
	}
	return v
}

var (
	jsonKeyPattern     = regexp.MustCompile(`([-a-zA-Z0-9/]+):`)
	jsonCommaPattern   = regexp.MustCompile(`([\]0-9])\s+"`)
	isJSONKeyCharacter = func(c byte) bool {
		return c == '-' || c == '/' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
	}
)

// ParseJSONLikeConfig parses the value of an /* eslint rule: value */
// comment: first as levn does for an Object, and when that fails or gives
// an invalid severity, as JSON after quoting the keys.
func ParseJSONLikeConfig(s string) (OrderedObject, error) {
	if items, err := levnParseObject(s); err == nil {
		valid := true
		for _, e := range items {
			if !IsValidSeverity(ruleConfigSeverity(e.Value)) {
				valid = false
				break
			}
		}
		if valid {
			return items, nil
		}
	}
	normalized := quoteJSONKeys(s)
	// /([\]0-9])\s+(?=")/u → "$1,", for the first match only.
	if loc := jsonCommaPattern.FindStringSubmatchIndex(normalized); loc != nil {
		normalized = normalized[:loc[0]] + normalized[loc[2]:loc[3]] + "," + normalized[loc[1]-1:]
	}
	items, err := parseOrderedJSON("{" + normalized + "}")
	if err != nil {
		return nil, fmt.Errorf("Failed to parse JSON from '%s': %s", normalized, err.Error())
	}
	return items.(OrderedObject), nil
}

// quoteJSONKeys applies /(?<![-a-zA-Z0-9/])([-a-zA-Z0-9/]+):/gu → '"$1":'.
func quoteJSONKeys(s string) string {
	// Go's leftmost match of a run of key characters followed by ':'
	// starts where the run starts, so the lookbehind always holds.
	var b strings.Builder
	last := 0
	for _, loc := range jsonKeyPattern.FindAllStringIndex(s, -1) {
		if loc[0] > 0 && isJSONKeyCharacter(s[loc[0]-1]) {
			continue
		}
		b.WriteString(s[last:loc[0]])
		b.WriteString(`"` + s[loc[0]:loc[1]-1] + `":`)
		last = loc[1]
	}
	b.WriteString(s[last:])
	return b.String()
}

// parseOrderedJSON parses JSON with objects as OrderedObject, arrays as
// []any and numbers as float64.
func parseOrderedJSON(text string) (any, error) {
	dec := json.NewDecoder(bytes.NewReader([]byte(text)))
	dec.UseNumber()
	v, err := decodeOrdered(dec)
	if err != nil {
		return nil, err
	}
	if _, err := dec.Token(); err == nil {
		return nil, fmt.Errorf("Unexpected non-whitespace character after JSON")
	}
	return v, nil
}

func decodeOrdered(dec *json.Decoder) (any, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := OrderedObject{}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, _ := keyTok.(string)
				value, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				obj.set(key, value)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return obj, nil
		case '[':
			list := []any{}
			for dec.More() {
				value, err := decodeOrdered(dec)
				if err != nil {
					return nil, err
				}
				list = append(list, value)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return list, nil
		}
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return nil, err
		}
		return f, nil
	}
	return tok, nil
}

// levn's tokenizer: quoted strings, regular expressions, #dates#, the
// special characters []{}():, and runs of other characters that may
// contain white space.
var levnTokenRegex = jsregex.MustNew(`("(?:\\"|[^"])*")|('(?:\\'|[^'])*')|(/(?:\\/|[^/])*/[a-zA-Z]*)|(#.*#)|([\[\]\(\)}{:,])|([^\s\[\]\(\)}{:,](?:\s*[^\s\[\]\(\)}{:,]+)*)`, "y")

func levnTokens(s string) []string {
	text := jsregex.TextFromString(s)
	var tokens []string
	for pos := 0; pos < text.Len(); {
		m, err := levnTokenRegex.ExecAt(text, pos)
		if err == nil && m != nil && m.End() > pos {
			tokens = append(tokens, jsregex.UnitsToString(text.Slice(m.Index(), m.End())))
			pos = m.End()
			continue
		}
		// White space between tokens.
		pos++
	}
	return tokens
}

type levnParser struct {
	tokens []string
}

func (p *levnParser) consumeOp(op string) error {
	if len(p.tokens) > 0 && p.tokens[0] == op {
		p.tokens = p.tokens[1:]
		return nil
	}
	got := "undefined"
	if len(p.tokens) > 0 {
		got = p.tokens[0]
	}
	return fmt.Errorf("Expected '%s', but got '%s' instead.", op, got)
}

func (p *levnParser) maybeConsumeOp(op string) {
	if len(p.tokens) > 0 && p.tokens[0] == op {
		p.tokens = p.tokens[1:]
	}
}

// levnArray is a parsed [] list and levnTuple a parsed () list; both are
// arrays in JavaScript.
type levnArray []any

func (p *levnParser) consumeList(open, close string) (levnArray, error) {
	if err := p.consumeOp(open); err != nil {
		return nil, err
	}
	result := levnArray{}
	untilTest := "," + close
	for len(p.tokens) > 0 && p.tokens[0] != close {
		e, err := p.consumeElement(untilTest)
		if err != nil {
			return nil, err
		}
		result = append(result, e)
		p.maybeConsumeOp(",")
	}
	if err := p.consumeOp(close); err != nil {
		return nil, err
	}
	return result, nil
}

func (p *levnParser) consumeFields(hasDelimiters bool) (OrderedObject, error) {
	if hasDelimiters {
		if err := p.consumeOp("{"); err != nil {
			return nil, err
		}
	}
	result := OrderedObject{}
	untilTest := ","
	if hasDelimiters {
		untilTest += "}"
	}
	for len(p.tokens) > 0 && (!hasDelimiters || p.tokens[0] != "}") {
		key := p.consumeValue(":")
		if err := p.consumeOp(":"); err != nil {
			return nil, err
		}
		value, err := p.consumeElement(untilTest)
		if err != nil {
			return nil, err
		}
		result.set(key, value)
		p.maybeConsumeOp(",")
	}
	if hasDelimiters {
		if err := p.consumeOp("}"); err != nil {
			return nil, err
		}
	}
	return result, nil
}

func (p *levnParser) consumeValue(untilTest string) string {
	out := ""
	for len(p.tokens) > 0 && !strings.Contains(untilTest, p.tokens[0]) {
		out += p.tokens[0]
		p.tokens = p.tokens[1:]
	}
	return out
}

func (p *levnParser) consumeElement(untilTest string) (any, error) {
	if len(p.tokens) > 0 {
		switch p.tokens[0] {
		case "[":
			return p.consumeList("[", "]")
		case "(":
			return p.consumeList("(", ")")
		case "{":
			return p.consumeFields(true)
		}
	}
	return p.consumeValue(untilTest), nil
}

// levnParseObject is levn.parse("Object", s).
func levnParseObject(s string) (OrderedObject, error) {
	tokens := levnTokens(s)
	p := &levnParser{tokens: append([]string{}, tokens...)}
	hasDelimiters := len(p.tokens) > 0 && p.tokens[0] == "{"
	result, err := p.consumeFields(hasDelimiters)
	if err != nil {
		return nil, err
	}
	if len(p.tokens) > 0 {
		// Tokens are left over: levn parses the whole text as a tuple,
		// which is not an Object.
		return nil, fmt.Errorf("Value does not type check against Object.")
	}
	if result == nil {
		return nil, fmt.Errorf("Error parsing '%s'.", s)
	}
	return castFields(result)
}

func castFields(fields OrderedObject) (OrderedObject, error) {
	result := OrderedObject{}
	for _, e := range fields {
		value, err := castAny(e.Value)
		if err != nil {
			return nil, err
		}
		result.set(castString(e.Key), value)
	}
	return result, nil
}

// castAny casts a parsed value to levn's "*" type.
func castAny(v any) (any, error) {
	switch x := v.(type) {
	case levnArray:
		list := make([]any, len(x))
		for i, e := range x {
			c, err := castAny(e)
			if err != nil {
				return nil, err
			}
			list[i] = c
		}
		return list, nil
	case OrderedObject:
		return castFields(x)
	case string:
		return castScalar(x), nil
	}
	return v, nil
}

var levnDatePattern = regexp.MustCompile(`^#([\s\S]*)#$`)
var levnRegExpPattern = regexp.MustCompile(`^/([\s\S]*)/([gimy]*)$`)

// castScalar tries levn's types Undefined, Null, NaN, Boolean, Number,
// Date, RegExp and String, in that order, with explicit casts.
func castScalar(s string) any {
	switch s {
	case "undefined":
		return jsvalue.Undefined
	case "null":
		return nil
	case "NaN":
		return math.NaN()
	case "true":
		return true
	case "false":
		return false
	}
	if n := jsvalue.StringToNumber(s); !math.IsNaN(n) {
		return n
	}
	if levnDatePattern.MatchString(s) {
		// Dates have no JSON form in rule options; keep the text.
		return s
	}
	if m := levnRegExpPattern.FindStringSubmatch(s); m != nil {
		return jsvalue.RegExp{Pattern: m[1], Flags: m[2]}
	}
	return castString(s)
}

var levnEscapePattern = regexp.MustCompile(`\\([^u]|u[0-9a-fA-F]{4})`)

// castString removes the quotes of a quoted string and its escapes.
func castString(s string) string {
	replace := func(value string, quote byte) string {
		return levnEscapePattern.ReplaceAllStringFunc(value, func(all string) string {
			escaped := all[1:]
			switch escaped[0] {
			case quote:
				return string(quote)
			case '\\':
				return "\\"
			case 'b':
				return "\b"
			case 'f':
				return "\f"
			case 'n':
				return "\n"
			case 'r':
				return "\r"
			case 't':
				return "\t"
			case 'u':
				var r string
				if err := json.Unmarshal([]byte(`"`+all+`"`), &r); err == nil {
					return r
				}
				return all
			}
			return escaped
		})
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return replace(s[1:len(s)-1], '\'')
	}
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		return replace(s[1:len(s)-1], '"')
	}
	return s
}
