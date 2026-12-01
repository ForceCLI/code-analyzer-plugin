package babel

import (
	"fmt"
	"strings"
)

// TypeError is an exception that @babel/types throws. Class is the
// JavaScript class of the exception: "TypeError" for the validators'
// errors, "Error" for the few others.
type TypeError struct {
	Class   string
	Message string
}

func (e *TypeError) Error() string { return e.Message }

func typeError(format string, args ...any) *TypeError {
	return &TypeError{Class: "TypeError", Message: fmt.Sprintf(format, args...)}
}

type undefined struct{}

// Undefined stands for JavaScript's undefined as an argument of a builder
// or of Validate: a builder gives the parameter its default value.
var Undefined any = undefined{}

func isUndefined(v any) bool {
	_, ok := v.(undefined)
	return ok
}

// isNullish reports whether a value is null or undefined (val == null).
func isNullish(v any) bool {
	switch v := v.(type) {
	case nil, undefined:
		return true
	case *Node:
		return v == nil
	case *Object:
		return v == nil
	}
	return false
}

// getType is getType of @babel/types' definitions/utils.js.
func getType(v any) string {
	switch v := v.(type) {
	case nil:
		return "null"
	case undefined:
		return "undefined"
	case bool:
		return "boolean"
	case float64, int:
		return "number"
	case string:
		return "string"
	case []*Node, []any:
		return "array"
	case *Node:
		if v == nil {
			return "null"
		}
	case *Object:
		if v == nil {
			return "null"
		}
	}
	return "object"
}

// typeOf is JavaScript's typeof of a value; absent properties are
// undefined.
func typeOf(v any) string {
	switch v.(type) {
	case nil, []*Node, []any, *Node, *Object:
		return "object"
	}
	return getType(v)
}

// valueNodeType returns val.type for a node, and false for other values.
func valueNodeType(v any) (string, bool) {
	if n, ok := v.(*Node); ok && n != nil {
		return n.Type, true
	}
	return "", false
}

// jsonStringify is JSON.stringify of a value, with "undefined" for
// undefined, as a template literal shows the result.
func jsonStringify(v any) string {
	if isUndefined(v) {
		return "undefined"
	}
	return JSON(v, false)
}

func jsonStrings(list []string) string {
	vals := make([]any, len(list))
	for i, s := range list {
		vals[i] = s
	}
	return JSON(vals, false)
}

func (t *Types) assertNodeType(types []string, node *Node, key string, val any) error {
	if vn, ok := val.(*Node); ok && vn != nil {
		for _, typ := range types {
			if t.Is(typ, vn) {
				return nil
			}
		}
	}
	got := "undefined"
	if typ, ok := valueNodeType(val); ok {
		got = jsonStringify(typ)
	}
	return typeError("Property %s of %s expected node to be of a type %s but instead got %s", key, node.Type, jsonStrings(types), got)
}

func (t *Types) runValidator(v *validator, node *Node, key string, val any) error {
	switch v.kind {
	case vNoop:
		return nil
	case vValueType:
		if getType(val) == v.types[0] {
			return nil
		}
		return typeError("Property %s expected type of %s but got %s", key, v.types[0], getType(val))
	case vOneOf:
		for _, allowed := range v.values {
			if sameValueZero(allowed, val) {
				return nil
			}
		}
		return typeError("Property %s expected value to be one of %s but got %s", key, JSON(v.values, false), jsonStringify(val))
	case vNodeType:
		return t.assertNodeType(v.types, node, key, val)
	case vNodeOrValueType:
		primitive := getType(val)
		vn, _ := val.(*Node)
		for _, typ := range v.types {
			if primitive == typ || vn != nil && t.Is(typ, vn) {
				return nil
			}
		}
		got := "undefined"
		if typ, ok := valueNodeType(val); ok {
			got = jsonStringify(typ)
		}
		return typeError("Property %s of %s expected node to be of a type %s but instead got %s", key, node.Type, jsonStrings(v.types), got)
	case vEach:
		var elems []any
		switch a := val.(type) {
		case []*Node:
			for _, e := range a {
				if e == nil {
					elems = append(elems, nil)
				} else {
					elems = append(elems, e)
				}
			}
		case []any:
			elems = a
		default:
			return nil
		}
		for i, e := range elems {
			if err := t.runValidator(v.each, node, fmt.Sprintf("%s[%d]", key, i), e); err != nil {
				return err
			}
		}
		return nil
	case vChain:
		for _, c := range v.chain {
			if err := t.runValidator(c, node, key, val); err != nil {
				return err
			}
		}
		return nil
	case vShape:
		var messages []string
		for i := range v.shape {
			f := &v.shape[i]
			var pv any = Undefined
			if o, ok := val.(*Object); ok && o != nil {
				if x, ok := o.Get(f.name); ok {
					pv = x
				}
			} else if n, ok := val.(*Node); ok && n != nil {
				if x, ok := n.Get(f.name); ok {
					pv = x
				}
			} else if isNullish(val) {
				// val[property] throws a TypeError, which assertShape
				// collects like the validators' errors.
				messages = append(messages, fmt.Sprintf("Cannot read properties of %s (reading '%s')", getType(val), f.name))
				continue
			}
			if err := t.validateField(node, f.name, pv, f); err != nil {
				te, ok := err.(*TypeError)
				if ok && te.Class == "TypeError" {
					messages = append(messages, te.Message)
					continue
				}
				return err
			}
		}
		if len(messages) > 0 {
			return typeError("Property %s of %s expected to have the following:\n%s", key, node.Type, strings.Join(messages, "\n"))
		}
		return nil
	case vCustom:
		return t.validateCustom(v.custom, node, key, val)
	}
	return fmt.Errorf("babel: unknown validator kind %d", v.kind)
}

// sameValueZero compares as Array.prototype.includes does.
func sameValueZero(a, b any) bool {
	switch a := a.(type) {
	case float64:
		bf, ok := b.(float64)
		return ok && (a == bf || a != a && bf != bf)
	case string:
		bs, ok := b.(string)
		return ok && a == bs
	case bool:
		bb, ok := b.(bool)
		return ok && a == bb
	case nil:
		return b == nil
	}
	return a == b
}

// computedKeyValidators gives the node types that the custom validators of
// the form "node.computed ? computed : normal" accept for a computed and a
// normal key. They are the same in both copies of @babel/types.
var computedKeyValidators = map[string][2][]string{
	"MemberExpression.property":         {{"Expression"}, {"Identifier", "PrivateName"}},
	"OptionalMemberExpression.property": {{"Expression"}, {"Identifier"}},
	"ObjectMethod.key":                  {{"Expression"}, {"Identifier", "StringLiteral", "NumericLiteral", "BigIntLiteral"}},
	"ObjectProperty.key":                {{"Expression"}, {"Identifier", "StringLiteral", "NumericLiteral", "BigIntLiteral", "DecimalLiteral", "PrivateName"}},
	"ClassMethod.key#0":                 {{"Expression"}, {"Identifier", "StringLiteral", "NumericLiteral", "BigIntLiteral"}},
	"ClassProperty.key#0":               {{"Expression"}, {"Identifier", "StringLiteral", "NumericLiteral", "BigIntLiteral"}},
	"TSDeclareMethod.key#0":             {{"Expression"}, {"Identifier", "StringLiteral", "NumericLiteral", "BigIntLiteral"}},
	"ClassAccessorProperty.key#0":       {{"Expression"}, {"Identifier", "StringLiteral", "NumericLiteral", "BigIntLiteral", "PrivateName"}},
}

// hasCustomValidator reports whether validateCustom implements a custom
// validator.
func hasCustomValidator(name string) bool {
	if _, ok := computedKeyValidators[name]; ok {
		return true
	}
	switch name {
	case "BinaryExpression.left", "NumericLiteral.value#1", "TemplateElement.value#1",
		"TemplateLiteral.expressions#2", "TSTemplateLiteralType.types#2", "TSLiteralType.literal":
		return true
	}
	return false
}

// validateCustom runs a validator that @babel/types writes as its own
// function. The names are those of Types.customs.
func (t *Types) validateCustom(name string, node *Node, key string, val any) error {
	if kinds, ok := computedKeyValidators[name]; ok {
		if Truthy(prop(node, "computed")) {
			return t.assertNodeType(kinds[0], node, key, val)
		}
		return t.assertNodeType(kinds[1], node, key, val)
	}
	switch name {
	case "BinaryExpression.left":
		if node.Str("operator") == "in" {
			return t.assertNodeType([]string{"Expression", "PrivateName"}, node, key, val)
		}
		return t.assertNodeType([]string{"Expression"}, node, key, val)
	case "NumericLiteral.value#1":
		// 7.29.7 builds an Error for a negative or non-finite value but
		// does not throw it; the bundled copy's function is empty.
		return nil
	case "TemplateElement.value#1":
		return templateElementCookedValidator(node)
	case "TemplateLiteral.expressions#2", "TSTemplateLiteralType.types#2":
		what := "expressions"
		if name == "TSTemplateLiteralType.types#2" {
			what = "types"
		}
		n := arrayLength(val)
		quasis := arrayLength(prop(node, "quasis"))
		if quasis != n+1 {
			return typeError("Number of %s quasis should be exactly one more than the number of %s.\nExpected %d quasis but got %d", node.Type, what, n+1, quasis)
		}
		return nil
	case "TSLiteralType.literal":
		vn, _ := val.(*Node)
		if t.Is("UnaryExpression", vn) {
			if err := t.runValidator(&validator{kind: vOneOf, values: []any{"-"}}, vn, "operator", propOrUndefined(vn, "operator")); err != nil {
				return err
			}
			return t.assertNodeType([]string{"NumericLiteral", "BigIntLiteral"}, vn, "argument", propOrUndefined(vn, "argument"))
		}
		return t.assertNodeType([]string{"NumericLiteral", "StringLiteral", "BooleanLiteral", "BigIntLiteral", "TemplateLiteral"}, node, key, val)
	}
	return fmt.Errorf("babel: custom validator %s is not ported", name)
}

func propOrUndefined(n *Node, key string) any {
	if v, ok := n.Get(key); ok {
		return v
	}
	return Undefined
}

func arrayLength(v any) int {
	switch a := v.(type) {
	case []*Node:
		return len(a)
	case []any:
		return len(a)
	}
	return 0
}

// templateElementCookedValidator checks that value.raw of a TemplateElement
// is the raw text of a template element and sets value.cooked from it.
func templateElementCookedValidator(node *Node) error {
	value := node.Obj("value")
	if value == nil {
		return &TypeError{Class: "TypeError", Message: "Cannot read properties of undefined (reading 'raw')"}
	}
	rawValue, _ := value.Get("raw")
	raw, _ := rawValue.(string)
	res := readTemplateContents(UTF16(raw))
	if !res.unterminated {
		return &TypeError{Class: "Error", Message: "Invalid raw"}
	}
	if res.invalid {
		value.Set("cooked", nil)
	} else {
		value.Set("cooked", res.str)
	}
	return nil
}

type templateContents struct {
	str          string
	invalid      bool
	unterminated bool
}

// readTemplateContents is readStringContents("template", ...) of
// @babel/helper-string-parser for the text of a template element. In a
// template the error callbacks that throw are never called: invalid
// escapes make firstInvalidLoc set instead.
func readTemplateContents(input []uint16) templateContents {
	var out []uint16
	var res templateContents
	pos, chunkStart := 0, 0
	at := func(i int) int {
		if i < len(input) {
			return int(input[i])
		}
		return -1
	}
	for {
		if pos >= len(input) {
			res.unterminated = true
			// After a backslash at the end, pos is past the end and the
			// slice is empty.
			if chunkStart < len(input) {
				out = append(out, input[chunkStart:]...)
			}
			break
		}
		ch := int(input[pos])
		if ch == '`' || ch == '$' && at(pos+1) == '{' {
			out = append(out, input[chunkStart:pos]...)
			break
		}
		switch {
		case ch == '\\':
			out = append(out, input[chunkStart:pos]...)
			units, next, ok := readEscapedChar(input, pos)
			if !ok {
				res.invalid = true
			} else {
				out = append(out, units...)
			}
			pos = next
			chunkStart = pos
		case ch == 0x2028 || ch == 0x2029:
			pos++
		case ch == '\n' || ch == '\r':
			out = append(out, input[chunkStart:pos]...)
			out = append(out, '\n')
			pos++
			if ch == '\r' && at(pos) == '\n' {
				pos++
			}
			chunkStart = pos
		default:
			pos++
		}
	}
	res.str = string(appendWTF8(nil, out))
	return res
}

// readEscapedChar reads the escape at input[pos] (a backslash) in a
// template. It returns the code units of the escaped character, the
// position after the escape, and false for an invalid escape.
func readEscapedChar(input []uint16, pos int) ([]uint16, int, bool) {
	pos++
	ch := -1
	if pos < len(input) {
		ch = int(input[pos])
	}
	pos++
	switch ch {
	case 'n':
		return []uint16{'\n'}, pos, true
	case 'r':
		return []uint16{'\r'}, pos, true
	case 'x':
		code, next, ok := readHexChar(input, pos, 2, false)
		if !ok {
			return nil, next, false
		}
		return []uint16{uint16(code)}, next, true
	case 'u':
		code, next, ok := readCodePoint(input, pos)
		if !ok {
			return nil, next, false
		}
		return codePointUnits(code), next, true
	case 't':
		return []uint16{'\t'}, pos, true
	case 'b':
		return []uint16{'\b'}, pos, true
	case 'v':
		return []uint16{0x0b}, pos, true
	case 'f':
		return []uint16{'\f'}, pos, true
	case '\r':
		if pos < len(input) && input[pos] == '\n' {
			pos++
		}
		return nil, pos, true
	case '\n', 0x2028, 0x2029:
		return nil, pos, true
	case '8', '9':
		return nil, pos, false
	}
	if ch >= '0' && ch <= '7' {
		startPos := pos - 1
		end := startPos
		for end < len(input) && end < pos+2 && input[end] >= '0' && input[end] <= '7' {
			end++
		}
		octalStr := input[startPos:end]
		octal := 0
		for _, d := range octalStr {
			octal = octal*8 + int(d-'0')
		}
		if octal > 255 {
			octalStr = octalStr[:len(octalStr)-1]
			octal /= 8
		}
		pos += len(octalStr) - 1
		next := -1
		if pos < len(input) {
			next = int(input[pos])
		}
		if len(octalStr) != 1 || octalStr[0] != '0' || next == '8' || next == '9' {
			return nil, pos, false
		}
		return []uint16{uint16(octal)}, pos, true
	}
	if ch < 0 {
		// String.fromCharCode(NaN) is "\0".
		return []uint16{0}, pos, true
	}
	return []uint16{uint16(ch)}, pos, true
}

func codePointUnits(code int) []uint16 {
	if code >= 0x10000 {
		code -= 0x10000
		return []uint16{uint16(0xD800 + code>>10), uint16(0xDC00 + code&0x3FF)}
	}
	return []uint16{uint16(code)}
}

// readHexChar reads len hexadecimal digits (all of them when forceLen is
// set, where an invalid digit makes the escape invalid) as readHexChar of
// @babel/helper-string-parser does in a template, where errors make the
// escape invalid and set the position back to the backslash's next
// character.
func readHexChar(input []uint16, pos, length int, forceLen bool) (int, int, bool) {
	initialPos := pos
	n, next, ok := readInt(input, pos, 16, length, forceLen)
	if !ok {
		return 0, initialPos - 1, false
	}
	return n, next, true
}

// readInt is readInt of @babel/helper-string-parser with radix 16, no
// numeric separators and bailOnError set, as escapes in templates use it.
func readInt(input []uint16, pos, radix, length int, forceLen bool) (int, int, bool) {
	start := pos
	invalid := false
	total := 0
	for i := 0; i < length; i++ {
		code := -1
		if pos < len(input) {
			code = int(input[pos])
		}
		if code == '_' {
			return 0, pos, false
		}
		var val int
		switch {
		case code >= 'a':
			val = code - 'a' + 10
		case code >= 'A':
			val = code - 'A' + 10
		case code >= '0' && code <= '9':
			val = code - '0'
		default:
			val = 1 << 30
		}
		if val >= radix {
			if val <= 9 {
				return 0, pos, false
			} else if forceLen {
				val = 0
				invalid = true
			} else {
				break
			}
		}
		pos++
		total = total*radix + val
	}
	if pos == start || pos-start != length || invalid {
		return 0, pos, false
	}
	return total, pos, true
}

// readCodePoint reads the code point of a \u escape in a template.
func readCodePoint(input []uint16, pos int) (int, int, bool) {
	if pos < len(input) && input[pos] == '{' {
		pos++
		closing := -1
		for i := pos; i < len(input); i++ {
			if input[i] == '}' {
				closing = i
				break
			}
		}
		code, next, ok := readHexChar(input, pos, closing-pos, true)
		next++
		if !ok {
			return 0, next, false
		}
		if code > 0x10ffff {
			return 0, next, false
		}
		return code, next, true
	}
	return readHexChar(input, pos, 4, false)
}

// validateField is validateField of @babel/types.
func (t *Types) validateField(node *Node, key string, val any, field *fieldDef) error {
	if field == nil || field.validate == nil {
		return nil
	}
	if field.optional && isNullish(val) {
		return nil
	}
	return t.runValidator(field.validate, node, key, val)
}

// validateInternal is validateInternal of @babel/types, which the builders
// call. NODE_PARENT_VALIDATIONS is empty in both copies, so the parent
// validation of a child node does nothing; reading val.type of a null or
// undefined val throws as in JavaScript.
func (t *Types) validateInternal(field *fieldDef, node *Node, key string, val any, maybeNode bool) error {
	if field == nil || field.validate == nil {
		return nil
	}
	if field.optional && isNullish(val) {
		return nil
	}
	if err := t.runValidator(field.validate, node, key, val); err != nil {
		return err
	}
	if maybeNode && isNullish(val) {
		return &TypeError{Class: "TypeError", Message: fmt.Sprintf("Cannot read properties of %s (reading 'type')", getType(val))}
	}
	return nil
}

// Validate is validate(node, key, val) of @babel/types: it checks a value
// for a field of node's type.
func (t *Types) Validate(node *Node, key string, val any) error {
	if node == nil {
		return nil
	}
	if _, ok := t.fields[node.Type]; !ok {
		return nil
	}
	return t.validateField(node, key, normalizeValue(val), t.field(node.Type, key))
}

// normalizeValue turns Go values that callers pass into the AST's values:
// int into float64, and an []any whose elements are all nodes or nil into
// []*Node.
func normalizeValue(v any) any {
	switch v := v.(type) {
	case int:
		return float64(v)
	case *Node:
		if v == nil {
			return nil
		}
	case *Object:
		if v == nil {
			return nil
		}
	case []any:
		nodes := make([]*Node, len(v))
		for i, e := range v {
			switch e := e.(type) {
			case nil:
			case *Node:
				nodes[i] = e
			default:
				return v
			}
		}
		return nodes
	}
	return v
}
