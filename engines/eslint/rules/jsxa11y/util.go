package jsxa11y

import (
	"math"
	"sort"
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/jsxastutils"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/minimatch"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

// roleDefinition is the part of an aria-query role definition that the
// rules read.
type roleDefinition struct {
	Abstract      bool
	SuperClass    [][]string
	RequiredProps []string
	Props         []string
}

// ariaProperty is an aria-query ARIA attribute definition. The
// allowundefined property is left out: the rules read allowUndefined,
// which aria-query does not set.
type ariaProperty struct {
	Type   string
	Values []any
}

// schemaAttribute is an attribute of an element schema; Value counts only
// when HasValue is set.
type schemaAttribute struct {
	Name     string
	Value    string
	HasValue bool
}

// elementSchema is an element name with the attributes that select it.
type elementSchema struct {
	Name       string
	Attributes []schemaAttribute
}

type elementRoleEntry struct {
	Schema elementSchema
	Roles  []string
}

type elementAXObjectEntry struct {
	Schema    elementSchema
	AXObjects []string
}

// isRole reports whether v is the name of an aria-query role.
func isRole(v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	_, ok = roleDefinitions[s]
	return ok
}

// isDOM reports whether name is an element of aria-query's dom map.
func isDOM(name string) bool {
	_, ok := domReserved[name]
	return ok
}

func isAria(name string) bool {
	_, ok := ariaProperties[name]
	return ok
}

func superClassIncludes(role *roleDefinition, class string) bool {
	for _, classes := range role.SuperClass {
		for _, c := range classes {
			if c == class {
				return true
			}
		}
	}
	return false
}

func contains[T comparable](list []T, v T) bool {
	for _, x := range list {
		if x == v {
			return true
		}
	}
	return false
}

// containsValue is Array.prototype.includes of a list of strings and a
// JavaScript value.
func containsValue(list []string, v any) bool {
	s, ok := v.(string)
	return ok && contains(list, s)
}

func getProp(attributes []ast.Node, name string) ast.Node {
	return jsxastutils.GetProp(attributes, name, jsxastutils.DefaultGetPropOptions)
}

func hasAnyProp(attributes []ast.Node, names []string) bool {
	return jsxastutils.HasAnyProp(attributes, names, jsxastutils.DefaultHasPropOptions)
}

func hasProp(attributes []ast.Node, name string) bool {
	return jsxastutils.HasProp(attributes, name, jsxastutils.DefaultHasPropOptions)
}

// literalPropValue is getLiteralPropValue(getProp(attributes, name)).
func literalPropValue(attributes []ast.Node, name string) any {
	return jsxastutils.GetLiteralPropValue(getProp(attributes, name))
}

// propValue is getPropValue(getProp(attributes, name)).
func propValue(attributes []ast.Node, name string) any {
	return jsxastutils.GetPropValue(getProp(attributes, name))
}

func isNullish(v any) bool {
	return v == nil || v == jsvalue.Undefined
}

func a11ySettings(ctx *linter.RuleContext) map[string]any {
	m, _ := ctx.Settings["jsx-a11y"].(map[string]any)
	return m
}

// getElementType ports util/getElementType: the element type of an
// opening element, with the polymorphic prop and the component map of
// settings["jsx-a11y"].
func getElementType(ctx *linter.RuleContext) func(*ast.JSXOpeningElement) string {
	settings := a11ySettings(ctx)
	polymorphicPropName, _ := settings["polymorphicPropName"]
	allowList, hasAllowList := settings["polymorphicAllowList"]
	componentMap, _ := settings["components"].(map[string]any)
	return func(node *ast.JSXOpeningElement) string {
		var polymorphicProp any = jsvalue.Undefined
		if jsxastutils.Truthy(polymorphicPropName) {
			polymorphicProp = literalPropValue(node.Attributes, jsxastutils.ToString(polymorphicPropName))
		}
		rawType := jsxastutils.ElementType(node)
		if jsxastutils.Truthy(polymorphicProp) {
			allowed := !hasAllowList || !jsxastutils.Truthy(allowList)
			if !allowed {
				if list, ok := allowList.([]any); ok {
					for _, item := range list {
						if s, ok := item.(string); ok && s == rawType {
							allowed = true
						}
					}
				}
			}
			if allowed {
				rawType = jsxastutils.ToString(polymorphicProp)
			}
		}
		if componentMap == nil {
			return rawType
		}
		if mapped, ok := componentMap[rawType]; ok {
			return jsvalue.ToString(mapped)
		}
		return rawType
	}
}

// openingElementOf returns the opening element of a JSXElement.
func openingElementOf(node ast.Node) *ast.JSXOpeningElement {
	if el, ok := node.(*ast.JSXElement); ok {
		o, _ := el.OpeningElement.(*ast.JSXOpeningElement)
		return o
	}
	return nil
}

// attributesComparator ports util/attributesComparator: every base
// attribute is among the attributes, with the base value when it has a
// non-empty one.
func attributesComparator(base []schemaAttribute, attributes []ast.Node) bool {
	for _, baseAttr := range base {
		found := false
		for _, attribute := range attributes {
			if _, ok := attribute.(*ast.JSXAttribute); !ok {
				continue
			}
			if baseAttr.Name != jsxastutils.PropName(attribute) {
				continue
			}
			if baseAttr.HasValue && baseAttr.Value != "" && !jsxastutils.StrictEquals(baseAttr.Value, jsxastutils.GetLiteralPropValue(attribute)) {
				continue
			}
			found = true
			break
		}
		if !found {
			return false
		}
	}
	return true
}

// getExplicitRole ports util/getExplicitRole: the role attribute in lower
// case when it is a role.
func getExplicitRole(attributes []ast.Node) string {
	value := literalPropValue(attributes, "role")
	s, ok := value.(string)
	if !ok {
		return ""
	}
	s = strings.ToLower(s)
	if isRole(s) {
		return s
	}
	return ""
}

// implicitRoles ports util/implicitRoles.
var implicitRoles = map[string]func([]ast.Node) string{
	"a":        hrefLink,
	"area":     hrefLink,
	"article":  constantRole("article"),
	"aside":    constantRole("complementary"),
	"body":     constantRole("document"),
	"button":   constantRole("button"),
	"datalist": constantRole("listbox"),
	"details":  constantRole("group"),
	"dialog":   constantRole("dialog"),
	"form":     constantRole("form"),
	"h1":       constantRole("heading"),
	"h2":       constantRole("heading"),
	"h3":       constantRole("heading"),
	"h4":       constantRole("heading"),
	"h5":       constantRole("heading"),
	"h6":       constantRole("heading"),
	"hr":       constantRole("separator"),
	"img": func(attributes []ast.Node) string {
		if alt := getProp(attributes, "alt"); alt != nil && jsxastutils.StrictEquals(jsxastutils.GetLiteralPropValue(alt), "") {
			return ""
		}
		if src := getProp(attributes, "src"); src != nil {
			// Upstream calls includes('.svg') on the value: strings and
			// arrays have it; other values throw, and this port treats them
			// as not including it.
			switch v := jsxastutils.GetLiteralPropValue(src).(type) {
			case string:
				if strings.Contains(v, ".svg") {
					return ""
				}
			case *jsxastutils.Array:
				for _, e := range v.Elements {
					if e == ".svg" {
						return ""
					}
				}
			}
		}
		return "img"
	},
	"input": func(attributes []ast.Node) string {
		if getProp(attributes, "type") == nil {
			return "textbox"
		}
		value, _ := literalPropValue(attributes, "type").(string)
		switch strings.ToUpper(value) {
		case "BUTTON", "IMAGE", "RESET", "SUBMIT":
			return "button"
		case "CHECKBOX":
			return "checkbox"
		case "RADIO":
			return "radio"
		case "RANGE":
			return "slider"
		}
		return "textbox"
	},
	"li":   constantRole("listitem"),
	"link": hrefLink,
	"menu": func(attributes []ast.Node) string {
		if getProp(attributes, "type") == nil {
			return ""
		}
		value := literalPropValue(attributes, "type")
		if !jsxastutils.Truthy(value) {
			return ""
		}
		s, ok := value.(string)
		if !ok {
			// upstream calls toUpperCase on the value, which only strings
			// have; other values are not "TOOLBAR".
			return ""
		}
		if strings.ToUpper(s) == "TOOLBAR" {
			return "toolbar"
		}
		return ""
	},
	"menuitem": func(attributes []ast.Node) string {
		if getProp(attributes, "type") == nil {
			return ""
		}
		value, _ := literalPropValue(attributes, "type").(string)
		switch strings.ToUpper(value) {
		case "COMMAND":
			return "menuitem"
		case "CHECKBOX":
			return "menuitemcheckbox"
		case "RADIO":
			return "menuitemradio"
		}
		return ""
	},
	"meter":    constantRole("progressbar"),
	"nav":      constantRole("navigation"),
	"ol":       constantRole("list"),
	"option":   constantRole("option"),
	"output":   constantRole("status"),
	"progress": constantRole("progressbar"),
	"section":  constantRole("region"),
	"select":   constantRole("listbox"),
	"tbody":    constantRole("rowgroup"),
	"textarea": constantRole("textbox"),
	"tfoot":    constantRole("rowgroup"),
	"thead":    constantRole("rowgroup"),
	"ul":       constantRole("list"),
}

func hrefLink(attributes []ast.Node) string {
	if getProp(attributes, "href") != nil {
		return "link"
	}
	return ""
}

func constantRole(role string) func([]ast.Node) string {
	return func([]ast.Node) string { return role }
}

// getImplicitRole ports util/getImplicitRole.
func getImplicitRole(typ string, attributes []ast.Node) string {
	f, ok := implicitRoles[typ]
	if !ok {
		return ""
	}
	role := f(attributes)
	if isRole(role) {
		return role
	}
	return ""
}

// editDistance is the steps of damerau-levenshtein 1.0.8, over UTF-16
// code units.
func editDistance(a, b string) int {
	s, t := utf16.Encode([]rune(a)), utf16.Encode([]rune(b))
	if len(s) == 0 {
		return len(t)
	}
	if len(t) == 0 {
		return len(s)
	}
	matrix := make([][]int, len(s)+1)
	for i := range matrix {
		matrix[i] = make([]int, len(t)+1)
		matrix[i][0] = i
	}
	for j := range matrix[0] {
		matrix[0][j] = j
	}
	for i := 1; i <= len(s); i++ {
		for j := 1; j <= len(t); j++ {
			cost := 1
			if s[i-1] == t[j-1] {
				cost = 0
			}
			best := matrix[i-1][j] + 1
			if v := matrix[i][j-1] + 1; v < best {
				best = v
			}
			if v := matrix[i-1][j-1] + cost; v < best {
				best = v
			}
			if i > 1 && j > 1 && s[i-1] == t[j-2] && s[i-2] == t[j-1] {
				if v := matrix[i-2][j-2] + cost; v < best {
					best = v
				}
			}
			matrix[i][j] = best
		}
	}
	return matrix[len(s)][len(t)]
}

// getSuggestion ports util/getSuggestion: up to two dictionary words
// within an edit distance of 2, closest first.
func getSuggestion(word string, dictionary []string) []string {
	type candidate struct {
		word     string
		distance int
	}
	var candidates []candidate
	for _, d := range dictionary {
		distance := editDistance(strings.ToUpper(word), strings.ToUpper(d))
		if distance <= 2 {
			candidates = append(candidates, candidate{d, distance})
		}
	}
	sort.SliceStable(candidates, func(i, j int) bool { return candidates[i].distance < candidates[j].distance })
	var out []string
	for i := 0; i < len(candidates) && i < 2; i++ {
		out = append(out, candidates[i].word)
	}
	return out
}

// getTabIndex ports util/getTabIndex: an integer tab index as float64,
// undefined, or the value of an expression.
func getTabIndex(tabIndex ast.Node) any {
	literal := jsxastutils.GetLiteralPropValue(tabIndex)
	switch v := literal.(type) {
	case string:
		if v == "" {
			return jsvalue.Undefined
		}
		return integerOrUndefined(jsvalue.StringToNumber(v))
	case float64:
		return integerOrUndefined(v)
	case bool:
		return jsvalue.Undefined
	}
	return jsxastutils.GetPropValue(tabIndex)
}

func integerOrUndefined(f float64) any {
	if math.IsNaN(f) || math.IsInf(f, 0) || f != math.Trunc(f) {
		return jsvalue.Undefined
	}
	return f
}

// greaterOrEqual is JavaScript's value >= n for the values getTabIndex
// gives.
func greaterOrEqual(value any, n float64) bool {
	if value == jsvalue.Undefined {
		return false
	}
	f := jsxastutils.ToNumber(value)
	return !math.IsNaN(f) && f >= n
}

// hasAccessibleChild ports util/hasAccessibleChild.
func hasAccessibleChild(node ast.Node, elementType func(*ast.JSXOpeningElement) string) bool {
	el, ok := node.(*ast.JSXElement)
	if !ok {
		return false
	}
	for _, child := range el.Children {
		switch c := child.(type) {
		case *ast.Literal:
			if jsxastutils.Truthy(c.Value) {
				return true
			}
		case *ast.JSXText:
			if c.Value != "" {
				return true
			}
		case *ast.JSXElement:
			o := openingElementOf(c)
			if !isHiddenFromScreenReader(elementType(o), o.Attributes) {
				return true
			}
		case *ast.JSXExpressionContainer:
			if id, ok := c.Expression.(*ast.Identifier); ok {
				if id.Name != "undefined" {
					return true
				}
				continue
			}
			return true
		}
	}
	return hasAnyProp(openingElementOf(el).Attributes, []string{"dangerouslySetInnerHTML", "children"})
}

// isAbstractRole ports util/isAbstractRole.
func isAbstractRole(tagName string, attributes []ast.Node) bool {
	if !isDOM(tagName) {
		return false
	}
	role, ok := literalPropValue(attributes, "role").(string)
	if !ok {
		return false
	}
	def, ok := roleDefinitions[role]
	return ok && def.Abstract
}

// isContentEditable ports util/isContentEditable: the raw value of the
// contentEditable attribute is "true" in double quotes.
func isContentEditable(attributes []ast.Node) bool {
	attr, ok := getProp(attributes, "contentEditable").(*ast.JSXAttribute)
	if !ok || attr.Value == nil {
		return false
	}
	lit, ok := attr.Value.(*ast.Literal)
	return ok && lit.Raw == `"true"`
}

// isDisabledElement ports util/isDisabledElement.
func isDisabledElement(attributes []ast.Node) bool {
	disabled := getProp(attributes, "disabled")
	if disabled != nil && jsxastutils.GetPropValue(disabled) != jsvalue.Undefined {
		return true
	}
	ariaDisabled := getProp(attributes, "aria-disabled")
	return ariaDisabled != nil && jsxastutils.GetLiteralPropValue(ariaDisabled) == true
}

// isHiddenFromScreenReader ports util/isHiddenFromScreenReader.
func isHiddenFromScreenReader(typ string, attributes []ast.Node) bool {
	if strings.ToUpper(typ) == "INPUT" {
		hidden := literalPropValue(attributes, "type")
		if jsxastutils.Truthy(hidden) {
			if s, ok := hidden.(string); ok && strings.ToUpper(s) == "HIDDEN" {
				return true
			}
		}
	}
	return propValue(attributes, "aria-hidden") == true
}

// interactiveSets holds the role and element schema sets of
// isInteractiveElement or isNonInteractiveElement, which differ in the
// generic role.
type interactiveSets struct {
	interactiveSchemas    []elementSchema
	nonInteractiveSchemas []elementSchema
	axSchemas             []elementSchema
}

func buildInteractiveSets(excludeGeneric bool, axTypes []string) interactiveSets {
	nonInteractiveRoles := map[string]bool{}
	interactiveRoles := map[string]bool{}
	for _, name := range roleNames {
		role := roleDefinitions[name]
		if role.Abstract || (excludeGeneric && name == "generic") {
			continue
		}
		widget := superClassIncludes(role, "widget")
		if name != "toolbar" && !widget {
			nonInteractiveRoles[name] = true
		}
		if name != "progressbar" && widget {
			interactiveRoles[name] = true
		}
	}
	nonInteractiveRoles["progressbar"] = true
	interactiveRoles["toolbar"] = true
	var sets interactiveSets
	for _, entry := range elementRoles {
		some, every := false, true
		for _, r := range entry.Roles {
			if interactiveRoles[r] {
				some = true
			}
			if !nonInteractiveRoles[r] {
				every = false
			}
		}
		if some {
			sets.interactiveSchemas = append(sets.interactiveSchemas, entry.Schema)
		}
		if every {
			sets.nonInteractiveSchemas = append(sets.nonInteractiveSchemas, entry.Schema)
		}
	}
	axObjects := map[string]bool{}
	for _, name := range axObjectNames {
		if contains(axTypes, axObjectTypes[name]) {
			axObjects[name] = true
		}
	}
	for _, entry := range elementAXObjects {
		every := true
		for _, name := range entry.AXObjects {
			if !axObjects[name] {
				every = false
			}
		}
		if every {
			sets.axSchemas = append(sets.axSchemas, entry.Schema)
		}
	}
	return sets
}

var (
	interactiveElementSets    = buildInteractiveSets(false, []string{"widget"})
	nonInteractiveElementSets = buildInteractiveSets(true, []string{"window", "structure"})
)

func matchesAnySchema(schemas []elementSchema, tagName string, attributes []ast.Node, excludeTD bool) bool {
	for _, schema := range schemas {
		if tagName == schema.Name && !(excludeTD && tagName == "td") && attributesComparator(schema.Attributes, attributes) {
			return true
		}
	}
	return false
}

// isInteractiveElement ports util/isInteractiveElement.
func isInteractiveElement(tagName string, attributes []ast.Node) bool {
	if !isDOM(tagName) {
		return false
	}
	sets := interactiveElementSets
	if matchesAnySchema(sets.interactiveSchemas, tagName, attributes, false) {
		return true
	}
	if matchesAnySchema(sets.nonInteractiveSchemas, tagName, attributes, false) {
		return false
	}
	return matchesAnySchema(sets.axSchemas, tagName, attributes, false)
}

// isNonInteractiveElement ports util/isNonInteractiveElement.
func isNonInteractiveElement(tagName string, attributes []ast.Node) bool {
	if !isDOM(tagName) || tagName == "header" {
		return false
	}
	sets := nonInteractiveElementSets
	if matchesAnySchema(sets.nonInteractiveSchemas, tagName, attributes, true) {
		return true
	}
	if matchesAnySchema(sets.interactiveSchemas, tagName, attributes, true) {
		return false
	}
	return matchesAnySchema(sets.axSchemas, tagName, attributes, true)
}

var (
	interactiveRoleNames = func() []string {
		var out []string
		for _, name := range roleNames {
			role := roleDefinitions[name]
			if !role.Abstract && superClassIncludes(role, "widget") {
				out = append(out, name)
			}
		}
		return append(out, "toolbar")
	}()
	nonInteractiveRoleNames = func() []string {
		var out []string
		for _, name := range roleNames {
			role := roleDefinitions[name]
			if !role.Abstract && !superClassIncludes(role, "widget") {
				out = append(out, name)
			}
		}
		return out
	}()
)

// firstValidRole returns the first of the space separated role values,
// lower cased, that is a role.
func firstValidRole(value any) (string, bool) {
	for _, name := range strings.Split(strings.ToLower(jsxastutils.ToString(value)), " ") {
		if isRole(name) {
			return name, true
		}
	}
	return "", false
}

// isInteractiveRole ports util/isInteractiveRole.
func isInteractiveRole(attributes []ast.Node) bool {
	value := literalPropValue(attributes, "role")
	if isNullish(value) {
		return false
	}
	role, ok := firstValidRole(value)
	return ok && contains(interactiveRoleNames, role)
}

// isNonInteractiveRole ports util/isNonInteractiveRole.
func isNonInteractiveRole(tagName string, attributes []ast.Node) bool {
	if !isDOM(tagName) {
		return false
	}
	role, ok := firstValidRole(literalPropValue(attributes, "role"))
	return ok && contains(nonInteractiveRoleNames, role)
}

// isNonLiteralProperty ports util/isNonLiteralProperty.
func isNonLiteralProperty(attributes []ast.Node, name string) bool {
	prop, ok := getProp(attributes, name).(*ast.JSXAttribute)
	if !ok || prop.Value == nil {
		return false
	}
	if _, ok := prop.Value.(*ast.Literal); ok {
		return false
	}
	if c, ok := prop.Value.(*ast.JSXExpressionContainer); ok {
		if id, ok := c.Expression.(*ast.Identifier); ok && id.Name == "undefined" {
			return false
		}
		if _, ok := c.Expression.(*ast.JSXText); ok {
			return false
		}
	}
	return true
}

// isPresentationRole ports util/isPresentationRole.
func isPresentationRole(attributes []ast.Node) bool {
	role := literalPropValue(attributes, "role")
	return role == "presentation" || role == "none"
}

// isSemanticRoleElement ports util/isSemanticRoleElement.
func isSemanticRoleElement(elementType string, attributes []ast.Node) bool {
	roleAttrValue := literalPropValue(attributes, "role")
	for _, entry := range elementAXObjects {
		if entry.Schema.Name != elementType {
			continue
		}
		matches := true
		for _, cAttr := range entry.Schema.Attributes {
			found := false
			for _, attr := range attributes {
				if _, ok := attr.(*ast.JSXAttribute); !ok {
					continue
				}
				if cAttr.Name != jsxastutils.PropName(attr) {
					continue
				}
				if cAttr.HasValue && !jsxastutils.StrictEquals(cAttr.Value, jsxastutils.GetLiteralPropValue(attr)) {
					continue
				}
				found = true
				break
			}
			if !found {
				matches = false
				break
			}
		}
		if !matches {
			continue
		}
		for _, name := range entry.AXObjects {
			for _, role := range axObjectRoles[name] {
				if jsxastutils.StrictEquals(role, roleAttrValue) {
					return true
				}
			}
		}
	}
	return false
}

// matchGlob is minimatch(name, pattern) as jsx-a11y calls it.
func matchGlob(name, pattern string) bool {
	return minimatch.Match(name, pattern, minimatch.Options{})
}

// mayContainChildComponent ports util/mayContainChildComponent.
func mayContainChildComponent(root ast.Node, componentName string, maxDepth int, elementType func(*ast.JSXOpeningElement) string) bool {
	var traverse func(node ast.Node, depth int) bool
	traverse = func(node ast.Node, depth int) bool {
		if depth > maxDepth {
			return false
		}
		for _, child := range jsxChildren(node) {
			if _, ok := child.(*ast.JSXExpressionContainer); ok {
				return true
			}
			if o := openingElementOf(child); o != nil && matchGlob(elementType(o), componentName) {
				return true
			}
			if traverse(child, depth+1) {
				return true
			}
		}
		return false
	}
	return traverse(root, 1)
}

// jsxChildren returns the children property of a node.
func jsxChildren(node ast.Node) []ast.Node {
	switch n := node.(type) {
	case *ast.JSXElement:
		return n.Children
	case *ast.JSXFragment:
		return n.Children
	}
	return nil
}

func tryTrimTruthy(v any) bool {
	if s, ok := v.(string); ok {
		return jsvalue.Trim(s) != ""
	}
	return jsxastutils.Truthy(v)
}

// mayHaveAccessibleLabel ports util/mayHaveAccessibleLabel.
func mayHaveAccessibleLabel(root ast.Node, maxDepth int, additionalLabellingProps []string, elementType func(*ast.JSXOpeningElement) string, controlComponents []string) bool {
	labellingProps := append([]string{"alt", "aria-label", "aria-labelledby"}, additionalLabellingProps...)
	hasLabellingProp := func(opening *ast.JSXOpeningElement) bool {
		for _, attribute := range opening.Attributes {
			if _, ok := attribute.(*ast.JSXAttribute); !ok {
				return true
			}
			if contains(labellingProps, jsxastutils.PropName(attribute)) && tryTrimTruthy(jsxastutils.GetPropValue(attribute)) {
				return true
			}
		}
		return false
	}
	var check func(node ast.Node, depth int) bool
	check = func(node ast.Node, depth int) bool {
		if depth > maxDepth {
			return false
		}
		switch n := node.(type) {
		case *ast.Literal:
			if tryTrimTruthy(n.Value) {
				return true
			}
		case *ast.JSXExpressionContainer:
			return true
		case *ast.JSXText:
			if tryTrimTruthy(n.Value) {
				return true
			}
		}
		if opening := openingElementOf(node); opening != nil {
			if hasLabellingProp(opening) {
				return true
			}
			if len(jsxChildren(node)) == 0 {
				name := elementType(opening)
				if name != "" {
					first := firstCodeUnitString(name)
					if first == jsToUpperCase(first) {
						isControl := false
						for _, control := range controlComponents {
							if matchGlob(name, control) {
								isControl = true
								break
							}
						}
						if !isControl {
							return true
						}
					}
				}
			}
		}
		for _, child := range jsxChildren(node) {
			if check(child, depth+1) {
				return true
			}
		}
		return false
	}
	return check(root, 0)
}

func firstCodeUnitString(s string) string {
	units := utf16.Encode([]rune(s))
	if len(units) == 0 {
		return ""
	}
	return string(utf16.Decode(units[:1]))
}

func jsToUpperCase(s string) string {
	return strings.ToUpper(s)
}

// jsToLowerCase is String.prototype.toLowerCase: Unicode's lowercase
// mapping with the special cases that change the length (İ) or depend on
// the context (final Σ).
func jsToLowerCase(s string) string {
	runes := []rune(s)
	var b strings.Builder
	for i, r := range runes {
		switch r {
		case 0x130:
			b.WriteString("i̇")
			continue
		case 0x3a3:
			if i > 0 && unicode.IsLetter(runes[i-1]) && (i+1 == len(runes) || !unicode.IsLetter(runes[i+1])) {
				b.WriteRune(0x3c2)
				continue
			}
		}
		b.WriteRune(unicode.ToLower(r))
	}
	return b.String()
}
