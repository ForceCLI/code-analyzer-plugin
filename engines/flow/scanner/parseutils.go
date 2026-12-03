package scanner

import (
	"bytes"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"unicode/utf8"
)

// StringLiteralToken stands for a literal value in an influence statement.
const StringLiteralToken = "** STRING LITERAL **"

const (
	connConnector     = "connector"
	connNextValue     = "nextValueConnector"
	connFault         = "faultConnector"
	connNoMoreValues  = "noMoreValuesConnector"
	connDefault       = "defaultConnector"
	connTimeout       = "timeoutConnector"
	complexFieldRef   = "complexValue.FieldReference"
	joinLeftElemRef   = "complexValueType.JoinDefinition.leftElementReference"
	joinRightElemRef  = "complexValueType.JoinDefinition.rightElementReference"
	transformValueRef = "transformValueReference"
)

var connList = []string{connConnector, connDefault, connNextValue, connFault, connNoMoreValues, connTimeout}

var (
	globalsRecord      = []string{"$Record", "$Record__Prior", "$User", "$Event"}
	globalsRecordGroup = []string{"$Input", "$Output", "$Setup", "$CustomMetadata"}
	globalsSingleton   = []string{"$Api", "$Client", "$Flow", "$Label", "$Permission",
		"$Organization", "$Profile", "$System", "$UserRole"}
	allGlobals = append(append(append([]string{}, globalsRecord...), globalsSingleton...), globalsRecordGroup...)
)

// ctrlFlowElem lists the element tags that take part in control flow.
var ctrlFlowElem = []string{"actionCalls", "apexPluginCalls", "assignments", "collectionProcessors",
	"customErrors", "decisions", "ends", "loops", "orchestratedStages", "recordLookups", "recordCreates",
	"recordDeletes", "recordLookups", "recordRollbacks", "recordUpdates", "screens", "subflows",
	"transforms", "waits"}

var startElems = []string{"start", "startElementReference"}
var startElemsTagged = []string{"<start>", "<startElementReference>"}
var bannedElemsTagged = []string{"<startElement>", "<connectors>", "<allocators>", "<questions>",
	"<experiments>", "<source>", "<target>", "<statements>"}

// ResourceTags are the tags of flow resources.
var ResourceTags = []string{"dynamicChoiceSets", "choices", "variables", "constants", "formulas", "textTemplates"}

var directRefHolders = []string{"assignNextValueToReference", "assignToReference", "assignRecordIdToReference",
	"choiceReferences", "collectionReference", "defaultSelectedChoiceReference", "elementReference",
	"eventSource", "field", "inputReference", "leftValueReference", "objectFieldReference",
	"outputFieldApiName", "outputReference"}

// expressionRefHolders is EXPRESSION_REF_HOLDERS.  Upstream omits a comma
// after "stringValue", so Python joins it with "expression".
var expressionRefHolders = []string{"text", "fieldText", "choiceText", "stringValueexpression", "formulaExpression"}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

var mergeFieldRE = regexp.MustCompile(`\{!([^}]*)`)

// ParseMergeFields returns the merge-field names in an expression or
// template, as parse_utils.parse_expression.
func ParseMergeFields(txt string) []string {
	var out []string
	for _, loc := range mergeFieldRE.FindAllStringIndex(txt, -1) {
		out = append(out, txt[loc[0]+2:loc[1]])
	}
	return out
}

// GetTag returns the tag without the namespace: the tag with its first 41
// characters removed.
func GetTag(e *Element) string {
	if e == nil {
		return ""
	}
	if e.Space == NS {
		return e.Local
	}
	r := []rune(e.Tag())
	if len(r) <= nsLen {
		return ""
	}
	return string(r[nsLen:])
}

// textOf returns the text of e, or None when ElementTree's text is None.
func textOf(e *Element) string {
	if e.Text == "" {
		return None
	}
	return e.Text
}

// GetTextOfTag returns the text of the only child with the tag, or None.
func GetTextOfTag(e *Element, tag string) string {
	res := e.FindAllChildren(tag)
	if len(res) == 1 {
		return textOf(res[0])
	}
	return None
}

// IsSubflow reports whether e is a subflows element.
func IsSubflow(e *Element) bool {
	if e == nil {
		return false
	}
	return GetTag(e) == "subflows"
}

// IsLoop reports whether e is a loops element.
func IsLoop(e *Element) bool {
	if e == nil {
		return false
	}
	return strings.HasSuffix(e.Tag(), "loops")
}

// isGotoConnector looks only at the first child, as upstream does.
func isGotoConnector(e *Element) bool {
	for _, c := range e.Children {
		if GetTag(c) == "isGoTo" {
			return c.Text == "true"
		}
		return false
	}
	return false
}

// GetByTag returns the children with the tag: findall('./{ns}tag').
func GetByTag(e *Element, tag string) []*Element {
	return e.FindAllChildren(tag)
}

// GetNamedElems returns the parents of every descendant name element, in
// document order and without processMetadataValues elements:
// findall('.//{ns}name/..').
func GetNamedElems(e *Element) []*Element {
	seen := map[*Element]bool{}
	var out []*Element
	for _, d := range e.descendants() {
		if !d.is("name") || d.Parent == nil {
			continue
		}
		p := d.Parent
		if seen[p] {
			continue
		}
		seen[p] = true
		if GetTag(p) != "processMetadataValues" {
			out = append(out, p)
		}
	}
	return out
}

// GetName returns the text of the name child, "*" for a start element
// without a name, or None.
func GetName(e *Element) string {
	if e == nil {
		return None
	}
	name := e.FindChild("name")
	if name == nil {
		if contains(startElems, GetTag(e)) {
			return "*"
		}
		return None
	}
	return textOf(name)
}

// GetElemString serializes an element, "" for nil.
func GetElemString(e *Element) string {
	if e == nil {
		return ""
	}
	return ToString(e)
}

// GetStartElement returns the start or startElementReference element.
func GetStartElement(root *Element) *Element {
	for _, tag := range startElems {
		res := GetByTag(root, tag)
		if len(res) == 1 {
			return res[0]
		}
	}
	return nil
}

// GetSubflowName returns the flowName or subflowName of a subflow element.
func GetSubflowName(subflow *Element) string {
	el := GetByTag(subflow, "flowName")
	if len(el) == 0 {
		el = GetByTag(subflow, "subflowName")
	}
	if len(el) == 0 {
		logCritical("public.parse_utils", "found a subflow with no name: %s", ToString(subflow))
		return None
	}
	return textOf(el[0])
}

// assignmentEntry is the statement data of one assignment item.
type assignmentEntry struct {
	operator string
	stmt     Statement
}

// GetAssignmentStatementDicts returns the statements of an assignments
// element, or nil.
func GetAssignmentStatementDicts(e *Element) []assignmentEntry {
	if GetTag(e) != "assignments" {
		return nil
	}
	name := GetName(e)
	var accum []assignmentEntry
	for _, c := range e.Children {
		if c.is("assignmentItems") {
			if res, ok := processAssignmentItem(c); ok {
				res.stmt.ElementName = name
				accum = append(accum, res)
			}
		}
	}
	return accum
}

func processAssignmentItem(e *Element) (assignmentEntry, bool) {
	influenced, influencer := None, None
	line := 0
	hasLine := false
	operator := None
	source := GetElemString(e)
	for _, c := range e.Children {
		if c.is("assignToReference") {
			influenced = textOf(c)
			line = c.Line
			hasLine = true
		}
		if c.is("operator") {
			operator = textOf(c)
			if operator != "Assign" && operator != "Add" {
				continue
			}
		}
		if c.is("value") {
			influencer = getValue(c)
		}
	}
	if influenced != None && influencer != None && hasLine && operator != None {
		return assignmentEntry{operator: operator, stmt: Statement{
			InfluencedVar: influenced,
			InfluencerVar: influencer,
			LineNo:        line,
			SourceText:    source,
			Comment:       "Variable Assignment",
		}}, true
	}
	logError("public.parse_utils", "Failed to process assignments in %s", source)
	return assignmentEntry{}, false
}

func getValue(e *Element) string {
	for _, c := range e.Children {
		if GetTag(c) == "elementReference" {
			return textOf(c)
		}
		return StringLiteralToken
	}
	return None
}

// transformInfluencer is one (transform type, output field, influencers)
// tuple of get_transform_influencers.
type transformInfluencer struct {
	kind        string
	outputField string
	influencers []string
}

// valueVars is the ordered dictionary returned by get_vars_from_value.
type valueVars struct {
	keys []string
	m    map[string][]string
}

func newValueVars(pairs ...any) *valueVars {
	v := &valueVars{m: map[string][]string{}}
	for i := 0; i+1 < len(pairs); i += 2 {
		k := pairs[i].(string)
		v.keys = append(v.keys, k)
		v.m[k] = pairs[i+1].([]string)
	}
	return v
}

// GetTransformInfluencers converts a transforms element to influencer
// tuples, or returns nil.
func GetTransformInfluencers(e *Element) (out []transformInfluencer, ok bool) {
	if e == nil {
		logError("public.parse_utils", "called get_transform_influencers will null element")
		return nil, false
	}
	values := GetByTag(e, "transformValues")
	if len(values) == 0 {
		return nil, false
	}
	defer func() {
		if r := recover(); r != nil {
			logCritical("public.parse_utils", "could not parse transform %s\n%v", GetElemString(e), r)
			out, ok = nil, false
		}
	}()
	joinName := None
	var joinDef *valueVars
	for _, tv := range values {
		ref := GetTextOfTag(tv, "transformValueName")
		if ref != None {
			joinName = ref
			actions := GetByTag(tv, "transformValueActions")
			assertf(len(actions) == 1, "one join action")
			assertf(GetTextOfTag(actions[0], "transformType") == "InnerJoin", "inner join")
			valEl := actions[0].FindPath("inputParameters", "value")
			joinDef = GetVarsFromValue(valEl)
			break
		}
	}
	out = []transformInfluencer{}
	for _, tv := range values {
		for _, action := range GetByTag(tv, "transformValueActions") {
			outputAPI := GetTextOfTag(action, "outputFieldApiName")
			actionType := GetTextOfTag(action, "transformType")
			switch actionType {
			case "InnerJoin":
				continue
			case "Map":
				valueEl := GetByTag(action, "value")[0]
				res := GetVarsFromValue(valueEl)
				var tvRef []string
				hasRef := false
				if res != nil {
					tvRef, hasRef = res.m[transformValueRef]
				}
				if res != nil && hasRef {
					assertf(joinName != None && joinDef != nil, "join definition")
					left := joinDef.m[joinLeftElemRef][0]
					right := joinDef.m[joinRightElemRef][0]
					if left == None || right == None {
						panic(&ScanError{Msg: "TypeError: replace() argument 2 must be str, not None"})
					}
					fixed := strings.ReplaceAll(tvRef[0], joinName+".LeftTable", left)
					fixed = strings.ReplaceAll(fixed, joinName+".RightTable", right)
					out = append(out, transformInfluencer{"Map", outputAPI, []string{fixed}})
				} else if res != nil {
					var accum []string
					for _, k := range res.keys {
						accum = append(accum, res.m[k]...)
					}
					out = append(out, transformInfluencer{"Map", outputAPI, accum})
				}
			case "Sum", "Count":
				elemTop := None
				field := None
				var actionOut []transformInfluencer
				for _, input := range GetByTag(action, "inputParameters") {
					inputName := GetTextOfTag(input, "name")
					if inputName == "aggregationField" {
						field = textOf(input.FindPath("value", "stringValue"))
					} else if inputName == "aggregationValues" {
						elemTop = textOf(input.FindPath("value", "elementReference"))
					} else if inputName == "aggregationFieldReference" {
						res := GetVarsFromValue(input.FindPath("value"))
						refs, found := res.m[complexFieldRef]
						if !found {
							panic(&ScanError{Msg: "KeyError: " + complexFieldRef})
						}
						actionOut = append(actionOut, transformInfluencer{actionType, outputAPI, refs})
						break
					}
				}
				if len(actionOut) == 0 {
					assertf(elemTop != None, "aggregation values")
					if field == None {
						actionOut = append(actionOut, transformInfluencer{actionType, outputAPI, []string{elemTop}})
					} else {
						actionOut = append(actionOut, transformInfluencer{actionType, outputAPI, []string{elemTop + "." + field}})
					}
				}
				out = append(out, actionOut...)
			}
		}
	}
	return out, true
}

// GetVarsFromValue returns the variables that influence a value element,
// keyed by the tag that holds them, or nil.
func GetVarsFromValue(e *Element) *valueVars {
	if e == nil {
		logError("public.parse_utils", "called 'get_vars_from_value' with null input")
		return nil
	}
	for _, child := range e.Children {
		childTag := GetTag(child)
		if childTag == "collectionElements" {
			for _, el := range child.Children {
				if res := processValChild(el, GetTag(el), child); res != nil {
					return res
				}
			}
			return nil
		}
		if res := processValChild(child, childTag, e); res != nil {
			return res
		}
	}
	return nil
}

func jsonString(v any) (string, bool) {
	s, ok := v.(string)
	return s, ok
}

func processValChild(e *Element, tag string, parent *Element) *valueVars {
	if e.Text == "" {
		return nil
	}
	data := ridItem(e.Text)
	if data == "" {
		return nil
	}
	switch tag {
	case "elementReference":
		return newValueVars(tag, []string{data})
	case "stringValue", "formulaExpression":
		vars := ParseMergeFields(data)
		if len(vars) > 0 {
			return newValueVars(tag, vars)
		}
		return nil
	case "complexValue":
		tType := GetTextOfTag(parent, "complexValueType")
		if tType == None || !complexValueTypes[strings.ToLower(tType)] {
			return nil
		}
		var typeDict any
		if err := json.Unmarshal([]byte(data), &typeDict); err != nil {
			logError("public.parse_utils", "could not de-serialize complex value type %s", data)
			return nil
		}
		return processComplexValue(tType, typeDict, data)
	case "transformValueReference":
		return newValueVars(transformValueRef, []string{data})
	case "apexValue", "sobjectValue":
		strs, err := jsonStringValues(data)
		if err != nil {
			logError("public.parse_utils", "could not json parse data %s in tag %s", data, tag)
			return nil
		}
		var accum []string
		for _, str := range strs {
			accum = append(accum, ParseMergeFields(str)...)
		}
		if len(accum) == 0 {
			return nil
		}
		return newValueVars(tag, accum)
	}
	return nil
}

// processComplexValue handles the complexValue types.  A failure in
// Python (for example a missing key or a value of the wrong type) logs and
// returns None.
func processComplexValue(tType string, typeDict any, data string) (res *valueVars) {
	defer func() {
		if r := recover(); r != nil {
			logError("public.parse_utils", "could not process complex value type %s", data)
			res = nil
		}
	}()
	dict, isDict := typeDict.(map[string]any)
	get := func(key string) (any, bool) {
		if !isDict {
			panic("not a dict")
		}
		v, ok := dict[key]
		return v, ok && v != nil
	}
	pyLen := func(v any) int {
		switch x := v.(type) {
		case string:
			return utf8.RuneCountInString(x)
		case []any:
			return len(x)
		case map[string]any:
			return len(x)
		}
		panic("object has no len()")
	}
	switch tType {
	case "FieldReference":
		fieldRefs, hasRefs := get("fieldReferences")
		elemRef, hasElem := get("elementReference")
		if (!hasRefs || pyLen(fieldRefs) == 0) && (!hasElem || pyLen(elemRef) == 0) {
			return nil
		}
		if !hasRefs || pyLen(fieldRefs) == 0 {
			return newValueVars(complexFieldRef, []string{pyFormat(elemRef)})
		}
		var toAdd []string
		for _, f := range iterate(fieldRefs) {
			toAdd = append(toAdd, pyFormat(elemRef)+"."+pyFormat(f))
		}
		return newValueVars(complexFieldRef, toAdd)
	case "JoinDefinition":
		left, _ := get("leftElementReference")
		leftKeys, _ := get("leftJoinKeys")
		leftSel, ok := get("leftSelectedFields")
		if !ok {
			leftSel = []any{}
		}
		right, _ := get("rightElementReference")
		rightKeys, _ := get("rightJoinKeys")
		rightSel, ok := get("rightSelectedFields")
		if !ok {
			rightSel = []any{}
		}
		prefixed := func(ref any, list any) []string {
			out := []string{}
			for _, x := range iterate(list) {
				out = append(out, pyFormat(ref)+"."+pyFormat(x))
			}
			return out
		}
		return newValueVars(
			"complexValueType.JoinDefinition.leftJoinKeys", prefixed(left, leftKeys),
			"complexValueType.JoinDefinition.rightJoinKeys", prefixed(right, rightKeys),
			"complexValueType.JoinDefinition.leftSelectedFields", prefixed(left, leftSel),
			"complexValueType.JoinDefinition.rightSelectedFields", prefixed(right, rightSel),
			joinLeftElemRef, []string{refOrNone(left)},
			joinRightElemRef, []string{refOrNone(right)},
		)
	case "ResourceDescriptor":
		v, ok := get("resourceTemplate")
		if !ok {
			v = ""
		}
		s, isStr := jsonString(v)
		if !isStr {
			panic("expected string")
		}
		vars := ParseMergeFields(s)
		if len(vars) > 0 {
			return newValueVars("complexValue.ResourceDescriptor", vars)
		}
		return nil
	case "ResourceAnnotationMap":
		v, ok := get("name")
		if !ok {
			v = ""
		}
		s, isStr := jsonString(v)
		if !isStr {
			panic("expected string")
		}
		vars := ParseMergeFields(s)
		if len(vars) > 0 {
			return newValueVars("complexValue.ResourceAnnotationMap", vars)
		}
		return nil
	}
	return nil
}

// refOrNone keeps a JSON null as None.
func refOrNone(v any) string {
	if v == nil {
		return None
	}
	return pyFormat(v)
}

// iterate returns the elements Python's "for x in v" visits for a JSON
// value: list items, dict keys or string characters.
func iterate(v any) []any {
	switch x := v.(type) {
	case []any:
		return x
	case map[string]any:
		var out []any
		for k := range x {
			out = append(out, k)
		}
		return out
	case string:
		var out []any
		for _, r := range x {
			out = append(out, string(r))
		}
		return out
	}
	panic("object is not iterable")
}

// pyFormat formats a JSON value as a Python f-string formats the decoded
// value.
func pyFormat(v any) string {
	switch x := v.(type) {
	case nil:
		return "None"
	case string:
		return x
	case bool:
		if x {
			return "True"
		}
		return "False"
	case float64:
		b, _ := json.Marshal(x)
		return string(b)
	}
	b, _ := json.Marshal(v)
	return string(b)
}

// jsonStringValues returns the string values of a JSON document in
// document order, the order recursive_parse visits them in.  Object keys
// are not values.
func jsonStringValues(data string) ([]string, error) {
	var check any
	if err := json.Unmarshal([]byte(data), &check); err != nil {
		return nil, err
	}
	d := json.NewDecoder(strings.NewReader(data))
	var out []string
	var walk func() error
	walk = func() error {
		tok, err := d.Token()
		if err != nil {
			return err
		}
		switch t := tok.(type) {
		case json.Delim:
			isObject := t == '{'
			for d.More() {
				if isObject {
					if _, err := d.Token(); err != nil {
						return err
					}
				}
				if err := walk(); err != nil {
					return err
				}
			}
			_, err := d.Token()
			return err
		case string:
			out = append(out, t)
		}
		return nil
	}
	if err := walk(); err != nil {
		return nil, err
	}
	return out, nil
}

// fieldOpValue is a (field, operator, influencer) triple.
type fieldOpValue struct {
	field      string
	operator   string
	influencer string
}

// GetSinksFromFieldValues returns the field, operator and influencer of
// filter and input assignment elements.
func GetSinksFromFieldValues(elems []*Element) []fieldOpValue {
	var accum []fieldOpValue
	for _, f := range elems {
		field, influencer, operator := None, None, None
		for _, c := range f.Children {
			tag := GetTag(c)
			if tag == "field" {
				field = textOf(c)
			}
			if tag == "operator" {
				operator = textOf(c)
			}
			if tag == "value" {
				for _, ref := range c.Children {
					if GetTag(ref) == "elementReference" {
						influencer = textOf(ref)
					}
				}
			}
		}
		if influencer != None && field != None {
			accum = append(accum, fieldOpValue{field, operator, influencer})
		}
	}
	return accum
}

// GetFieldOpValuesFromElem returns the triples of every descendant with the
// tag.
func GetFieldOpValuesFromElem(e *Element, tag string) []fieldOpValue {
	return GetSinksFromFieldValues(e.FindAllDescendants(tag))
}

// connTarget is a value of the connector map.
type connTarget struct {
	conn     *Element
	target   string
	connType ConnType
	optional bool
}

// GetConnTargetMap returns the connectors of an element and their targets,
// in the order upstream inserts them into its dictionary.
func GetConnTargetMap(e *Element) []connTarget {
	if e == nil {
		return nil
	}
	tag := GetTag(e)
	if tag == "startElementReference" {
		name := textOf(e)
		if name == None {
			return []connTarget{}
		}
		return []connTarget{{e, name, ConnOther, false}}
	}
	// For start elements upstream also looks for scheduled path
	// connectors, but it searches for the literal tag "{ns}targetReference"
	// (the string is not an f-string), never finds it and adds nothing.
	return getConnTargetMap(e)
}

func getConnTargetMap(e *Element) []connTarget {
	if e == nil {
		return []connTarget{}
	}
	out := []connTarget{}
	elTag := GetTag(e)
	optional := false
	missingConnector := false
	var seenTargets []string
	if elTag == "decisions" {
		for _, rule := range GetByTag(e, "rules") {
			if len(GetByTag(rule, "connector")) == 0 {
				missingConnector = true
				break
			}
		}
	}
	for _, connType := range connList {
		for _, x := range e.FindAllDescendants(connType) {
			if connType == connFault || connType == connTimeout || connType == connNextValue {
				optional = true
			}
			if connType == connNoMoreValues {
				optional = false
			}
			if elTag == "decisions" && (missingConnector || connType != connDefault) {
				optional = true
			}
			res := GetByTag(x, "targetReference")
			if len(res) == 0 {
				logError("public.parse_utils", "ERROR: found a connector without a target reference! %s", GetElemString(e))
				continue
			}
			target := textOf(res[0])
			if contains(seenTargets, target) {
				continue
			}
			seenTargets = append(seenTargets, target)
			switch {
			case isGotoConnector(x):
				out = append(out, connTarget{x, target, ConnGoto, optional})
			case connType == connNextValue:
				out = append(out, connTarget{x, target, ConnLoop, optional})
			case connType == connFault || connType == connTimeout:
				out = append(out, connTarget{x, target, ConnException, optional})
			default:
				out = append(out, connTarget{x, target, ConnOther, optional})
			}
		}
	}
	return out
}

func boolChild(e *Element, tag string) OptBool {
	res := e.FindChild(tag)
	if res == nil {
		return BoolNone
	}
	return optBool(res.Text == "true")
}

// IsAssignNull reads assignNullValuesIfNoRecordsFound.
func IsAssignNull(e *Element) OptBool { return boolChild(e, "assignNullValuesIfNoRecordsFound") }

// IsAutoStore reads storeOutputAutomatically.
func IsAutoStore(e *Element) OptBool { return boolChild(e, "storeOutputAutomatically") }

// IsCollection reads isCollection.
func IsCollection(e *Element) OptBool { return boolChild(e, "isCollection") }

// IsGetFirstRecordOnly reads getFirstRecordOnly.
func IsGetFirstRecordOnly(e *Element) OptBool { return boolChild(e, "getFirstRecordOnly") }

// GetInputFields returns the fields descendants whose fieldType is
// InputField, in document order, or nil.
func GetInputFields(e *Element) []*Element {
	var accum []*Element
	for _, el := range e.FindAllDescendants("fields") {
		for _, c := range el.Children {
			if c.is("fieldType") && c.Text == "InputField" {
				accum = append(accum, el)
				break
			}
		}
	}
	return accum
}

// GetObjName returns the text of the object child, or "" for None.
func GetObjName(e *Element) string {
	o := e.FindChild("object")
	if o == nil {
		return ""
	}
	return o.Text
}

// GetDatatype reads dataType.
func GetDatatype(e *Element) DataType {
	o := e.FindChild("dataType")
	if o == nil || o.Text == "" {
		return DataTypeNone
	}
	switch o.Text {
	case "SObject":
		return DataTypeObject
	case "String":
		return DataTypeStringValue
	}
	return DataTypeLiteral
}

// IsInput reports whether the first isInput child is true.
func IsInput(e *Element) bool {
	res := GetByTag(e, "isInput")
	return len(res) > 0 && res[0].Text == "true"
}

// IsOutput reports whether the first isOutput child is true.
func IsOutput(e *Element) bool {
	res := GetByTag(e, "isOutput")
	return len(res) > 0 && res[0].Text == "true"
}

// outputMap is an ordered child name to parent name map.
type outputMap struct {
	keys []string
	m    map[string]string
}

func newOutputMap() *outputMap { return &outputMap{m: map[string]string{}} }

func (o *outputMap) set(k, v string) {
	if _, ok := o.m[k]; !ok {
		o.keys = append(o.keys, k)
	}
	o.m[k] = v
}

// GetSubflowOutputMap returns whether outputs are stored automatically and
// the child to parent variable map.
func GetSubflowOutputMap(subflow *Element) (bool, *outputMap) {
	mappings := newOutputMap()
	res1 := GetByTag(subflow, "storeOutputAutomatically")
	if len(res1) > 0 {
		assertf(len(res1) == 1, "one storeOutputAutomatically")
		if strings.TrimSpace(mustText(res1[0])) == "true" {
			return true, mappings
		}
	}
	for _, a := range GetByTag(subflow, "outputAssignments") {
		child := textOf(GetByTag(a, "name")[0])
		parent := textOf(GetByTag(a, "assignToReference")[0])
		mappings.set(child, parent)
	}
	return false, mappings
}

// mustText returns the text of e, panicking where Python would raise on
// None.text methods.
func mustText(e *Element) string {
	if e.Text == "" {
		panic(&ScanError{Msg: "AttributeError: 'NoneType' object has no attribute"})
	}
	return e.Text
}

// GetSubflowInputMap returns the parent variable to child input variable
// map of a subflow element.
func GetSubflowInputMap(subflow *Element) *outputMap {
	accum := newOutputMap()
	for _, a := range GetByTag(subflow, "inputAssignments") {
		names := GetByTag(a, "name")
		if len(names) != 1 {
			continue
		}
		val := textOf(names[0])
		values := GetByTag(a, "value")
		if len(values) == 0 {
			continue
		}
		refs := GetByTag(values[0], "elementReference")
		if len(refs) == 0 {
			continue
		}
		accum.set(textOf(refs[0]), val)
	}
	return accum
}

func getTags(root *Element, tags []string) []string {
	var accum []string
	for _, tag := range tags {
		for _, r := range root.FindAllDescendants(tag) {
			if strings.TrimSpace(r.Text) != "" {
				accum = append(accum, strings.TrimSpace(r.Text))
			}
		}
	}
	return accum
}

// GetAllFlowRefs returns the distinct variable references of a flow.
func GetAllFlowRefs(root *Element) []string {
	accum := getTags(root, directRefHolders)
	for _, expr := range getTags(root, expressionRefHolders) {
		accum = append(accum, ParseMergeFields(expr)...)
	}
	return dedupe(accum)
}

func ridItem(s string) string {
	return strings.ReplaceAll(s, "[$EachItem]", "")
}

// cp1252Undefined are the bytes cp1252 cannot decode.
var cp1252Undefined = []byte{0x81, 0x8D, 0x8F, 0x90, 0x9D}

// QuickValidate checks that a file has a start element and no legacy
// elements.  ok is false when upstream returns None for a missing file.
func QuickValidate(path string) (valid bool, ok bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			logCritical("public.parse_utils", "Could not find file %s", path)
			return false, false
		}
		logCritical("public.parse_utils", "could not quick_validate flow %s\n%v", path, err)
		return false, true
	}
	if !utf8.Valid(data) && containsAnyByte(data, cp1252Undefined) {
		logCritical("public.parse_utils", "could not quick_validate flow %s", path)
		return false, true
	}
	hasStart := false
	for _, t := range startElemsTagged {
		if bytes.Contains(data, []byte(t)) {
			hasStart = true
			break
		}
	}
	for _, t := range bannedElemsTagged {
		if bytes.Contains(data, []byte(t)) {
			return false, true
		}
	}
	return hasStart, true
}

func containsAnyByte(data, set []byte) bool {
	for _, b := range set {
		if bytes.IndexByte(data, b) >= 0 {
			return true
		}
	}
	return false
}

func dedupe(values []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range values {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}
