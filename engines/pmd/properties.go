package pmd

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/pmd/apex/rules"
)

// This file ports the property types of PMD 7.29.0 (PropertyTypeId and
// PropertyParsingUtil) and the languages of the jars Code Analyzer puts on
// the classpath, as rulesets use them.

// pmdLanguage is a language of PMD's language registry with its
// versions.
type pmdLanguage struct {
	id string
	// versions are the version names in order; aliases maps other names
	// of a version to its name.
	versions       []string
	aliases        map[string]string
	defaultVersion string
}

// pmdLanguages are the languages of the PMD 7.29.0 jars of Code Analyzer
// 5.17.0, sorted by id. Visualforce has the versions of Apex.
var pmdLanguages = []*pmdLanguage{
	{id: "apex", versions: []string{"52", "53", "54", "55", "56", "57", "58", "59", "60", "61", "62", "63", "64", "65", "66", "67"}, defaultVersion: "67"},
	{id: "ecmascript", versions: []string{"3", "5", "6", "7", "8", "9"}, aliases: map[string]string{"ES6": "6", "ES2015": "6", "ES2016": "7", "ES2017": "8", "ES2018": "9"}, defaultVersion: "9"},
	{id: "html", versions: []string{"4", "5"}, defaultVersion: "5"},
	{id: "pom", versions: []string{"4.0.0"}, defaultVersion: "4.0.0"},
	{id: "visualforce", versions: []string{"52", "53", "54", "55", "56", "57", "58", "59", "60", "61", "62", "63", "64", "65", "66", "67"}, defaultVersion: "67"},
	{id: "wsdl", versions: []string{"1.1", "2.0"}, defaultVersion: "2.0"},
	{id: "xml", versions: []string{"1.0", "1.1"}, defaultVersion: "1.1"},
	{id: "xsl", versions: []string{"1.0", "2.0", "3.0"}, defaultVersion: "3.0"},
}

func pmdLanguageByID(id string) *pmdLanguage {
	for _, l := range pmdLanguages {
		if l.id == id {
			return l
		}
	}
	return nil
}

// pmdLanguageList is LanguageRegistry.commaSeparatedList of the ids in
// single quotes.
func pmdLanguageList() string {
	quoted := make([]string, len(pmdLanguages))
	for i, l := range pmdLanguages {
		quoted[i] = "'" + l.id + "'"
	}
	return strings.Join(quoted, ", ")
}

// versionIndex returns the index of the version a name or alias gives, or
// -1.
func (l *pmdLanguage) versionIndex(name string) int {
	if alias, ok := l.aliases[name]; ok {
		name = alias
	}
	for i, v := range l.versions {
		if v == name {
			return i
		}
	}
	return -1
}

func (l *pmdLanguage) versionList() string {
	quoted := make([]string, len(l.versions))
	for i, v := range l.versions {
		quoted[i] = "'" + v + "'"
	}
	return strings.Join(quoted, ", ")
}

// appliesToDefaultVersion is RuleSet.applies(rule, languageVersion) for
// the default version of the rule's language, which code-analyzer forces
// for every file.
func appliesToDefaultVersion(r *ruleDef) bool {
	lang := pmdLanguageByID(r.Language)
	if lang == nil {
		return true
	}
	def := lang.versionIndex(lang.defaultVersion)
	if r.MinimumLanguageVersion != "" && lang.versionIndex(r.MinimumLanguageVersion) > def {
		return false
	}
	if r.MaximumLanguageVersion != "" && lang.versionIndex(r.MaximumLanguageVersion) < def {
		return false
	}
	return true
}

// propertyType is a property type of PropertyTypeId: its name in
// rulesets, how a value is parsed, and whether min and max apply.
type propertyType struct {
	name       string
	list       bool
	item       string
	comparable bool
}

var propertyTypes = []*propertyType{
	{name: "Boolean"},
	{name: "String"},
	{name: "List[String]", list: true, item: "String"},
	{name: "Character"},
	{name: "List[Character]", list: true, item: "Character"},
	{name: "Regex"},
	{name: "Integer", comparable: true},
	{name: "List[Integer]", list: true, item: "Integer"},
	{name: "Long", comparable: true},
	{name: "List[Long]", list: true, item: "Long"},
	{name: "Double", comparable: true},
	{name: "List[Double]", list: true, item: "Double"},
}

func propertyTypeByName(name string) *propertyType {
	for _, t := range propertyTypes {
		if t.name == name {
			return t
		}
	}
	return nil
}

// parse converts a value as the type's ValueSyntax does: Go values
// string, bool, int64, float64, *rules.Regex, or a []any of these for a
// list. The errors have the messages of Java's exceptions.
func (t *propertyType) parse(s string) (any, error) {
	if t.list {
		item := propertyTypeByName(t.item)
		var items []any
		var err error
		parseListWithEscapes(s, func(token string) {
			if err != nil {
				return
			}
			var v any
			v, err = item.parse(token)
			items = append(items, v)
		})
		if err != nil {
			return nil, err
		}
		return items, nil
	}
	switch t.name {
	case "Boolean":
		return parseBoolean(javaTrim(s)), nil
	case "String":
		return javaTrim(s), nil
	case "Character":
		if len(utf16.Encode([]rune(s))) != 1 {
			return nil, fmt.Errorf("'%s' should be exactly one character in length", s)
		}
		return s, nil
	case "Regex":
		re, err := rules.CompileRegex(s)
		if err != nil {
			return nil, err
		}
		return re, nil
	case "Integer", "Long":
		bits := 32
		if t.name == "Long" {
			bits = 64
		}
		v := javaTrim(s)
		n, ok := javaInteger(v, bits)
		if !ok {
			return nil, fmt.Errorf("For input string: \"%s\"", v)
		}
		return n, nil
	case "Double":
		v := javaTrim(s)
		f, ok := javaParseDouble(v)
		if !ok {
			if v == "" {
				return nil, fmt.Errorf("empty String")
			}
			return nil, fmt.Errorf("For input string: \"%s\"", v)
		}
		return f, nil
	}
	return s, nil
}

// javaParseInt is Integer.parseInt without trimming.
func javaParseInt(s string) (int64, bool) {
	return javaInteger(s, 32)
}

// javaInteger parses an integer as Integer.parseInt (bits 32) or
// Long.parseLong (bits 64) do: an optional sign and decimal digits.
func javaInteger(s string, bits int) (int64, bool) {
	digits := s
	if digits != "" && (digits[0] == '+' || digits[0] == '-') {
		digits = digits[1:]
	}
	if digits == "" || strings.Trim(digits, "0123456789") != "" {
		return 0, false
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(s, "+"), 10, bits)
	return n, err == nil
}

// javaParseDouble is Double.parseDouble for decimal values, Infinity and
// NaN, with an optional type suffix.
func javaParseDouble(s string) (float64, bool) {
	v := s
	if n := len(v); n > 1 && strings.ContainsRune("dDfF", rune(v[n-1])) {
		v = v[:n-1]
	}
	switch strings.TrimLeft(v, "+-") {
	case "Infinity":
		if strings.HasPrefix(v, "-") {
			return math.Inf(-1), true
		}
		return math.Inf(1), true
	case "NaN":
		return math.NaN(), true
	}
	if strings.ContainsAny(v, "xXpP_") || strings.EqualFold(strings.TrimLeft(v, "+-"), "inf") {
		return 0, false
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, false
	}
	return f, true
}

// parseListWithEscapes is PropertyParsingUtil.parseListWithEscapes with
// ',' as delimiter: each token is trimmed; a backslash escapes the next
// character; an empty last token is dropped.
func parseListWithEscapes(s string, add func(string)) {
	if s == "" {
		return
	}
	units := utf16.Encode([]rune(s))
	var current []uint16
	escape := false
	for i, c := range units {
		switch {
		case escape:
			escape = false
			current = append(current, c)
		case c == ',':
			add(javaTrim(string(utf16.Decode(current))))
			current = nil
		case c == '\\' && i < len(units)-1:
			escape = true
		default:
			current = append(current, c)
		}
	}
	if last := javaTrim(string(utf16.Decode(current))); last != "" {
		add(last)
	}
}

// compareNumbers compares two values of a comparable type.
func compareNumbers(a, b any) int {
	switch x := a.(type) {
	case int64:
		y := b.(int64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	case float64:
		y := b.(float64)
		switch {
		case x < y:
			return -1
		case x > y:
			return 1
		}
	}
	return 0
}

// formatNumber formats a value as its toString does.
func formatNumber(v any) string {
	switch x := v.(type) {
	case int64:
		return strconv.FormatInt(x, 10)
	case float64:
		return rules.JavaDouble(x)
	}
	return fmt.Sprint(v)
}

// checkBounds returns the message of the ConstraintViolatedException of
// a value outside the min and max of a defined property, or "".
func (t *propertyType) checkBounds(value any, minRaw, maxRaw string) string {
	if !t.comparable || (minRaw == "" && maxRaw == "") {
		return ""
	}
	var lo, hi any
	if minRaw != "" {
		lo, _ = t.parse(minRaw)
	}
	if maxRaw != "" {
		hi, _ = t.parse(maxRaw)
	}
	v := formatNumber(value)
	switch {
	case lo != nil && hi != nil:
		if compareNumbers(value, lo) < 0 || compareNumbers(value, hi) > 0 {
			return fmt.Sprintf("'%s' should be between %s and %s", v, formatNumber(lo), formatNumber(hi))
		}
	case lo != nil:
		if compareNumbers(value, lo) < 0 {
			return fmt.Sprintf("'%s' should be greater or equal to %s", v, formatNumber(lo))
		}
	case hi != nil:
		if compareNumbers(value, hi) > 0 {
			return fmt.Sprintf("'%s' should be smaller or equal to %s", v, formatNumber(hi))
		}
	}
	return ""
}

// xpathValue converts a parsed property value to the value the XPath
// evaluator binds to the property's variable, as PMD's DomainConversion
// converts it.
func xpathValue(v any) any {
	switch x := v.(type) {
	case int64:
		return x
	case []any:
		out := make([]any, len(x))
		for i, e := range x {
			out[i] = xpathValue(e)
		}
		return out
	}
	return v
}

// propertyString is String.valueOf of a parsed property value, which
// "${name}" in a message gives.
func propertyString(v any) string {
	switch x := v.(type) {
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			parts[i] = propertyString(e)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case bool:
		return strconv.FormatBool(x)
	case int64, float64:
		return formatNumber(x)
	case *rules.Regex:
		return x.String()
	}
	return fmt.Sprint(v)
}
