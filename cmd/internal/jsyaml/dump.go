// Package jsyaml is a Go port of the dump() function of js-yaml 4.1 called
// with default options: the DEFAULT_SCHEMA, indent 2, lineWidth 80, no flow
// level, no key sorting and the compatibility quoting of YAML 1.1 booleans
// and base 60 numbers.
//
// js-yaml writes an anchor (&ref_N) and alias (*ref_N) when the same
// JavaScript object or array appears more than once in the input.  Go values
// passed to Dump are trees without shared identity, so this port writes no
// anchors or aliases.
//
// JavaScript strings are sequences of UTF-16 code units, and js-yaml measures
// line widths and key lengths in code units.  This port converts each string
// to UTF-16 before choosing its style so that the measurements match.
package jsyaml

import (
	"fmt"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
)

type undefinedType struct{}

// Undefined stands for the JavaScript value undefined.  Dump skips a mapping
// entry whose value is Undefined, writes null for an Undefined sequence item,
// and returns "" for Undefined itself.
var Undefined = undefinedType{}

const (
	indentPerLevel = 2
	maxLineWidth   = 80
)

// Dump returns the YAML text that js-yaml's dump(value) returns for the
// JavaScript equivalent of value, including the final newline.
//
// value and the values nested in it may be nil (null), Undefined, bool, any Go
// integer or floating point type (a JavaScript number), string, []any,
// []string, *engineapi.ConfigObject or map[string]any.  The keys of a
// map[string]any are written in the order a JavaScript object would keep them
// if they were added in sorted order: array index keys ("0", "1", ...) first
// in numeric order, then the other keys sorted.  A nil *engineapi.ConfigObject
// is written as null.  Dump panics on any other type, as js-yaml throws on a
// value it cannot represent.
func Dump(value any) string {
	out, ok := writeNode(0, value, true, true, false)
	if !ok {
		return ""
	}
	return out + "\n"
}

// writeNode corresponds to js-yaml's writeNode with block always true, since
// with the default flowLevel of -1 only empty mappings and sequences use flow
// style.  It returns false for Undefined.
func writeNode(level int, value any, block, compact, isKey bool) (string, bool) {
	switch v := value.(type) {
	case nil:
		return "null", true
	case undefinedType:
		return "", false
	case bool:
		if v {
			return "true", true
		}
		return "false", true
	case string:
		return writeScalar(v, level, isKey, block), true
	case []any:
		return writeBlockSequence(level, v, compact), true
	case []string:
		items := make([]any, len(v))
		for i, s := range v {
			items[i] = s
		}
		return writeBlockSequence(level, items, compact), true
	case *engineapi.ConfigObject:
		if v == nil {
			return "null", true
		}
		return writeBlockMapping(level, v, compact), true
	case map[string]any:
		return writeBlockMapping(level, objectFromMap(v), compact), true
	}
	if f, ok := toFloat(value); ok {
		return representNumber(f), true
	}
	panic(fmt.Sprintf("jsyaml: unacceptable kind of an object to dump %T", value))
}

func toFloat(value any) (float64, bool) {
	rv := reflect.ValueOf(value)
	switch rv.Kind() {
	case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
		return float64(rv.Int()), true
	case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
		return float64(rv.Uint()), true
	case reflect.Float32, reflect.Float64:
		return rv.Float(), true
	}
	return 0, false
}

// objectFromMap builds a ConfigObject whose key order is the order a
// JavaScript object gets when the keys are added in sorted order.
func objectFromMap(m map[string]any) *engineapi.ConfigObject {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	o := engineapi.NewConfigObject()
	for _, k := range keys {
		o.Set(k, m[k])
	}
	return o
}

// representNumber combines the represent functions of js-yaml's int type
// (integers other than negative zero) and float type (everything else).
func representNumber(f float64) string {
	switch {
	case math.IsNaN(f):
		return ".nan"
	case math.IsInf(f, 1):
		return ".inf"
	case math.IsInf(f, -1):
		return "-.inf"
	case f == 0 && math.Signbit(f):
		return "-0.0"
	}
	s := engineapi.JSONNumber(f)
	if f == math.Trunc(f) {
		return s
	}
	// JavaScript writes exponents without a dot (5e-100), which YAML would
	// read as a string, so js-yaml inserts one (5.e-100).
	if scientificWithoutDot.MatchString(s) {
		s = strings.Replace(s, "e", ".e", 1)
	}
	return s
}

var scientificWithoutDot = regexp.MustCompile(`^[-+]?[0-9]+e`)

func generateNextLine(level int) string {
	return "\n" + strings.Repeat(" ", indentPerLevel*level)
}

func writeBlockSequence(level int, items []any, compact bool) string {
	var b strings.Builder
	for _, item := range items {
		out, ok := writeNode(level+1, item, true, true, false)
		if !ok {
			out = "null"
		}
		if !compact || b.Len() > 0 {
			b.WriteString(generateNextLine(level))
		}
		if strings.HasPrefix(out, "\n") {
			b.WriteString("-")
		} else {
			b.WriteString("- ")
		}
		b.WriteString(out)
	}
	if b.Len() == 0 {
		return "[]"
	}
	return b.String()
}

func writeBlockMapping(level int, object *engineapi.ConfigObject, compact bool) string {
	var b strings.Builder
	for _, key := range object.Keys() {
		value, _ := object.Get(key)
		var pair strings.Builder
		if !compact || b.Len() > 0 {
			pair.WriteString(generateNextLine(level))
		}
		keyOut := writeScalar(key, level+1, true, true)
		explicitPair := utf16Len(keyOut) > 1024
		if explicitPair {
			pair.WriteString("? ")
		}
		pair.WriteString(keyOut)
		if explicitPair {
			pair.WriteString(generateNextLine(level))
		}
		valueOut, ok := writeNode(level+1, value, true, explicitPair, false)
		if !ok {
			continue
		}
		if strings.HasPrefix(valueOut, "\n") {
			pair.WriteString(":")
		} else {
			pair.WriteString(": ")
		}
		pair.WriteString(valueOut)
		b.WriteString(pair.String())
	}
	if b.Len() == 0 {
		return "{}"
	}
	return b.String()
}

func utf16Len(s string) int {
	n := 0
	for _, r := range s {
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
	}
	return n
}

const (
	charTab                = 0x09
	charLineFeed           = 0x0A
	charCarriageReturn     = 0x0D
	charSpace              = 0x20
	charExclamation        = 0x21
	charDoubleQuote        = 0x22
	charSharp              = 0x23
	charPercent            = 0x25
	charAmpersand          = 0x26
	charSingleQuote        = 0x27
	charAsterisk           = 0x2A
	charComma              = 0x2C
	charMinus              = 0x2D
	charColon              = 0x3A
	charEquals             = 0x3D
	charGreaterThan        = 0x3E
	charQuestion           = 0x3F
	charCommercialAt       = 0x40
	charLeftSquareBracket  = 0x5B
	charRightSquareBracket = 0x5D
	charGraveAccent        = 0x60
	charLeftCurlyBracket   = 0x7B
	charVerticalLine       = 0x7C
	charRightCurlyBracket  = 0x7D
	charBOM                = 0xFEFF
)

var escapeSequences = map[int]string{
	0x00:   `\0`,
	0x07:   `\a`,
	0x08:   `\b`,
	0x09:   `\t`,
	0x0A:   `\n`,
	0x0B:   `\v`,
	0x0C:   `\f`,
	0x0D:   `\r`,
	0x1B:   `\e`,
	0x22:   `\"`,
	0x5C:   `\\`,
	0x85:   `\N`,
	0xA0:   `\_`,
	0x2028: `\L`,
	0x2029: `\P`,
}

var deprecatedBooleansSyntax = map[string]bool{
	"y": true, "Y": true, "yes": true, "Yes": true, "YES": true, "on": true, "On": true, "ON": true,
	"n": true, "N": true, "no": true, "No": true, "NO": true, "off": true, "Off": true, "OFF": true,
}

var deprecatedBase60Syntax = regexp.MustCompile(`^[-+]?[0-9_]+(?::[0-9_]+)+(?:\.[0-9_]*)?$`)

const (
	stylePlain = iota + 1
	styleSingle
	styleLiteral
	styleFolded
	styleDouble
)

// writeScalar writes a string node.  Block scalars drop their last newline
// because the caller (or Dump) adds one.
func writeScalar(s string, level int, isKey, inBlock bool) string {
	if s == "" {
		return "''"
	}
	if deprecatedBooleansSyntax[s] || deprecatedBase60Syntax.MatchString(s) {
		return "'" + s + "'"
	}

	indent := indentPerLevel * max(1, level)
	// As indentation grows, the width shrinks down to min(lineWidth, 40).
	lineWidth := max(min(maxLineWidth, 40), maxLineWidth-indent)

	str := utf16.Encode([]rune(s))
	// Invalid UTF-8 bytes became U+FFFD above; write what was measured.
	s = decode(str)
	switch chooseScalarStyle(str, isKey, lineWidth, inBlock) {
	case stylePlain:
		return s
	case styleSingle:
		return "'" + strings.ReplaceAll(s, "'", "''") + "'"
	case styleLiteral:
		return "|" + blockHeader(str) + dropEndingNewline(indentString(s, indent))
	case styleFolded:
		return ">" + blockHeader(str) + dropEndingNewline(indentString(decode(foldString(str, lineWidth)), indent))
	default:
		return `"` + escapeString(str) + `"`
	}
}

func decode(units []uint16) string {
	return string(utf16.Decode(units))
}

// codePointAt returns the code point at index i, combining a surrogate pair.
func codePointAt(s []uint16, i int) int {
	first := int(s[i])
	if first >= 0xD800 && first <= 0xDBFF && i+1 < len(s) {
		second := int(s[i+1])
		if second >= 0xDC00 && second <= 0xDFFF {
			return (first-0xD800)*0x400 + second - 0xDC00 + 0x10000
		}
	}
	return first
}

func isWhitespace(c int) bool {
	return c == charSpace || c == charTab
}

// isPrintable reports whether c can be written without escaping: nb-char
// from YAML 1.2 without tab, U+0085, U+00A0, U+2028 and U+2029.
func isPrintable(c int) bool {
	return (0x00020 <= c && c <= 0x00007E) ||
		((0x000A1 <= c && c <= 0x00D7FF) && c != 0x2028 && c != 0x2029) ||
		((0x0E000 <= c && c <= 0x00FFFD) && c != charBOM) ||
		(0x10000 <= c && c <= 0x10FFFF)
}

func isNsCharOrWhitespace(c int) bool {
	return isPrintable(c) && c != charBOM && c != charCarriageReturn && c != charLineFeed
}

// isPlainSafe reports whether c may appear in a plain scalar after prev.  prev
// is -1 for the first character.
func isPlainSafe(c, prev int, inBlock bool) bool {
	cIsNsCharOrWhitespace := isNsCharOrWhitespace(c)
	cIsNsChar := cIsNsCharOrWhitespace && !isWhitespace(c)
	var safe bool
	if inBlock {
		safe = cIsNsCharOrWhitespace
	} else {
		safe = cIsNsCharOrWhitespace &&
			c != charComma &&
			c != charLeftSquareBracket &&
			c != charRightSquareBracket &&
			c != charLeftCurlyBracket &&
			c != charRightCurlyBracket
	}
	return (safe && c != charSharp && !(prev == charColon && !cIsNsChar)) ||
		(isNsCharOrWhitespace(prev) && !isWhitespace(prev) && c == charSharp) ||
		(prev == charColon && cIsNsChar)
}

func isPlainSafeFirst(c int) bool {
	return isPrintable(c) && c != charBOM &&
		!isWhitespace(c) &&
		c != charMinus &&
		c != charQuestion &&
		c != charColon &&
		c != charComma &&
		c != charLeftSquareBracket &&
		c != charRightSquareBracket &&
		c != charLeftCurlyBracket &&
		c != charRightCurlyBracket &&
		c != charSharp &&
		c != charAmpersand &&
		c != charAsterisk &&
		c != charExclamation &&
		c != charVerticalLine &&
		c != charEquals &&
		c != charGreaterThan &&
		c != charSingleQuote &&
		c != charDoubleQuote &&
		c != charPercent &&
		c != charCommercialAt &&
		c != charGraveAccent
}

func isPlainSafeLast(c int) bool {
	return !isWhitespace(c) && c != charColon
}

// needIndentIndicator reports whether s matches /^\n* /, in which case a
// block scalar needs an explicit indentation indicator.
func needIndentIndicator(s []uint16) bool {
	i := 0
	for i < len(s) && s[i] == '\n' {
		i++
	}
	return i < len(s) && s[i] == ' '
}

// unitAt returns s[i], or -1 when i is out of range, where JavaScript would
// return undefined.
func unitAt(s []uint16, i int) int {
	if i < 0 || i >= len(s) {
		return -1
	}
	return int(s[i])
}

// chooseScalarStyle returns the style js-yaml picks for a non-empty string.
// Keys are limited to single-line styles.
func chooseScalarStyle(s []uint16, singleLineOnly bool, lineWidth int, inBlock bool) int {
	hasLineBreak := false
	hasFoldableLine := false
	previousLineBreak := -1
	plain := isPlainSafeFirst(codePointAt(s, 0)) && isPlainSafeLast(codePointAt(s, len(s)-1))
	char := 0
	prevChar := -1
	i := 0

	if singleLineOnly {
		for i = 0; i < len(s); {
			char = codePointAt(s, i)
			if !isPrintable(char) {
				return styleDouble
			}
			plain = plain && isPlainSafe(char, prevChar, inBlock)
			prevChar = char
			if char >= 0x10000 {
				i += 2
			} else {
				i++
			}
		}
	} else {
		for i = 0; i < len(s); {
			char = codePointAt(s, i)
			if char == charLineFeed {
				hasLineBreak = true
				// A line can be folded if it is too long and not more-indented.
				hasFoldableLine = hasFoldableLine ||
					(i-previousLineBreak-1 > lineWidth && unitAt(s, previousLineBreak+1) != ' ')
				previousLineBreak = i
			} else if !isPrintable(char) {
				return styleDouble
			}
			plain = plain && isPlainSafe(char, prevChar, inBlock)
			prevChar = char
			if char >= 0x10000 {
				i += 2
			} else {
				i++
			}
		}
		hasFoldableLine = hasFoldableLine ||
			(i-previousLineBreak-1 > lineWidth && unitAt(s, previousLineBreak+1) != ' ')
	}

	if !hasLineBreak && !hasFoldableLine {
		if plain && !testImplicitResolving(decode(s)) {
			return stylePlain
		}
		return styleSingle
	}
	// js-yaml returns double-quoted style here when indentPerLevel > 9 and
	// an indentation indicator is needed; with indent 2 that never happens.
	if hasFoldableLine {
		return styleFolded
	}
	return styleLiteral
}

// blockHeader returns the indentation indicator, chomping indicator and
// newline that follow | or >.  The string "\n" counts as a trailing empty
// line, so it gets the keep indicator.
func blockHeader(s []uint16) string {
	indicator := ""
	if needIndentIndicator(s) {
		indicator = strconv.Itoa(indentPerLevel)
	}
	clip := unitAt(s, len(s)-1) == '\n'
	keep := clip && (unitAt(s, len(s)-2) == '\n' || (len(s) == 1 && s[0] == '\n'))
	chomp := "-"
	if keep {
		chomp = "+"
	} else if clip {
		chomp = ""
	}
	return indicator + chomp + "\n"
}

func dropEndingNewline(s string) string {
	return strings.TrimSuffix(s, "\n")
}

// indentString indents every line of s except empty lines.
func indentString(s string, spaces int) string {
	ind := strings.Repeat(" ", spaces)
	var b strings.Builder
	for len(s) > 0 {
		var line string
		if next := strings.IndexByte(s, '\n'); next == -1 {
			line, s = s, ""
		} else {
			line, s = s[:next+1], s[next+1:]
		}
		if line != "\n" {
			b.WriteString(ind)
		}
		b.WriteString(line)
	}
	return b.String()
}

// foldString folds s for the folded block style.  In folded style k
// consecutive newlines are read back as k-1 newlines, unless they are next to
// a more-indented line or at the start or end, where they are read as k.  So
// the string is processed as a first line followed by chunks of newlines
// each followed by a content line.
func foldString(s []uint16, width int) []uint16 {
	nextLF := indexUnit(s, '\n', 0)
	if nextLF == -1 {
		nextLF = len(s)
	}
	result := foldLine(s[:nextLF], width)
	prevMoreIndented := unitAt(s, 0) == '\n' || unitAt(s, 0) == ' '

	pos := nextLF
	for pos < len(s) {
		start := pos
		for pos < len(s) && s[pos] == '\n' {
			pos++
		}
		prefix := s[start:pos]
		lineStart := pos
		for pos < len(s) && s[pos] != '\n' {
			pos++
		}
		line := s[lineStart:pos]
		moreIndented := unitAt(line, 0) == ' '
		result = append(result, prefix...)
		if !prevMoreIndented && !moreIndented && len(line) > 0 {
			result = append(result, '\n')
		}
		result = append(result, foldLine(line, width)...)
		prevMoreIndented = moreIndented
	}
	return result
}

func indexUnit(s []uint16, u uint16, from int) int {
	for i := from; i < len(s); i++ {
		if s[i] == u {
			return i
		}
	}
	return -1
}

// foldLine breaks a line greedily at single spaces: each piece is the
// longest one within width, or, when there is none, the shortest one over
// it.  Lines that start with a space are more-indented and cannot be folded,
// and a break may not be followed by a space.
func foldLine(line []uint16, width int) []uint16 {
	if len(line) == 0 || line[0] == ' ' {
		return append([]uint16(nil), line...)
	}

	// start is inclusive; end, curr and next are exclusive.
	start, curr, next := 0, 0, 0
	var result []uint16
	for i := 0; i+1 < len(line); i++ {
		if line[i] != ' ' || line[i+1] == ' ' {
			continue
		}
		next = i
		if next-start > width {
			end := next
			if curr > start {
				end = curr
			}
			result = append(result, '\n')
			result = append(result, line[start:end]...)
			// The space at end is written as the newline.
			start = end + 1
		}
		curr = next
		// The regular expression / [^ ]/g consumes the character after
		// the space, so the next match starts after it.
		i++
	}

	result = append(result, '\n')
	if len(line)-start > width && curr > start {
		result = append(result, line[start:curr]...)
		result = append(result, '\n')
		result = append(result, line[curr+1:]...)
	} else {
		result = append(result, line[start:]...)
	}
	return result[1:]
}

// escapeString escapes a string for the double-quoted style.
func escapeString(s []uint16) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		char := codePointAt(s, i)
		seq, hasSeq := escapeSequences[char]
		switch {
		case !hasSeq && isPrintable(char):
			b.WriteRune(rune(char))
		case hasSeq:
			b.WriteString(seq)
		default:
			b.WriteString(encodeHex(char))
		}
		if char >= 0x10000 {
			i += 2
		} else {
			i++
		}
	}
	return b.String()
}

func encodeHex(c int) string {
	switch {
	case c <= 0xFF:
		return fmt.Sprintf(`\x%02X`, c)
	case c <= 0xFFFF:
		return fmt.Sprintf(`\u%04X`, c)
	default:
		return fmt.Sprintf(`\U%08X`, c)
	}
}

// testImplicitResolving reports whether a plain scalar s would be read back
// as something other than a string by one of the implicit types of
// DEFAULT_SCHEMA: null, bool, int, float, timestamp or merge.
func testImplicitResolving(s string) bool {
	return resolveNull(s) || resolveBool(s) || resolveInt(s) || resolveFloat(s) ||
		resolveTimestamp(s) || s == "<<"
}

func resolveNull(s string) bool {
	return s == "~" || s == "null" || s == "Null" || s == "NULL"
}

func resolveBool(s string) bool {
	switch s {
	case "true", "True", "TRUE", "false", "False", "FALSE":
		return true
	}
	return false
}

func isHexCode(c byte) bool {
	return ('0' <= c && c <= '9') || ('A' <= c && c <= 'F') || ('a' <= c && c <= 'f')
}

func isOctCode(c byte) bool {
	return '0' <= c && c <= '7'
}

func isDecCode(c byte) bool {
	return '0' <= c && c <= '9'
}

// resolveInt follows js-yaml's resolveYamlInteger.  It works on bytes; every
// character it accepts is ASCII, so the result matches the UTF-16 version.
func resolveInt(data string) bool {
	n := len(data)
	if n == 0 {
		return false
	}
	// at returns 0 past the end, where JavaScript would return undefined.
	at := func(i int) byte {
		if i < n {
			return data[i]
		}
		return 0
	}
	index := 0
	ch := at(index)
	if ch == '-' || ch == '+' {
		index++
		ch = at(index)
	}

	if ch == '0' {
		if index+1 == n {
			return true
		}
		index++
		ch = at(index)

		var digit func(byte) bool
		switch ch {
		case 'b':
			digit = func(c byte) bool { return c == '0' || c == '1' }
		case 'x':
			digit = isHexCode
		case 'o':
			digit = isOctCode
		}
		if digit != nil {
			hasDigits := false
			for index++; index < n; index++ {
				ch = data[index]
				if ch == '_' {
					continue
				}
				if !digit(ch) {
					return false
				}
				hasDigits = true
			}
			return hasDigits && ch != '_'
		}
	}

	if ch == '_' {
		return false
	}
	hasDigits := false
	for ; index < n; index++ {
		ch = data[index]
		if ch == '_' {
			continue
		}
		if !isDecCode(ch) {
			return false
		}
		hasDigits = true
	}
	return hasDigits && ch != '_'
}

var yamlFloatPattern = regexp.MustCompile(`^(?:[-+]?(?:[0-9][0-9_]*)(?:\.[0-9_]*)?(?:[eE][-+]?[0-9]+)?` +
	`|\.[0-9_]+(?:[eE][-+]?[0-9]+)?` +
	`|[-+]?\.(?:inf|Inf|INF)` +
	`|\.(?:nan|NaN|NAN))$`)

func resolveFloat(s string) bool {
	return yamlFloatPattern.MatchString(s) && !strings.HasSuffix(s, "_")
}

var (
	yamlDateRegexp      = regexp.MustCompile(`^([0-9][0-9][0-9][0-9])-([0-9][0-9])-([0-9][0-9])$`)
	yamlTimestampRegexp = regexp.MustCompile(`^([0-9][0-9][0-9][0-9])` +
		`-([0-9][0-9]?)` +
		`-([0-9][0-9]?)` +
		`(?:[Tt]|[ \t]+)` +
		`([0-9][0-9]?)` +
		`:([0-9][0-9])` +
		`:([0-9][0-9])` +
		`(?:\.([0-9]*))?` +
		`(?:[ \t]*(Z|([-+])([0-9][0-9]?)` +
		`(?::([0-9][0-9]))?))?$`)
)

func resolveTimestamp(s string) bool {
	return yamlDateRegexp.MatchString(s) || yamlTimestampRegexp.MatchString(s)
}
