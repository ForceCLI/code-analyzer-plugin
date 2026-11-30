package astutils

// The builtin functions of eslint-utils' callAllowed list that this port
// evaluates (see eslint_utils_static.go).

import (
	"math"
	"math/big"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"golang.org/x/text/unicode/norm"
)

type builtinFunc func(this any, args []any) any

func arg(args []any, i int) any {
	if i < len(args) {
		return args[i]
	}
	return jsvalue.Undefined
}

func isUndefined(v any) bool { return v == jsvalue.Undefined }

// toIntegerOrInfinity is ToIntegerOrInfinity.
func toIntegerOrInfinity(v any) float64 {
	f := ToJSNumber(v)
	if math.IsNaN(f) {
		return 0
	}
	return math.Trunc(f)
}

// relativeIndex clamps a relative index (negative from the end) to
// [0, length].
func relativeIndex(v any, length int, defaultValue int) int {
	if isUndefined(v) {
		return defaultValue
	}
	f := toIntegerOrInfinity(v)
	if f < 0 {
		f += float64(length)
		if f < 0 {
			f = 0
		}
	}
	if f > float64(length) {
		f = float64(length)
	}
	return int(f)
}

// thisString is the this value of a String.prototype method, converted
// with ToString after RequireObjectCoercible.
func thisString(this any) []uint16 {
	if jsvalue.IsNullish(this) {
		throw()
	}
	return toUnits(ToJSString(this))
}

func thisArray(this any) *JSArray {
	a, ok := this.(*JSArray)
	if !ok {
		throw()
	}
	return a
}

func thisNumber(this any) float64 {
	f, ok := this.(float64)
	if !ok {
		throw()
	}
	return f
}

func sameValueZero(a, b any) bool {
	x, xok := a.(float64)
	y, yok := b.(float64)
	if xok && yok && math.IsNaN(x) && math.IsNaN(y) {
		return true
	}
	return StrictEqual(a, b)
}

func sameValue(a, b any) bool {
	x, xok := a.(float64)
	y, yok := b.(float64)
	if xok && yok {
		if math.IsNaN(x) && math.IsNaN(y) {
			return true
		}
		if x == 0 && y == 0 {
			return math.Signbit(x) == math.Signbit(y)
		}
	}
	return StrictEqual(a, b)
}

func indexOfUnits(s, search []uint16, from int) int {
	for i := from; i+len(search) <= len(s); i++ {
		match := true
		for j := range search {
			if s[i+j] != search[j] {
				match = false
				break
			}
		}
		if match {
			return i
		}
	}
	return -1
}

func numberFunc(f func(float64) float64) builtinFunc {
	return func(_ any, args []any) any { return f(ToJSNumber(arg(args, 0))) }
}

func jsRound(x float64) float64 {
	if math.IsNaN(x) || math.IsInf(x, 0) || x == math.Trunc(x) {
		return x
	}
	if x < 0 && x >= -0.5 {
		return math.Copysign(0, -1)
	}
	r := math.Floor(x)
	if x-r >= 0.5 {
		r++
	}
	return r
}

func mathMax(_ any, args []any) any {
	result := math.Inf(-1)
	for _, a := range args {
		x := ToJSNumber(a)
		if math.IsNaN(x) || math.IsNaN(result) {
			result = math.NaN()
			continue
		}
		if x > result || (x == 0 && result == 0 && !math.Signbit(x)) {
			result = x
		}
	}
	return result
}

func mathMin(_ any, args []any) any {
	result := math.Inf(1)
	for _, a := range args {
		x := ToJSNumber(a)
		if math.IsNaN(x) || math.IsNaN(result) {
			result = math.NaN()
			continue
		}
		if x < result || (x == 0 && result == 0 && math.Signbit(x)) {
			result = x
		}
	}
	return result
}

func mathHypot(_ any, args []any) any {
	nums := make([]float64, len(args))
	for i, a := range args {
		nums[i] = ToJSNumber(a)
	}
	for _, x := range nums {
		if math.IsInf(x, 0) {
			return math.Inf(1)
		}
	}
	sum := 0.0
	for _, x := range nums {
		if math.IsNaN(x) {
			return math.NaN()
		}
		sum += x * x
	}
	if len(nums) == 1 {
		return math.Abs(nums[0])
	}
	if len(nums) == 2 {
		return math.Hypot(nums[0], nums[1])
	}
	return math.Sqrt(sum)
}

// jsParseFloat is parseFloat.
func jsParseFloat(_ any, args []any) any {
	s := strings.TrimLeftFunc(ToJSString(arg(args, 0)), jsvalue.IsWhiteSpaceOrLineTerminator)
	i := 0
	if i < len(s) && (s[i] == '+' || s[i] == '-') {
		i++
	}
	if strings.HasPrefix(s[i:], "Infinity") {
		if s[0] == '-' {
			return math.Inf(-1)
		}
		return math.Inf(1)
	}
	start := i
	digits := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
		digits++
	}
	if i < len(s) && s[i] == '.' {
		i++
		for i < len(s) && s[i] >= '0' && s[i] <= '9' {
			i++
			digits++
		}
	}
	if digits == 0 {
		return math.NaN()
	}
	if i < len(s) && (s[i] == 'e' || s[i] == 'E') {
		j := i + 1
		if j < len(s) && (s[j] == '+' || s[j] == '-') {
			j++
		}
		k := j
		for k < len(s) && s[k] >= '0' && s[k] <= '9' {
			k++
		}
		if k > j {
			i = k
		}
	}
	text := s[:i]
	if strings.HasSuffix(text, ".") {
		text += "0"
	}
	if text[start:] == "" {
		return math.NaN()
	}
	f, err := strconv.ParseFloat(text, 64)
	if err != nil {
		if ne, ok := err.(*strconv.NumError); !ok || ne.Err != strconv.ErrRange {
			return math.NaN()
		}
	}
	return f
}

// jsParseInt is parseInt.
func jsParseInt(_ any, args []any) any {
	s := strings.TrimLeftFunc(ToJSString(arg(args, 0)), jsvalue.IsWhiteSpaceOrLineTerminator)
	sign := 1.0
	if s != "" && (s[0] == '+' || s[0] == '-') {
		if s[0] == '-' {
			sign = -1
		}
		s = s[1:]
	}
	radix := int(toInt32(ToJSNumber(arg(args, 1))))
	stripPrefix := true
	if radix != 0 {
		if radix < 2 || radix > 36 {
			return math.NaN()
		}
		if radix != 16 {
			stripPrefix = false
		}
	} else {
		radix = 10
	}
	if stripPrefix && len(s) >= 2 && s[0] == '0' && (s[1] == 'x' || s[1] == 'X') {
		s = s[2:]
		radix = 16
	}
	end := 0
	for end < len(s) {
		c := s[end]
		var d int
		switch {
		case c >= '0' && c <= '9':
			d = int(c - '0')
		case c >= 'a' && c <= 'z':
			d = int(c-'a') + 10
		case c >= 'A' && c <= 'Z':
			d = int(c-'A') + 10
		default:
			d = 99
		}
		if d >= radix {
			break
		}
		end++
	}
	if end == 0 {
		return math.NaN()
	}
	n, _ := new(big.Int).SetString(strings.ToLower(s[:end]), radix)
	f, _ := new(big.Float).SetInt(n).Float64()
	return sign * f
}

func jsBigInt(_ any, args []any) any {
	v := toPrimitive(arg(args, 0))
	switch x := v.(type) {
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || x != math.Trunc(x) {
			throw()
		}
		n, _ := big.NewFloat(x).Int(nil)
		return n
	case bool:
		if x {
			return big.NewInt(1)
		}
		return big.NewInt(0)
	case string:
		n, ok := stringToBigInt(x)
		if !ok {
			throw()
		}
		return n
	case *big.Int:
		return x
	}
	throw()
	return nil
}

const (
	uriReserved   = ";/?:@&=+$,"
	uriUnreserved = "-_.!~*'()"
)

func isAlnum(c rune) bool {
	return c < 128 && (c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9')
}

func uriEncode(s string, unescaped string) string {
	units := toUnits(s)
	var b strings.Builder
	for i := 0; i < len(units); i++ {
		u := rune(units[i])
		if u < 128 && (isAlnum(u) || strings.ContainsRune(unescaped, u)) {
			b.WriteRune(u)
			continue
		}
		cp := u
		if u >= 0xDC00 && u <= 0xDFFF {
			throw()
		}
		if u >= 0xD800 && u <= 0xDBFF {
			if i+1 >= len(units) || units[i+1] < 0xDC00 || units[i+1] > 0xDFFF {
				throw()
			}
			cp = utf16.DecodeRune(u, rune(units[i+1]))
			i++
		}
		var buf [4]byte
		n := utf8.EncodeRune(buf[:], cp)
		for _, c := range buf[:n] {
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(c)|0x100, 16)[1:]))
		}
	}
	return b.String()
}

func hexValue(c byte) int {
	switch {
	case c >= '0' && c <= '9':
		return int(c - '0')
	case c >= 'a' && c <= 'f':
		return int(c-'a') + 10
	case c >= 'A' && c <= 'F':
		return int(c-'A') + 10
	}
	return -1
}

func uriDecode(s string, reserved string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] != '%' {
			b.WriteByte(s[i])
			continue
		}
		start := i
		readByte := func(at int) int {
			if at+2 >= len(s) || s[at] != '%' {
				throw()
			}
			h, l := hexValue(s[at+1]), hexValue(s[at+2])
			if h < 0 || l < 0 {
				throw()
			}
			return h<<4 | l
		}
		first := readByte(i)
		i += 2
		if first < 0x80 {
			if strings.ContainsRune(reserved, rune(first)) {
				b.WriteString(s[start : i+1])
			} else {
				b.WriteByte(byte(first))
			}
			continue
		}
		n := 0
		switch {
		case first&0xE0 == 0xC0:
			n = 2
		case first&0xF0 == 0xE0:
			n = 3
		case first&0xF8 == 0xF0:
			n = 4
		default:
			throw()
		}
		buf := []byte{byte(first)}
		for k := 1; k < n; k++ {
			if i+1 >= len(s) {
				throw()
			}
			c := readByte(i + 1)
			if c&0xC0 != 0x80 {
				throw()
			}
			buf = append(buf, byte(c))
			i += 3
		}
		r, size := utf8.DecodeRune(buf)
		if r == utf8.RuneError || size != n {
			throw()
		}
		b.WriteRune(r)
	}
	return b.String()
}

func jsEscape(_ any, args []any) any {
	var b strings.Builder
	for _, u := range toUnits(ToJSString(arg(args, 0))) {
		r := rune(u)
		switch {
		case isAlnum(r) || strings.ContainsRune("@*_+-./", r):
			b.WriteRune(r)
		case u < 256:
			b.WriteString("%" + strings.ToUpper(strconv.FormatInt(int64(u)|0x100, 16)[1:]))
		default:
			b.WriteString("%u" + strings.ToUpper(strconv.FormatInt(int64(u)|0x10000, 16)[1:]))
		}
	}
	return b.String()
}

func jsUnescape(_ any, args []any) any {
	units := toUnits(ToJSString(arg(args, 0)))
	var out []uint16
	hex := func(us []uint16) (int, bool) {
		v := 0
		for _, u := range us {
			if u > 127 {
				return 0, false
			}
			h := hexValue(byte(u))
			if h < 0 {
				return 0, false
			}
			v = v<<4 | h
		}
		return v, true
	}
	for i := 0; i < len(units); i++ {
		if units[i] == '%' {
			if i+6 <= len(units) && units[i+1] == 'u' {
				if v, ok := hex(units[i+2 : i+6]); ok {
					out = append(out, uint16(v))
					i += 5
					continue
				}
			}
			if i+3 <= len(units) {
				if v, ok := hex(units[i+1 : i+3]); ok {
					out = append(out, uint16(v))
					i += 2
					continue
				}
			}
		}
		out = append(out, units[i])
	}
	return fromUnits(out)
}

// exactDecimal returns the decimal digits of |x| and the exponent of the
// first digit (x = 0.d1d2... * 10^exp), exactly.
func exactDecimal(x float64) (digits string, exp int) {
	s := new(big.Float).SetPrec(2000).SetFloat64(math.Abs(x)).Text('e', 1100)
	mantissa, e, _ := strings.Cut(s, "e")
	digits = strings.TrimRight(strings.Replace(mantissa, ".", "", 1), "0")
	n, _ := strconv.Atoi(e)
	if digits == "" {
		return "0", 1
	}
	return digits, n + 1
}

// roundDigits rounds a digit string to n digits, ties away from zero,
// as the Number methods do; it returns the digits and whether the
// rounding added a digit.
func roundDigits(digits string, n int) (string, bool) {
	if n < 0 {
		return "", false
	}
	if len(digits) <= n {
		return digits + strings.Repeat("0", n-len(digits)), false
	}
	kept := []byte(digits[:n])
	if digits[n] >= '5' {
		i := n - 1
		for i >= 0 {
			if kept[i] == '9' {
				kept[i] = '0'
				i--
				continue
			}
			kept[i]++
			break
		}
		if i < 0 {
			return "1" + string(kept), true
		}
	}
	return string(kept), false
}

func numberToFixed(this any, args []any) any {
	x := thisNumber(this)
	f := toIntegerOrInfinity(arg(args, 0))
	if f < 0 || f > 100 {
		throw()
	}
	if math.IsNaN(x) {
		return "NaN"
	}
	if math.Abs(x) >= 1e21 || math.IsInf(x, 0) {
		return jsvalue.NumberToString(x)
	}
	fd := int(f)
	// n is the integer nearest to |x| * 10^fd, the larger one on a tie.
	scaled := new(big.Float).SetPrec(4000).SetFloat64(math.Abs(x))
	scaled.Mul(scaled, new(big.Float).SetPrec(4000).SetInt(new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(fd)), nil)))
	scaled.Add(scaled, big.NewFloat(0.5).SetPrec(4000))
	n, _ := scaled.Int(nil)
	digits := n.String()
	if fd > 0 {
		if len(digits) <= fd {
			digits = strings.Repeat("0", fd-len(digits)+1) + digits
		}
		digits = digits[:len(digits)-fd] + "." + digits[len(digits)-fd:]
	}
	if x < 0 {
		return "-" + digits
	}
	return digits
}

func numberToExponential(this any, args []any) any {
	x := thisNumber(this)
	fv := arg(args, 0)
	f := toIntegerOrInfinity(fv)
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return jsvalue.NumberToString(x)
	}
	if f < 0 || f > 100 {
		throw()
	}
	var digits string
	exp := 0
	if x == 0 {
		n := int(f)
		if isUndefined(fv) {
			n = 0
		}
		digits = strings.Repeat("0", n+1)
	} else if isUndefined(fv) {
		s := strconv.FormatFloat(math.Abs(x), 'e', -1, 64)
		m, e, _ := strings.Cut(s, "e")
		digits = strings.Replace(m, ".", "", 1)
		exp, _ = strconv.Atoi(e)
	} else {
		d, e := exactDecimal(x)
		r, carried := roundDigits(d, int(f)+1)
		exp = e - 1
		if carried {
			r = r[:len(r)-1]
			exp++
		}
		digits = r
	}
	s := digits[:1]
	if len(digits) > 1 {
		s += "." + digits[1:]
	}
	sign := "+"
	if exp < 0 {
		sign = "-"
		exp = -exp
	}
	s += "e" + sign + strconv.Itoa(exp)
	if x < 0 {
		s = "-" + s
	}
	return s
}

func numberToPrecision(this any, args []any) any {
	x := thisNumber(this)
	pv := arg(args, 0)
	if isUndefined(pv) {
		return jsvalue.NumberToString(x)
	}
	p := toIntegerOrInfinity(pv)
	if math.IsNaN(x) || math.IsInf(x, 0) {
		return jsvalue.NumberToString(x)
	}
	if p < 1 || p > 100 {
		throw()
	}
	n := int(p)
	var digits string
	e := 0
	if x == 0 {
		digits = strings.Repeat("0", n)
	} else {
		d, exp := exactDecimal(x)
		r, carried := roundDigits(d, n)
		e = exp - 1
		if carried {
			r = r[:len(r)-1]
			e++
		}
		digits = r
	}
	sign := ""
	if x < 0 {
		sign = "-"
	}
	if e < -6 || e >= n {
		s := digits[:1]
		if n > 1 {
			s += "." + digits[1:]
		}
		es := "+"
		if e < 0 {
			es = "-"
			e = -e
		}
		return sign + s + "e" + es + strconv.Itoa(e)
	}
	if e == n-1 {
		return sign + digits
	}
	if e >= 0 {
		return sign + digits[:e+1] + "." + digits[e+1:]
	}
	return sign + "0." + strings.Repeat("0", -(e+1)) + digits
}

func numberToString(this any, args []any) any {
	x := thisNumber(this)
	radix := 10.0
	if !isUndefined(arg(args, 0)) {
		radix = toIntegerOrInfinity(arg(args, 0))
	}
	if radix < 2 || radix > 36 {
		throw()
	}
	if radix == 10 || math.IsNaN(x) || math.IsInf(x, 0) {
		return jsvalue.NumberToString(x)
	}
	if x != math.Trunc(x) || math.Abs(x) >= 1<<53 {
		// Fractions and large numbers in other radices are not modeled.
		throw()
	}
	return strconv.FormatInt(int64(x), int(radix))
}

func objectKeys(v any) []string {
	switch x := v.(type) {
	case nil, jsvalue.UndefinedType:
		throw()
	case *JSObject:
		return x.Keys()
	case *JSArray:
		var keys []string
		for i, e := range x.Elements {
			if e != Hole {
				keys = append(keys, strconv.Itoa(i))
			}
		}
		return keys
	case string:
		units := toUnits(x)
		keys := make([]string, len(units))
		for i := range units {
			keys[i] = strconv.Itoa(i)
		}
		return keys
	case JSBuiltin:
		return nil
	}
	return nil
}

func flatten(elements []any, depth float64) []any {
	var out []any
	for _, e := range elements {
		if e == Hole {
			continue
		}
		if a, ok := e.(*JSArray); ok && depth > 0 {
			out = append(out, flatten(a.Elements, depth-1)...)
			continue
		}
		out = append(out, e)
	}
	return out
}

func stringMethod(f func(s []uint16, args []any) any) builtinFunc {
	return func(this any, args []any) any { return f(thisString(this), args) }
}

func padString(s []uint16, args []any, start bool) any {
	maxLength := int(math.Min(toIntegerOrInfinity(arg(args, 0)), 1<<24))
	if maxLength <= len(s) {
		return fromUnits(s)
	}
	fill := []uint16{' '}
	if !isUndefined(arg(args, 1)) {
		fill = toUnits(ToJSString(arg(args, 1)))
	}
	if len(fill) == 0 {
		return fromUnits(s)
	}
	var pad []uint16
	for len(pad) < maxLength-len(s) {
		pad = append(pad, fill...)
	}
	pad = pad[:maxLength-len(s)]
	if start {
		return fromUnits(append(pad, s...))
	}
	return fromUnits(append(append([]uint16(nil), s...), pad...))
}

func trimUnits(s []uint16, left, right bool) any {
	str := fromUnits(s)
	if left {
		str = strings.TrimLeftFunc(str, jsvalue.IsWhiteSpaceOrLineTerminator)
	}
	if right {
		str = strings.TrimRightFunc(str, jsvalue.IsWhiteSpaceOrLineTerminator)
	}
	return str
}

func searchArg(args []any) []uint16 {
	if _, ok := arg(args, 0).(*JSRegExp); ok {
		throw()
	}
	return toUnits(ToJSString(arg(args, 0)))
}

// constructRegExp is RegExp(pattern, flags) and, with isNew, new
// RegExp(pattern, flags). It throws for an invalid pattern or invalid
// flags, as the constructor does. RegExp(re) without flags returns re,
// whose constructor is RegExp.
func constructRegExp(args []any, isNew bool) any {
	pattern, flags := arg(args, 0), arg(args, 1)
	var p, f string
	if re, ok := pattern.(*JSRegExp); ok {
		if !isNew && flags == jsvalue.Undefined {
			return re
		}
		p, f = re.Source, re.Flags
	} else if pattern != jsvalue.Undefined {
		p = ToJSString(pattern)
	}
	if flags != jsvalue.Undefined {
		f = ToJSString(flags)
	}
	if _, err := jsregex.New(p, f); err != nil {
		throw()
	}
	return &JSRegExp{Source: jsregex.EscapeSource(p), Flags: f}
}

var allowedCalls map[string]builtinFunc

func init() {
	allowedCalls = map[string]builtinFunc{
		"Array.isArray": func(_ any, args []any) any { _, ok := arg(args, 0).(*JSArray); return ok },
		"Array.of":      func(_ any, args []any) any { return &JSArray{Elements: append([]any{}, args...)} },
		"Array.prototype.at": func(this any, args []any) any {
			a := thisArray(this)
			i := toIntegerOrInfinity(arg(args, 0))
			if i < 0 {
				i += float64(len(a.Elements))
			}
			if i < 0 || i >= float64(len(a.Elements)) {
				return jsvalue.Undefined
			}
			return unhole(a.Elements[int(i)])
		},
		"Array.prototype.concat": func(this any, args []any) any {
			a := thisArray(this)
			out := append([]any{}, a.Elements...)
			for _, x := range args {
				if xa, ok := x.(*JSArray); ok {
					out = append(out, xa.Elements...)
				} else {
					out = append(out, x)
				}
			}
			return &JSArray{Elements: out}
		},
		"Array.prototype.flat": func(this any, args []any) any {
			depth := 1.0
			if !isUndefined(arg(args, 0)) {
				depth = toIntegerOrInfinity(arg(args, 0))
			}
			return &JSArray{Elements: flatten(thisArray(this).Elements, depth)}
		},
		"Array.prototype.includes": func(this any, args []any) any {
			a := thisArray(this)
			for i := relativeIndex(arg(args, 1), len(a.Elements), 0); i < len(a.Elements); i++ {
				if sameValueZero(unhole(a.Elements[i]), arg(args, 0)) {
					return true
				}
			}
			return false
		},
		"Array.prototype.indexOf": func(this any, args []any) any {
			a := thisArray(this)
			for i := relativeIndex(arg(args, 1), len(a.Elements), 0); i < len(a.Elements); i++ {
				if a.Elements[i] != Hole && StrictEqual(a.Elements[i], arg(args, 0)) {
					return float64(i)
				}
			}
			return float64(-1)
		},
		"Array.prototype.lastIndexOf": func(this any, args []any) any {
			a := thisArray(this)
			from := len(a.Elements) - 1
			if len(args) > 1 {
				f := toIntegerOrInfinity(args[1])
				if f < 0 {
					f += float64(len(a.Elements))
				}
				if f < float64(from) {
					from = int(f)
				}
			}
			for i := from; i >= 0; i-- {
				if a.Elements[i] != Hole && StrictEqual(a.Elements[i], arg(args, 0)) {
					return float64(i)
				}
			}
			return float64(-1)
		},
		"Array.prototype.join": func(this any, args []any) any {
			sep := ","
			if !isUndefined(arg(args, 0)) {
				sep = ToJSString(arg(args, 0))
			}
			return arrayJoin(thisArray(this), sep)
		},
		"Array.prototype.slice": func(this any, args []any) any {
			a := thisArray(this)
			start := relativeIndex(arg(args, 0), len(a.Elements), 0)
			end := relativeIndex(arg(args, 1), len(a.Elements), len(a.Elements))
			if end < start {
				end = start
			}
			return &JSArray{Elements: append([]any{}, a.Elements[start:end]...)}
		},
		"Array.prototype.toString": func(this any, _ []any) any { return arrayJoin(thisArray(this), ",") },
		"BigInt":                   jsBigInt,
		"Boolean":                  func(_ any, args []any) any { return Truthy(arg(args, 0)) },
		"decodeURI":                func(_ any, args []any) any { return uriDecode(ToJSString(arg(args, 0)), uriReserved+"#") },
		"decodeURIComponent":       func(_ any, args []any) any { return uriDecode(ToJSString(arg(args, 0)), "") },
		"encodeURI": func(_ any, args []any) any {
			return uriEncode(ToJSString(arg(args, 0)), uriReserved+uriUnreserved+"#")
		},
		"encodeURIComponent": func(_ any, args []any) any { return uriEncode(ToJSString(arg(args, 0)), uriUnreserved) },
		"escape":             jsEscape,
		"unescape":           jsUnescape,
		"isFinite": func(_ any, args []any) any {
			f := ToJSNumber(arg(args, 0))
			return !math.IsNaN(f) && !math.IsInf(f, 0)
		},
		"isNaN": func(_ any, args []any) any { return math.IsNaN(ToJSNumber(arg(args, 0))) },
		"Number": func(_ any, args []any) any {
			if len(args) == 0 {
				return float64(0)
			}
			n := toNumeric(args[0])
			if b, ok := n.(*big.Int); ok {
				f, _ := new(big.Float).SetInt(b).Float64()
				return f
			}
			return n
		},
		"Number.isFinite": func(_ any, args []any) any {
			f, ok := arg(args, 0).(float64)
			return ok && !math.IsNaN(f) && !math.IsInf(f, 0)
		},
		"Number.isNaN": func(_ any, args []any) any {
			f, ok := arg(args, 0).(float64)
			return ok && math.IsNaN(f)
		},
		"parseFloat":                     jsParseFloat,
		"parseInt":                       jsParseInt,
		"Number.prototype.toExponential": numberToExponential,
		"Number.prototype.toFixed":       numberToFixed,
		"Number.prototype.toPrecision":   numberToPrecision,
		"Number.prototype.toString":      numberToString,
		"Object": func(_ any, args []any) any {
			v := arg(args, 0)
			if jsvalue.IsNullish(v) {
				return NewJSObject()
			}
			if isObject(v) {
				return v
			}
			throw()
			return nil
		},
		"Object.entries": func(_ any, args []any) any {
			v := arg(args, 0)
			var out []any
			for _, k := range objectKeys(v) {
				value, _ := getProperty(v, k)
				out = append(out, &JSArray{Elements: []any{k, value}})
			}
			return &JSArray{Elements: append([]any{}, out...)}
		},
		"Object.keys": func(_ any, args []any) any {
			var out []any
			for _, k := range objectKeys(arg(args, 0)) {
				out = append(out, k)
			}
			return &JSArray{Elements: append([]any{}, out...)}
		},
		"Object.values": func(_ any, args []any) any {
			v := arg(args, 0)
			var out []any
			for _, k := range objectKeys(v) {
				value, _ := getProperty(v, k)
				out = append(out, value)
			}
			return &JSArray{Elements: append([]any{}, out...)}
		},
		"Object.is":           func(_ any, args []any) any { return sameValue(arg(args, 0), arg(args, 1)) },
		"Object.isExtensible": func(_ any, args []any) any { return isObject(arg(args, 0)) },
		"Object.isFrozen": func(_ any, args []any) any {
			v := arg(args, 0)
			if !isObject(v) {
				return true
			}
			return false
		},
		"Object.isSealed": func(_ any, args []any) any { return !isObject(arg(args, 0)) },
		"RegExp":          func(_ any, args []any) any { return constructRegExp(args, false) },
		"String": func(_ any, args []any) any {
			if len(args) == 0 {
				return ""
			}
			return ToJSString(args[0])
		},
		"String.fromCharCode": func(_ any, args []any) any {
			units := make([]uint16, len(args))
			for i, a := range args {
				units[i] = uint16(toUint32(ToJSNumber(a)))
			}
			return fromUnits(units)
		},
		"String.fromCodePoint": func(_ any, args []any) any {
			var units []uint16
			for _, a := range args {
				f := ToJSNumber(a)
				if f != math.Trunc(f) || f < 0 || f > 0x10FFFF {
					throw()
				}
				r := rune(f)
				if r >= 0x10000 {
					r1, r2 := utf16.EncodeRune(r)
					units = append(units, uint16(r1), uint16(r2))
				} else {
					units = append(units, uint16(r))
				}
			}
			return fromUnits(units)
		},
		"String.raw": func(_ any, args []any) any {
			strs, ok := arg(args, 0).(*JSObject)
			if !ok {
				throw()
			}
			rawValue, _ := strs.Get("raw")
			raw, ok := rawValue.(*JSArray)
			if !ok {
				throw()
			}
			var parts []string
			for _, r := range raw.Elements {
				parts = append(parts, ToJSString(r))
			}
			return stringRaw(parts, args[1:])
		},
		"String.prototype.at": stringMethod(func(s []uint16, args []any) any {
			i := toIntegerOrInfinity(arg(args, 0))
			if i < 0 {
				i += float64(len(s))
			}
			if i < 0 || i >= float64(len(s)) {
				return jsvalue.Undefined
			}
			return fromUnits(s[int(i) : int(i)+1])
		}),
		"String.prototype.charAt": stringMethod(func(s []uint16, args []any) any {
			i := toIntegerOrInfinity(arg(args, 0))
			if i < 0 || i >= float64(len(s)) {
				return ""
			}
			return fromUnits(s[int(i) : int(i)+1])
		}),
		"String.prototype.charCodeAt": stringMethod(func(s []uint16, args []any) any {
			i := toIntegerOrInfinity(arg(args, 0))
			if i < 0 || i >= float64(len(s)) {
				return math.NaN()
			}
			return float64(s[int(i)])
		}),
		"String.prototype.codePointAt": stringMethod(func(s []uint16, args []any) any {
			i := toIntegerOrInfinity(arg(args, 0))
			if i < 0 || i >= float64(len(s)) {
				return jsvalue.Undefined
			}
			k := int(i)
			if s[k] >= 0xD800 && s[k] <= 0xDBFF && k+1 < len(s) && s[k+1] >= 0xDC00 && s[k+1] <= 0xDFFF {
				return float64(utf16.DecodeRune(rune(s[k]), rune(s[k+1])))
			}
			return float64(s[k])
		}),
		"String.prototype.concat": stringMethod(func(s []uint16, args []any) any {
			out := fromUnits(s)
			for _, a := range args {
				out += ToJSString(a)
			}
			return out
		}),
		"String.prototype.endsWith": stringMethod(func(s []uint16, args []any) any {
			search := searchArg(args)
			end := relativeEnd(arg(args, 1), len(s))
			start := end - len(search)
			return start >= 0 && indexOfUnits(s[:end], search, start) == start
		}),
		"String.prototype.includes": stringMethod(func(s []uint16, args []any) any {
			search := searchArg(args)
			return indexOfUnits(s, search, clampPosition(arg(args, 1), len(s))) >= 0
		}),
		"String.prototype.indexOf": stringMethod(func(s []uint16, args []any) any {
			search := toUnits(ToJSString(arg(args, 0)))
			return float64(indexOfUnits(s, search, clampPosition(arg(args, 1), len(s))))
		}),
		"String.prototype.lastIndexOf": stringMethod(func(s []uint16, args []any) any {
			search := toUnits(ToJSString(arg(args, 0)))
			pos := math.Inf(1)
			if n := ToJSNumber(arg(args, 1)); !math.IsNaN(n) {
				pos = math.Trunc(n)
			}
			start := int(math.Min(math.Max(pos, 0), float64(len(s))))
			for i := start; i >= 0; i-- {
				if i+len(search) <= len(s) && indexOfUnits(s, search, i) == i {
					return float64(i)
				}
			}
			return float64(-1)
		}),
		"String.prototype.normalize": stringMethod(func(s []uint16, args []any) any {
			form := "NFC"
			if !isUndefined(arg(args, 0)) {
				form = ToJSString(arg(args, 0))
			}
			str := fromUnits(s)
			switch form {
			case "NFC":
				return norm.NFC.String(str)
			case "NFD":
				return norm.NFD.String(str)
			case "NFKC":
				return norm.NFKC.String(str)
			case "NFKD":
				return norm.NFKD.String(str)
			}
			throw()
			return nil
		}),
		"String.prototype.padEnd":   stringMethod(func(s []uint16, args []any) any { return padString(s, args, false) }),
		"String.prototype.padStart": stringMethod(func(s []uint16, args []any) any { return padString(s, args, true) }),
		"String.prototype.slice": stringMethod(func(s []uint16, args []any) any {
			start := relativeIndex(arg(args, 0), len(s), 0)
			end := relativeIndex(arg(args, 1), len(s), len(s))
			if end < start {
				return ""
			}
			return fromUnits(s[start:end])
		}),
		"String.prototype.startsWith": stringMethod(func(s []uint16, args []any) any {
			search := searchArg(args)
			start := clampPosition(arg(args, 1), len(s))
			return start+len(search) <= len(s) && indexOfUnits(s, search, start) == start
		}),
		"String.prototype.substr": stringMethod(func(s []uint16, args []any) any {
			start := relativeIndex(arg(args, 0), len(s), 0)
			length := float64(len(s) - start)
			if !isUndefined(arg(args, 1)) {
				length = math.Min(math.Max(toIntegerOrInfinity(arg(args, 1)), 0), length)
			}
			if length <= 0 {
				return ""
			}
			return fromUnits(s[start : start+int(length)])
		}),
		"String.prototype.substring": stringMethod(func(s []uint16, args []any) any {
			start := clampPosition(arg(args, 0), len(s))
			end := len(s)
			if !isUndefined(arg(args, 1)) {
				end = clampPosition(arg(args, 1), len(s))
			}
			if start > end {
				start, end = end, start
			}
			return fromUnits(s[start:end])
		}),
		"String.prototype.toLowerCase": stringMethod(func(s []uint16, _ []any) any { return strings.ToLower(fromUnits(s)) }),
		"String.prototype.toUpperCase": stringMethod(func(s []uint16, _ []any) any { return toUpper(fromUnits(s)) }),
		"String.prototype.toString": func(this any, _ []any) any {
			s, ok := this.(string)
			if !ok {
				throw()
			}
			return s
		},
		"String.prototype.trim":      stringMethod(func(s []uint16, _ []any) any { return trimUnits(s, true, true) }),
		"String.prototype.trimEnd":   stringMethod(func(s []uint16, _ []any) any { return trimUnits(s, false, true) }),
		"String.prototype.trimRight": stringMethod(func(s []uint16, _ []any) any { return trimUnits(s, false, true) }),
		"String.prototype.trimStart": stringMethod(func(s []uint16, _ []any) any { return trimUnits(s, true, false) }),
		"String.prototype.trimLeft":  stringMethod(func(s []uint16, _ []any) any { return trimUnits(s, true, false) }),
		"Math.abs":                   numberFunc(math.Abs),
		"Math.acos":                  numberFunc(math.Acos),
		"Math.acosh":                 numberFunc(math.Acosh),
		"Math.asin":                  numberFunc(math.Asin),
		"Math.asinh":                 numberFunc(math.Asinh),
		"Math.atan":                  numberFunc(math.Atan),
		"Math.atanh":                 numberFunc(math.Atanh),
		"Math.atan2": func(_ any, args []any) any {
			return math.Atan2(ToJSNumber(arg(args, 0)), ToJSNumber(arg(args, 1)))
		},
		"Math.cbrt":  numberFunc(math.Cbrt),
		"Math.ceil":  numberFunc(math.Ceil),
		"Math.clz32": func(_ any, args []any) any { return float64(clz32(toUint32(ToJSNumber(arg(args, 0))))) },
		"Math.cos":   numberFunc(math.Cos),
		"Math.cosh":  numberFunc(math.Cosh),
		"Math.exp":   numberFunc(math.Exp),
		"Math.expm1": numberFunc(math.Expm1),
		"Math.floor": numberFunc(math.Floor),
		"Math.fround": numberFunc(func(x float64) float64 {
			return float64(float32(x))
		}),
		"Math.hypot": mathHypot,
		"Math.imul": func(_ any, args []any) any {
			return float64(toInt32(ToJSNumber(arg(args, 0))) * toInt32(ToJSNumber(arg(args, 1))))
		},
		"Math.log":   numberFunc(math.Log),
		"Math.log1p": numberFunc(math.Log1p),
		"Math.log10": numberFunc(math.Log10),
		"Math.log2":  numberFunc(math.Log2),
		"Math.max":   mathMax,
		"Math.min":   mathMin,
		"Math.pow": func(_ any, args []any) any {
			return jsPow(ToJSNumber(arg(args, 0)), ToJSNumber(arg(args, 1)))
		},
		"Math.round": numberFunc(jsRound),
		"Math.sign": numberFunc(func(x float64) float64 {
			switch {
			case math.IsNaN(x) || x == 0:
				return x
			case x > 0:
				return 1
			}
			return -1
		}),
		"Math.sin":   numberFunc(math.Sin),
		"Math.sinh":  numberFunc(math.Sinh),
		"Math.sqrt":  numberFunc(math.Sqrt),
		"Math.tan":   numberFunc(math.Tan),
		"Math.tanh":  numberFunc(math.Tanh),
		"Math.trunc": numberFunc(math.Trunc),
	}
}

func clz32(x uint32) int {
	n := 0
	for i := 31; i >= 0; i-- {
		if x&(1<<uint(i)) != 0 {
			break
		}
		n++
	}
	return n
}

func clampPosition(v any, length int) int {
	f := toIntegerOrInfinity(v)
	return int(math.Min(math.Max(f, 0), float64(length)))
}

func relativeEnd(v any, length int) int {
	if isUndefined(v) {
		return length
	}
	return clampPosition(v, length)
}

// toUpper is String.prototype.toUpperCase, with the special casing of ß.
func toUpper(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == 'ß' {
			b.WriteString("SS")
			continue
		}
		b.WriteRune(unicode.ToUpper(r))
	}
	return b.String()
}
