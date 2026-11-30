package tseslint

import (
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/tsutil"
	tu "github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/tseslint/typeutil"
	"github.com/ForceCLI/code-analyzer-plugin/engines/regex/jsregex"
	"github.com/microsoft/typescript-go/pkg/tsapi"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// This file ports naming-convention-utils of the plugin: enums.js,
// format.js, parse-options.js, shared.js and validator.js.

// ncPredefinedFormats are the values of PredefinedFormats, by name.
var ncPredefinedFormats = map[string]int{
	"camelCase":        1,
	"strictCamelCase":  2,
	"PascalCase":       3,
	"StrictPascalCase": 4,
	"snake_case":       5,
	"UPPER_CASE":       6,
}

var ncPredefinedFormatNames = map[int]string{1: "camelCase", 2: "strictCamelCase", 3: "PascalCase", 4: "StrictPascalCase", 5: "snake_case", 6: "UPPER_CASE"}

const (
	ncUnderscoreForbid = 1 + iota
	ncUnderscoreAllow
	ncUnderscoreRequire
	ncUnderscoreRequireDouble
	ncUnderscoreAllowDouble
	ncUnderscoreAllowSingleOrDouble
)

var ncUnderscoreOptions = map[string]int{
	"forbid":              ncUnderscoreForbid,
	"allow":               ncUnderscoreAllow,
	"require":             ncUnderscoreRequire,
	"requireDouble":       ncUnderscoreRequireDouble,
	"allowDouble":         ncUnderscoreAllowDouble,
	"allowSingleOrDouble": ncUnderscoreAllowSingleOrDouble,
}

// ncSelectorNames are the names of Selectors, in the order of the enum.
var ncSelectorNames = []string{
	"variable", "function", "parameter",
	"parameterProperty", "classicAccessor", "enumMember", "classMethod", "objectLiteralMethod", "typeMethod", "classProperty", "objectLiteralProperty", "typeProperty", "autoAccessor",
	"class", "interface", "typeAlias", "enum", "typeParameter",
	"import",
}

// ncSelectors are the values of Selectors, by name.
var ncSelectors = func() map[string]int {
	m := map[string]int{}
	for i, name := range ncSelectorNames {
		m[name] = 1 << i
	}
	return m
}()

// ncMetaSelectors are the values of MetaSelectors, by name.
var ncMetaSelectors = map[string]int{
	"default":      -1,
	"variableLike": 7,
	"memberLike":   8184,
	"typeLike":     253952,
	"method":       448,
	"property":     3584,
	"accessor":     4112,
}

// Modifiers.
const (
	ncModConst = 1 << iota
	ncModReadonly
	ncModStatic
	ncModPublic
	ncModProtected
	ncModPrivate
	ncModHashPrivate
	ncModAbstract
	ncModDestructured
	ncModGlobal
	ncModExported
	ncModUnused
	ncModRequiresQuotes
	ncModOverride
	ncModAsync
	ncModDefault
	ncModNamespace
)

var ncModifiers = map[string]int{
	"const":          ncModConst,
	"readonly":       ncModReadonly,
	"static":         ncModStatic,
	"public":         ncModPublic,
	"protected":      ncModProtected,
	"private":        ncModPrivate,
	"#private":       ncModHashPrivate,
	"abstract":       ncModAbstract,
	"destructured":   ncModDestructured,
	"global":         ncModGlobal,
	"exported":       ncModExported,
	"unused":         ncModUnused,
	"requiresQuotes": ncModRequiresQuotes,
	"override":       ncModOverride,
	"async":          ncModAsync,
	"default":        ncModDefault,
	"namespace":      ncModNamespace,
}

// TypeModifiers.
const (
	ncTypeBoolean = 131072 << iota
	ncTypeString
	ncTypeNumber
	ncTypeFunction
	ncTypeArray
)

var ncTypeModifiers = map[string]int{
	"boolean":  ncTypeBoolean,
	"string":   ncTypeString,
	"number":   ncTypeNumber,
	"function": ncTypeFunction,
	"array":    ncTypeArray,
}

var ncTypeModifierNames = map[int]string{ncTypeBoolean: "boolean", ncTypeString: "string", ncTypeNumber: "number"}

// isMetaSelector is shared.js's isMetaSelector of a selector's value: `in
// MetaSelectors` finds the enum's reverse mapping of the value.
func ncIsMetaSelector(selector int) bool {
	for _, v := range ncMetaSelectors {
		if v == selector {
			return true
		}
	}
	return false
}

func ncIsMethodOrPropertySelector(selector int) bool {
	return selector == ncMetaSelectors["method"] || selector == ncMetaSelectors["property"]
}

// ncSelectorTypeToMessageString is shared.js's selectorTypeToMessageString.
func ncSelectorTypeToMessageString(selectorType string) string {
	var b strings.Builder
	for _, r := range selectorType {
		if r >= 'A' && r <= 'Z' {
			b.WriteByte(' ')
		}
		b.WriteRune(r)
	}
	s := b.String()
	if s == "" {
		return s
	}
	return jsUpperCaseOfCodeUnit(s[:1]) + s[1:]
}

// ncRegex is a RegExp of a filter or custom option, created with the "u"
// flag, and the option's match.
type ncRegex struct {
	match bool
	regex *jsregex.RegExp
}

func (r *ncRegex) test(s string) bool {
	ok, err := r.regex.Test(jsregex.TextFromString(s))
	return err == nil && ok
}

// ncNormalizedSelector is a normalized option of one selector.
type ncNormalizedSelector struct {
	selector           int
	custom             *ncRegex
	filter             *ncRegex
	format             []int
	leadingUnderscore  int
	trailingUnderscore int
	modifiers          []int
	prefix             []string
	suffix             []string
	types              []int
	modifierWeight     int
}

func ncNewRegex(source string) *jsregex.RegExp {
	re, err := jsregex.New(source, "u")
	if err != nil {
		panic(linter.SyntaxError("Invalid regular expression: /" + source + "/u: " + err.Error()))
	}
	return re
}

func ncStrings(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, item := range list {
		s, _ := item.(string)
		out = append(out, s)
	}
	return out
}

// ncNormalizeOption is parse-options.js's normalizeOption.
func ncNormalizeOption(option map[string]any) []ncNormalizedSelector {
	weight := 0
	modifiers, hasModifiers := option["modifiers"].([]any)
	for _, m := range modifiers {
		s, _ := m.(string)
		weight |= ncModifiers[s]
	}
	types, hasTypes := option["types"].([]any)
	for _, t := range types {
		s, _ := t.(string)
		weight |= ncTypeModifiers[s]
	}
	filterValue, hasFilter := option["filter"]
	if hasFilter && filterValue != nil {
		weight |= 1 << 30
	}
	n := ncNormalizedSelector{modifierWeight: weight}
	if custom, ok := option["custom"].(map[string]any); ok {
		match, _ := custom["match"].(bool)
		source, _ := custom["regex"].(string)
		n.custom = &ncRegex{match: match, regex: ncNewRegex(source)}
	}
	if hasFilter && filterValue != nil {
		switch f := filterValue.(type) {
		case string:
			n.filter = &ncRegex{match: true, regex: ncNewRegex(f)}
		case map[string]any:
			match, _ := f["match"].(bool)
			source, _ := f["regex"].(string)
			n.filter = &ncRegex{match: match, regex: ncNewRegex(source)}
		}
	}
	if format, ok := option["format"].([]any); ok {
		n.format = []int{}
		for _, f := range format {
			s, _ := f.(string)
			n.format = append(n.format, ncPredefinedFormats[s])
		}
	}
	if s, ok := option["leadingUnderscore"].(string); ok {
		n.leadingUnderscore = ncUnderscoreOptions[s]
	}
	if s, ok := option["trailingUnderscore"].(string); ok {
		n.trailingUnderscore = ncUnderscoreOptions[s]
	}
	if hasModifiers {
		n.modifiers = []int{}
		for _, m := range modifiers {
			s, _ := m.(string)
			n.modifiers = append(n.modifiers, ncModifiers[s])
		}
	}
	if prefix := ncStrings(option["prefix"]); len(prefix) > 0 {
		n.prefix = prefix
	}
	if suffix := ncStrings(option["suffix"]); len(suffix) > 0 {
		n.suffix = suffix
	}
	if hasTypes {
		n.types = []int{}
		for _, t := range types {
			s, _ := t.(string)
			n.types = append(n.types, ncTypeModifiers[s])
		}
	}
	var selectors []string
	switch s := option["selector"].(type) {
	case []any:
		selectors = ncStrings(s)
	case string:
		selectors = []string{s}
	}
	var out []ncNormalizedSelector
	for _, selector := range selectors {
		c := n
		if v, ok := ncMetaSelectors[selector]; ok {
			c.selector = v
		} else {
			c.selector = ncSelectors[selector]
		}
		out = append(out, c)
	}
	return out
}

// ncValidator checks a name node with its modifiers.
type ncValidator func(node ast.Node, modifiers int)

// ncParseOptions is parse-options.js's parseOptions: a validator for each
// selector.
func ncParseOptions(ctx *linter.RuleContext, options []any) map[string]ncValidator {
	var normalized []ncNormalizedSelector
	for _, option := range options {
		m, _ := option.(map[string]any)
		normalized = append(normalized, ncNormalizeOption(m)...)
	}
	validators := map[string]ncValidator{}
	for _, name := range ncSelectorNames {
		validators[name] = ncCreateValidator(name, ctx, normalized)
	}
	return validators
}

// ncName is the name a validator checks: an identifier's name, or the
// string of a literal's value.
func ncName(node ast.Node) string {
	switch n := node.(type) {
	case *ast.Identifier:
		return n.Name
	case *ast.PrivateIdentifier:
		return n.Name
	case *ast.Literal:
		return tsutil.LiteralString(n)
	}
	return "undefined"
}

// ncCreateValidator is validator.js's createValidator.
func ncCreateValidator(typeName string, ctx *linter.RuleContext, allConfigs []ncNormalizedSelector) ncValidator {
	selectorType := ncSelectors[typeName]
	var configs []ncNormalizedSelector
	for _, c := range allConfigs {
		if c.selector&selectorType != 0 || c.selector == ncMetaSelectors["default"] {
			configs = append(configs, c)
		}
	}
	compare := func(a, b ncNormalizedSelector) int {
		if a.selector == b.selector {
			return b.modifierWeight - a.modifierWeight
		}
		aIsMeta, bIsMeta := ncIsMetaSelector(a.selector), ncIsMetaSelector(b.selector)
		if aIsMeta && !bIsMeta {
			return 1
		}
		if !aIsMeta && bIsMeta {
			return -1
		}
		aIsMethodOrProperty, bIsMethodOrProperty := ncIsMethodOrPropertySelector(a.selector), ncIsMethodOrPropertySelector(b.selector)
		if aIsMethodOrProperty && !bIsMethodOrProperty {
			return -1
		}
		if !aIsMethodOrProperty && bIsMethodOrProperty {
			return 1
		}
		return b.selector - a.selector
	}
	sort.SliceStable(configs, func(i, j int) bool { return compare(configs[i], configs[j]) < 0 })

	messageType := ncSelectorTypeToMessageString(typeName)
	report := func(node ast.Node, messageID string, data map[string]any) {
		data["type"] = messageType
		ctx.Report(linter.ReportDescriptor{Node: node, MessageID: messageID, Data: data})
	}

	validateUnderscore := func(position string, config ncNormalizedSelector, name string, node ast.Node, originalName string) (string, bool) {
		option := config.leadingUnderscore
		if position == "trailing" {
			option = config.trailingUnderscore
		}
		if option == 0 {
			return name, true
		}
		leading := position == "leading"
		hasSingle := func() bool {
			if leading {
				return strings.HasPrefix(name, "_")
			}
			return strings.HasSuffix(name, "_")
		}
		trimSingle := func() string {
			if leading {
				return name[1:]
			}
			return name[:len(name)-1]
		}
		hasDouble := func() bool {
			if leading {
				return strings.HasPrefix(name, "__")
			}
			return strings.HasSuffix(name, "__")
		}
		trimDouble := func() string {
			if leading {
				return name[2:]
			}
			return name[:len(name)-2]
		}
		switch option {
		case ncUnderscoreAllow:
			if hasSingle() {
				return trimSingle(), true
			}
			return name, true
		case ncUnderscoreAllowDouble:
			if hasDouble() {
				return trimDouble(), true
			}
			return name, true
		case ncUnderscoreAllowSingleOrDouble:
			if hasDouble() {
				return trimDouble(), true
			}
			if hasSingle() {
				return trimSingle(), true
			}
			return name, true
		case ncUnderscoreForbid:
			if hasSingle() {
				report(node, "unexpectedUnderscore", map[string]any{"count": "one", "name": originalName, "position": position})
				return "", false
			}
			return name, true
		case ncUnderscoreRequire:
			if !hasSingle() {
				report(node, "missingUnderscore", map[string]any{"count": "one", "name": originalName, "position": position})
				return "", false
			}
			return trimSingle(), true
		case ncUnderscoreRequireDouble:
			if !hasDouble() {
				report(node, "missingUnderscore", map[string]any{"count": "two", "name": originalName, "position": position})
				return "", false
			}
			return trimDouble(), true
		}
		return "", false
	}

	validateAffix := func(position string, config ncNormalizedSelector, name string, node ast.Node, originalName string) (string, bool) {
		affixes := config.prefix
		if position == "suffix" {
			affixes = config.suffix
		}
		if len(affixes) == 0 {
			return name, true
		}
		for _, affix := range affixes {
			if position == "prefix" {
				if strings.HasPrefix(name, affix) {
					return name[len(affix):], true
				}
			} else if strings.HasSuffix(name, affix) {
				if affix == "" {
					// name.slice(0, -0) is the empty string.
					return "", true
				}
				return name[:len(name)-len(affix)], true
			}
		}
		report(node, "missingAffix", map[string]any{"affixes": strings.Join(affixes, ", "), "name": originalName, "position": position})
		return "", false
	}

	validateCustom := func(config ncNormalizedSelector, name string, node ast.Node, originalName string) bool {
		custom := config.custom
		if custom == nil {
			return true
		}
		result := custom.test(name)
		if custom.match && result || !custom.match && !result {
			return true
		}
		regexMatch := "not match"
		if custom.match {
			regexMatch = "match"
		}
		report(node, "satisfyCustom", map[string]any{"name": originalName, "regex": custom.regex.String(), "regexMatch": regexMatch})
		return false
	}

	validatePredefinedFormat := func(config ncNormalizedSelector, name string, node ast.Node, originalName string, modifiers int) bool {
		formats := config.format
		if len(formats) == 0 {
			return true
		}
		if modifiers&ncModRequiresQuotes == 0 {
			for _, format := range formats {
				if ncFormatCheck(format, name) {
					return true
				}
			}
		}
		var names []string
		for _, f := range formats {
			names = append(names, ncPredefinedFormatNames[f])
		}
		messageID := "doesNotMatchFormatTrimmed"
		if originalName == name {
			messageID = "doesNotMatchFormat"
		}
		report(node, messageID, map[string]any{"formats": strings.Join(names, ", "), "name": originalName, "processedName": name})
		return false
	}

	return func(node ast.Node, modifiers int) {
		originalName := ncName(node)
		for _, config := range configs {
			if config.filter != nil {
				if config.filter.test(originalName) != config.filter.match {
					continue
				}
			}
			missing := false
			for _, m := range config.modifiers {
				if modifiers&m == 0 {
					missing = true
					break
				}
			}
			if missing {
				continue
			}
			if !ncIsCorrectType(node, config, ctx, selectorType) {
				continue
			}
			name, ok := validateUnderscore("leading", config, originalName, node, originalName)
			if !ok {
				return
			}
			if name, ok = validateUnderscore("trailing", config, name, node, originalName); !ok {
				return
			}
			if name, ok = validateAffix("prefix", config, name, node, originalName); !ok {
				return
			}
			if name, ok = validateAffix("suffix", config, name, node, originalName); !ok {
				return
			}
			if !validateCustom(config, name, node, originalName) {
				return
			}
			if !validatePredefinedFormat(config, name, node, originalName, modifiers) {
				return
			}
			return
		}
	}
}

// ncSelectorsAllowedToHaveTypes is validator.js's
// SelectorsAllowedToHaveTypes.
var ncSelectorsAllowedToHaveTypes = ncSelectors["variable"] | ncSelectors["parameter"] | ncSelectors["classProperty"] | ncSelectors["objectLiteralProperty"] | ncSelectors["typeProperty"] | ncSelectors["parameterProperty"] | ncSelectors["classicAccessor"]

// ncIsCorrectType is validator.js's isCorrectType.
func ncIsCorrectType(node ast.Node, config ncNormalizedSelector, ctx *linter.RuleContext, selector int) bool {
	if config.types == nil {
		return true
	}
	if ncSelectorsAllowedToHaveTypes&selector == 0 {
		return true
	}
	services := tu.GetParserServices(ctx)
	checker := services.Checker()
	t := checker.GetNonNullableType(services.GetTypeAtLocation(node))
	isAllTypesMatch := func(cb func(*tsapi.Type) bool) bool {
		if t.Flags()&tsapi.TypeFlagsUnion != 0 {
			for _, part := range t.Types() {
				if !cb(part) {
					return false
				}
			}
			return true
		}
		return cb(t)
	}
	for _, allowedType := range config.types {
		switch allowedType {
		case ncTypeArray:
			if isAllTypesMatch(func(t *tsapi.Type) bool { return checker.IsArrayType(t) || tsapi.IsTupleType(t) }) {
				return true
			}
		case ncTypeFunction:
			if isAllTypesMatch(func(t *tsapi.Type) bool { return len(checker.GetSignaturesOfType(t, tsapi.SignatureKindCall)) > 0 }) {
				return true
			}
		case ncTypeBoolean, ncTypeNumber, ncTypeString:
			typeString := checker.TypeToString(checker.GetWidenedType(checker.GetBaseTypeOfLiteralType(t)))
			if typeString == ncTypeModifierNames[allowedType] {
				return true
			}
		}
	}
	return false
}

// The format checks of format.js. JavaScript compares strings and the
// results of toUpperCase and toLowerCase, which use the full case mappings
// of Unicode (SpecialCasing.txt) and work on UTF-16 code units when the
// string is a single character (name[0]).

// ncSpecialUpper are the characters whose uppercase mapping in
// SpecialCasing.txt is more than one character; Go's simple mapping leaves
// some of them unchanged (ß).
var ncSpecialUpper = &unicode.RangeTable{
	R16: []unicode.Range16{
		{0x00DF, 0x00DF, 1},
		{0x0149, 0x0149, 1},
		{0x01F0, 0x01F0, 1},
		{0x0390, 0x0390, 1},
		{0x03B0, 0x03B0, 1},
		{0x0587, 0x0587, 1},
		{0x1E96, 0x1E9A, 1},
		{0x1F50, 0x1F56, 2},
		{0x1F80, 0x1FAF, 1},
		{0x1FB2, 0x1FB4, 1},
		{0x1FB6, 0x1FB7, 1},
		{0x1FBC, 0x1FBC, 1},
		{0x1FC2, 0x1FC4, 1},
		{0x1FC6, 0x1FC7, 1},
		{0x1FCC, 0x1FCC, 1},
		{0x1FD2, 0x1FD3, 1},
		{0x1FD6, 0x1FD7, 1},
		{0x1FE2, 0x1FE4, 1},
		{0x1FE6, 0x1FE7, 1},
		{0x1FF2, 0x1FF4, 1},
		{0x1FF6, 0x1FF7, 1},
		{0x1FFC, 0x1FFC, 1},
		{0xFB00, 0xFB06, 1},
		{0xFB13, 0xFB17, 1},
	},
}

// jsUpperChanges reports whether toUpperCase changes a character.
func jsUpperChanges(r rune) bool {
	return unicode.ToUpper(r) != r || unicode.Is(ncSpecialUpper, r)
}

// jsLowerChanges reports whether toLowerCase changes a character.
func jsLowerChanges(r rune) bool {
	return unicode.ToLower(r) != r
}

// jsUpperCaseOfCodeUnit returns s.toUpperCase() for a string of ASCII
// characters.
func jsUpperCaseOfCodeUnit(s string) string {
	return strings.ToUpper(s)
}

// firstUnit returns name[0] as a rune; a surrogate, which toUpperCase and
// toLowerCase leave unchanged, is returned as -1.
func firstUnit(name string) rune {
	units := utf16.Encode([]rune(name))
	if utf16.IsSurrogate(rune(units[0])) {
		return -1
	}
	return rune(units[0])
}

func ncFirstIsUpperInvariant(name string) bool {
	r := firstUnit(name)
	return r < 0 || !jsUpperChanges(r)
}

func ncFirstIsLowerInvariant(name string) bool {
	r := firstUnit(name)
	return r < 0 || !jsLowerChanges(r)
}

func ncIsPascalCase(name string) bool {
	return name == "" || ncFirstIsUpperInvariant(name) && !strings.Contains(name, "_")
}

func ncIsStrictPascalCase(name string) bool {
	return name == "" || ncFirstIsUpperInvariant(name) && ncHasStrictCamelHumps(name, true)
}

func ncIsCamelCase(name string) bool {
	return name == "" || ncFirstIsLowerInvariant(name) && !strings.Contains(name, "_")
}

func ncIsStrictCamelCase(name string) bool {
	return name == "" || ncFirstIsLowerInvariant(name) && ncHasStrictCamelHumps(name, false)
}

func ncHasStrictCamelHumps(name string, isUpper bool) bool {
	isUppercaseChar := func(u uint16) bool {
		r := rune(u)
		if utf16.IsSurrogate(r) {
			return false
		}
		return !jsUpperChanges(r) && jsLowerChanges(r)
	}
	if strings.HasPrefix(name, "_") {
		return false
	}
	units := utf16.Encode([]rune(name))
	for i := 1; i < len(units); i++ {
		if units[i] == '_' {
			return false
		}
		if isUpper == isUppercaseChar(units[i]) {
			if isUpper {
				return false
			}
		} else {
			isUpper = !isUpper
		}
	}
	return true
}

func ncIsSnakeCase(name string) bool {
	if name == "" {
		return true
	}
	for _, r := range name {
		if jsLowerChanges(r) {
			return false
		}
	}
	return ncValidateUnderscores(name)
}

func ncIsUpperCase(name string) bool {
	if name == "" {
		return true
	}
	for _, r := range name {
		if jsUpperChanges(r) {
			return false
		}
	}
	return ncValidateUnderscores(name)
}

// ncValidateUnderscores checks for leading, trailing and adjacent
// underscores.
func ncValidateUnderscores(name string) bool {
	if strings.HasPrefix(name, "_") {
		return false
	}
	wasUnderscore := false
	for i := 1; i < len(name); i++ {
		if name[i] == '_' {
			if wasUnderscore {
				return false
			}
			wasUnderscore = true
		} else {
			wasUnderscore = false
		}
	}
	return !wasUnderscore
}

func ncFormatCheck(format int, name string) bool {
	switch format {
	case 1:
		return ncIsCamelCase(name)
	case 2:
		return ncIsStrictCamelCase(name)
	case 3:
		return ncIsPascalCase(name)
	case 4:
		return ncIsStrictPascalCase(name)
	case 5:
		return ncIsSnakeCase(name)
	case 6:
		return ncIsUpperCase(name)
	}
	return false
}
