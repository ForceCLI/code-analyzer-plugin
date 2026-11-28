package linter

import (
	"encoding/json"
	"errors"
	"sort"
	"strings"
	"sync"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/ajv"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
)

// This file ports the validation of rule options of ESLint 9.39.5's
// lib/config/config.js: getRuleOptionsSchema, getOrCreateValidator,
// the merging of meta.defaultOptions and validateRulesConfig with its
// error messages.

// RuleOptionsError is the error that Config#validateRulesConfig throws for
// options that do not match the rule's schema.
type RuleOptionsError struct {
	RuleID string
	Errors []*ajv.Error
}

func (e *RuleOptionsError) Error() string {
	var b strings.Builder
	b.WriteString(`Key "rules": Key "` + e.RuleID + `":` + "\n")
	for _, err := range e.Errors {
		b.WriteString(optionErrorLine(err))
	}
	return b.String()
}

// RuleSchemaError is ESLint's InvalidRuleOptionsSchemaError: the rule's
// meta.schema cannot be compiled. ESLint throws it out of the linting of
// the file, for configured and inline options alike.
type RuleSchemaError struct {
	RuleID string
	Err    error
}

func (e *RuleSchemaError) Error() string {
	return "Error while processing options validation schema of rule '" + e.RuleID + "': " + e.Err.Error()
}

func (e *RuleSchemaError) Unwrap() error { return e.Err }

// optionErrorLine formats an ajv error as validateRulesConfig does.
func optionErrorLine(e *ajv.Error) string {
	data, ok := ajv.Stringify(e.Data)
	if !ok {
		data = "undefined"
	}
	if e.Keyword == "additionalProperties" && e.Schema == false {
		parent, _ := e.ParentSchema.(jsvalue.Object)
		properties, hasProperties := parent.Get("properties")
		object, isObject := properties.(jsvalue.Object)
		property, isString := e.Params.Get("additionalProperty")
		if hasProperties && isObject && isString {
			var expected []string
			for _, k := range jsvalue.OwnKeys(object.Keys()) {
				expected = append(expected, `"`+k+`"`)
			}
			return "\tValue " + data + " " + e.Message + ".\n\t\tUnexpected property \"" + property.(string) +
				"\". Expected properties: " + strings.Join(expected, ", ") + ".\n"
		}
	}
	return "\tValue " + data + " " + e.Message + ".\n"
}

// InlineConfigProblem is the message ESLint reports at an /* eslint */
// comment whose options are invalid, from the message of the validation
// error.
func InlineConfigProblem(ruleID string, err error) string {
	message := err.Error()
	var base string
	if strings.HasPrefix(message, `Key "rules":`) {
		base = message[strings.Index(message[12:], ":")+12+1:]
	} else {
		base = message[strings.Index(message, ":")+1:]
	}
	return "Inline configuration for rule \"" + ruleID + "\" is invalid:\n\t" + jsvalue.Trim(base) + "\n"
}

type ruleOptionsValidator struct {
	// validator is nil when meta.schema is false.
	validator *ajv.Validator
	// defaults are meta.defaultOptions, with objects as jsvalue.Object in
	// their order.
	defaults []any
	err      error
}

var ruleOptionsValidators sync.Map

// noOptionsSchema is the schema of rules without meta.schema or with
// meta.schema [].
var noOptionsSchema = jsvalue.Object{{Key: "type", Value: "array"}, {Key: "minItems", Value: 0.0}, {Key: "maxItems", Value: 0.0}}

// ruleOptionsSchema is getRuleOptionsSchema: nil for meta.schema false.
func ruleOptionsSchema(raw json.RawMessage) (any, error) {
	if len(raw) == 0 {
		return noOptionsSchema, nil
	}
	schema, err := ajv.ParseJSON(raw)
	if err != nil {
		return nil, err
	}
	switch x := schema.(type) {
	case nil:
		return noOptionsSchema, nil
	case bool:
		if !x {
			return nil, nil
		}
	case []any:
		if len(x) == 0 {
			return noOptionsSchema, nil
		}
		return jsvalue.Object{
			{Key: "type", Value: "array"},
			{Key: "items", Value: x},
			{Key: "minItems", Value: 0.0},
			{Key: "maxItems", Value: float64(len(x))},
		}, nil
	case jsvalue.Object:
		return x, nil
	}
	return nil, errors.New("Rule's `meta.schema` must be an array or object")
}

// optionsValidatorOf returns the compiled schema of a rule. The cache key
// is the rule's ID, schema and default options rather than the *Rule, since
// tests create copies of rules with other create functions.
func optionsValidatorOf(ruleID string, rule *Rule) *ruleOptionsValidator {
	key := ruleID + "\x00" + string(rule.Meta.Schema) + "\x00" + string(rule.Meta.DefaultOptionsJSON)
	if len(rule.Meta.DefaultOptionsJSON) == 0 && rule.Meta.DefaultOptions != nil {
		defaults, _ := json.Marshal(rule.Meta.DefaultOptions)
		key += "\x00" + string(defaults)
	}
	if v, ok := ruleOptionsValidators.Load(key); ok {
		return v.(*ruleOptionsValidator)
	}
	v := &ruleOptionsValidator{}
	if len(rule.Meta.DefaultOptionsJSON) > 0 {
		if defaults, err := ajv.ParseJSON(rule.Meta.DefaultOptionsJSON); err == nil {
			v.defaults, _ = defaults.([]any)
		}
	} else if rule.Meta.DefaultOptions != nil {
		v.defaults = toOrderedValues(rule.Meta.DefaultOptions)
	}
	schema, err := ruleOptionsSchema(rule.Meta.Schema)
	if err == nil && schema != nil {
		v.validator, err = ajv.Compile(schema)
	}
	if err != nil {
		v.err = &RuleSchemaError{RuleID: ruleID, Err: err}
	}
	actual, _ := ruleOptionsValidators.LoadOrStore(key, v)
	return actual.(*ruleOptionsValidator)
}

// NormalizeRuleOptions returns the options of a configured rule as ESLint
// gives them to the rule: merged with meta.defaultOptions and validated
// against the rule's schema, which assigns the schema's defaults. The
// error is a *RuleOptionsError for options the schema rejects and a
// *RuleSchemaError for a schema that does not compile. The options passed
// in are not changed.
func NormalizeRuleOptions(ruleID string, rule *Rule, options []any) ([]any, error) {
	v := optionsValidatorOf(ruleID, rule)
	merged := mergeDefaultOptions(v.defaults, toOrderedValues(options))
	if v.err != nil {
		return toOptionValues(merged), v.err
	}
	return validateMergedOptions(ruleID, v, merged)
}

func validateMergedOptions(ruleID string, v *ruleOptionsValidator, merged []any) ([]any, error) {
	if v.validator == nil {
		return toOptionValues(merged), nil
	}
	validated, errs := v.validator.Validate(merged)
	result, _ := validated.([]any)
	// ESLint validates a copy of the list of options (ruleOptions.slice(1)),
	// so the defaults ajv assigns to elements of the list itself are lost;
	// those it assigns inside objects of the list are kept.
	final := make([]any, len(merged))
	for i, option := range merged {
		if option == jsvalue.Undefined || i >= len(result) {
			final[i] = option
		} else {
			final[i] = result[i]
		}
	}
	if len(errs) > 0 {
		return toOptionValues(final), &RuleOptionsError{RuleID: ruleID, Errors: errs}
	}
	return toOptionValues(final), nil
}

// ValidateRuleSchema compiles the options schema of a rule and returns the
// *RuleSchemaError of a schema that does not compile.
func ValidateRuleSchema(ruleID string, rule *Rule) error {
	return optionsValidatorOf(ruleID, rule).err
}

// toOrderedValues converts options to the forms the validator reads:
// objects become jsvalue.Object, maps with their keys sorted.
func toOrderedValues(values []any) []any {
	if values == nil {
		return nil
	}
	result := make([]any, len(values))
	for i, v := range values {
		result[i] = toOrderedValue(v)
	}
	return result
}

func toOrderedValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		o := make(jsvalue.Object, 0, len(x))
		for _, k := range keys {
			o = append(o, jsvalue.Entry{Key: k, Value: toOrderedValue(x[k])})
		}
		return o
	case jsvalue.Object:
		o := make(jsvalue.Object, len(x))
		for i, e := range x {
			o[i] = jsvalue.Entry{Key: e.Key, Value: toOrderedValue(e.Value)}
		}
		return o
	case []any:
		return toOrderedValues(x)
	}
	return v
}

// mergeDefaultOptions is deepMergeArrays of lib/shared/deep-merge-arrays.js
// on ordered objects.
func mergeDefaultOptions(first, second []any) []any {
	if first == nil || second == nil {
		if second != nil {
			return second
		}
		if first != nil {
			return first
		}
		return []any{}
	}
	result := make([]any, 0, max(len(first), len(second)))
	for i, value := range first {
		if i < len(second) {
			result = append(result, mergeDefaultObjects(value, second[i]))
		} else {
			result = append(result, value)
		}
	}
	if len(second) > len(first) {
		result = append(result, second[len(first):]...)
	}
	return result
}

func isObjectNotArray(v any) bool {
	switch v.(type) {
	case jsvalue.Object, jsvalue.RegExp:
		return true
	}
	return false
}

func mergeDefaultObjects(first, second any) any {
	if second == jsvalue.Undefined {
		return first
	}
	if !isObjectNotArray(first) || !isObjectNotArray(second) {
		return second
	}
	// A regular expression has no own enumerable properties.
	a, _ := first.(jsvalue.Object)
	b, _ := second.(jsvalue.Object)
	result := make(jsvalue.Object, len(a), len(a)+len(b))
	copy(result, a)
	for _, e := range b {
		if av, ok := a.Get(e.Key); ok {
			result.Set(e.Key, mergeDefaultObjects(av, e.Value))
		} else {
			result.Set(e.Key, e.Value)
		}
	}
	return result
}
