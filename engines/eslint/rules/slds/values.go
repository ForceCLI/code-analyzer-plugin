package slds

// The value helpers of the plugin's build/utils: css-utils.js,
// hardcoded-shared-utils.js, value-utils.js, css-functions.js,
// color-lib-utils.js, styling-hook-utils.js, property-matcher.js,
// custom-mapping-utils.js and boxShadowValueParser.js.

import (
	"math"
	"math/big"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/csstree"
)

// UTF-16 string operations, as the rules' JavaScript strings work.

func u16(s string) []uint16 { return utf16.Encode([]rune(s)) }

func u16Len(s string) int { return jsvalue.UTF16Len(s) }

// u16Slice is s.substring(start, end) for start <= end.
func u16Slice(s string, start, end int) string {
	units := u16(s)
	start = min(max(start, 0), len(units))
	end = min(max(end, 0), len(units))
	if end < start {
		start, end = end, start
	}
	return string(utf16.Decode(units[start:end]))
}

// position is a CSSTree position relative to a parsed value text.
type position = csstree.Position

// relativeEnd returns the CSSTree position of the end of text, parsed from
// its start.
func relativeEnd(text string) position {
	pos := position{Offset: 0, Line: 1, Column: 1}
	b := []byte(text)
	for i := 0; i < len(b); i++ {
		c := b[i]
		switch {
		case c == '\r' && i+1 < len(b) && b[i+1] == '\n':
			pos.Offset += 2
			pos.Line++
			pos.Column = 1
			i++
			continue
		case c == '\n' || c == '\r' || c == '\f':
			pos.Offset++
			pos.Line++
			pos.Column = 1
			continue
		}
		if c >= 0x80 {
			if c >= 0xf0 {
				pos.Offset += 2
				pos.Column += 2
				i += 3
			} else if c >= 0xe0 {
				pos.Offset++
				pos.Column++
				i += 2
			} else if c >= 0xc0 {
				pos.Offset++
				pos.Column++
				i++
			}
			continue
		}
		pos.Offset++
		pos.Column++
	}
	return pos
}

// forEachValue parses a value text as the rules do with CSSTree's
// parse(valueText, {context: "value", positions: true}) and walks the tree:
// shouldSkip skips a node and its children, and extract gives the value of
// a node or false. A text that does not parse gives nothing.
func forEachValue[T any](valueText string, extract func(csstree.Node) (T, bool), shouldSkip func(csstree.Node) bool, callback func(T, position, position)) {
	if valueText == "" {
		return
	}
	v, err := csstree.ParseValue(valueText)
	if err != nil {
		return
	}
	csstree.Walk(v, func(n csstree.Node) bool {
		if shouldSkip(n) {
			return false
		}
		if value, ok := extract(n); ok {
			loc := n.GetLoc()
			if loc != nil {
				callback(value, loc.Start, loc.End)
			}
		}
		return true
	}, nil)
}

// css-functions.js

var cssFunctions = map[string]bool{"attr": true, "calc": true, "color-mix": true, "conic-gradient": true, "counter": true, "cubic-bezier": true,
	"linear-gradient": true, "max": true, "min": true, "radial-gradient": true, "repeating-conic-gradient": true,
	"repeating-linear-gradient": true, "repeating-radial-gradient": true, "var": true}

func isCSSFunction(name string) bool     { return cssFunctions[name] }
func isCSSMathFunction(name string) bool { return name == "calc" || name == "min" || name == "max" }
func isCSSColorFunction(name string) bool {
	return name == "rgb" || name == "rgba" || name == "hsl" || name == "hsla"
}

// css-utils.js

// cssVariable is the first Identifier of a var() function with its
// fallback: a comma in its arguments.
type cssVariable struct {
	name        string
	hasFallback bool
}

func varFunctionVariable(n csstree.Node) (string, []csstree.Node, bool) {
	fn, ok := n.(*csstree.Function)
	if !ok || fn.Name != "var" || len(fn.Children) == 0 {
		return "", nil, false
	}
	id, ok := fn.Children[0].(*csstree.Identifier)
	if !ok || id.Name == "" {
		return "", nil, false
	}
	return id.Name, fn.Children, true
}

func getVarToken(n csstree.Node) string {
	name, _, _ := varFunctionVariable(n)
	return name
}

func hasComma(children []csstree.Node) bool {
	for _, c := range children {
		if op, ok := c.(*csstree.Operator); ok && op.Value == "," {
			return true
		}
	}
	return false
}

func noSkip(csstree.Node) bool { return false }

func forEachVariable(valueText string, accept func(name string) bool, withFallback bool, callback func(cssVariable, position, position)) {
	forEachValue(valueText, func(n csstree.Node) (cssVariable, bool) {
		name, children, ok := varFunctionVariable(n)
		if !ok || !accept(name) {
			return cssVariable{}, false
		}
		return cssVariable{name: name, hasFallback: withFallback && hasComma(children)}, true
	}, noSkip, callback)
}

func forEachSldsVariable(valueText string, callback func(cssVariable, position, position)) {
	forEachVariable(valueText, func(name string) bool { return strings.HasPrefix(name, "--slds-") }, true, callback)
}

func forEachNamespacedVariable(valueText string, callback func(cssVariable, position, position)) {
	forEachVariable(valueText, func(name string) bool {
		return strings.HasPrefix(name, "--slds-") || strings.HasPrefix(name, "--sds-")
	}, false, callback)
}

func forEachLwcVariable(valueText string, callback func(cssVariable, position, position)) {
	forEachVariable(valueText, func(name string) bool { return strings.HasPrefix(name, "--lwc-") }, true, callback)
}

func formatSuggestionHooks(hooks []string) string {
	if len(hooks) == 1 {
		return hooks[0]
	}
	var b strings.Builder
	b.WriteString("\n")
	for i, hook := range hooks {
		if i > 0 {
			b.WriteString("\n")
		}
		b.WriteString(strconv.Itoa(i+1) + ". " + hook)
	}
	return b.String()
}

// value-utils.js

var allowedUnits = []string{"px", "em", "rem", "%", "ch"}

func isAllowedUnit(unit string) bool {
	for _, u := range allowedUnits {
		if u == unit {
			return true
		}
	}
	return false
}

// numericValue is a parsed value: a number with a unit ("" for none) or,
// for font weights, a keyword.
type numericValue struct {
	number  float64
	keyword string
	isWord  bool
	unit    string
}

func (v numericValue) raw() string {
	if v.isWord {
		return v.keyword
	}
	return jsvalue.NumberToString(v.number) + v.unit
}

var unitValuePattern = regexp.MustCompile(`^(-?\d*\.?\d+)(px|em|rem|%|ch)?$`)

func parseUnitValue(s string) (numericValue, bool) {
	if s == "" {
		return numericValue{}, false
	}
	m := unitValuePattern.FindStringSubmatch(s)
	if m == nil {
		return numericValue{}, false
	}
	n := jsvalue.StringToNumber(m[1])
	if math.IsNaN(n) {
		return numericValue{}, false
	}
	return numericValue{number: n, unit: m[2]}, true
}

// jsToFixed is Number.prototype.toFixed for |x| < 1e21: the decimal of
// digits fraction digits nearest to x, the larger one when two are as near.
func jsToFixed(x float64, digits int) string {
	exact := new(big.Float).SetPrec(0).SetFloat64(x)
	scale := new(big.Float).SetPrec(2000).SetFloat64(math.Pow10(digits))
	scaled := new(big.Float).SetPrec(2000).Mul(exact, scale)
	neg := scaled.Sign() < 0
	if neg {
		scaled.Neg(scaled)
	}
	half := new(big.Float).SetPrec(2000).SetFloat64(0.5)
	scaled.Add(scaled, half)
	n, _ := scaled.Int(nil)
	s := n.String()
	for len(s) <= digits {
		s = "0" + s
	}
	s = s[:len(s)-digits] + "." + s[len(s)-digits:]
	if neg && strings.Trim(s, "0.") != "" {
		s = "-" + s
	}
	return s
}

// parseIntOfNumber is parseInt(`${n}`).
func parseIntOfNumber(n float64) (float64, bool) {
	s := jsvalue.NumberToString(n)
	i := 0
	if i < len(s) && (s[i] == '-' || s[i] == '+') {
		i++
	}
	j := i
	for j < len(s) && s[j] >= '0' && s[j] <= '9' {
		j++
	}
	if j == i {
		return math.NaN(), false
	}
	v, _ := strconv.ParseFloat(s[:j], 64)
	return v, true
}

func toAlternateUnitValue(number float64, unit string) (numericValue, bool) {
	switch unit {
	case "px":
		f := number / 16
		if !math.IsNaN(f) {
			v := jsvalue.StringToNumber(jsToFixed(f, 4))
			return numericValue{number: v, unit: "rem"}, true
		}
	case "rem":
		if v, ok := parseIntOfNumber(number * 16); ok {
			return numericValue{number: v, unit: "px"}, true
		}
	}
	return numericValue{}, false
}

// styling-hook-utils.js

func isValueMatch(a numericValue, b numericValue, bOK bool) bool {
	return bOK && a.unit == b.unit && !a.isWord && a.number == b.number
}

func stylingHooksForDensityValue(v numericValue, supported []valueHooks, cssProperty string) []string {
	var matched []string
	if v.isWord {
		keyword := strings.ToLower(v.keyword)
		for _, entry := range supported {
			if strings.ToLower(entry.value) == keyword {
				for _, hook := range entry.hooks {
					if contains(hook.Properties, cssProperty) {
						matched = append(matched, hook.Name)
					}
				}
			}
		}
		return matched
	}
	alternate, alternateOK := toAlternateUnitValue(v.number, v.unit)
	for _, entry := range supported {
		parsed, ok := parseUnitValue(entry.value)
		if isValueMatch(v, parsed, ok) || alternateOK && isValueMatch(alternate, parsed, ok) {
			for _, hook := range entry.hooks {
				if contains(hook.Properties, cssProperty) {
					matched = append(matched, hook.Name)
				}
			}
		}
	}
	return matched
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

// hardcoded-shared-utils.js

var fontWeights = []string{"normal", "bold", "bolder", "lighter", "100", "200", "300", "400", "500", "600", "700", "800", "900"}

func isKnownFontWeight(v numericValue) bool {
	s := v.keyword
	if !v.isWord {
		s = jsvalue.NumberToString(v.number)
	}
	return contains(fontWeights, strings.ToLower(s))
}

func extractColorValue(n csstree.Node) (string, bool) {
	var value string
	switch x := n.(type) {
	case *csstree.Hash:
		value = "#" + x.Value
	case *csstree.Identifier:
		value = x.Name
	case *csstree.Function:
		if isCSSColorFunction(x.Name) {
			value = csstree.Generate(x)
		}
	}
	if value != "" && isValidColor(value) {
		return value, true
	}
	return "", false
}

func forEachColorValue(valueText string, callback func(string, position, position)) {
	forEachValue(valueText, extractColorValue, func(n csstree.Node) bool {
		fn, ok := n.(*csstree.Function)
		return ok && isCSSFunction(fn.Name)
	}, callback)
}

func isFunction(n csstree.Node) bool {
	_, ok := n.(*csstree.Function)
	return ok
}

func extractDimensionValue(n csstree.Node) (numericValue, bool) {
	switch x := n.(type) {
	case *csstree.Dimension:
		num := jsvalue.StringToNumber(x.Value)
		if num == 0 {
			return numericValue{}, false
		}
		unit := strings.ToLower(x.Unit)
		if !isAllowedUnit(unit) {
			return numericValue{}, false
		}
		return numericValue{number: num, unit: unit}, true
	case *csstree.Number:
		num := jsvalue.StringToNumber(x.Value)
		if num == 0 {
			return numericValue{}, false
		}
		return numericValue{number: num}, true
	case *csstree.Percentage:
		num := jsvalue.StringToNumber(x.Value)
		if num == 0 {
			return numericValue{}, false
		}
		return numericValue{number: num, unit: "%"}, true
	}
	return numericValue{}, false
}

func forEachDensityValue(valueText string, callback func(numericValue, position, position)) {
	forEachValue(valueText, extractDimensionValue, isFunction, callback)
}

func extractFontValue(n csstree.Node) (numericValue, bool) {
	switch x := n.(type) {
	case *csstree.Dimension:
		num := jsvalue.StringToNumber(x.Value)
		if !(num > 0) {
			return numericValue{}, false
		}
		unit := strings.ToLower(x.Unit)
		if !isAllowedUnit(unit) {
			return numericValue{}, false
		}
		return numericValue{number: num, unit: unit}, true
	case *csstree.Number:
		num := jsvalue.StringToNumber(x.Value)
		if !(num > 0) {
			return numericValue{}, false
		}
		v := numericValue{number: num}
		if !isKnownFontWeight(v) {
			return numericValue{}, false
		}
		return v, true
	case *csstree.Identifier:
		name := strings.ToLower(x.Name)
		if !contains(fontWeights, name) {
			return numericValue{}, false
		}
		if name == "normal" {
			return numericValue{number: 400}, true
		}
		return numericValue{keyword: name, isWord: true}, true
	case *csstree.Percentage:
		num := jsvalue.StringToNumber(x.Value)
		if num == 0 {
			return numericValue{}, false
		}
		return numericValue{number: num, unit: "%"}, true
	}
	return numericValue{}, false
}

func forEachFontValue(valueText string, callback func(numericValue, position, position)) {
	forEachValue(valueText, extractFontValue, isFunction, callback)
}

// color-lib-utils.js

const deltaEThreshold = 10

type closeHook struct {
	distance float64
	group    string
	name     string
}

func groupsForProperty(cssProperty string) []string {
	switch {
	case cssProperty == "color" || cssProperty == "fill":
		return []string{"surface", "theme", "feedback", "reference"}
	case strings.Contains(cssProperty, "background"):
		return []string{"surface", "surface-inverse", "theme", "feedback", "reference"}
	case strings.Contains(cssProperty, "border") || strings.Contains(cssProperty, "outline") || strings.Contains(cssProperty, "stroke"):
		return []string{"borders", "borders-inverse", "feedback", "theme", "reference"}
	}
	return []string{"surface", "surface-inverse", "borders", "borders-inverse", "theme", "feedback", "reference"}
}

func findClosestColorHook(hexColor string, supported []valueHooks, cssProperty string) []string {
	target, ok := parseColor(hexColor)
	if !ok {
		return nil
	}
	var close []closeHook
	for _, entry := range supported {
		if entry.value == "" {
			continue
		}
		value, ok := parseColor(entry.value)
		if !ok {
			continue
		}
		for _, hook := range entry.hooks {
			distance := 0.0
			if strings.ToLower(entry.value) != strings.ToLower(hexColor) {
				distance = deltaE(value, target)
			}
			if (contains(hook.Properties, cssProperty) || contains(hook.Properties, "*")) && distance <= deltaEThreshold {
				close = append(close, closeHook{distance: distance, group: hook.Group, name: hook.Name})
			}
		}
	}
	sort.SliceStable(close, func(i, j int) bool { return close[i].distance < close[j].distance })
	byGroup := map[string][]string{}
	for _, h := range close {
		byGroup[h.group] = append(byGroup[h.group], h.name)
	}
	var result []string
	for _, group := range groupsForProperty(cssProperty) {
		result = append(result, byGroup[group]...)
	}
	if len(result) > 5 {
		result = result[:5]
	}
	return result
}

// property-matcher.js

var colorProperties = []string{"color", "fill", "background", "background-color", "stroke", "border", "border*", "border*-color", "outline", "outline-color"}

var densificationProperties = []string{"border*", "margin*", "padding*", "width", "height", "min-width", "max-width", "min-height", "max-height",
	"inset", "top", "right", "left", "bottom", "outline", "outline-width", "line-height"}

var fontProperties = []string{"font", "font-size", "font-weight"}

func toSelector(properties []string) string {
	parts := make([]string, len(properties))
	for i, prop := range properties {
		if strings.Contains(prop, "*") {
			parts[i] = "Declaration[property=/^" + strings.ReplaceAll(prop, "*", ".*") + "$/]"
		} else {
			parts[i] = "Declaration[property='" + prop + "']"
		}
	}
	return strings.Join(parts, ", ")
}

func wildcardPattern(pattern string) *regexp.Regexp {
	return regexp.MustCompile("^" + strings.ReplaceAll(regexp.QuoteMeta(pattern), `\*`, ".*") + "$")
}

const directionValues = `(?:top|right|bottom|left|inline|block|inline-start|inline-end|start|end|block-start|block-end)`
const cornerValues = `(?:top-left|top-right|bottom-right|bottom-left|start-start|start-end|end-start|end-end)`
const insetValues = `(?:inline|block|inline-start|inline-end|block-start|block-end)`

var (
	borderColorRegex  = regexp.MustCompile(`^border(?:-` + directionValues + `)?-color$`)
	borderWidthRegex  = regexp.MustCompile(`^border(?:-` + directionValues + `)?-width$`)
	marginRegex       = regexp.MustCompile(`^margin(?:-` + directionValues + `)?$`)
	paddingRegex      = regexp.MustCompile(`^padding(?:-` + directionValues + `)?$`)
	borderRadiusRegex = regexp.MustCompile(`^border(?:-` + cornerValues + `)?-radius$`)
	insetRegex        = regexp.MustCompile(`^inset(?:-` + insetValues + `)?$`)
)

func isBorderColorProperty(p string) bool { return p == "border" || borderColorRegex.MatchString(p) }
func isBorderWidthProperty(p string) bool { return p == "border" || borderWidthRegex.MatchString(p) }
func isDimensionProperty(p string) bool {
	switch p {
	case "width", "height", "min-width", "max-width", "min-height", "max-height":
		return true
	}
	return false
}

func resolveDensityPropertyToMatch(cssProperty string) string {
	p := strings.ToLower(cssProperty)
	switch {
	case p == "outline" || p == "outline-width" || isBorderWidthProperty(p):
		return "border-width"
	case marginRegex.MatchString(p):
		return "margin"
	case paddingRegex.MatchString(p):
		return "padding"
	case borderRadiusRegex.MatchString(p):
		return "border-radius"
	case isDimensionProperty(p):
		return "width"
	case insetRegex.MatchString(p):
		return "top"
	}
	return p
}

func resolveColorPropertyToMatch(cssProperty string) string {
	p := strings.ToLower(cssProperty)
	switch {
	case p == "outline" || p == "outline-color":
		return "border-color"
	case p == "background" || p == "background-color":
		return "background-color"
	case isBorderColorProperty(p):
		return "border-color"
	}
	return p
}

// custom-mapping-utils.js

type customMappingEntry struct {
	hook       string
	properties []string
	values     []string
}

func matchesPropertyPattern(cssProperty, pattern string) bool {
	p, pat := strings.ToLower(cssProperty), strings.ToLower(pattern)
	if p == pat {
		return true
	}
	if strings.HasSuffix(pat, "*") {
		return strings.HasPrefix(p, pat[:len(pat)-1])
	}
	return false
}

func getCustomMapping(cssProperty, value string, mapping []customMappingEntry) (string, bool) {
	normalized := jsvalue.Trim(strings.ToLower(value))
	for _, entry := range mapping {
		propertyMatches := false
		for _, pattern := range entry.properties {
			if matchesPropertyPattern(cssProperty, pattern) {
				propertyMatches = true
				break
			}
		}
		if !propertyMatches {
			continue
		}
		for _, v := range entry.values {
			if jsvalue.Trim(strings.ToLower(v)) == normalized {
				return entry.hook, true
			}
		}
	}
	return "", false
}

// boxShadowValueParser.js

type boxShadow struct {
	offsetX, offsetY, blurRadius, spreadRadius *string
	color                                      *string
	inset                                      bool
	empty                                      bool
}

func isBoxShadowColorValue(n csstree.Node) bool {
	switch x := n.(type) {
	case *csstree.Hash:
		return true
	case *csstree.Identifier:
		return isValidColor(x.Name)
	case *csstree.Function:
		if isCSSColorFunction(strings.ToLower(x.Name)) {
			return true
		}
		return strings.HasPrefix(getVarToken(x), "--slds-g-color")
	}
	return false
}

var sldsSpacingOrSizing = regexp.MustCompile(`^--slds-g-(spacing|sizing)`)

func isBoxShadowLengthValue(n csstree.Node) bool {
	switch x := n.(type) {
	case *csstree.Dimension:
		_, ok := parseUnitValue(x.Value + x.Unit)
		return ok
	case *csstree.Number:
		return jsvalue.StringToNumber(x.Value) == 0
	case *csstree.Function:
		if isCSSMathFunction(strings.ToLower(x.Name)) {
			return true
		}
		return sldsSpacingOrSizing.MatchString(getVarToken(x))
	}
	return false
}

func parseBoxShadowValue(value string) []boxShadow {
	v, err := csstree.ParseValue(value)
	if err != nil {
		return nil
	}
	type parts struct {
		lengths []string
		colors  []string
		inset   bool
	}
	var shadows []parts
	var current *parts
	finalize := func() {
		if current != nil && (len(current.lengths) > 0 || len(current.colors) > 0 || current.inset) {
			shadows = append(shadows, *current)
		}
		current = nil
	}
	csstree.Walk(v, func(n csstree.Node) bool {
		if op, ok := n.(*csstree.Operator); ok && op.Value == "," {
			finalize()
			return true
		}
		if _, ok := n.(*csstree.WhiteSpace); ok {
			return true
		}
		if current == nil {
			current = &parts{}
		}
		if fn, ok := n.(*csstree.Function); ok {
			if isBoxShadowColorValue(fn) {
				current.colors = append(current.colors, csstree.Generate(fn))
			} else if isBoxShadowLengthValue(fn) {
				current.lengths = append(current.lengths, csstree.Generate(fn))
			}
			return false
		}
		if id, ok := n.(*csstree.Identifier); ok && strings.ToLower(id.Name) == "inset" {
			current.inset = true
			return true
		}
		if isBoxShadowLengthValue(n) {
			current.lengths = append(current.lengths, csstree.Generate(n))
			return true
		}
		if isBoxShadowColorValue(n) {
			current.colors = append(current.colors, csstree.Generate(n))
		}
		return true
	}, nil)
	finalize()
	result := make([]boxShadow, len(shadows))
	for i, s := range shadows {
		var b boxShadow
		fields := []**string{&b.offsetX, &b.offsetY, &b.blurRadius, &b.spreadRadius}
		for j, f := range fields {
			if len(s.lengths) > j {
				l := s.lengths[j]
				*f = &l
			}
		}
		if len(s.colors) > 0 {
			c := s.colors[0]
			b.color = &c
		}
		b.inset = s.inset
		b.empty = b.offsetX == nil && b.color == nil && !b.inset
		result[i] = b
	}
	return result
}

func toBoxShadowValue(value string) []boxShadow {
	var result []boxShadow
	for _, s := range parseBoxShadowValue(value) {
		if !s.empty {
			result = append(result, s)
		}
	}
	return result
}

func normalizeLength(v *string) string {
	if v == nil || *v == "" || *v == "0" {
		return "0px"
	}
	return *v
}

func isBoxShadowMatch(css, hook []boxShadow) bool {
	if len(css) != len(hook) {
		return false
	}
	for i := range css {
		a, b := css[i], hook[i]
		if (a.color == nil) != (b.color == nil) || a.color != nil && *a.color != *b.color || a.inset != b.inset {
			return false
		}
		for _, pair := range [][2]*string{{a.offsetX, b.offsetX}, {a.offsetY, b.offsetY}, {a.blurRadius, b.blurRadius}, {a.spreadRadius, b.spreadRadius}} {
			if normalizeLength(pair[0]) != normalizeLength(pair[1]) {
				return false
			}
		}
	}
	return true
}
