package jsxastutils

import (
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// The values that GetPropValue and GetLiteralPropValue return are
// JavaScript values:
//
//   - undefined is jsvalue.Undefined and null is nil; booleans are bool,
//     numbers float64, strings string and BigInts *big.Int;
//   - a regular expression literal's value is *jsvalue.RegExp;
//   - objects are *Object, arrays *Array;
//   - a function or arrow function expression gives a *Function, which
//     jsx-ast-utils represents as a function that returns the node;
//   - the identifiers Array, Date, Math, Number, Object and String give a
//     Builtin.

// Object is a JavaScript object with string keys.
type Object struct {
	keys   []string
	values map[string]any
}

// NewObject returns an empty object.
func NewObject() *Object {
	return &Object{values: map[string]any{}}
}

// Set sets a property.
func (o *Object) Set(key string, value any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// Get returns a property.
func (o *Object) Get(key string) (any, bool) {
	v, ok := o.values[key]
	return v, ok
}

// Keys returns the keys in JavaScript's property order: integer keys in
// ascending order, then the other keys in insertion order.
func (o *Object) Keys() []string {
	var ints, others []string
	for _, k := range o.keys {
		if isArrayIndex(k) {
			ints = append(ints, k)
		} else {
			others = append(others, k)
		}
	}
	sort.Slice(ints, func(i, j int) bool {
		a, _ := strconv.ParseUint(ints[i], 10, 32)
		b, _ := strconv.ParseUint(ints[j], 10, 32)
		return a < b
	})
	return append(ints, others...)
}

func isArrayIndex(k string) bool {
	if k == "" || (len(k) > 1 && k[0] == '0') {
		return false
	}
	n, err := strconv.ParseUint(k, 10, 32)
	return err == nil && n < math.MaxUint32
}

// Array is a JavaScript array.
type Array struct {
	Elements []any
}

// Function is the function jsx-ast-utils returns for a function or arrow
// function expression: one that returns the node.
type Function struct {
	Node ast.Node
}

// functionSource is the source text of that function in jsx-ast-utils
// 3.3.5 (lib/values/expressions/FunctionExpression.js), which is its
// String() value.
const functionSource = "function () {\n    return value;\n  }"

// Builtin is one of the global objects that jsx-ast-utils gives for an
// identifier: Array, Date, Math, Number, Object or String.
type Builtin string

// TypeOf returns the result of JavaScript's typeof operator.
func TypeOf(v any) string {
	switch x := v.(type) {
	case *Function:
		return "function"
	case Builtin:
		if x == "Math" {
			return "object"
		}
		return "function"
	case *Object, *Array, *jsvalue.RegExp:
		return "object"
	}
	return jsvalue.TypeOf(v)
}

// Truthy converts a value to a boolean as JavaScript does.
func Truthy(v any) bool {
	switch x := v.(type) {
	case nil, jsvalue.UndefinedType:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && !math.IsNaN(x)
	case string:
		return x != ""
	case *big.Int:
		return x.Sign() != 0
	}
	return true
}

// ToString converts a value to a string as JavaScript's String() does.
func ToString(v any) string {
	switch x := v.(type) {
	case *Object:
		return "[object Object]"
	case *Array:
		parts := make([]string, len(x.Elements))
		for i, e := range x.Elements {
			if !jsvalue.IsNullish(e) {
				parts[i] = ToString(e)
			}
		}
		return strings.Join(parts, ",")
	case *Function:
		return functionSource
	case Builtin:
		if x == "Math" {
			return "[object Math]"
		}
		return "function " + string(x) + "() { [native code] }"
	case *jsvalue.RegExp:
		return "/" + x.Pattern + "/" + x.Flags
	}
	return jsvalue.ToString(v)
}

func isObject(v any) bool {
	switch v.(type) {
	case *Object, *Array, *Function, Builtin, *jsvalue.RegExp:
		return true
	}
	return false
}

// toPrimitive converts objects to their primitive value (their string);
// other values are returned as they are.
func toPrimitive(v any) any {
	if isObject(v) {
		return ToString(v)
	}
	return v
}

// ToNumber converts a value to a number as JavaScript's Number() does. A
// BigInt converts to its value (where JavaScript's unary plus throws).
func ToNumber(v any) float64 {
	v = toPrimitive(v)
	switch x := v.(type) {
	case *big.Int:
		f, _ := new(big.Float).SetInt(x).Float64()
		return f
	}
	return jsvalue.ToNumber(v)
}

func toInt32(v any) int32 {
	return int32(toUint32(v))
}

func toUint32(v any) uint32 {
	f := ToNumber(v)
	if math.IsNaN(f) || math.IsInf(f, 0) {
		return 0
	}
	f = math.Trunc(f)
	f = math.Mod(f, 4294967296)
	if f < 0 {
		f += 4294967296
	}
	return uint32(f)
}

// StrictEquals is JavaScript's ===.
func StrictEquals(a, b any) bool {
	switch x := a.(type) {
	case float64:
		y, ok := b.(float64)
		return ok && x == y
	case *big.Int:
		y, ok := b.(*big.Int)
		return ok && x.Cmp(y) == 0
	case *Object, *Array, *Function, *jsvalue.RegExp:
		return a == b
	case Builtin:
		y, ok := b.(Builtin)
		return ok && x == y
	case string:
		y, ok := b.(string)
		return ok && x == y
	case bool:
		y, ok := b.(bool)
		return ok && x == y
	case nil:
		return b == nil
	case jsvalue.UndefinedType:
		return b == jsvalue.Undefined
	}
	return false
}

// LooseEquals is JavaScript's ==.
func LooseEquals(a, b any) bool {
	if sameType(a, b) {
		return StrictEquals(a, b)
	}
	if jsvalue.IsNullish(a) || jsvalue.IsNullish(b) {
		return jsvalue.IsNullish(a) && jsvalue.IsNullish(b)
	}
	if ba, ok := a.(bool); ok {
		return LooseEquals(boolNumber(ba), b)
	}
	if bb, ok := b.(bool); ok {
		return LooseEquals(a, boolNumber(bb))
	}
	if isObject(a) && !isObject(b) {
		return LooseEquals(toPrimitive(a), b)
	}
	if isObject(b) && !isObject(a) {
		return LooseEquals(a, toPrimitive(b))
	}
	if isObject(a) && isObject(b) {
		return a == b
	}
	ba, aBig := a.(*big.Int)
	bb, bBig := b.(*big.Int)
	switch {
	case aBig && bBig:
		return ba.Cmp(bb) == 0
	case aBig:
		return bigEqualsNumber(ba, ToNumber(b))
	case bBig:
		return bigEqualsNumber(bb, ToNumber(a))
	}
	return ToNumber(a) == ToNumber(b)
}

func sameType(a, b any) bool {
	switch a.(type) {
	case float64:
		_, ok := b.(float64)
		return ok
	case string:
		_, ok := b.(string)
		return ok
	case bool:
		_, ok := b.(bool)
		return ok
	case *big.Int:
		_, ok := b.(*big.Int)
		return ok
	case nil:
		return b == nil
	case jsvalue.UndefinedType:
		return b == jsvalue.Undefined
	}
	return false
}

func bigEqualsNumber(x *big.Int, f float64) bool {
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
		return false
	}
	y, _ := new(big.Float).SetFloat64(f).Int(nil)
	return x.Cmp(y) == 0
}

func boolNumber(b bool) float64 {
	if b {
		return 1
	}
	return 0
}

// less is JavaScript's abstract relational comparison a < b. The second
// result is false when the result is undefined (NaN).
func less(a, b any) (bool, bool) {
	pa, pb := toPrimitive(a), toPrimitive(b)
	sa, aString := pa.(string)
	sb, bString := pb.(string)
	if aString && bString {
		return jsvalue.CompareUTF16(sa, sb) < 0, true
	}
	na, nb := ToNumber(pa), ToNumber(pb)
	if math.IsNaN(na) || math.IsNaN(nb) {
		return false, false
	}
	return na < nb, true
}

// add is JavaScript's binary +.
func add(a, b any) any {
	pa, pb := toPrimitive(a), toPrimitive(b)
	_, aString := pa.(string)
	_, bString := pb.(string)
	if aString || bString {
		return ToString(pa) + ToString(pb)
	}
	if x, ok := pa.(*big.Int); ok {
		if y, ok := pb.(*big.Int); ok {
			return new(big.Int).Add(x, y)
		}
	}
	return ToNumber(pa) + ToNumber(pb)
}

// prototypeKeys are the properties that objects inherit from
// Object.prototype, which the in operator finds.
var prototypeKeys = map[string]bool{
	"constructor": true, "__defineGetter__": true, "__defineSetter__": true, "hasOwnProperty": true,
	"__lookupGetter__": true, "__lookupSetter__": true, "isPrototypeOf": true, "propertyIsEnumerable": true,
	"toString": true, "valueOf": true, "__proto__": true, "toLocaleString": true,
}

var arrayPrototypeKeys = map[string]bool{
	"length": true, "at": true, "concat": true, "copyWithin": true, "fill": true, "find": true, "findIndex": true,
	"findLast": true, "findLastIndex": true, "lastIndexOf": true, "pop": true, "push": true, "reverse": true,
	"shift": true, "unshift": true, "slice": true, "sort": true, "splice": true, "includes": true, "indexOf": true,
	"join": true, "keys": true, "entries": true, "values": true, "forEach": true, "filter": true, "flat": true,
	"flatMap": true, "map": true, "every": true, "some": true, "reduce": true, "reduceRight": true,
	"toReversed": true, "toSorted": true, "toSpliced": true, "with": true,
}

var functionPrototypeKeys = map[string]bool{
	"length": true, "name": true, "arguments": true, "caller": true, "apply": true, "bind": true, "call": true,
}

// in is JavaScript's in operator; it gives false where JavaScript throws
// (a right operand that is not an object), as jsx-ast-utils catches the
// error.
func in(a, b any) bool {
	key := ToString(a)
	if prototypeKeys[key] && isObject(b) {
		return true
	}
	switch x := b.(type) {
	case *Object:
		_, ok := x.values[key]
		return ok
	case *Array:
		if arrayPrototypeKeys[key] {
			return true
		}
		if isArrayIndex(key) {
			n, _ := strconv.Atoi(key)
			return n < len(x.Elements)
		}
	case *Function:
		return functionPrototypeKeys[key] || key == "prototype"
	case Builtin:
		if x == "Math" {
			return mathKeys[key]
		}
		return functionPrototypeKeys[key] || key == "prototype"
	case *jsvalue.RegExp:
		return key == "lastIndex"
	}
	return false
}

var mathKeys = map[string]bool{
	"abs": true, "acos": true, "acosh": true, "asin": true, "asinh": true, "atan": true, "atanh": true, "atan2": true,
	"ceil": true, "cbrt": true, "expm1": true, "clz32": true, "cos": true, "cosh": true, "exp": true, "floor": true,
	"fround": true, "hypot": true, "imul": true, "log": true, "log1p": true, "log2": true, "log10": true, "max": true,
	"min": true, "pow": true, "random": true, "round": true, "sign": true, "sin": true, "sinh": true, "sqrt": true,
	"tan": true, "tanh": true, "trunc": true, "E": true, "LN10": true, "LN2": true, "LOG10E": true, "LOG2E": true,
	"PI": true, "SQRT1_2": true, "SQRT2": true, "f16round": true, "sumPrecise": true,
}

// instanceOf is JavaScript's instanceof for the values jsx-ast-utils
// gives; jsx-ast-utils gives false when the right operand is not a
// function.
func instanceOf(a, b any) bool {
	if TypeOf(b) != "function" {
		return false
	}
	builtin, ok := b.(Builtin)
	if !ok {
		return false
	}
	switch builtin {
	case "Object":
		return isObject(a)
	case "Array":
		_, isArray := a.(*Array)
		return isArray
	}
	return false
}
