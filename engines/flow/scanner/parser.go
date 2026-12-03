package scanner

import (
	"regexp"
	"strings"
)

var tagRE = regexp.MustCompile(`<[^>]*>`)

// varKey identifies a variable: (flow path, name).
type varKey struct {
	path string
	name string
}

// varSet is an insertion-ordered set of variables.  Upstream uses Python
// sets and frozensets of tuples, which iterate in an order that changes
// from run to run.
type varSet struct {
	items []varKey
	idx   map[varKey]bool
}

func newVarSet() *varSet { return &varSet{idx: map[varKey]bool{}} }

func (s *varSet) add(k varKey) {
	if !s.idx[k] {
		s.idx[k] = true
		s.items = append(s.items, k)
	}
}

func (s *varSet) has(k varKey) bool { return s != nil && s.idx[k] }

func (s *varSet) len() int {
	if s == nil {
		return 0
	}
	return len(s.items)
}

func (s *varSet) update(o *varSet) {
	if o == nil {
		return
	}
	for _, k := range o.items {
		s.add(k)
	}
}

// resolution is the result of resolve_by_name: parent name, member (None
// when there is none) and type.
type resolution struct {
	parent string
	member string
	typ    VariableType
}

// triggerObjectState models trigger_object, which is False (unset), True
// (no object) or a string.
type triggerObjectState int

const (
	triggerObjectUnset triggerObjectState = iota
	triggerObjectNone
	triggerObjectSet
)

// Parser holds the global data of one flow file, as flow_parser.parse.Parser.
type Parser struct {
	root        *Element
	flowPath    string
	topFlowPath string

	declaredRunMode  RunMode
	effectiveRunMode RunMode
	hasEffective     bool

	flowType       FlowType
	hasFlowType    bool
	triggerType    TriggerType
	hasTriggerType bool
	triggerObjSt   triggerObjectState
	triggerObject  string

	allNamedElems []*Element
	allNames      []string
	byName        map[string]*Element

	traversableInbound map[string][]string

	inputVariables  *varSet
	outputVariables *varSet

	literalVar        VariableType
	cachedResolutions map[varKey]resolution
	varTypes          map[varKey]VariableType

	// taintedInputs is nil for None.  It is a pointer because upstream
	// shares one set object between parsers and updates it in place.
	taintedInputs *varSet

	in *Interner
}

// ParserFromFile builds a parser for a flow file, inheriting data from
// oldParser when it is not nil, as Parser.from_file.
func ParserFromFile(path string, oldParser *Parser, in *Interner) (*Parser, error) {
	root, err := ParseFile(path)
	if err != nil {
		return nil, err
	}
	return parserFromRoot(root, path, oldParser, in)
}

func parserFromRoot(root *Element, path string, oldParser *Parser, in *Interner) (p *Parser, err error) {
	defer recoverScanError(&err)
	p = &Parser{
		root:       root,
		flowPath:   path,
		literalVar: VariableType{Tag: "stringValue", DataType: DataTypeLiteral},
		in:         in,
	}
	p.update(oldParser)
	return p, nil
}

func (p *Parser) update(old *Parser) {
	if old != nil {
		p.topFlowPath = old.flowPath
	} else {
		p.topFlowPath = p.flowPath
	}
	named, names, vars, inputs, outputs := getGlobalFlowData(p.flowPath, p.root)
	p.allNamedElems = named
	p.allNames = names
	p.indexNames()
	p.varTypes = vars
	p.inputVariables = inputs
	p.outputVariables = outputs
	p.GetFlowType()
	p.declaredRunMode = p.getRunMode()
	p.GetFlowType()
	p.GetTriggerType()
	p.GetTriggerObject()
	p.cachedResolutions = map[varKey]resolution{}
	if old == nil {
		p.effectiveRunMode = p.declaredRunMode
		p.hasEffective = true
	} else {
		p.flowType = old.flowType
		p.hasFlowType = old.hasFlowType
		p.effectiveRunMode = getEffectiveRunMode(old.effectiveRunMode, old.hasEffective, p.declaredRunMode)
		p.hasEffective = true
		for k, v := range old.cachedResolutions {
			p.cachedResolutions[k] = v
		}
		for k, v := range old.varTypes {
			p.varTypes[k] = v
		}
	}
	tainted := p.GetTaintedInputs()
	if old != nil && old.taintedInputs.len() > 0 {
		if tainted.len() == 0 {
			p.taintedInputs = old.taintedInputs
		} else {
			p.taintedInputs.update(old.taintedInputs)
		}
	}
}

// indexNames builds the name lookup of GetByName.  Upstream iterates a
// frozenset of elements, whose order depends on memory addresses, and
// returns the first element with the name.  This port prefers children of
// the root (flow elements and resources) over nested named elements such
// as input parameters, then takes document order.
func (p *Parser) indexNames() {
	p.byName = map[string]*Element{}
	for _, topLevel := range []bool{true, false} {
		for _, e := range p.allNamedElems {
			if (e.Parent == p.root) != topLevel {
				continue
			}
			name := GetName(e)
			if _, ok := p.byName[name]; !ok {
				p.byName[name] = e
			}
		}
	}
}

// Root returns the root element.
func (p *Parser) Root() *Element { return p.root }

// FlowPath returns the path of the flow file.
func (p *Parser) FlowPath() string { return p.flowPath }

// AllNamedElems returns the elements that have a name child.
func (p *Parser) AllNamedElems() []*Element { return p.allNamedElems }

// EffectiveRunMode returns the run mode including inheritance from the
// calling flow.
func (p *Parser) EffectiveRunMode() RunMode { return p.effectiveRunMode }

// GetTraversableInbound maps each traversable element name to the names of
// the elements whose connectors point to it.
func (p *Parser) GetTraversableInbound() map[string][]string {
	if p.traversableInbound == nil {
		p.setTraversableInbound()
	}
	return p.traversableInbound
}

func (p *Parser) setTraversableInbound() {
	start := p.GetStartElem()
	nodes := append(p.GetAllTraversableFlowElements(), start)
	accum := map[string][]string{}
	for _, x := range nodes {
		accum[GetName(x)] = []string{}
	}
	for _, el := range nodes {
		name := GetName(el)
		for _, c := range GetConnTargetMap(el) {
			if _, ok := accum[c.target]; !ok {
				logCritical("flow_parser.parse", "non-traversable element %s in flow %s", c.target, p.flowPath)
				continue
			}
			accum[c.target] = append(accum[c.target], name)
		}
	}
	p.traversableInbound = accum
}

// actionCall is an (element, name) pair of get_action_call_map.
type actionCall struct {
	elem *Element
	name string
}

// GetActionCallMap groups the actionCalls by actionType.
func (p *Parser) GetActionCallMap() map[string][]actionCall {
	accum := map[string][]actionCall{}
	for _, el := range GetByTag(p.root, "actionCalls") {
		name := GetName(el)
		actionType := GetTextOfTag(el, "actionType")
		if actionType == None {
			logError("flow_parser.parse", "found invalid actionCall that has no actionType: %s in flow %s", GetElemString(el), p.flowPath)
			continue
		}
		accum[actionType] = append(accum[actionType], actionCall{el, name})
	}
	if len(accum) == 0 {
		return nil
	}
	return accum
}

// GetTriggerObject returns the object of a record trigger, or None.
func (p *Parser) GetTriggerObject() string {
	switch p.triggerObjSt {
	case triggerObjectNone:
		return None
	case triggerObjectSet:
		return p.triggerObject
	}
	tt := p.GetTriggerType()
	if tt == TriggerNotTrigger || tt == TriggerUnknown {
		p.triggerObjSt = triggerObjectNone
		return None
	}
	starts := GetByTag(p.root, "start")
	if len(starts) != 1 {
		p.triggerObjSt = triggerObjectNone
		return None
	}
	objs := GetByTag(starts[0], "object")
	if len(objs) != 1 || objs[0].Text == "" {
		p.triggerObjSt = triggerObjectNone
		return None
	}
	p.triggerObjSt = triggerObjectSet
	p.triggerObject = objs[0].Text
	return p.triggerObject
}

// GetTriggerType returns the trigger type of the flow.
func (p *Parser) GetTriggerType() TriggerType {
	if p.hasTriggerType {
		return p.triggerType
	}
	set := func(t TriggerType) TriggerType {
		p.triggerType = t
		p.hasTriggerType = true
		return t
	}
	starts := GetByTag(p.root, "start")
	if len(starts) != 1 {
		return set(TriggerNotTrigger)
	}
	els := GetByTag(starts[0], "triggerType")
	if len(els) != 1 {
		return set(TriggerNotTrigger)
	}
	if els[0].Text == "" {
		return set(TriggerUnknown)
	}
	switch strings.ToLower(els[0].Text) {
	case "recordaftersave":
		return set(TriggerRecordAfterSave)
	case "capability":
		return set(TriggerCapability)
	case "scheduled":
		return set(TriggerScheduled)
	case "recordbeforesave":
		return set(TriggerRecordBeforeSave)
	case "recordbeforedelete":
		return set(TriggerRecordBeforeDelete)
	case "platformevent":
		return set(TriggerPlatformEvent)
	case "segment":
		return set(TriggerSegment)
	}
	return set(TriggerUnknown)
}

// GetFlowType returns the type of the flow.
func (p *Parser) GetFlowType() FlowType {
	if p.hasFlowType {
		return p.flowType
	}
	set := func(f FlowType) FlowType {
		p.flowType = f
		p.hasFlowType = true
		return f
	}
	if p.GetTriggerType() != TriggerNotTrigger {
		return set(FlowTypeTrigger)
	}
	if pt := GetByTag(p.root, "processType"); len(pt) > 0 {
		t := strings.ToLower(mustText(pt[0]))
		switch {
		case t == "flow" || len(GetByTag(p.root, "screens")) > 0:
			return set(FlowTypeScreen)
		case t == "workflow":
			return set(FlowTypeWorkflow)
		case t == "invocableprocess":
			return set(FlowTypeInvocableProcess)
		case strings.HasSuffix(t, "autolaunchedflow"):
			return set(FlowTypeAutoLaunched)
		case t == "orchestrator":
			return set(FlowTypeOrchestrator)
		}
	}
	logCritical("flow_parser.parse", "Could not determine flow type for %s, setting to autolaunched", p.flowPath)
	return set(FlowTypeAutoLaunched)
}

// ResolveByName resolves a raw name such as "foo.bar.baz" to the parent
// variable, the member (None when there is none) and the type.  An unknown
// name resolves to a literal.  path "" means the current flow.
func (p *Parser) ResolveByName(name, path string) resolution {
	if name == StringLiteralToken {
		return resolution{name, None, p.literalVar}
	}
	if path == "" {
		path = p.flowPath
	}
	if r, ok := p.cachedResolutions[varKey{path, name}]; ok {
		return r
	}
	splits := strings.Split(name, ".")
	n := len(splits)
	for i := 0; i < n; i++ {
		tst := strings.Join(splits[:n-i], ".")
		vt, ok := p.varTypes[varKey{path, tst}]
		if !ok {
			continue
		}
		var res resolution
		switch {
		case strings.HasPrefix(vt.Tag, "$") && contains(globalsSingleton, vt.Tag):
			res = resolution{name, None, vt}
		case contains([]string{"subflows", "actions", "actionCalls", "apexPluginCalls", "stageSteps",
			"$Input", "$Output", "$Setup"}, vt.Tag):
			if len(tst) == len(name) {
				res = resolution{tst, None, vt}
			} else {
				parent := tst + "." + splits[n-i]
				member := None
				if len(parent) != len(name) {
					member = name[len(parent)+1:]
				}
				res = resolution{parent, member, vt}
			}
		default:
			if len(tst) == len(name) {
				res = resolution{tst, None, vt}
			} else {
				res = resolution{tst, name[len(tst)+1:], vt}
			}
		}
		p.cachedResolutions[varKey{path, name}] = res
		return res
	}
	logCritical("flow_parser.parse", "Could not resolve name %s in path %s", pyStr(name), path)
	return resolution{name, None, p.literalVar}
}

// GetTaintedInputs returns the user controlled inputs: input fields, and
// for the top flow also the input variables.
func (p *Parser) GetTaintedInputs() *varSet {
	start := p.flowPath == p.topFlowPath
	if p.taintedInputs.len() > 0 {
		return p.taintedInputs
	}
	tuples := newVarSet()
	for _, f := range GetInputFields(p.root) {
		tuples.add(varKey{p.flowPath, GetName(f)})
	}
	if start {
		for _, k := range p.inputVariables.items {
			if k.path == p.flowPath {
				tuples.add(k)
			}
		}
	}
	p.taintedInputs = tuples
	return p.taintedInputs
}

// GetByName returns the element with the name; "*" is the start element.
func (p *Parser) GetByName(name string) *Element {
	if name == "*" {
		return p.GetStartElem()
	}
	return p.byName[name]
}

// GetFlowName returns the label of the flow.
func (p *Parser) GetFlowName() string {
	res := GetByTag(p.root, "label")
	if len(res) == 0 {
		panic(&InvalidFlowError{Msg: "Flow " + p.flowPath + " has no name, skipping..", FlowPath: p.flowPath})
	}
	return textOf(res[0])
}

func (p *Parser) getRunMode() RunMode {
	switch p.GetFlowType() {
	case FlowTypeInvocableProcess:
		return RunModeDefaultMode
	case FlowTypeWorkflow, FlowTypeTrigger, FlowTypeProcessBuilder:
		return RunModeSystemModeWithoutSharing
	}
	elems := GetByTag(p.root, "runInMode")
	if len(elems) == 0 {
		return RunModeDefaultMode
	}
	declared := strings.TrimFunc(elems[0].Text, isPySpace)
	mode, ok := runModeNamed(declared)
	if !ok {
		logWarning("flow_parser.parse", "Unrecognized runInMode '%s' in %s, treating it as DefaultMode", declared, p.flowPath)
		return RunModeDefaultMode
	}
	return mode
}

// GetAllTraversableFlowElements returns the root children that take part
// in control flow.
func (p *Parser) GetAllTraversableFlowElements() []*Element {
	var out []*Element
	for _, c := range p.root.Children {
		if contains(ctrlFlowElem, GetTag(c)) {
			out = append(out, c)
		}
	}
	return out
}

// GetAllVariableElems returns the variables elements.
func (p *Parser) GetAllVariableElems() []*Element { return GetByTag(p.root, "variables") }

// GetTemplates returns the textTemplates elements.
func (p *Parser) GetTemplates() []*Element { return GetByTag(p.root, "textTemplates") }

// GetFormulas returns the formulas elements.
func (p *Parser) GetFormulas() []*Element { return GetByTag(p.root, "formulas") }

// GetChoices returns the choices elements.
func (p *Parser) GetChoices() []*Element { return GetByTag(p.root, "choices") }

// GetConstants returns the constants elements.
func (p *Parser) GetConstants() []*Element { return GetByTag(p.root, "constants") }

// GetStartElem returns the start element, raising InvalidFlowError when
// there is none.
func (p *Parser) GetStartElem() *Element {
	res := GetStartElement(p.root)
	if res == nil {
		panic(&InvalidFlowError{Msg: "No start element found in " + p.flowPath, FlowPath: p.flowPath})
	}
	return res
}

// indirectTuple is a (variable, formula or template element) pair.
type indirectTuple struct {
	variable string
	elem     *Element
}

// GetAllIndirectTuples returns the variables that influence each formula
// and template.
func (p *Parser) GetAllIndirectTuples() []indirectTuple {
	var accum []indirectTuple
	for _, el := range append(p.GetTemplates(), p.GetFormulas()...) {
		if el.is("textTemplates") {
			expr := textOf(el.FindChild("text"))
			if GetTextOfTag(el, "isViewedAsPlainText") == "false" {
				if expr == None {
					panic(&ScanError{Msg: "TypeError: expected string or bytes-like object, got 'NoneType'"})
				}
				expr = tagRE.ReplaceAllString(expr, "")
			}
			if expr != None {
				for _, v := range ExtractExpression(expr) {
					accum = append(accum, indirectTuple{v, el})
				}
			}
		}
		if el.is("formulas") {
			expr := textOf(el.FindChild("expression"))
			if expr != None {
				for _, v := range ParseExpression(expr) {
					accum = append(accum, indirectTuple{v, el})
				}
			}
		}
	}
	return accum
}

func (p *Parser) getCalledDescendants(name string) []string {
	var out []string
	for _, c := range GetConnTargetMap(p.GetByName(name)) {
		out = append(out, c.target)
	}
	return out
}

// GetTraversableDescendantsOfElem returns the element and every element
// reachable from it through connectors, in breadth first order.
func (p *Parser) GetTraversableDescendantsOfElem(name string) []string {
	var visited, worklist []string
	current := name
	for {
		visited = append(visited, current)
		for _, x := range p.getCalledDescendants(current) {
			if !contains(visited, x) && !contains(worklist, x) {
				worklist = append(worklist, x)
			}
		}
		if len(worklist) == 0 {
			return visited
		}
		current = worklist[0]
		worklist = worklist[1:]
	}
}

// BuildVartypeFromElem assigns type information to a named element, or
// returns false for elements the parser does not know.
func BuildVartypeFromElem(e *Element) (vt VariableType, ok bool) {
	if e == nil {
		return VariableType{}, false
	}
	tag := GetTag(e)
	defer func() {
		if r := recover(); r != nil {
			logCritical("flow_parser.parse", "Error parsing variable element %v", r)
			logCritical("flow_parser.parse", "Variable type cannot find match for elem %s with tag %s", pyStr(GetName(e)), tag)
			vt, ok = VariableType{}, false
		}
	}()
	node := VariableType{Tag: tag, Reference: ReferenceNodeReference}
	switch tag {
	case "actionCalls":
		if IsAutoStore(e) == BoolTrue {
			return VariableType{Tag: tag, Reference: ReferenceActionCallReference}, true
		}
		return node, true
	case "actions":
		return VariableType{Tag: tag, Reference: ReferenceElementReference}, true
	case "apexPluginCalls", "assignments", "capabilityTypes", "customErrors", "decisions", "ends",
		"exitActionInputParameters", "entryActionInputParameters", "inputAssignments", "inputs",
		"inputParameters", "orchestratedStages", "outputAssignments", "outputParameters",
		"recordDeletes", "recordRollbacks", "recordUpdates", "rules", "scheduledPaths", "screens",
		"waitEvents", "waits":
		return node, true
	case "choices":
		return VariableType{Tag: tag, DataType: GetDatatype(e), Reference: ReferenceElementReference}, true
	case "collectionProcessors":
		sub := e.FindChild("elementSubtype")
		if sub != nil && sub.Text == "FilterCollectionProcessor" {
			return VariableType{Tag: tag, Reference: ReferenceCollectionReference, IsCollection: BoolTrue}, true
		}
		return node, true
	case "constants":
		return VariableType{Tag: tag, DataType: GetDatatype(e), Reference: ReferenceConstant}, true
	case "customProperties":
		return VariableType{Tag: "stringValue", DataType: DataTypeLiteral}, true
	case "dynamicChoiceSets":
		return VariableType{Tag: tag, DataType: GetDatatype(e), ObjectName: GetObjName(e)}, true
	case "fields":
		if ft := e.FindChild("fieldType"); ft != nil {
			if ft.Text == "InputField" || ft.Text == "ComponentInstance" {
				req := e.FindChild("isRequired")
				notRequired := req != nil && req.Text == "true"
				return VariableType{Tag: tag, Reference: ReferenceElementReference, IsCollection: BoolFalse,
					IsOptional: optBool(notRequired)}, true
			}
		}
		return VariableType{Tag: tag, DataType: DataTypeStringValue, Reference: ReferenceElementReference,
			IsCollection: BoolFalse}, true
	case "formulas", "textTemplates":
		return VariableType{Tag: tag, DataType: DataTypeStringValue, Reference: ReferenceFormula, IsCollection: BoolFalse}, true
	case "loops":
		return VariableType{Tag: tag, Reference: ReferenceCollectionReference, IsOptional: BoolFalse, IsCollection: BoolTrue}, true
	case "recordCreates":
		obj := GetObjName(e)
		ref := ReferenceNodeReference
		if IsAutoStore(e) == BoolTrue && obj != "" {
			ref = ReferenceElementReference
		}
		return VariableType{Tag: tag, DataType: DataTypeStringValue, Reference: ref, ObjectName: obj, IsOptional: BoolFalse}, true
	case "recordLookups":
		nulls := IsAssignNull(e)
		isColl := optBool(IsGetFirstRecordOnly(e) != BoolTrue)
		ref := ReferenceNodeReference
		if IsAutoStore(e) == BoolTrue {
			ref = ReferenceElementReference
		}
		return VariableType{Tag: tag, DataType: DataTypeObject, Reference: ref, IsCollection: isColl,
			ObjectName: GetObjName(e), IsOptional: optBool(nulls == BoolFalse)}, true
	case "stageSteps", "stages":
		return VariableType{Tag: tag, Reference: ReferenceElementReference}, true
	case "subflows":
		if IsAutoStore(e) == BoolTrue {
			return VariableType{Tag: tag, Reference: ReferenceSubflowReference}, true
		}
		return node, true
	case "transforms":
		return VariableType{Tag: tag, IsCollection: IsCollection(e), DataType: GetDatatype(e), Reference: ReferenceElementReference}, true
	case "variables":
		dt := GetDatatype(e)
		obj := ""
		if o := e.FindChild("objectType"); o != nil {
			obj = o.Text
		}
		if dt == DataTypeNone {
			logWarning("flow_parser.parse", "Could not parse datatype")
		}
		return VariableType{Tag: tag, DataType: dt, Reference: ReferenceDirect, IsCollection: IsCollection(e),
			IsOptional: optBool(e.FindChild("value") == nil), ObjectName: obj,
			IsInput: optBool(IsInput(e)), IsOutput: optBool(IsOutput(e))}, true
	}
	logCritical("flow_parser.parse", "Variable type cannot find match for elem %s with tag %s", pyStr(GetName(e)), tag)
	return VariableType{}, false
}

// getGlobalFlowData returns the named elements, their names, the types of
// the named elements and globals, and the input and output variables.
func getGlobalFlowData(path string, root *Element) ([]*Element, []string, map[varKey]VariableType, *varSet, *varSet) {
	named := GetNamedElems(root)
	names := make([]string, len(named))
	for i, x := range named {
		names[i] = GetName(x)
	}
	vars := map[varKey]VariableType{}
	inputs, outputs := newVarSet(), newVarSet()
	for _, g := range allGlobals {
		vars[varKey{path, g}] = VariableType{Tag: g, Reference: ReferenceGlobal}
	}
	// Upstream iterates a frozenset, so when a nested named element (for
	// example an input parameter) shares a name with a flow element or
	// resource, the type kept varies from run to run.  Here the type of the
	// root child is kept.
	fromRoot := map[varKey]bool{}
	for i, x := range named {
		vt, ok := BuildVartypeFromElem(x)
		if !ok {
			continue
		}
		name := names[i]
		key := varKey{path, name}
		if vt.Tag == "actions" || vt.Tag == "stageSteps" {
			if name == None {
				panic(&ScanError{Msg: "TypeError: unsupported operand type(s) for +: 'NoneType' and 'str'"})
			}
			suffix := ".Results"
			if vt.Tag == "stageSteps" {
				suffix = ".Outputs"
			}
			key = varKey{path, name + suffix}
		}
		isRoot := x.Parent == root
		if !fromRoot[key] || isRoot {
			vars[key] = vt
			fromRoot[key] = fromRoot[key] || isRoot
		}
		if vt.IsInput == BoolTrue {
			inputs.add(varKey{path, name})
		}
		if vt.IsOutput == BoolTrue {
			outputs.add(varKey{path, name})
		}
	}
	return named, names, vars, inputs, outputs
}
