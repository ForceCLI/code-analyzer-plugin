package react

import (
	"math"
	"regexp"
	"strings"

	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/linter/jsvalue"
	"github.com/ForceCLI/code-analyzer-plugin/engines/eslint/rules/reactutil"
	"github.com/dlclark/regexp2"
	"github.com/octoberswimmer/skyfire/estree/ast"
)

func init() {
	Rules["react/sort-comp"] = detect(sortComp)
}

var sortCompLifecycle = []string{
	"displayName", "propTypes", "contextTypes", "childContextTypes", "mixins", "statics", "defaultProps", "constructor",
	"getDefaultProps", "state", "getInitialState", "getChildContext", "getDerivedStateFromProps", "componentWillMount",
	"UNSAFE_componentWillMount", "componentDidMount", "componentWillReceiveProps", "UNSAFE_componentWillReceiveProps",
	"shouldComponentUpdate", "componentWillUpdate", "UNSAFE_componentWillUpdate", "getSnapshotBeforeUpdate",
	"componentDidUpdate", "componentDidCatch", "componentWillUnmount",
}

var sortCompDefaultOrder = []string{"static-methods", "lifecycle", "everything-else", "render"}

var sortCompNamedGroups = append(append([]string{}, sortCompLifecycle...), "render")

var regExpRegExp = regexp.MustCompile(`/(.*)/([gimsuy]*)`)

// sortCompMethodsOrder is getMethodsOrder: the order option with the
// groups expanded.
func sortCompMethodsOrder(option map[string]any) []string {
	groups := map[string][]string{"lifecycle": sortCompLifecycle}
	if userGroups, ok := option["groups"].(map[string]any); ok {
		for name, v := range userGroups {
			var list []string
			if items, ok := v.([]any); ok {
				for _, x := range items {
					list = append(list, jsvalue.ToString(x))
				}
			}
			groups[name] = list
		}
	}
	order := sortCompDefaultOrder
	if list, ok := option["order"].([]any); ok {
		order = nil
		for _, x := range list {
			order = append(order, jsvalue.ToString(x))
		}
	}
	var config []string
	for _, entry := range order {
		if g, ok := groups[entry]; ok {
			config = append(config, g...)
		} else {
			config = append(config, entry)
		}
	}
	return config
}

// sortCompProperty is a propertiesInfos entry of checkPropsOrder.
type sortCompProperty struct {
	name                                                                           any
	getter, setter, staticVariable, staticMethod, instanceVariable, instanceMethod bool
	typeAnnotation                                                                 bool
}

// sortCompError is an entry of the errors object, keyed by a group index.
type sortCompError struct {
	node     ast.Node
	score    int
	distance float64
	refNode  ast.Node
	refIndex float64
}

// sortCompErrors is the errors object: its keys are the strings of
// numbers, in JavaScript's property order.
type sortCompErrors struct {
	keys   []string
	values map[string]*sortCompError
}

func (e *sortCompErrors) liveKeys() []string {
	var ints, others []string
	for _, k := range e.keys {
		if _, ok := e.values[k]; !ok {
			continue
		}
		if isArrayIndex(k) {
			ints = append(ints, k)
		} else {
			others = append(others, k)
		}
	}
	sortNumericStrings(ints)
	return append(ints, others...)
}

func (e *sortCompErrors) set(k string, v *sortCompError) {
	if _, ok := e.values[k]; !ok {
		e.keys = append(e.keys, k)
	}
	e.values[k] = v
}

// sortComp ports sort-comp.
func sortComp(ctx *linter.RuleContext, comps *components, d *detector) linter.Listeners {
	methodsOrder := sortCompMethodsOrder(ctx.ObjectOption(0))
	errors := &sortCompErrors{values: map[string]*sortCompError{}}

	// regexps holds the compiled regular expressions of the groups.
	regexps := map[string]*regexp2.Regexp{}
	sticky := map[string]bool{}
	testGroup := func(group string, name any) (matched, isRegExp bool) {
		m := regExpRegExp.FindStringSubmatch(group)
		if m == nil {
			return false, false
		}
		re, ok := regexps[group]
		if !ok {
			var options regexp2.RegexOptions = regexp2.ECMAScript
			if strings.Contains(m[2], "i") {
				options |= regexp2.IgnoreCase
			}
			if strings.Contains(m[2], "m") {
				options |= regexp2.Multiline
			}
			if strings.Contains(m[2], "s") {
				options |= regexp2.Singleline
			}
			var err error
			re, err = regexp2.Compile(m[1], options)
			if err != nil {
				// An invalid regular expression in the order option is an
				// invalid configuration, for which upstream throws too.
				panic(linter.SyntaxError("Invalid regular expression: /" + m[1] + "/" + m[2]))
			}
			regexps[group] = re
			sticky[group] = strings.Contains(m[2], "y")
		}
		match, err := re.FindStringMatch(jsvalue.ToString(name))
		if err != nil || match == nil {
			return false, true
		}
		return !sticky[group] || match.Index == 0, true
	}
	getRefPropIndexes := func(method *sortCompProperty) []float64 {
		var indexes []float64
		for i, group := range methodsOrder {
			add := false
			switch group {
			case "getters":
				add = method.getter
			case "setters":
				add = method.setter
			case "type-annotations":
				add = method.typeAnnotation
			case "static-variables":
				add = method.staticVariable
			case "static-methods":
				add = method.staticMethod
			case "instance-variables":
				add = method.instanceVariable
			case "instance-methods":
				add = method.instanceMethod
			default:
				if contains(sortCompNamedGroups, group) {
					add = method.name == any(group)
				} else if matched, isRegExp := testGroup(group, method.name); isRegExp {
					add = matched
				} else {
					add = method.name == any(group)
				}
			}
			if add {
				indexes = append(indexes, float64(i))
			}
		}
		if len(indexes) == 0 {
			everythingElse := -1
			for i, g := range methodsOrder {
				if g == "everything-else" {
					everythingElse = i
					break
				}
			}
			if everythingElse != -1 {
				indexes = append(indexes, float64(everythingElse))
			} else {
				indexes = append(indexes, math.Inf(1))
			}
		}
		return indexes
	}
	getPropertyName := func(node ast.Node) any {
		if kind, _ := node.Prop("kind"); kind == "get" {
			return "getter functions"
		} else if kind == "set" {
			return "setter functions"
		}
		nameNode := reactutil.GetPropertyNameNode(node)
		if nameNode == nil {
			return ""
		}
		if name, ok := reactutil.Name(nameNode); ok {
			return name
		}
		return jsvalue.Undefined
	}
	storeError := func(nodeA ast.Node, indexA float64, nodeB ast.Node, indexB float64) {
		key := jsvalue.NumberToString(indexA)
		e, ok := errors.values[key]
		if !ok {
			e = &sortCompError{node: nodeA, distance: math.Inf(1)}
			errors.set(key, e)
		}
		e.score++
		if getPropertyName(e.node) != getPropertyName(nodeA) {
			return
		}
		distance := math.Abs(indexA - indexB)
		if distance > e.distance {
			return
		}
		e.distance = distance
		e.refNode = nodeB
		e.refIndex = indexB
	}
	checkPropsOrder := func(properties []ast.Node) {
		infos := make([]*sortCompProperty, len(properties))
		for i, node := range properties {
			kind, _ := node.Prop("kind")
			static, _ := node.Prop("static")
			isStatic := static == true
			value := reactutil.Child(node, "value")
			isField := node.Type() == "ClassProperty" || node.Type() == "PropertyDefinition"
			isFunctionValue := value != nil && reactutil.IsFunctionLikeExpression(value)
			valueIsNull := false
			if v, ok := node.Prop("value"); ok {
				n, _ := v.(ast.Node)
				valueIsNull = n == nil
			}
			infos[i] = &sortCompProperty{
				name:             getPropertyName(node),
				getter:           kind == "get",
				setter:           kind == "set",
				staticVariable:   isStatic && isField && !isFunctionValue,
				staticMethod:     isStatic && (isField || node.Type() == "MethodDefinition") && isFunctionValue,
				instanceVariable: !isStatic && isField && !isFunctionValue,
				instanceMethod:   !isStatic && isField && isFunctionValue,
				typeAnnotation:   reactutil.Child(node, "typeAnnotation") != nil && valueIsNull,
			}
		}
		for i, propA := range infos {
			for k, propB := range infos {
				if i == k {
					continue
				}
				refIndexesA, refIndexesB := getRefPropIndexes(propA), getRefPropIndexes(propB)
				correct := false
				var refIndexA, refIndexB float64
			search:
				for _, refIndexA = range refIndexesA {
					for _, refIndexB = range refIndexesB {
						if refIndexA == refIndexB || (refIndexA < refIndexB && i < k) || (refIndexA > refIndexB && i > k) {
							correct = true
							break search
						}
					}
				}
				if !correct {
					storeError(properties[i], refIndexA, properties[k], refIndexB)
				}
			}
		}
	}
	reportErrors := func() {
		// dedupeErrors iterates over the entries as they were before it
		// deletes any.
		type entry struct {
			key string
			e   *sortCompError
		}
		var snapshot []entry
		for _, k := range errors.liveKeys() {
			snapshot = append(snapshot, entry{k, errors.values[k]})
		}
		for _, en := range snapshot {
			refKey := jsvalue.NumberToString(en.e.refIndex)
			if other, ok := errors.values[refKey]; ok {
				if en.e.score > other.score {
					delete(errors.values, refKey)
				} else {
					delete(errors.values, en.key)
				}
			}
		}
		for _, k := range errors.liveKeys() {
			e := errors.values[k]
			position := "after"
			if jsvalue.LessThan(k, e.refIndex) {
				position = "before"
			}
			ctx.Report(linter.ReportDescriptor{Node: e.node, MessageID: "unsortedProps", Data: map[string]any{
				"propA":    getPropertyName(e.node),
				"propB":    getPropertyName(e.refNode),
				"position": position,
			}})
		}
	}
	return linter.Listeners{
		"Program:exit": func(ast.Node) {
			for _, c := range comps.list() {
				checkPropsOrder(reactutil.GetComponentProperties(c.node))
			}
			reportErrors()
		},
	}
}
