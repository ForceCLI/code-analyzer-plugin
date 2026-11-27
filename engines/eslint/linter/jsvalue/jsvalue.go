// Package jsvalue converts the values of ESTree properties and rule options
// as JavaScript does: String(), Number(), typeof and the relational
// operators. ESLint, esquery and rules depend on these conversions, for
// example when an attribute selector compares a property with a literal.
package jsvalue

import (
	"math"
	"math/big"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engineapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// UndefinedType is the type of Undefined.
type UndefinedType struct{}

// Undefined is JavaScript's undefined: the value of a property that an
// object does not have. nil is null.
var Undefined = UndefinedType{}

// RegExp is the value of a regular expression Literal's "value" property.
type RegExp struct {
	Pattern string
	Flags   string
}

// IsNullish reports whether v is null or undefined.
func IsNullish(v any) bool {
	if v == nil || v == Undefined {
		return true
	}
	return isNilPointer(v)
}

func isNilPointer(v any) bool {
	rv := reflect.ValueOf(v)
	switch rv.Kind() {
	case reflect.Pointer, reflect.Interface, reflect.Map, reflect.Func:
		return rv.IsNil()
	}
	return false
}

// TypeOf returns the result of JavaScript's typeof operator.
func TypeOf(v any) string {
	if v == Undefined {
		return "undefined"
	}
	switch v.(type) {
	case string:
		return "string"
	case float64, float32, int, int64, int32:
		return "number"
	case bool:
		return "boolean"
	case *big.Int:
		if v.(*big.Int) == nil {
			return "object"
		}
		return "bigint"
	case func():
		return "function"
	}
	return "object"
}

// NumberToString formats a number as JavaScript's String() does.
func NumberToString(f float64) string {
	switch {
	case math.IsNaN(f):
		return "NaN"
	case math.IsInf(f, 1):
		return "Infinity"
	case math.IsInf(f, -1):
		return "-Infinity"
	}
	return engineapi.JSONNumber(f)
}

// ToString converts a value as JavaScript's String() does. Nodes and other
// objects become "[object Object]".
func ToString(v any) string {
	if v == Undefined {
		return "undefined"
	}
	if v == nil || isNilPointer(v) {
		return "null"
	}
	switch x := v.(type) {
	case string:
		return x
	case bool:
		if x {
			return "true"
		}
		return "false"
	case float64:
		return NumberToString(x)
	case float32:
		return NumberToString(float64(x))
	case int:
		return strconv.Itoa(x)
	case int64:
		return strconv.FormatInt(x, 10)
	case int32:
		return strconv.FormatInt(int64(x), 10)
	case *big.Int:
		return x.String()
	case RegExp:
		return "/" + x.Pattern + "/" + x.Flags
	case *RegExp:
		return "/" + x.Pattern + "/" + x.Flags
	case ast.Range:
		return strconv.Itoa(x[0]) + "," + strconv.Itoa(x[1])
	case []ast.Node:
		parts := make([]string, len(x))
		for i, e := range x {
			if e != nil {
				parts[i] = ToString(e)
			}
		}
		return strings.Join(parts, ",")
	case []any:
		parts := make([]string, len(x))
		for i, e := range x {
			if !IsNullish(e) {
				parts[i] = ToString(e)
			}
		}
		return strings.Join(parts, ",")
	case []string:
		return strings.Join(x, ",")
	}
	return "[object Object]"
}

// ToNumber converts a value as JavaScript's Number() does.
func ToNumber(v any) float64 {
	if v == Undefined {
		return math.NaN()
	}
	if v == nil || isNilPointer(v) {
		return 0
	}
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	case int32:
		return float64(x)
	case bool:
		if x {
			return 1
		}
		return 0
	case string:
		return StringToNumber(x)
	case *big.Int:
		f, _ := new(big.Float).SetInt(x).Float64()
		return f
	case []ast.Node, []any, []string, ast.Range:
		return StringToNumber(ToString(x))
	}
	return math.NaN()
}

// StringToNumber converts a string as JavaScript's Number() does: the
// whitespace around it is ignored, the empty string is 0, and 0x, 0o and 0b
// prefixes, Infinity and decimal literals are accepted.
func StringToNumber(s string) float64 {
	s = strings.TrimFunc(s, IsWhiteSpaceOrLineTerminator)
	if s == "" {
		return 0
	}
	if len(s) > 2 && s[0] == '0' {
		base := 0
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 0 {
			n := new(big.Int)
			if _, ok := n.SetString(s[2:], base); !ok || strings.ContainsAny(s[2:], "+-_") {
				return math.NaN()
			}
			f, _ := new(big.Float).SetInt(n).Float64()
			return f
		}
	}
	switch s {
	case "Infinity", "+Infinity":
		return math.Inf(1)
	case "-Infinity":
		return math.Inf(-1)
	}
	for _, r := range s {
		if !(r >= '0' && r <= '9' || r == '.' || r == 'e' || r == 'E' || r == '+' || r == '-') {
			return math.NaN()
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); ok && ne.Err == strconv.ErrRange {
			return f
		}
		return math.NaN()
	}
	return f
}

// IsWhiteSpaceOrLineTerminator reports whether r is JavaScript white space
// or a line terminator, the characters String.prototype.trim removes.
func IsWhiteSpaceOrLineTerminator(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', 0xA0, 0x1680, 0x2028, 0x2029, 0x202F, 0x205F, 0x3000, 0xFEFF:
		return true
	}
	return r >= 0x2000 && r <= 0x200A
}

// Trim removes white space and line terminators from both ends of s, as
// String.prototype.trim does.
func Trim(s string) string {
	return strings.TrimFunc(s, IsWhiteSpaceOrLineTerminator)
}

// Less evaluates a < b with JavaScript's abstract relational comparison.
// The second result is false when the comparison is undefined (a NaN
// operand), in which case every relational operator gives false.
func Less(a, b any) (bool, bool) {
	sa, aString := primitiveString(a)
	sb, bString := primitiveString(b)
	if aString && bString {
		return CompareUTF16(sa, sb) < 0, true
	}
	na, nb := ToNumber(a), ToNumber(b)
	if math.IsNaN(na) || math.IsNaN(nb) {
		return false, false
	}
	return na < nb, true
}

// primitiveString returns the string a value converts to when it is a
// string, or an object whose primitive value is a string.
func primitiveString(v any) (string, bool) {
	switch x := v.(type) {
	case string:
		return x, true
	case []ast.Node, []any, []string, ast.Range, RegExp, *RegExp:
		return ToString(x), true
	case ast.Node:
		if x != nil && !isNilPointer(x) {
			return "[object Object]", true
		}
	}
	return "", false
}

// LessThan, LessOrEqual, GreaterThan and GreaterOrEqual are JavaScript's
// relational operators.
func LessThan(a, b any) bool {
	r, ok := Less(a, b)
	return ok && r
}

func GreaterThan(a, b any) bool {
	r, ok := Less(b, a)
	return ok && r
}

func LessOrEqual(a, b any) bool {
	r, ok := Less(b, a)
	return ok && !r
}

func GreaterOrEqual(a, b any) bool {
	r, ok := Less(a, b)
	return ok && !r
}

// CompareUTF16 compares two strings by their UTF-16 code units, as
// JavaScript's string comparison does.
func CompareUTF16(a, b string) int {
	ua, ub := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	for i := 0; i < len(ua) && i < len(ub); i++ {
		if ua[i] != ub[i] {
			if ua[i] < ub[i] {
				return -1
			}
			return 1
		}
	}
	switch {
	case len(ua) < len(ub):
		return -1
	case len(ua) > len(ub):
		return 1
	}
	return 0
}

// UTF16Len returns the length of s in UTF-16 code units, as JavaScript's
// length property does. Bytes that are not valid UTF-8 count as one unit.
func UTF16Len(s string) int {
	n := 0
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r >= 0x10000 {
			n += 2
		} else {
			n++
		}
		i += size
	}
	return n
}
