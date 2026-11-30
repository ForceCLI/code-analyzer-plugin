package astutils

// This file ports getStaticValue, getStringIfConstant and their helpers
// from @eslint-community/eslint-utils 4.10.1 (MIT License, Copyright (c)
// 2018 Toru Nagashima). Upstream evaluates expressions with the JavaScript
// engine that runs ESLint; this port evaluates them with a model of the
// values involved:
//
//   - undefined is jsvalue.Undefined, null is nil, and booleans, numbers
//     (float64), strings and bigints (*big.Int) are Go values;
//   - arrays are *JSArray, plain objects *JSObject, and builtin objects and
//     functions (Math, Math.max, String.prototype.slice) JSBuiltin, with
//     their properties from eslint_utils_builtins_gen.go.
//
// Upstream calls the functions in its callAllowed list. This port
// implements the following of them: Array.isArray, Array.of, the Array
// methods at, concat, flat, includes, indexOf, join, lastIndexOf, slice and
// toString, BigInt, Boolean, decodeURI, decodeURIComponent, encodeURI,
// encodeURIComponent, escape, unescape, isFinite, isNaN, every Math
// function but random, f16round and sumPrecise, Number, Number.isFinite,
// Number.isNaN, parseFloat, parseInt, the Number methods toExponential,
// toFixed, toPrecision and toString (radix 10, and other radices for
// integers), Object.entries, Object.is, Object.isExtensible,
// Object.isFrozen, Object.isSealed, Object.keys, Object.values, String,
// String.fromCharCode, String.fromCodePoint, String.raw, the String
// methods of the list, and RegExp, called or with new (a pattern is
// validated with engines/regex/jsregex). The others (the array methods
// that take a callback or return an iterator, Date, Date.parse, Map, Set,
// Symbol.for, Symbol.keyFor, isPrototypeOf, Object with a primitive
// argument) and the other new expressions make the value unknown, as do
// getters, symbols and objects with their own toString, valueOf or
// __proto__.

import (
	"math"
	"math/big"
	"sort"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/scope"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// StaticValue is the value of an expression that GetStaticValue could
// evaluate. Optional is true when an optional chain short-circuited.
type StaticValue struct {
	Value    any
	Optional bool
}

// JSArray is a JavaScript array. Holes of sparse arrays are Hole.
type JSArray struct {
	Elements []any
}

type holeType struct{}

// Hole is an element of a sparse array that is not present.
var Hole = holeType{}

func unhole(v any) any {
	if v == Hole {
		return jsvalue.Undefined
	}
	return v
}

// JSObject is a plain JavaScript object, with its own properties.
type JSObject struct {
	keys   []string
	values map[string]any
}

// NewJSObject returns an empty object.
func NewJSObject() *JSObject {
	return &JSObject{values: map[string]any{}}
}

// Set sets a property.
func (o *JSObject) Set(key string, value any) {
	if _, ok := o.values[key]; !ok {
		o.keys = append(o.keys, key)
	}
	o.values[key] = value
}

// Get returns an own property.
func (o *JSObject) Get(key string) (any, bool) {
	v, ok := o.values[key]
	return v, ok
}

// Keys returns the own property keys in JavaScript's order: integer keys
// in ascending order, then the others in insertion order.
func (o *JSObject) Keys() []string {
	var ints, others []string
	for _, k := range o.keys {
		if isArrayIndex(k) {
			ints = append(ints, k)
		} else {
			others = append(others, k)
		}
	}
	sort.Slice(ints, func(i, j int) bool {
		a, _ := strconv.ParseUint(ints[i], 10, 64)
		b, _ := strconv.ParseUint(ints[j], 10, 64)
		return a < b
	})
	return append(ints, others...)
}

func isArrayIndex(k string) bool {
	if k == "" || (len(k) > 1 && k[0] == '0') {
		return false
	}
	n, err := strconv.ParseUint(k, 10, 64)
	return err == nil && n < 1<<32-1
}

// JSRegExp is a regular expression object.
type JSRegExp struct {
	Source, Flags string
}

var regExpFlagGetters = map[string]byte{"dotAll": 's', "global": 'g', "hasIndices": 'd', "ignoreCase": 'i', "multiline": 'm', "sticky": 'y', "unicode": 'u', "unicodeSets": 'v'}

// sortedFlags returns the flags in the order of RegExp.prototype.flags.
func (r *JSRegExp) sortedFlags() string {
	var b strings.Builder
	for _, f := range "dgimsuvy" {
		if strings.ContainsRune(r.Flags, f) {
			b.WriteRune(f)
		}
	}
	return b.String()
}

// JSBuiltin is a builtin object or function, named as in
// eslint_utils_builtins_gen.go.
type JSBuiltin struct {
	Name string
}

// IsFunction reports whether the builtin is a function.
func (b JSBuiltin) IsFunction() bool {
	o := builtinObjects[b.Name]
	return o != nil && o.Function
}

type builtinKind int

const (
	builtinRef builtinKind = iota + 1
	builtinNumber
	builtinString
	builtinBool
	builtinUndefined
	builtinNull
	builtinGetter
	builtinOther
)

type builtinValue struct {
	Kind builtinKind
	Ref  string
	Num  float64
	Str  string
	Bool bool
}

type builtinObject struct {
	Function     bool
	Proto        string
	FunctionName string
	Props        map[string]builtinValue
}

// jsThrow is raised for what would throw in JavaScript, or cannot be
// evaluated by this port. GetStaticValue recovers it and returns nil, as
// upstream catches errors.
type jsThrow struct{}

func throw() { panic(jsThrow{}) }

// GetStaticValue returns the value of node when it can be determined
// without running the code, or nil. With initialScope, identifiers of
// constants and builtin globals are resolved.
func GetStaticValue(node ast.Node, initialScope *scope.Scope) (result *StaticValue) {
	defer func() {
		if r := recover(); r != nil {
			if _, ok := r.(jsThrow); !ok {
				panic(r)
			}
			result = nil
		}
	}()
	return getStaticValueR(node, initialScope)
}

// GetStringIfConstant returns the string value of node when it is
// constant: String() of its static value, or the text of a regular
// expression or bigint literal.
func GetStringIfConstant(node ast.Node, initialScope *scope.Scope) (string, bool) {
	if lit, ok := node.(*ast.Literal); ok && lit.Value == nil {
		if lit.Regex != nil {
			return "/" + lit.Regex.Pattern + "/" + lit.Regex.Flags, true
		}
		if lit.Bigint != "" {
			return lit.Bigint, true
		}
	}
	evaluated := GetStaticValue(node, initialScope)
	if evaluated == nil {
		return "", false
	}
	s, ok := tryToString(evaluated.Value)
	return s, ok
}

func tryToString(v any) (s string, ok bool) {
	defer func() {
		if r := recover(); r != nil {
			if _, isThrow := r.(jsThrow); !isThrow {
				panic(r)
			}
			ok = false
		}
	}()
	return ToJSString(v), true
}

func isNil(n ast.Node) bool { return n == nil }

func getStaticValueR(node ast.Node, initialScope *scope.Scope) *StaticValue {
	if isNil(node) {
		return nil
	}
	switch n := node.(type) {
	case *ast.ArrayExpression:
		elements := getElementValues(n.Elements, initialScope)
		if elements == nil {
			return nil
		}
		return &StaticValue{Value: &JSArray{Elements: elements}}
	case *ast.AssignmentExpression:
		if n.Operator == "=" {
			return getStaticValueR(n.Right, initialScope)
		}
		return nil
	case *ast.BinaryExpression:
		if n.Operator == "in" || n.Operator == "instanceof" {
			return nil
		}
		left := getStaticValueR(n.Left, initialScope)
		right := getStaticValueR(n.Right, initialScope)
		if left == nil || right == nil {
			return nil
		}
		v, ok := binaryOperation(n.Operator, left.Value, right.Value)
		if !ok {
			return nil
		}
		return &StaticValue{Value: v}
	case *ast.CallExpression:
		return staticCall(n, initialScope)
	case *ast.ConditionalExpression:
		test := getStaticValueR(n.Test, initialScope)
		if test == nil {
			return nil
		}
		if Truthy(test.Value) {
			return getStaticValueR(n.Consequent, initialScope)
		}
		return getStaticValueR(n.Alternate, initialScope)
	case *ast.ExpressionStatement:
		return getStaticValueR(n.Expression, initialScope)
	case *ast.Identifier:
		return staticIdentifier(n, initialScope)
	case *ast.Literal:
		if n.Regex != nil {
			return &StaticValue{Value: &JSRegExp{Source: n.Regex.Pattern, Flags: n.Regex.Flags}}
		}
		if n.Bigint != "" && n.Value == nil {
			return nil
		}
		return &StaticValue{Value: n.Value}
	case *ast.LogicalExpression:
		left := getStaticValueR(n.Left, initialScope)
		if left == nil {
			return nil
		}
		if (n.Operator == "||" && Truthy(left.Value)) || (n.Operator == "&&" && !Truthy(left.Value)) ||
			(n.Operator == "??" && !jsvalue.IsNullish(left.Value)) {
			return left
		}
		return getStaticValueR(n.Right, initialScope)
	case *ast.MemberExpression:
		if n.Property.Type() == "PrivateIdentifier" {
			return nil
		}
		object := getStaticValueR(n.Object, initialScope)
		if object == nil {
			return nil
		}
		if jsvalue.IsNullish(object.Value) && (object.Optional || n.Optional) {
			return &StaticValue{Value: jsvalue.Undefined, Optional: true}
		}
		property := getStaticPropertyNameValue(n, initialScope)
		if property == nil {
			return nil
		}
		v, ok := getProperty(object.Value, propertyKey(property.Value))
		if !ok {
			return nil
		}
		return &StaticValue{Value: v}
	case *ast.ChainExpression:
		expression := getStaticValueR(n.Expression, initialScope)
		if expression == nil {
			return nil
		}
		return &StaticValue{Value: expression.Value}
	case *ast.NewExpression:
		// Of the constructors, only RegExp is modeled.
		callee := getStaticValueR(n.Callee, initialScope)
		args := getElementValues(n.Arguments, initialScope)
		if callee == nil || args == nil {
			return nil
		}
		if b, ok := callee.Value.(JSBuiltin); ok && b.Name == "RegExp" {
			return &StaticValue{Value: constructRegExp(args, true)}
		}
		return nil
	case *ast.ObjectExpression:
		object := NewJSObject()
		for _, p := range n.Properties {
			switch prop := p.(type) {
			case *ast.Property:
				if prop.Kind != "init" {
					return nil
				}
				key := getStaticPropertyNameValue(prop, initialScope)
				value := getStaticValueR(prop.Value, initialScope)
				if key == nil || value == nil {
					return nil
				}
				k := propertyKey(key.Value)
				if k == "__proto__" {
					return nil
				}
				object.Set(k, value.Value)
			case *ast.SpreadElement:
				argument := getStaticValueR(prop.Argument, initialScope)
				if argument == nil {
					return nil
				}
				assign(object, argument.Value)
			default:
				return nil
			}
		}
		return &StaticValue{Value: object}
	case *ast.SequenceExpression:
		return getStaticValueR(n.Expressions[len(n.Expressions)-1], initialScope)
	case *ast.TaggedTemplateExpression:
		tag := getStaticValueR(n.Tag, initialScope)
		quasi, ok := n.Quasi.(*ast.TemplateLiteral)
		if !ok {
			return nil
		}
		expressions := getElementValues(quasi.Expressions, initialScope)
		if tag == nil || expressions == nil {
			return nil
		}
		if b, ok := tag.Value.(JSBuiltin); ok && b.Name == "String.raw" {
			var raw []string
			for _, q := range quasi.Quasis {
				raw = append(raw, q.(*ast.TemplateElement).Value.Raw)
			}
			return &StaticValue{Value: stringRaw(raw, expressions)}
		}
		return nil
	case *ast.TemplateLiteral:
		expressions := getElementValues(n.Expressions, initialScope)
		if expressions == nil {
			return nil
		}
		cooked := func(i int) string {
			c := n.Quasis[i].(*ast.TemplateElement).Value.Cooked
			if c == nil {
				return "undefined"
			}
			return *c
		}
		var b strings.Builder
		b.WriteString(cooked(0))
		for i, e := range expressions {
			b.WriteString(ToJSString(e))
			b.WriteString(cooked(i + 1))
		}
		return &StaticValue{Value: b.String()}
	case *ast.UnaryExpression:
		if n.Operator == "delete" {
			return nil
		}
		if n.Operator == "void" {
			return &StaticValue{Value: jsvalue.Undefined}
		}
		arg := getStaticValueR(n.Argument, initialScope)
		if arg == nil {
			return nil
		}
		switch n.Operator {
		case "-":
			if b, ok := arg.Value.(*big.Int); ok {
				return &StaticValue{Value: new(big.Int).Neg(b)}
			}
			return &StaticValue{Value: -ToJSNumber(arg.Value)}
		case "+":
			return &StaticValue{Value: ToJSNumber(arg.Value)}
		case "!":
			return &StaticValue{Value: !Truthy(arg.Value)}
		case "~":
			if b, ok := arg.Value.(*big.Int); ok {
				return &StaticValue{Value: new(big.Int).Not(b)}
			}
			return &StaticValue{Value: float64(^toInt32(ToJSNumber(arg.Value)))}
		case "typeof":
			return &StaticValue{Value: TypeOf(arg.Value)}
		}
		return nil
	}
	switch node.Type() {
	case "TSAsExpression", "TSSatisfiesExpression", "TSTypeAssertion", "TSNonNullExpression", "TSInstantiationExpression":
		return getStaticValueR(propNode(node, "expression"), initialScope)
	}
	return nil
}

func getElementValues(nodes []ast.Node, initialScope *scope.Scope) []any {
	values := []any{}
	for _, element := range nodes {
		switch e := element.(type) {
		case nil:
			values = append(values, Hole)
		case *ast.SpreadElement:
			argument := getStaticValueR(e.Argument, initialScope)
			if argument == nil {
				return nil
			}
			values = append(values, iterate(argument.Value)...)
		default:
			v := getStaticValueR(element, initialScope)
			if v == nil {
				return nil
			}
			values = append(values, v.Value)
		}
	}
	return values
}

// iterate returns the values of an iterable, or throws.
func iterate(v any) []any {
	switch x := v.(type) {
	case *JSArray:
		out := make([]any, len(x.Elements))
		for i, e := range x.Elements {
			out[i] = unhole(e)
		}
		return out
	case string:
		var out []any
		units := toUnits(x)
		for i := 0; i < len(units); {
			n := 1
			if utf16.IsSurrogate(rune(units[i])) && units[i] < 0xDC00 && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
				n = 2
			}
			out = append(out, fromUnits(units[i:i+n]))
			i += n
		}
		return out
	}
	throw()
	return nil
}

// assign copies the own enumerable properties of source into target, as
// Object.assign does.
func assign(target *JSObject, source any) {
	switch s := source.(type) {
	case *JSObject:
		for _, k := range s.Keys() {
			target.Set(k, s.values[k])
		}
	case *JSArray:
		for i, e := range s.Elements {
			if e != Hole {
				target.Set(strconv.Itoa(i), e)
			}
		}
	case string:
		for i, u := range toUnits(s) {
			target.Set(strconv.Itoa(i), fromUnits([]uint16{u}))
		}
	}
}

func getStaticPropertyNameValue(node ast.Node, initialScope *scope.Scope) *StaticValue {
	var nameNode ast.Node
	computed := false
	switch n := node.(type) {
	case *ast.Property:
		nameNode, computed = n.Key, n.Computed
	case *ast.MemberExpression:
		nameNode, computed = n.Property, n.Computed
	default:
		return nil
	}
	if computed {
		return getStaticValueR(nameNode, initialScope)
	}
	switch k := nameNode.(type) {
	case *ast.Identifier:
		return &StaticValue{Value: k.Name}
	case *ast.Literal:
		return &StaticValue{Value: literalKeyString(k)}
	}
	return nil
}

func propertyKey(v any) string {
	return ToJSString(v)
}

func staticIdentifier(node *ast.Identifier, initialScope *scope.Scope) *StaticValue {
	if initialScope == nil {
		return nil
	}
	variable := FindVariableOfNode(initialScope, node)
	if variable == nil {
		return nil
	}
	if len(variable.Defs) == 0 && builtinGlobalNames[variable.Name] {
		switch variable.Name {
		case "undefined":
			return &StaticValue{Value: jsvalue.Undefined}
		case "NaN":
			return &StaticValue{Value: math.NaN()}
		case "Infinity":
			return &StaticValue{Value: math.Inf(1)}
		case "isPrototypeOf":
			return &StaticValue{Value: JSBuiltin{Name: "Object.prototype.isPrototypeOf"}}
		}
		return &StaticValue{Value: JSBuiltin{Name: variable.Name}}
	}
	if !canBeConsideredConst(variable) {
		return nil
	}
	declarator, ok := variable.Defs[0].Node.(*ast.VariableDeclarator)
	if !ok || declarator.ID.Type() != "Identifier" {
		return nil
	}
	init := getStaticValueR(declarator.Init, initialScope)
	if init != nil {
		switch init.Value.(type) {
		case *JSArray, *JSObject, *JSRegExp:
			if hasMutationInProperty(variable, initialScope) {
				return nil
			}
		case JSBuiltin:
			if !init.Value.(JSBuiltin).IsFunction() && hasMutationInProperty(variable, initialScope) {
				return nil
			}
		}
	}
	return init
}

func canBeConsideredConst(variable *scope.Variable) bool {
	if len(variable.Defs) != 1 {
		return false
	}
	def := variable.Defs[0]
	return def.Parent != nil && def.Type == scope.DefVariable && (def.Kind == "const" || isEffectivelyConst(variable))
}

func isEffectivelyConst(variable *scope.Variable) bool {
	inits, reads := 0, 0
	for _, r := range variable.References {
		if r.Init {
			inits++
		}
		if r.IsReadOnly() {
			reads++
		}
	}
	return inits == 1 && reads+inits == len(variable.References)
}

var mutationArrayMethods = map[string]bool{"copyWithin": true, "fill": true, "pop": true, "push": true, "reverse": true, "shift": true, "sort": true, "splice": true, "unshift": true}

func hasMutationInProperty(variable *scope.Variable, initialScope *scope.Scope) bool {
	for _, ref := range variable.References {
		node := ref.Identifier
		for node != nil && node.GetParent() != nil && node.GetParent().Type() == "MemberExpression" {
			node = node.GetParent()
		}
		if node == nil || node.GetParent() == nil {
			continue
		}
		switch p := node.GetParent().(type) {
		case *ast.AssignmentExpression:
			if p.Left == node {
				return true
			}
		case *ast.UpdateExpression:
			if p.Argument == node {
				return true
			}
		case *ast.CallExpression:
			if p.Callee == node && node.Type() == "MemberExpression" {
				name := getStaticPropertyNameValue(node, initialScope)
				if name != nil {
					if s, ok := name.Value.(string); ok && mutationArrayMethods[s] {
						return true
					}
				}
			}
		}
	}
	return false
}

func staticCall(node *ast.CallExpression, initialScope *scope.Scope) *StaticValue {
	args := getElementValues(node.Arguments, initialScope)
	if args == nil {
		return nil
	}
	if callee, ok := node.Callee.(*ast.MemberExpression); ok {
		if callee.Property.Type() == "PrivateIdentifier" {
			return nil
		}
		object := getStaticValueR(callee.Object, initialScope)
		if object == nil {
			return nil
		}
		if jsvalue.IsNullish(object.Value) && (object.Optional || node.Optional) {
			return &StaticValue{Value: jsvalue.Undefined, Optional: true}
		}
		property := getStaticPropertyNameValue(callee, initialScope)
		if property == nil {
			return nil
		}
		method, ok := getProperty(object.Value, propertyKey(property.Value))
		if !ok {
			return nil
		}
		return callBuiltin(method, object.Value, args)
	}
	callee := getStaticValueR(node.Callee, initialScope)
	if callee == nil {
		return nil
	}
	if jsvalue.IsNullish(callee.Value) && node.Optional {
		return &StaticValue{Value: jsvalue.Undefined, Optional: true}
	}
	return callBuiltin(callee.Value, jsvalue.Undefined, args)
}

var callPassThrough = map[string]bool{"Object.freeze": true, "Object.preventExtensions": true, "Object.seal": true}

func callBuiltin(fn any, this any, args []any) *StaticValue {
	b, ok := fn.(JSBuiltin)
	if !ok {
		return nil
	}
	if callPassThrough[b.Name] {
		if len(args) == 0 {
			return &StaticValue{Value: jsvalue.Undefined}
		}
		return &StaticValue{Value: args[0]}
	}
	impl, ok := allowedCalls[b.Name]
	if !ok {
		return nil
	}
	return &StaticValue{Value: impl(this, args)}
}

// getProperty returns object[key]. ok is false when the value is a getter
// or cannot be determined. It throws for null and undefined.
func getProperty(object any, key string) (any, bool) {
	switch o := object.(type) {
	case nil, jsvalue.UndefinedType:
		throw()
	case string:
		units := toUnits(o)
		if key == "length" {
			return float64(len(units)), true
		}
		if isArrayIndex(key) {
			i, _ := strconv.Atoi(key)
			if i < len(units) {
				return fromUnits(units[i : i+1]), true
			}
		}
		return builtinLookup("String.prototype", key)
	case float64:
		return builtinLookup("Number.prototype", key)
	case bool:
		return builtinLookup("Boolean.prototype", key)
	case *big.Int:
		return builtinLookup("BigInt.prototype", key)
	case *JSArray:
		if key == "length" {
			return float64(len(o.Elements)), true
		}
		if isArrayIndex(key) {
			i, _ := strconv.Atoi(key)
			if i < len(o.Elements) && o.Elements[i] != Hole {
				return o.Elements[i], true
			}
		}
		return builtinLookup("Array.prototype", key)
	case *JSObject:
		if v, ok := o.values[key]; ok {
			return v, true
		}
		return builtinLookup("Object.prototype", key)
	case JSBuiltin:
		return builtinLookup(o.Name, key)
	case *JSRegExp:
		// The getters of upstream's getterAllowed.
		switch key {
		case "lastIndex":
			return float64(0), true
		case "source":
			if o.Source == "" {
				return "(?:)", true
			}
			return o.Source, true
		case "flags":
			return o.sortedFlags(), true
		}
		if f, ok := regExpFlagGetters[key]; ok {
			if key == "unicodeSets" {
				return nil, false
			}
			return strings.IndexByte(o.Flags, f) >= 0, true
		}
		return builtinLookup("RegExp.prototype", key)
	}
	return nil, false
}

// builtinLookup looks up a property of a builtin object along its
// prototype chain. A property that no object of the chain has is
// undefined.
func builtinLookup(name, key string) (any, bool) {
	for name != "" {
		o := builtinObjects[name]
		if o == nil {
			return nil, false
		}
		if p, ok := o.Props[key]; ok {
			switch p.Kind {
			case builtinRef:
				return JSBuiltin{Name: p.Ref}, true
			case builtinNumber:
				return p.Num, true
			case builtinString:
				return p.Str, true
			case builtinBool:
				return p.Bool, true
			case builtinUndefined:
				return jsvalue.Undefined, true
			case builtinNull:
				return nil, true
			}
			return nil, false
		}
		name = o.Proto
	}
	return jsvalue.Undefined, true
}

// Truthy converts a value as JavaScript's Boolean() does.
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

// TypeOf returns the result of typeof for a static value.
func TypeOf(v any) string {
	switch x := v.(type) {
	case JSBuiltin:
		if x.IsFunction() {
			return "function"
		}
		return "object"
	case *JSArray, *JSObject, *JSRegExp:
		return "object"
	}
	return jsvalue.TypeOf(v)
}

// toPrimitive converts an object to a primitive as JavaScript does for
// arithmetic, comparisons and String().
func toPrimitive(v any) any {
	switch x := v.(type) {
	case *JSArray:
		return arrayJoin(x, ",")
	case *JSObject:
		for _, k := range []string{"toString", "valueOf", "__proto__"} {
			if _, ok := x.values[k]; ok {
				throw()
			}
		}
		return "[object Object]"
	case *JSRegExp:
		source, _ := getProperty(x, "source")
		return "/" + source.(string) + "/" + x.sortedFlags()
	case JSBuiltin:
		o := builtinObjects[x.Name]
		if o != nil && o.Function {
			return "function " + o.FunctionName + "() { [native code] }"
		}
		switch x.Name {
		case "Math", "JSON", "Reflect":
			return "[object " + x.Name + "]"
		case "String.prototype", "Array.prototype":
			return ""
		case "Number.prototype":
			return float64(0)
		case "Boolean.prototype":
			return false
		case "Object.prototype":
			return "[object Object]"
		}
		throw()
	}
	return v
}

// ToJSString converts a static value as JavaScript's String() does.
func ToJSString(v any) string {
	switch x := toPrimitive(v).(type) {
	case float64:
		return jsvalue.NumberToString(x)
	case string:
		return x
	default:
		return jsvalue.ToString(x)
	}
}

// ToJSNumber converts a static value as JavaScript's unary + does; it
// throws for bigints.
func ToJSNumber(v any) float64 {
	p := toPrimitive(v)
	if _, ok := p.(*big.Int); ok {
		throw()
	}
	return jsvalue.ToNumber(p)
}

func toNumeric(v any) any {
	p := toPrimitive(v)
	if b, ok := p.(*big.Int); ok {
		return b
	}
	return jsvalue.ToNumber(p)
}

func toInt32(f float64) int32 {
	return int32(toUint32(f))
}

func toUint32(f float64) uint32 {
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

func isObject(v any) bool {
	switch v.(type) {
	case *JSArray, *JSObject, JSBuiltin, *JSRegExp:
		return true
	}
	return false
}

// StrictEqual is JavaScript's ===.
func StrictEqual(a, b any) bool {
	switch x := a.(type) {
	case *big.Int:
		y, ok := b.(*big.Int)
		return ok && x.Cmp(y) == 0
	case *JSArray:
		y, ok := b.(*JSArray)
		return ok && x == y
	case *JSObject:
		y, ok := b.(*JSObject)
		return ok && x == y
	case JSBuiltin:
		y, ok := b.(JSBuiltin)
		return ok && x == y
	case *JSRegExp:
		y, ok := b.(*JSRegExp)
		return ok && x == y
	case jsvalue.UndefinedType:
		return b == jsvalue.Undefined
	}
	return StrictEquals(a, b)
}

// LooseEqual is JavaScript's ==.
func LooseEqual(a, b any) bool {
	if TypeOf(a) == TypeOf(b) && (a == nil) == (b == nil) {
		return StrictEqual(a, b)
	}
	if jsvalue.IsNullish(a) && jsvalue.IsNullish(b) {
		return true
	}
	if jsvalue.IsNullish(a) || jsvalue.IsNullish(b) {
		return false
	}
	switch x := a.(type) {
	case bool:
		return LooseEqual(jsvalue.ToNumber(x), b)
	case float64:
		switch y := b.(type) {
		case string:
			return x == jsvalue.StringToNumber(y)
		case *big.Int:
			return compareBigNumber(y, x) == 0
		}
	case string:
		switch y := b.(type) {
		case float64:
			return jsvalue.StringToNumber(x) == y
		case *big.Int:
			if bx, ok := stringToBigInt(x); ok {
				return bx.Cmp(y) == 0
			}
			return false
		}
	case *big.Int:
		switch b.(type) {
		case float64, string:
			return LooseEqual(b, a)
		}
	}
	if _, ok := b.(bool); ok {
		return LooseEqual(a, jsvalue.ToNumber(b))
	}
	if isObject(a) && !isObject(b) {
		return LooseEqual(toPrimitive(a), b)
	}
	if isObject(b) && !isObject(a) {
		return LooseEqual(a, toPrimitive(b))
	}
	return false
}

// compareBigNumber compares a bigint with a number; it returns 2 when the
// number is NaN.
func compareBigNumber(b *big.Int, f float64) int {
	if math.IsNaN(f) {
		return 2
	}
	if math.IsInf(f, 1) {
		return -1
	}
	if math.IsInf(f, -1) {
		return 1
	}
	return new(big.Float).SetInt(b).Cmp(big.NewFloat(f))
}

func stringToBigInt(s string) (*big.Int, bool) {
	s = jsvalue.Trim(s)
	if s == "" {
		return new(big.Int), true
	}
	base := 10
	if len(s) > 2 && s[0] == '0' {
		switch s[1] {
		case 'x', 'X':
			base = 16
		case 'o', 'O':
			base = 8
		case 'b', 'B':
			base = 2
		}
		if base != 10 {
			s = s[2:]
		}
	}
	if strings.Contains(s, "_") || (base != 10 && strings.ContainsAny(s, "+-")) {
		return nil, false
	}
	n, ok := new(big.Int).SetString(s, base)
	return n, ok
}

// lessThan is the abstract relational comparison a < b; ok is false when
// it is undefined.
func lessThan(a, b any) (result, ok bool) {
	pa, pb := toPrimitive(a), toPrimitive(b)
	sa, aString := pa.(string)
	sb, bString := pb.(string)
	if aString && bString {
		return jsvalue.CompareUTF16(sa, sb) < 0, true
	}
	ba, aBig := pa.(*big.Int)
	bb, bBig := pb.(*big.Int)
	switch {
	case aBig && bBig:
		return ba.Cmp(bb) < 0, true
	case aBig:
		if bString {
			y, ok := stringToBigInt(sb)
			if !ok {
				return false, false
			}
			return ba.Cmp(y) < 0, true
		}
		c := compareBigNumber(ba, jsvalue.ToNumber(pb))
		return c == -1, c != 2
	case bBig:
		if aString {
			x, ok := stringToBigInt(sa)
			if !ok {
				return false, false
			}
			return x.Cmp(bb) < 0, true
		}
		c := compareBigNumber(bb, jsvalue.ToNumber(pa))
		return c == 1, c != 2
	}
	x, y := jsvalue.ToNumber(pa), jsvalue.ToNumber(pb)
	if math.IsNaN(x) || math.IsNaN(y) {
		return false, false
	}
	return x < y, true
}

func jsPow(x, y float64) float64 {
	if math.IsNaN(y) {
		return math.NaN()
	}
	if (x == 1 || x == -1) && math.IsInf(y, 0) {
		return math.NaN()
	}
	return math.Pow(x, y)
}

func binaryOperation(operator string, left, right any) (any, bool) {
	switch operator {
	case "==":
		return LooseEqual(left, right), true
	case "!=":
		return !LooseEqual(left, right), true
	case "===":
		return StrictEqual(left, right), true
	case "!==":
		return !StrictEqual(left, right), true
	case "<":
		r, ok := lessThan(left, right)
		return ok && r, true
	case ">":
		r, ok := lessThan(right, left)
		return ok && r, true
	case "<=":
		r, ok := lessThan(right, left)
		return ok && !r, true
	case ">=":
		r, ok := lessThan(left, right)
		return ok && !r, true
	case "+":
		pl, pr := toPrimitive(left), toPrimitive(right)
		_, ls := pl.(string)
		_, rs := pr.(string)
		if ls || rs {
			return ToJSString(pl) + ToJSString(pr), true
		}
	}
	l, r := toNumeric(left), toNumeric(right)
	lb, lBig := l.(*big.Int)
	rb, rBig := r.(*big.Int)
	if lBig != rBig {
		throw()
	}
	if lBig {
		return bigIntOperation(operator, lb, rb), true
	}
	x, y := l.(float64), r.(float64)
	switch operator {
	case "+":
		return x + y, true
	case "-":
		return x - y, true
	case "*":
		return x * y, true
	case "/":
		return x / y, true
	case "%":
		if math.IsInf(y, 0) && !math.IsInf(x, 0) {
			return x, true
		}
		return math.Mod(x, y), true
	case "**":
		return jsPow(x, y), true
	case "<<":
		return float64(toInt32(x) << (toUint32(y) & 31)), true
	case ">>":
		return float64(toInt32(x) >> (toUint32(y) & 31)), true
	case ">>>":
		return float64(toUint32(x) >> (toUint32(y) & 31)), true
	case "|":
		return float64(toInt32(x) | toInt32(y)), true
	case "^":
		return float64(toInt32(x) ^ toInt32(y)), true
	case "&":
		return float64(toInt32(x) & toInt32(y)), true
	}
	return nil, false
}

func bigIntOperation(operator string, x, y *big.Int) any {
	z := new(big.Int)
	switch operator {
	case "+":
		return z.Add(x, y)
	case "-":
		return z.Sub(x, y)
	case "*":
		return z.Mul(x, y)
	case "/":
		if y.Sign() == 0 {
			throw()
		}
		return z.Quo(x, y)
	case "%":
		if y.Sign() == 0 {
			throw()
		}
		return z.Rem(x, y)
	case "**":
		if y.Sign() < 0 || y.BitLen() > 32 {
			throw()
		}
		return z.Exp(x, y, nil)
	case "<<", ">>":
		if !y.IsInt64() || y.Int64() > 1<<20 || y.Int64() < -(1<<20) {
			throw()
		}
		shift := y.Int64()
		if operator == ">>" {
			shift = -shift
		}
		if shift >= 0 {
			return z.Lsh(x, uint(shift))
		}
		return z.Rsh(x, uint(-shift))
	case "|":
		return z.Or(x, y)
	case "^":
		return z.Xor(x, y)
	case "&":
		return z.And(x, y)
	}
	throw()
	return nil
}

// toUnits returns the UTF-16 code units of a string whose lone surrogates
// are encoded as WTF-8.
func toUnits(s string) []uint16 {
	units := make([]uint16, 0, len(s))
	for i := 0; i < len(s); {
		r, size := utf8.DecodeRuneInString(s[i:])
		if r == utf8.RuneError && size == 1 && i+2 < len(s) && s[i] == 0xED && s[i+1] >= 0xA0 && s[i+1] <= 0xBF {
			units = append(units, uint16(0xD000|uint16(s[i+1]&0x3F)<<6|uint16(s[i+2]&0x3F)))
			i += 3
			continue
		}
		if r >= 0x10000 {
			r1, r2 := utf16.EncodeRune(r)
			units = append(units, uint16(r1), uint16(r2))
		} else {
			units = append(units, uint16(r))
		}
		i += size
	}
	return units
}

// fromUnits returns the string of UTF-16 code units, with lone surrogates
// encoded as WTF-8.
func fromUnits(units []uint16) string {
	var b strings.Builder
	for i := 0; i < len(units); i++ {
		u := units[i]
		if u >= 0xD800 && u <= 0xDBFF && i+1 < len(units) && units[i+1] >= 0xDC00 && units[i+1] <= 0xDFFF {
			b.WriteRune(utf16.DecodeRune(rune(u), rune(units[i+1])))
			i++
			continue
		}
		if u >= 0xD800 && u <= 0xDFFF {
			b.WriteByte(0xE0 | byte(u>>12))
			b.WriteByte(0x80 | byte(u>>6)&0x3F)
			b.WriteByte(0x80 | byte(u)&0x3F)
			continue
		}
		b.WriteRune(rune(u))
	}
	return b.String()
}

func arrayJoin(a *JSArray, sep string) string {
	parts := make([]string, len(a.Elements))
	for i, e := range a.Elements {
		if e != Hole && !jsvalue.IsNullish(e) {
			parts[i] = ToJSString(e)
		}
	}
	return strings.Join(parts, sep)
}

func stringRaw(raw []string, substitutions []any) string {
	var b strings.Builder
	for i, r := range raw {
		b.WriteString(r)
		if i+1 < len(raw) && i < len(substitutions) {
			b.WriteString(ToJSString(substitutions[i]))
		}
	}
	return b.String()
}
