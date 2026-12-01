package ajv

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
)

// frame is a compiled validation function of ajv: the root schema or a
// reference target that is not inlined. Its errors are vErrors; an error
// outside a composite rule returns from the function.
type frame struct {
	errors   []*Error
	returned bool
}

// Validate validates a value and returns it with the assigned defaults,
// in the forms of fromData (objects as jsvalue.Object), and the errors.
// The value itself is not changed.
func (v *Validator) Validate(value any) (any, []*Error) {
	data := toData(value)
	f := &frame{}
	v.validate(v.root, data, false, f)
	for _, e := range f.errors {
		e.Data = fromData(e.data)
	}
	if len(f.errors) == 0 {
		return fromData(data), nil
	}
	return fromData(data), f.errors
}

func (v *Validator) newError(keyword, message string, params jsvalue.Object, data, schema, parentSchema any) *Error {
	return &Error{Keyword: keyword, Message: message, Params: params, data: data, Schema: schema, ParentSchema: parentSchema}
}

// fail is ajv's def.error: outside a composite rule the function returns
// with this error alone.
func (f *frame) fail(composite bool, err *Error) {
	if !composite {
		f.errors = []*Error{err}
		f.returned = true
		return
	}
	f.errors = append(f.errors, err)
}

// failExtra is ajv's def.extraError: the error is added to the others,
// and outside a composite rule the function returns with all of them.
func (f *frame) failExtra(composite bool, err *Error) {
	f.errors = append(f.errors, err)
	if !composite {
		f.returned = true
	}
}

func (f *frame) reset(errs int) {
	f.errors = f.errors[:errs]
}

type ruleGroup struct {
	typeName string
	rules    []groupRule
}

type groupRule struct {
	keyword    string
	implements []string
}

// groups is ajv's RULES (lib/compile/rules.js), in order.
var groups = []ruleGroup{
	{"number", []groupRule{{"maximum", []string{"exclusiveMaximum"}}, {"minimum", []string{"exclusiveMinimum"}}, {"multipleOf", nil}, {"format", nil}}},
	{"string", []groupRule{{"maxLength", nil}, {"minLength", nil}, {"pattern", nil}, {"format", nil}}},
	{"array", []groupRule{{"maxItems", nil}, {"minItems", nil}, {"items", nil}, {"contains", nil}, {"uniqueItems", nil}}},
	{"object", []groupRule{{"maxProperties", nil}, {"minProperties", nil}, {"required", nil}, {"dependencies", nil}, {"propertyNames", nil},
		{"properties", []string{"additionalProperties", "patternProperties"}}}},
	{"", []groupRule{{"$ref", nil}, {"const", nil}, {"enum", nil}, {"not", nil}, {"anyOf", nil}, {"oneOf", nil}, {"allOf", nil}, {"if", nil}}},
}

var typeGroups = map[string]*ruleGroup{"number": &groups[0], "string": &groups[1], "array": &groups[2], "object": &groups[3]}

// knownTypes are ajv's RULES.types without a group of their own.
var knownTypes = map[string]bool{"integer": true, "boolean": true, "null": true}

func shouldUseRule(obj jsvalue.Object, r groupRule) bool {
	if _, ok := obj.Get(r.keyword); ok {
		return true
	}
	for _, k := range r.implements {
		if _, ok := obj.Get(k); ok {
			return true
		}
	}
	return false
}

func shouldUseGroup(obj jsvalue.Object, g *ruleGroup) bool {
	for _, r := range g.rules {
		if shouldUseRule(obj, r) {
			return true
		}
	}
	return false
}

// validate is validate.jst for one schema level. It returns whether the
// level added no error.
func (v *Validator) validate(s any, data any, composite bool, f *frame) bool {
	if b, ok := s.(bool); ok {
		if !b {
			f.fail(composite, v.newError("false schema", "boolean schema is false", jsvalue.Object{}, data, false, s))
			return false
		}
		return true
	}
	obj, _ := s.(jsvalue.Object)
	_, hasRefKeyword := obj.Get("$ref")
	if !hasRefKeyword && !hasRulesExcept(s, "$ref") {
		return true
	}
	errs := len(f.errors)

	types, typeIsArray := typeSchema(obj)
	if len(types) > 0 {
		group, hasGroup := typeGroups[types[0]]
		if typeIsArray || (!hasGroup && knownTypes[types[0]]) || (hasGroup && !shouldUseGroup(obj, group)) {
			if !checkDataTypes(types, data) {
				f.fail(composite, v.typeError(types, typeIsArray, data, obj))
				if f.returned {
					return false
				}
			}
		}
	}

	if hasRefKeyword {
		ref, _ := obj.Get("$ref")
		v.validateRef(ref.(string), data, composite, f)
		return !f.returned && len(f.errors) == errs
	}

	firstGroup := true
	for gi := range groups {
		g := &groups[gi]
		if !shouldUseGroup(obj, g) {
			continue
		}
		if !firstGroup && len(f.errors) != errs {
			break
		}
		firstGroup = false
		if g.typeName != "" {
			if checkDataType(g.typeName, data) {
				if !composite {
					v.assignDefaults(g.typeName, obj, data)
				}
				v.runRules(g, obj, data, composite, f)
			} else if len(types) == 1 && !typeIsArray && types[0] == g.typeName {
				f.fail(composite, v.typeError(types, false, data, obj))
			}
		} else {
			v.runRules(g, obj, data, composite, f)
		}
		if f.returned {
			return false
		}
	}
	return len(f.errors) == errs
}

func typeSchema(obj jsvalue.Object) ([]string, bool) {
	t, ok := obj.Get("type")
	if !ok {
		return nil, false
	}
	switch x := t.(type) {
	case string:
		return []string{x}, false
	case []any:
		var types []string
		for _, item := range x {
			if s, ok := item.(string); ok {
				types = append(types, s)
			}
		}
		return types, len(types) > 1
	}
	return nil, false
}

func checkDataTypes(types []string, data any) bool {
	for _, t := range types {
		if checkDataType(t, data) {
			return true
		}
	}
	return false
}

func (v *Validator) typeError(types []string, typeIsArray bool, data any, parent jsvalue.Object) *Error {
	name := types[0]
	if typeIsArray {
		name = strings.Join(types, ",")
	}
	schema, _ := parent.Get("type")
	return v.newError("type", "should be "+name, jsvalue.Object{{Key: "type", Value: name}}, data, schema, parent)
}

// assignDefaults is def.defaultProperties and def.defaultItems.
func (v *Validator) assignDefaults(typeName string, obj jsvalue.Object, data any) {
	switch typeName {
	case "object":
		props, ok := obj.Get("properties")
		po, isObject := props.(jsvalue.Object)
		o, dataIsObject := data.(*object)
		if !ok || !isObject || !dataIsObject {
			return
		}
		for _, e := range po {
			if d, has := get(e.Value, "default"); has && o.get(e.Key) == jsvalue.Undefined {
				o.set(e.Key, toData(d))
			}
		}
	case "array":
		items, _ := obj.Get("items")
		list, isList := items.([]any)
		a, dataIsArray := data.(*array)
		if !isList || !dataIsArray {
			return
		}
		for i, item := range list {
			if d, has := get(item, "default"); has {
				for len(a.items) <= i {
					a.items = append(a.items, jsvalue.Undefined)
				}
				if a.items[i] == jsvalue.Undefined {
					a.items[i] = toData(d)
				}
			}
		}
	}
}

// runRules runs the keywords of a group; the first keyword that fails
// ends the group.
func (v *Validator) runRules(g *ruleGroup, obj jsvalue.Object, data any, composite bool, f *frame) {
	for _, r := range g.rules {
		if !shouldUseRule(obj, r) {
			continue
		}
		errs := len(f.errors)
		ok := v.runRule(r.keyword, obj, data, composite, f)
		if f.returned || !ok || len(f.errors) != errs {
			return
		}
	}
}

func (v *Validator) runRule(keyword string, obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get(keyword)
	switch keyword {
	case "maximum", "minimum":
		return v.limit(keyword, obj, data, composite, f)
	case "maxLength", "minLength":
		n := schema.(float64)
		length := float64(utf8.RuneCountInString(data.(string)))
		if (keyword == "maxLength" && length > n) || (keyword == "minLength" && length < n) {
			word := "shorter"
			if keyword == "maxLength" {
				word = "longer"
			}
			f.fail(composite, v.newError(keyword, "should NOT be "+word+" than "+jsvalue.NumberToString(n)+" characters",
				jsvalue.Object{{Key: "limit", Value: n}}, data, schema, obj))
			return false
		}
	case "pattern":
		re := v.patterns[schema.(string)]
		if !testPattern(re, data.(string)) {
			f.fail(composite, v.newError("pattern", `should match pattern "`+schema.(string)+`"`,
				jsvalue.Object{{Key: "pattern", Value: schema}}, data, schema, obj))
			return false
		}
	case "maxItems", "minItems":
		n := schema.(float64)
		length := float64(len(data.(*array).items))
		if (keyword == "maxItems" && length > n) || (keyword == "minItems" && length < n) {
			word := "fewer"
			if keyword == "maxItems" {
				word = "more"
			}
			f.fail(composite, v.newError(keyword, "should NOT have "+word+" than "+jsvalue.NumberToString(n)+" items",
				jsvalue.Object{{Key: "limit", Value: n}}, data, schema, obj))
			return false
		}
	case "maxProperties", "minProperties":
		n := schema.(float64)
		length := float64(objectKeyCount(data))
		if (keyword == "maxProperties" && length > n) || (keyword == "minProperties" && length < n) {
			word := "fewer"
			if keyword == "maxProperties" {
				word = "more"
			}
			f.fail(composite, v.newError(keyword, "should NOT have "+word+" than "+jsvalue.NumberToString(n)+" properties",
				jsvalue.Object{{Key: "limit", Value: n}}, data, schema, obj))
			return false
		}
	case "items":
		return v.items(obj, data, composite, f)
	case "uniqueItems":
		return v.uniqueItems(obj, data, composite, f)
	case "contains":
		return v.contains(obj, data, composite, f)
	case "dependencies":
		return v.dependencies(obj, data, composite, f)
	case "required":
		return v.required(obj, data, composite, f)
	case "propertyNames":
		return v.propertyNames(obj, data, composite, f)
	case "properties":
		return v.properties(obj, data, composite, f)
	case "const":
		if !equal(data, toData(schema)) {
			f.fail(composite, v.newError("const", "should be equal to constant", jsvalue.Object{{Key: "allowedValue", Value: schema}}, data, schema, obj))
			return false
		}
	case "enum":
		list, _ := schema.([]any)
		for _, allowed := range list {
			if equal(data, toData(allowed)) {
				return true
			}
		}
		f.fail(composite, v.newError("enum", "should be equal to one of the allowed values", jsvalue.Object{{Key: "allowedValues", Value: schema}}, data, schema, obj))
		return false
	case "not":
		return v.not(obj, data, composite, f)
	case "anyOf":
		return v.anyOf(obj, data, composite, f)
	case "oneOf":
		return v.oneOf(obj, data, composite, f)
	case "allOf":
		for _, sub := range schema.([]any) {
			if !hasRules(sub) {
				continue
			}
			if !v.validate(sub, data, composite, f) || f.returned {
				return false
			}
		}
	case "if":
		return v.ifThenElse(obj, data, composite, f)
	}
	return true
}

// objectOf returns the properties of an object; a regular expression
// has none.
func objectOf(data any) *object {
	if o, ok := data.(*object); ok {
		return o
	}
	return &object{values: map[string]any{}}
}

func objectKeyCount(data any) int {
	if o, ok := data.(*object); ok {
		return len(o.keys)
	}
	return 0
}

func testPattern(re *jsregex.RegExp, s string) bool {
	if re == nil {
		return false
	}
	ok, err := re.Test(jsregex.TextFromString(s))
	return err == nil && ok
}

// limit is _limit.jst without $data.
func (v *Validator) limit(keyword string, obj jsvalue.Object, data any, composite bool, f *frame) bool {
	isMax := keyword == "maximum"
	exclusiveKeyword, op, notOp := "exclusiveMinimum", ">", "<"
	if isMax {
		exclusiveKeyword, op, notOp = "exclusiveMaximum", "<", ">"
	}
	schemaValue, hasSchema := obj.Get(keyword)
	schemaExcl, hasExcl := obj.Get(exclusiveKeyword)
	exclNumber, exclIsNumber := schemaExcl.(float64)
	errorKeyword := keyword
	opStr := op
	exclusive := false
	limit, _ := schemaValue.(float64)
	if exclIsNumber && !hasSchema {
		exclusive = true
		errorKeyword = exclusiveKeyword
		limit = exclNumber
		notOp += "="
	} else {
		if exclIsNumber {
			if isMax {
				limit = min(exclNumber, limit)
			} else {
				limit = max(exclNumber, limit)
			}
		}
		if (exclIsNumber && exclNumber == limit) || (!exclIsNumber && hasExcl && schemaExcl == true) {
			exclusive = true
			errorKeyword = exclusiveKeyword
			notOp += "="
		} else {
			opStr += "="
		}
	}
	x := data.(float64)
	var failed bool
	switch notOp {
	case ">":
		failed = x > limit
	case ">=":
		failed = x >= limit
	case "<":
		failed = x < limit
	case "<=":
		failed = x <= limit
	}
	if failed || x != x {
		f.fail(composite, v.newError(errorKeyword, "should be "+opStr+" "+jsvalue.NumberToString(limit),
			jsvalue.Object{{Key: "comparison", Value: opStr}, {Key: "limit", Value: limit}, {Key: "exclusive", Value: exclusive}}, data, limit, obj))
		return false
	}
	return true
}

func (v *Validator) items(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	a := data.(*array)
	errs := len(f.errors)
	schema, _ := obj.Get("items")
	if list, isList := schema.([]any); isList {
		additional, hasAdditional := obj.Get("additionalItems")
		if hasAdditional && additional == false {
			if len(a.items) > len(list) {
				n := float64(len(list))
				f.fail(composite, v.newError("additionalItems", "should NOT have more than "+jsvalue.NumberToString(n)+" items",
					jsvalue.Object{{Key: "limit", Value: n}}, data, false, obj))
				return false
			}
		}
		for i, sub := range list {
			if !hasRules(sub) {
				continue
			}
			if len(a.items) > i {
				if !v.validate(sub, a.items[i], composite, f) || f.returned {
					return false
				}
			}
		}
		if _, isObject := additional.(jsvalue.Object); isObject && hasRules(additional) {
			for i := len(list); i < len(a.items); i++ {
				if !v.validate(additional, a.items[i], composite, f) || f.returned {
					return false
				}
			}
		}
	} else if hasRules(schema) {
		for _, item := range a.items {
			if !v.validate(schema, item, composite, f) || f.returned {
				return false
			}
		}
	}
	return len(f.errors) == errs
}

func (v *Validator) uniqueItems(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("uniqueItems")
	if !truthy(schema) {
		return true
	}
	items := data.(*array).items
	i, j := len(items), 0
	valid := true
	if i > 1 {
		itemsSchema, _ := obj.Get("items")
		itemType, _ := get(itemsSchema, "type")
		types, typeIsArray := []string(nil), false
		switch x := itemType.(type) {
		case string:
			types = []string{x}
		case []any:
			typeIsArray = true
			for _, t := range x {
				if s, ok := t.(string); ok {
					types = append(types, s)
				}
			}
		}
		if itemType == nil || itemType == "object" || itemType == "array" || (typeIsArray && (contains(types, "object") || contains(types, "array"))) {
		outer:
			for i--; i >= 0; i-- {
				for j = i - 1; j >= 0; j-- {
					if equal(items[i], items[j]) {
						valid = false
						break outer
					}
				}
			}
		} else {
			indices := map[string]int{}
			for i--; i >= 0; i-- {
				item := items[i]
				if !checkDataTypes(types, item) {
					continue
				}
				key := jsvalue.ToString(item)
				if typeIsArray {
					if s, ok := item.(string); ok {
						key = `"` + s
					}
				}
				if found, ok := indices[key]; ok {
					valid = false
					j = found
					break
				}
				indices[key] = i
			}
		}
	}
	if !valid {
		f.fail(composite, v.newError("uniqueItems", "should NOT have duplicate items (items ## "+strconv.Itoa(j)+" and "+strconv.Itoa(i)+" are identical)",
			jsvalue.Object{{Key: "i", Value: float64(i)}, {Key: "j", Value: float64(j)}}, data, schema, obj))
		return false
	}
	return true
}

func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case float64:
		return x != 0 && x == x
	case string:
		return x != ""
	}
	return v != jsvalue.Undefined
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var identifier = regexp.MustCompile(`(?i)^[a-z$_][a-z$_0-9]*$`)

// getProperty is ajv's util.getProperty: the accessor of a key in
// generated code.
func getProperty(key string) string {
	if identifier.MatchString(key) {
		return "." + key
	}
	return "['" + escapeQuotes(key) + "']"
}

func escapeQuotes(s string) string {
	s = strings.NewReplacer(`'`, `\'`, `\`, `\\`).Replace(s)
	return strings.NewReplacer("\n", `\n`, "\r", `\r`, "\f", `\f`, "\t", `\t`).Replace(s)
}

// required is required.jst: the required properties that properties.jst
// does not check, in order; the first missing one fails.
func (v *Validator) required(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("required")
	list, _ := schema.([]any)
	props, _ := obj.Get("properties")
	po, hasProps := props.(jsvalue.Object)
	var required []string
	for _, item := range list {
		name := jsvalue.ToString(item)
		if hasProps && len(po) > 0 {
			if sub, ok := po.Get(name); ok && hasRules(sub) {
				continue
			}
		}
		required = append(required, name)
	}
	o := objectOf(data)
	for _, name := range required {
		if o.get(name) == jsvalue.Undefined {
			missing := getProperty(name)
			f.fail(composite, v.newError("required", "should have required property '"+missing+"'",
				jsvalue.Object{{Key: "missingProperty", Value: missing}}, data, schema, obj))
			return false
		}
	}
	return true
}

// contains is contains.jst: some item validates against the schema, or,
// for a schema without rules, the array is not empty. The items' errors
// are dropped when one validates.
func (v *Validator) contains(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("contains")
	items := data.(*array).items
	nonEmpty := hasRules(schema)
	errs := len(f.errors)
	valid := len(items) > 0
	if nonEmpty {
		valid = false
		for _, item := range items {
			if v.validate(schema, item, true, f) {
				valid = true
				break
			}
		}
	}
	if !valid {
		f.fail(composite, v.newError("contains", "should contain a valid item", jsvalue.Object{}, data, schema, obj))
		return false
	}
	if nonEmpty {
		f.reset(errs)
	}
	return true
}

// dependencies is dependencies.jst without allErrors: for each property
// whose dependencies are a list of properties, in the schema's key order,
// a present property whose first missing dependency fails the keyword;
// then each dependency schema with rules is validated when its property
// is present, and the first that fails ends the keyword.
func (v *Validator) dependencies(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("dependencies")
	deps, _ := schema.(jsvalue.Object)
	o := objectOf(data)
	keys := make([]string, 0, len(deps))
	for _, e := range deps {
		if e.Key != "__proto__" {
			keys = append(keys, e.Key)
		}
	}
	keys = jsvalue.OwnKeys(keys)
	var schemaDeps []string
	for _, property := range keys {
		value, _ := deps.Get(property)
		list, isList := value.([]any)
		if !isList {
			schemaDeps = append(schemaDeps, property)
			continue
		}
		if len(list) == 0 || o.get(property) == jsvalue.Undefined {
			continue
		}
		names := make([]string, len(list))
		for i, item := range list {
			names[i] = jsvalue.ToString(item)
		}
		for _, name := range names {
			if o.get(name) != jsvalue.Undefined {
				continue
			}
			message := "should have property " + names[0]
			if len(names) > 1 {
				message = "should have properties " + strings.Join(names, ", ")
			}
			f.fail(composite, v.newError("dependencies", message+" when property "+property+" is present", jsvalue.Object{
				{Key: "property", Value: property},
				{Key: "missingProperty", Value: getProperty(name)},
				{Key: "depsCount", Value: float64(len(names))},
				{Key: "deps", Value: strings.Join(names, ", ")},
			}, data, schema, obj))
			return false
		}
	}
	for _, property := range schemaDeps {
		sub, _ := deps.Get(property)
		if !hasRules(sub) || o.get(property) == jsvalue.Undefined {
			continue
		}
		if !v.validate(sub, data, composite, f) || f.returned {
			return false
		}
	}
	return true
}

func (v *Validator) propertyNames(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("propertyNames")
	if !hasRules(schema) {
		return true
	}
	errs := len(f.errors)
	for _, key := range objectOf(data).ownKeys() {
		if !v.validate(schema, key, true, f) {
			f.failExtra(composite, v.newError("propertyNames", "property name '"+key+"' is invalid",
				jsvalue.Object{{Key: "propertyName", Value: key}}, data, schema, obj))
			break
		}
	}
	return len(f.errors) == errs
}

// properties is properties.jst: additionalProperties first, then
// properties, then patternProperties.
func (v *Validator) properties(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	o := objectOf(data)
	errs := len(f.errors)
	propsSchema, _ := obj.Get("properties")
	po, _ := propsSchema.(jsvalue.Object)
	var schemaKeys []string
	for _, e := range po {
		if e.Key != "__proto__" {
			schemaKeys = append(schemaKeys, e.Key)
		}
	}
	ppSchema, _ := obj.Get("patternProperties")
	pp, _ := ppSchema.(jsvalue.Object)
	var patternKeys []string
	for _, e := range pp {
		if e.Key != "__proto__" {
			patternKeys = append(patternKeys, e.Key)
		}
	}
	additional, hasAdditional := obj.Get("additionalProperties")
	noAdditional := hasAdditional && additional == false
	additionalObject, additionalIsSchema := additional.(jsvalue.Object)
	additionalIsSchema = additionalIsSchema && len(additionalObject) > 0
	someProperties := len(schemaKeys) > 0 || len(patternKeys) > 0

	if noAdditional || additionalIsSchema {
		valid := true
		for _, key := range o.ownKeys() {
			if someProperties {
				isAdditional := !contains(schemaKeys, key)
				for _, p := range patternKeys {
					if !isAdditional {
						break
					}
					if testPattern(v.patterns[p], key) {
						isAdditional = false
					}
				}
				if !isAdditional {
					continue
				}
			}
			if noAdditional {
				valid = false
				f.fail(composite, v.newError("additionalProperties", "should NOT have additional properties",
					jsvalue.Object{{Key: "additionalProperty", Value: key}}, data, false, obj))
				break
			}
			if !v.validate(additional, o.values[key], composite, f) {
				valid = false
				break
			}
			if f.returned {
				return false
			}
		}
		if f.returned || !valid {
			return false
		}
	}

	required := map[string]bool{}
	if r, ok := obj.Get("required"); ok {
		if list, isList := r.([]any); isList {
			for _, item := range list {
				required[jsvalue.ToString(item)] = true
			}
		}
	}
	for _, key := range schemaKeys {
		sub, _ := po.Get(key)
		if !hasRules(sub) {
			continue
		}
		_, hasDefault := get(sub, "default")
		hasDefault = hasDefault && !composite
		value := o.get(key)
		switch {
		case hasDefault:
			if !v.validate(sub, value, composite, f) || f.returned {
				return false
			}
		case required[key] && value == jsvalue.Undefined:
			f.fail(composite, v.newError("required", "should have required property '"+key+"'",
				jsvalue.Object{{Key: "missingProperty", Value: key}}, data, nil, obj))
			return false
		case value == jsvalue.Undefined:
		default:
			if !v.validate(sub, value, composite, f) || f.returned {
				return false
			}
		}
	}
	for _, pattern := range patternKeys {
		sub, _ := pp.Get(pattern)
		if !hasRules(sub) {
			continue
		}
		for _, key := range o.ownKeys() {
			if !testPattern(v.patterns[pattern], key) {
				continue
			}
			if !v.validate(sub, o.values[key], composite, f) || f.returned {
				return false
			}
		}
	}
	return len(f.errors) == errs
}

func (v *Validator) not(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("not")
	if !hasRules(schema) {
		f.errors = append(f.errors, v.newError("not", "should NOT be valid", jsvalue.Object{}, data, schema, obj))
		return false
	}
	errs := len(f.errors)
	valid := v.validate(schema, data, true, f)
	f.reset(errs)
	if valid {
		f.fail(composite, v.newError("not", "should NOT be valid", jsvalue.Object{}, data, schema, obj))
		return false
	}
	return true
}

func (v *Validator) anyOf(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("anyOf")
	list := schema.([]any)
	for _, sub := range list {
		if !hasRules(sub) {
			return true
		}
	}
	errs := len(f.errors)
	valid := false
	for _, sub := range list {
		if v.validate(sub, data, true, f) {
			valid = true
			break
		}
	}
	if !valid {
		f.failExtra(composite, v.newError("anyOf", "should match some schema in anyOf", jsvalue.Object{}, data, schema, obj))
		return false
	}
	f.reset(errs)
	return true
}

func (v *Validator) oneOf(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	schema, _ := obj.Get("oneOf")
	list := schema.([]any)
	errs := len(f.errors)
	valid, prevValid := false, false
	var passing any
	for i, sub := range list {
		nextValid := true
		if hasRules(sub) {
			nextValid = v.validate(sub, data, true, f)
		}
		if i > 0 && nextValid && prevValid {
			valid = false
			passing = []any{passing, float64(i)}
			break
		}
		if nextValid {
			valid, prevValid = true, true
			passing = float64(i)
		}
	}
	if !valid {
		f.failExtra(composite, v.newError("oneOf", "should match exactly one schema in oneOf",
			jsvalue.Object{{Key: "passingSchemas", Value: passing}}, data, schema, obj))
		return false
	}
	f.reset(errs)
	return true
}

// ifThenElse is if.jst: then and else run in the composite state of the
// schema that has them.
func (v *Validator) ifThenElse(obj jsvalue.Object, data any, composite bool, f *frame) bool {
	ifSchema, _ := obj.Get("if")
	thenSchema, hasThen := obj.Get("then")
	elseSchema, hasElse := obj.Get("else")
	thenPresent := hasThen && hasRules(thenSchema)
	elsePresent := hasElse && hasRules(elseSchema)
	if !thenPresent && !elsePresent {
		return true
	}
	errs := len(f.errors)
	nextValid := v.validate(ifSchema, data, true, f)
	f.reset(errs)
	valid := true
	clause := ""
	if nextValid && thenPresent {
		valid = v.validate(thenSchema, data, composite, f)
		clause = "then"
	} else if !nextValid && elsePresent {
		valid = v.validate(elseSchema, data, composite, f)
		clause = "else"
	}
	if f.returned {
		return false
	}
	if !valid {
		f.failExtra(composite, v.newError("if", `should match "`+clause+`" schema`,
			jsvalue.Object{{Key: "failingKeyword", Value: clause}}, data, ifSchema, obj))
		return false
	}
	return true
}

// validateRef is ref.jst: an inlined target is validated in this
// function, another one as a function of its own, whose errors are added
// to these.
func (v *Validator) validateRef(ref string, data any, composite bool, f *frame) {
	var target *refTarget
	if ref == "#" || ref == "#/" {
		target = &refTarget{schema: v.root}
	} else {
		target = v.refs[ref]
	}
	if target == nil {
		// missingRefs "ignore": the reference is valid.
		return
	}
	if target.inline {
		v.validate(target.schema, data, composite, f)
		return
	}
	sub := &frame{}
	if !v.validate(target.schema, data, false, sub) || len(sub.errors) > 0 {
		f.errors = append(f.errors, sub.errors...)
	}
}
