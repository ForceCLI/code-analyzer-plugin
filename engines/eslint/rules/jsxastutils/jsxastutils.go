// Package jsxastutils ports jsx-ast-utils 3.3.5, the functions that
// eslint-plugin-react and eslint-plugin-jsx-a11y use to read JSX elements
// and their attributes: elementType, propName, getProp, hasProp,
// hasAnyProp, hasEveryProp, getPropValue, getLiteralPropValue and the
// event handler lists. Values are JavaScript values (see values.go).
package jsxastutils

import (
	"math"
	"math/big"
	"sort"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// ElementType returns the tag name of a JSXOpeningElement, or "<>" for a
// JSXOpeningFragment: "div", "Foo.Bar" or "ns:name".
func ElementType(node ast.Node) string {
	switch n := node.(type) {
	case *ast.JSXOpeningFragment:
		return "<>"
	case *ast.JSXOpeningElement:
		return nameString(n.Name)
	case *ast.JSXClosingElement:
		return nameString(n.Name)
	}
	panic("The argument provided is not a JSXElement node.")
}

func nameString(name ast.Node) string {
	switch n := name.(type) {
	case *ast.JSXMemberExpression:
		return resolveMemberExpressions(n.Object, n.Property)
	case *ast.JSXNamespacedName:
		return identName(n.Namespace) + ":" + identName(n.Name)
	}
	return identName(name)
}

func resolveMemberExpressions(object, property ast.Node) string {
	if m, ok := object.(*ast.JSXMemberExpression); ok {
		return resolveMemberExpressions(m.Object, m.Property) + "." + identName(property)
	}
	return identName(object) + "." + identName(property)
}

// identName returns the name property of a node as a string, or
// "undefined" when it has none.
func identName(n ast.Node) string {
	switch x := n.(type) {
	case *ast.JSXIdentifier:
		return x.Name
	case *ast.Identifier:
		return x.Name
	}
	return "undefined"
}

// PropName returns the name of a JSXAttribute: "name" or "ns:name".
func PropName(prop ast.Node) string {
	attr, ok := prop.(*ast.JSXAttribute)
	if !ok {
		panic("The prop must be a JSXAttribute collected by the AST parser.")
	}
	if ns, ok := attr.Name.(*ast.JSXNamespacedName); ok {
		return identName(ns.Namespace) + ":" + identName(ns.Name)
	}
	return identName(attr.Name)
}

// GetPropOptions are the options of GetProp.
type GetPropOptions struct {
	IgnoreCase bool
}

// DefaultGetPropOptions are getProp's default options.
var DefaultGetPropOptions = GetPropOptions{IgnoreCase: true}

// GetProp returns the JSXAttribute called prop among the attributes of an
// element, or nil. A spread of an object expression that has the property
// gives a JSXAttribute made from the property, without a parent.
func GetProp(props []ast.Node, prop string, options GetPropOptions) ast.Node {
	getName := func(name string) string {
		if options.IgnoreCase {
			return strings.ToUpper(name)
		}
		return name
	}
	propToFind := getName(prop)
	isPropToFind := func(property ast.Node) bool {
		p, ok := property.(*ast.Property)
		if !ok {
			return false
		}
		key, ok := p.Key.(*ast.Identifier)
		return ok && propToFind == getName(key.Name)
	}
	for _, attribute := range props {
		if spread, ok := attribute.(*ast.JSXSpreadAttribute); ok {
			obj, ok := spread.Argument.(*ast.ObjectExpression)
			if !ok || propToFind == getName("key") {
				continue
			}
			for _, property := range obj.Properties {
				if isPropToFind(property) {
					return propertyToJSXAttribute(property.(*ast.Property))
				}
			}
			continue
		}
		if propToFind == getName(PropName(attribute)) {
			return attribute
		}
	}
	return nil
}

func propertyToJSXAttribute(node *ast.Property) ast.Node {
	key := node.Key.(*ast.Identifier)
	name := &ast.JSXIdentifier{Name: key.Name}
	ast.SetRange(name, key.Range)
	ast.SetLoc(name, key.Loc)
	attr := &ast.JSXAttribute{Name: name}
	if _, ok := node.Value.(*ast.Literal); ok {
		attr.Value = node.Value
	} else {
		container := &ast.JSXExpressionContainer{Expression: node.Value}
		ast.SetRange(container, node.Value.GetRange())
		ast.SetLoc(container, node.Value.GetLoc())
		attr.Value = container
	}
	ast.SetRange(attr, node.Range)
	ast.SetLoc(attr, node.Loc)
	return attr
}

// HasPropOptions are the options of HasProp, HasAnyProp and HasEveryProp.
type HasPropOptions struct {
	SpreadStrict bool
	IgnoreCase   bool
}

// DefaultHasPropOptions are hasProp's default options.
var DefaultHasPropOptions = HasPropOptions{SpreadStrict: true, IgnoreCase: true}

// HasProp reports whether an element has the attribute prop. A spread
// attribute counts as having it unless SpreadStrict is set.
func HasProp(props []ast.Node, prop string, options HasPropOptions) bool {
	propToCheck := prop
	if options.IgnoreCase {
		propToCheck = strings.ToUpper(prop)
	}
	for _, attribute := range props {
		if _, ok := attribute.(*ast.JSXSpreadAttribute); ok {
			if !options.SpreadStrict {
				return true
			}
			continue
		}
		current := PropName(attribute)
		if options.IgnoreCase {
			current = strings.ToUpper(current)
		}
		if propToCheck == current {
			return true
		}
	}
	return false
}

// HasAnyProp reports whether an element has any of the attributes.
func HasAnyProp(nodeProps []ast.Node, props []string, options HasPropOptions) bool {
	for _, prop := range props {
		if HasProp(nodeProps, prop, options) {
			return true
		}
	}
	return false
}

// HasEveryProp reports whether an element has all of the attributes.
func HasEveryProp(nodeProps []ast.Node, props []string, options HasPropOptions) bool {
	for _, prop := range props {
		if !HasProp(nodeProps, prop, options) {
			return false
		}
	}
	return true
}

// EventHandlersByType are jsx-ast-utils' event handler names by type.
var EventHandlersByType = map[string][]string{
	"clipboard":   {"onCopy", "onCut", "onPaste"},
	"composition": {"onCompositionEnd", "onCompositionStart", "onCompositionUpdate"},
	"keyboard":    {"onKeyDown", "onKeyPress", "onKeyUp"},
	"focus":       {"onFocus", "onBlur"},
	"form":        {"onChange", "onInput", "onSubmit"},
	"mouse":       {"onClick", "onContextMenu", "onDblClick", "onDoubleClick", "onDrag", "onDragEnd", "onDragEnter", "onDragExit", "onDragLeave", "onDragOver", "onDragStart", "onDrop", "onMouseDown", "onMouseEnter", "onMouseLeave", "onMouseMove", "onMouseOut", "onMouseOver", "onMouseUp"},
	"selection":   {"onSelect"},
	"touch":       {"onTouchCancel", "onTouchEnd", "onTouchMove", "onTouchStart"},
	"ui":          {"onScroll"},
	"wheel":       {"onWheel"},
	"media":       {"onAbort", "onCanPlay", "onCanPlayThrough", "onDurationChange", "onEmptied", "onEncrypted", "onEnded", "onError", "onLoadedData", "onLoadedMetadata", "onLoadStart", "onPause", "onPlay", "onPlaying", "onProgress", "onRateChange", "onSeeked", "onSeeking", "onStalled", "onSuspend", "onTimeUpdate", "onVolumeChange", "onWaiting"},
	"image":       {"onLoad", "onError"},
	"animation":   {"onAnimationStart", "onAnimationEnd", "onAnimationIteration"},
	"transition":  {"onTransitionEnd"},
}

// eventHandlerTypes is the order of EventHandlersByType's keys in
// jsx-ast-utils.
var eventHandlerTypes = []string{"clipboard", "composition", "keyboard", "focus", "form", "mouse", "selection", "touch", "ui", "wheel", "media", "image", "animation", "transition"}

// EventHandlers is the flat list of the event handler names, in
// jsx-ast-utils' order (with "onError" twice).
var EventHandlers = func() []string {
	var all []string
	for _, t := range eventHandlerTypes {
		all = append(all, EventHandlersByType[t]...)
	}
	return all
}()

// GetPropValue returns the value of a JSXAttribute: true for an attribute
// without a value, and otherwise the value jsx-ast-utils computes from
// the attribute's expression. It returns undefined for nodes that are
// not JSXAttributes.
func GetPropValue(attribute ast.Node) any {
	return extractAttribute(attribute, getValue)
}

// GetLiteralPropValue returns the value of a JSXAttribute when it is a
// literal value (strings, numbers, booleans, null as "null", arrays of
// those), and null for other expressions.
func GetLiteralPropValue(attribute ast.Node) any {
	return extractAttribute(attribute, getLiteralValue)
}

func extractAttribute(attribute ast.Node, extractor func(ast.Node) any) any {
	attr, ok := attribute.(*ast.JSXAttribute)
	if !ok || attr == nil {
		return jsvalue.Undefined
	}
	if attr.Value == nil {
		return true
	}
	return extractor(attr.Value)
}

// getValue is values/index.js getValue.
func getValue(value ast.Node) any {
	switch value.Type() {
	case "Literal":
		return literalValue(value.(*ast.Literal))
	case "JSXElement":
		return jsxElementValue(value.(*ast.JSXElement))
	case "JSXExpressionContainer":
		return extract(value)
	case "JSXText":
		return value.(*ast.JSXText).Raw
	case "JSXFragment":
		return jsxFragmentValue(value.(*ast.JSXFragment))
	}
	// jsx-ast-utils throws a TypeError for other children of an element
	// (a JSXSpreadChild); this port gives undefined.
	return jsvalue.Undefined
}

// getLiteralValue is values/index.js getLiteralValue.
func getLiteralValue(value ast.Node) any {
	switch value.Type() {
	case "JSXElement":
		return nil
	case "JSXExpressionContainer":
		return extractLiteral(value)
	}
	return getValue(value)
}

// rawLiteralValue is the value property of a Literal.
func rawLiteralValue(n *ast.Literal) any {
	switch {
	case n.Regex != nil:
		return &jsvalue.RegExp{Pattern: n.Regex.Pattern, Flags: n.Regex.Flags}
	case n.Bigint != "":
		b, ok := new(big.Int).SetString(n.Bigint, 10)
		if !ok {
			return jsvalue.Undefined
		}
		return b
	}
	return n.Value
}

// literalValue is values/Literal.js: "true" and "false" in any case
// become booleans.
func literalValue(n *ast.Literal) any {
	v := rawLiteralValue(n)
	if s, ok := v.(string); ok {
		switch strings.ToLower(s) {
		case "true":
			return true
		case "false":
			return false
		}
	}
	return v
}

func jsxElementValue(n *ast.JSXElement) any {
	opening := n.OpeningElement.(*ast.JSXOpeningElement)
	tag := "undefined"
	switch name := opening.Name.(type) {
	case *ast.JSXIdentifier:
		tag = name.Name
	case *ast.JSXNamespacedName:
		tag = "[object Object]"
	}
	if opening.SelfClosing {
		return "<" + tag + " />"
	}
	var b strings.Builder
	b.WriteString("<" + tag + ">")
	for _, child := range n.Children {
		b.WriteString(joinPart(getValue(child)))
	}
	b.WriteString("</" + tag + ">")
	return b.String()
}

func jsxFragmentValue(n *ast.JSXFragment) any {
	if len(n.Children) == 0 {
		return "<></>"
	}
	var b strings.Builder
	b.WriteString("<>")
	for _, child := range n.Children {
		b.WriteString(joinPart(getValue(child)))
	}
	b.WriteString("</>")
	return b.String()
}

// joinPart is how Array.prototype.join converts an element.
func joinPart(v any) string {
	if jsvalue.IsNullish(v) {
		return ""
	}
	return ToString(v)
}

// expressionChild returns the expression property of a node when it is a
// node (not the boolean of an arrow function).
func expressionChild(n ast.Node) ast.Node {
	v, ok := n.Prop("expression")
	if !ok {
		return nil
	}
	child, _ := v.(ast.Node)
	return child
}

func objectChild(n ast.Node) ast.Node {
	v, ok := n.Prop("object")
	if !ok {
		return nil
	}
	child, _ := v.(ast.Node)
	return child
}

// extract is values/expressions/index.js extract.
func extract(value ast.Node) any {
	expression := value
	if child := expressionChild(value); child != nil {
		expression = child
	}
	typ := expression.Type()
	if obj := objectChild(expression); obj != nil && obj.Type() == "TSNonNullExpression" {
		typ = "TSNonNullExpression"
	}
	for typ == "TSAsExpression" {
		typ = expression.Type()
		if child := expressionChild(expression); child != nil {
			expression = child
		} else if b, ok := expression.Prop("expression"); ok {
			// An arrow function's expression property is a boolean;
			// jsx-ast-utils goes on with that boolean, whose type is
			// undefined.
			if _, isBool := b.(bool); isBool {
				if typ == "ArrowFunctionExpression" {
					return &Function{Node: expression}
				}
			}
		}
	}
	return extractByType(typ, expression)
}

func extractByType(typ string, expression ast.Node) any {
	switch typ {
	case "Identifier":
		return identifierValue(expression)
	case "Literal":
		return literalValue(expression.(*ast.Literal))
	case "JSXElement":
		return jsxElementValue(expression.(*ast.JSXElement))
	case "JSXFragment":
		return jsxFragmentValue(expression.(*ast.JSXFragment))
	case "JSXText":
		return expression.(*ast.JSXText).Raw
	case "TaggedTemplateExpression":
		return templateLiteralValue(expression.(*ast.TaggedTemplateExpression).Quasi)
	case "TemplateLiteral":
		return templateLiteralValue(expression)
	case "ArrowFunctionExpression", "FunctionExpression":
		return &Function{Node: expression}
	case "LogicalExpression":
		n := expression.(*ast.LogicalExpression)
		left, right := extract(n.Left), extract(n.Right)
		switch n.Operator {
		case "&&":
			if Truthy(left) {
				return right
			}
			return left
		case "??":
			if jsvalue.IsNullish(left) {
				return right
			}
			return left
		}
		if Truthy(left) {
			return left
		}
		return right
	case "MemberExpression":
		n := expression.(*ast.MemberExpression)
		sep := "."
		if n.Optional {
			sep = "?."
		}
		return ToString(extract(n.Object)) + sep + ToString(extract(n.Property))
	case "ChainExpression":
		return extract(expression)
	case "CallExpression":
		n := expression.(*ast.CallExpression)
		return callValue(n)
	case "UnaryExpression":
		return unaryValue(expression.(*ast.UnaryExpression))
	case "ThisExpression":
		return "this"
	case "ConditionalExpression":
		n := expression.(*ast.ConditionalExpression)
		if Truthy(extract(n.Test)) {
			return extract(n.Consequent)
		}
		return extract(n.Alternate)
	case "BinaryExpression":
		return binaryValue(expression.(*ast.BinaryExpression))
	case "ObjectExpression":
		return objectValue(expression.(*ast.ObjectExpression))
	case "NewExpression":
		return NewObject()
	case "UpdateExpression":
		return updateValue(expression.(*ast.UpdateExpression))
	case "ArrayExpression":
		n := expression.(*ast.ArrayExpression)
		arr := &Array{}
		for _, e := range n.Elements {
			if e == nil {
				arr.Elements = append(arr.Elements, jsvalue.Undefined)
				continue
			}
			arr.Elements = append(arr.Elements, extract(e))
		}
		return arr
	case "SpreadElement":
		return jsvalue.Undefined
	case "SequenceExpression":
		n := expression.(*ast.SequenceExpression)
		arr := &Array{}
		for _, e := range n.Expressions {
			arr.Elements = append(arr.Elements, extract(e))
		}
		return arr
	case "TSNonNullExpression":
		return tsNonNullValue(expression)
	case "AssignmentExpression":
		n := expression.(*ast.AssignmentExpression)
		return ToString(extract(n.Left)) + " " + n.Operator + " " + ToString(extract(n.Right))
	}
	// jsx-ast-utils logs an error and gives null for other expression
	// types.
	return nil
}

var reservedIdentifiers = map[string]any{
	"Array":     Builtin("Array"),
	"Date":      Builtin("Date"),
	"Infinity":  math.Inf(1),
	"Math":      Builtin("Math"),
	"Number":    Builtin("Number"),
	"Object":    Builtin("Object"),
	"String":    Builtin("String"),
	"undefined": jsvalue.Undefined,
}

func identifierValue(n ast.Node) any {
	name := identName(n)
	if v, ok := reservedIdentifiers[name]; ok {
		return v
	}
	if id, ok := n.(*ast.Identifier); ok {
		return id.Name
	}
	return jsvalue.Undefined
}

func templateLiteralValue(n ast.Node) any {
	t, ok := n.(*ast.TemplateLiteral)
	if !ok {
		return ""
	}
	parts := append(append([]ast.Node{}, t.Quasis...), t.Expressions...)
	sort.SliceStable(parts, func(i, j int) bool { return parts[i].GetRange()[0] < parts[j].GetRange()[0] })
	var b strings.Builder
	for _, p := range parts {
		switch x := p.(type) {
		case *ast.TemplateElement:
			b.WriteString(x.Value.Raw)
		case *ast.Identifier:
			if x.Name == "undefined" {
				b.WriteString(x.Name)
			} else {
				b.WriteString("{" + x.Name + "}")
			}
		default:
			if strings.Contains(p.Type(), "Expression") {
				b.WriteString("{" + p.Type() + "}")
			}
		}
	}
	return b.String()
}

func callValue(n *ast.CallExpression) string {
	args := make([]string, len(n.Arguments))
	for i, a := range n.Arguments {
		args[i] = joinPart(extract(a))
	}
	optional := ""
	if n.Optional {
		optional = "?."
	}
	return ToString(extract(n.Callee)) + optional + "(" + strings.Join(args, ", ") + ")"
}

func unaryValue(n *ast.UnaryExpression) any {
	switch n.Operator {
	case "-":
		v := extract(n.Argument)
		if b, ok := v.(*big.Int); ok {
			return new(big.Int).Neg(b)
		}
		return -ToNumber(v)
	case "+":
		return ToNumber(extract(n.Argument))
	case "!":
		return !Truthy(extract(n.Argument))
	case "~":
		return float64(^toInt32(extract(n.Argument)))
	case "delete":
		return true
	}
	return jsvalue.Undefined
}

func updateValue(n *ast.UpdateExpression) any {
	val := ToNumber(extract(n.Argument))
	switch n.Operator {
	case "++":
		if n.Prefix {
			return val + 1
		}
		return val
	case "--":
		if n.Prefix {
			return val - 1
		}
		return val
	}
	return jsvalue.Undefined
}

func binaryValue(n *ast.BinaryExpression) any {
	left, right := extract(n.Left), extract(n.Right)
	switch n.Operator {
	case "==":
		return LooseEquals(left, right)
	case "!=":
		return !LooseEquals(left, right)
	case "===":
		return StrictEquals(left, right)
	case "!==":
		return !StrictEquals(left, right)
	case "<":
		r, ok := less(left, right)
		return ok && r
	case "<=":
		r, ok := less(right, left)
		return ok && !r
	case ">":
		r, ok := less(right, left)
		return ok && r
	case ">=":
		r, ok := less(left, right)
		return ok && !r
	case "<<":
		return float64(toInt32(left) << (toUint32(right) & 31))
	case ">>":
		return float64(toInt32(left) >> (toUint32(right) & 31))
	case ">>>":
		return float64(toUint32(left) >> (toUint32(right) & 31))
	case "+":
		return add(left, right)
	case "-":
		return ToNumber(left) - ToNumber(right)
	case "*":
		return ToNumber(left) * ToNumber(right)
	case "/":
		return ToNumber(left) / ToNumber(right)
	case "%":
		return jsMod(ToNumber(left), ToNumber(right))
	case "|":
		return float64(toInt32(left) | toInt32(right))
	case "^":
		return float64(toInt32(left) ^ toInt32(right))
	case "&":
		return float64(toInt32(left) & toInt32(right))
	case "in":
		return in(left, right)
	case "instanceof":
		return instanceOf(left, right)
	}
	return jsvalue.Undefined
}

func jsMod(a, b float64) float64 {
	if math.IsNaN(a) || math.IsNaN(b) || math.IsInf(a, 0) || b == 0 {
		return math.NaN()
	}
	if math.IsInf(b, 0) {
		return a
	}
	return math.Mod(a, b)
}

func objectValue(n *ast.ObjectExpression) *Object {
	obj := NewObject()
	for _, property := range n.Properties {
		switch p := property.(type) {
		case *ast.SpreadElement:
			if inner, ok := p.Argument.(*ast.ObjectExpression); ok {
				spread := objectValue(inner)
				for _, k := range spread.keys {
					obj.Set(k, spread.values[k])
				}
			}
		case *ast.Property:
			obj.Set(ToString(extract(p.Key)), extract(p.Value))
		}
	}
	return obj
}

// tsNonNullValue is values/expressions/TSNonNullExpression.js.
func tsNonNullValue(value ast.Node) any {
	switch v := value.(type) {
	case *ast.Identifier:
		return v.Name
	case *ast.Literal:
		return rawLiteralValue(v)
	case *ast.TSAsExpression:
		return tsNonNullValue(v.Expression)
	case *ast.CallExpression:
		return callValue(v)
	case *ast.ThisExpression:
		return "this"
	case *ast.TSNonNullExpression:
		// typescript-estree's nodes have no extra.parenthesized.
		return ToString(tsNonNullValue(v.Expression)) + "!"
	case *ast.MemberExpression:
		obj := ToString(tsNonNullValue(v.Object))
		prop := ToString(tsNonNullValue(v.Property))
		if v.Computed {
			if v.Optional {
				return obj + "?.[" + prop + "]"
			}
			return obj + "[" + prop + "]"
		}
		if v.Optional {
			return obj + "?." + prop
		}
		return obj + "." + prop
	}
	for e := expressionChild(value); e != nil; e = expressionChild(e) {
		if id, ok := e.(*ast.Identifier); ok {
			return id.Name
		}
	}
	return ""
}

// extractLiteral is values/expressions/index.js extractLiteral.
func extractLiteral(value ast.Node) any {
	expression := value
	if v, ok := value.Prop("expression"); ok {
		switch child := v.(type) {
		case ast.Node:
			if child != nil {
				expression = child
			}
		case bool:
			if child {
				// value.expression is true: jsx-ast-utils looks up the
				// type of a boolean, logs an error and gives null.
				return nil
			}
		}
	}
	switch expression.Type() {
	case "Literal":
		v := literalValue(expression.(*ast.Literal))
		if v == nil {
			return "null"
		}
		return v
	case "Identifier":
		if identifierValue(expression) == jsvalue.Undefined {
			return jsvalue.Undefined
		}
		return nil
	case "UnaryExpression":
		v := unaryValue(expression.(*ast.UnaryExpression))
		if v == jsvalue.Undefined {
			return nil
		}
		return v
	case "UpdateExpression":
		v := updateValue(expression.(*ast.UpdateExpression))
		if v == jsvalue.Undefined {
			return nil
		}
		return v
	case "ArrayExpression":
		arr := extractByType("ArrayExpression", expression).(*Array)
		filtered := &Array{}
		for _, e := range arr.Elements {
			if e != nil {
				filtered.Elements = append(filtered.Elements, e)
			}
		}
		return filtered
	case "TemplateLiteral", "TaggedTemplateExpression", "AssignmentExpression":
		return extractByType(expression.Type(), expression)
	}
	return nil
}
