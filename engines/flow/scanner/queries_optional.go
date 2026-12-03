package scanner

import (
	"regexp"
	"strings"
)

// OptionalHelpURL is DEFAULT_HELP_URL of optional_query.py.
const OptionalHelpURL = "https://developer.salesforce.com/docs/atlas.en-us.secure_coding_guide.meta" +
	"/secure_coding_guide/secure_coding_considerations_flow_design.htm"

var (
	copyNamePattern  = regexp.MustCompile(`^Copy_\p{Nd}+_of_[a-zA-Z]+`)
	copyLabelPattern = regexp.MustCompile(`^Copy \p{Nd}+ of [a-zA-Z]+`)
)

func lexical() []QueryAction { return []QueryAction{ActionLexical} }

// dbInLoop is DbInLoop.
type dbInLoop struct{}

func (q *dbInLoop) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "DbInLoop",
		QueryName: "Database Operation In Loop",
		QueryDescription: "A Database operation (RecordLookups, RecordCreates, RecordUpdates, RecordDeletes) " +
			"is being performed within a loop. To avoid excessive Database calls, the operation " +
			"should be bulkified by using collection variables and the 'IN' operator.",
		QueryVersion: "1.0",
		Severity:     SeverityModerate,
		HelpURL:      OptionalHelpURL,
	}
}

func (q *dbInLoop) WhenToRun() []QueryAction { return []QueryAction{ActionFlowEnter} }

func (q *dbInLoop) Execute(s *BranchState, c *Crawler) []QueryResult {
	p := s.Parser()
	flowPath := p.FlowPath()
	var steps []*CrawlStep
	for _, step := range c.CrawlSchedule() {
		if !contains([]string{"recordLookups", "recordCreates", "recordUpdates", "recordDeletes"}, step.ElementTag) || step.Visitor == nil {
			continue
		}
		lc := step.Visitor.LoopContext
		if len(lc) > 0 && lc[len(lc)-1].Type == ConnLoop {
			el := p.GetByName(step.ElementName)
			_ = el.Line
			_ = GetElemString(el)
			steps = append(steps, step)
		}
	}
	var out []QueryResult
	for _, step := range steps {
		loopName := step.Visitor.LoopContext[len(step.Visitor.LoopContext)-1].Name
		loopEl := p.GetByName(loopName)
		loopCode := GetElemString(loopEl)
		loopLine := loopEl.Line
		stepEl := p.GetByName(step.ElementName)
		stepLine := stepEl.Line
		stepCode := GetElemString(stepEl)
		src := Statement{InfluencedVar: loopName, InfluencerVar: loopName, ElementName: loopName, Comment: "Loop",
			FlowPath: flowPath, LineNo: loopLine, SourceText: loopCode, SourcePath: flowPath}
		sink := Statement{InfluencedVar: step.ElementName, InfluencerVar: loopName, ElementName: step.ElementName,
			Comment:  "Database Operation " + step.ElementTag + " performed within the Loop " + pyStr(loopName),
			FlowPath: flowPath, LineNo: stepLine, SourceText: stepCode, SourcePath: flowPath}
		path := p.in.newPath([]Statement{src}, Path{InfluencedName: step.ElementName, InfluencerName: loopName,
			InfluencerProp: None, InfluencedProp: None, InfluencedFile: flowPath, InfluencerFile: flowPath})
		r := newResult("DbInLoop", p.GetFlowType())
		r.Statement = &sink
		r.ElemCode = loopCode
		r.ElemLine, r.HasLine = loopLine, true
		r.ElemName = loopName
		r.Filename = flowPath
		r.Paths, r.HasPaths = []*Path{path}, true
		out = append(out, r)
	}
	return out
}

// hardcodedID is HardcodedId.
type hardcodedID struct{}

func (q *hardcodedID) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "HardcodedId",
		QueryName: "Hardcoded Id",
		QueryDescription: "The flow has a hardcoded Id. Hardcoded Ids are a bad practice, and flows with " +
			"hardcoded Ids are not appropriate for distribution.",
		QueryVersion: "1.0",
		Severity:     SeverityLow,
		HelpURL:      OptionalHelpURL,
	}
}

func (q *hardcodedID) WhenToRun() []QueryAction { return lexical() }

func (q *hardcodedID) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	if p == nil {
		return nil
	}
	type hit struct{ top, el *Element }
	var hits []hit
	for _, top := range p.Root().Children {
		if GetTag(top) == "processMetadataValues" {
			continue
		}
		for _, el := range top.Iter() {
			if !el.is("stringValue") || el.Text == "" {
				continue
			}
			if isValidSalesforceID(el.Text) {
				h := hit{top, el}
				dup := false
				for _, x := range hits {
					if x == h {
						dup = true
					}
				}
				if !dup {
					hits = append(hits, h)
				}
			}
		}
	}
	var out []QueryResult
	for _, h := range hits {
		name := GetName(h.top)
		if name == None {
			name = GetTag(h.top)
		}
		r := newResult("HardcodedId", p.GetFlowType())
		r.ElemCode = GetElemString(h.el)
		r.ElemLine, r.HasLine = h.el.Line, true
		r.ElemName = name
		r.Filename = p.FlowPath()
		out = append(out, r)
	}
	return out
}

// missingFaultHandler is MissingFaultHandler.
type missingFaultHandler struct{}

func (q *missingFaultHandler) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "MissingFaultHandler",
		QueryName: "Missing Fault Handler",
		Severity:  SeverityLow,
		HelpURL:   OptionalHelpURL,
		QueryDescription: "An element that can fire fault events is missing " +
			"fault handlers. Add fault handlers to all Create Records, " +
			"Update Records, Delete Records, Action Calls, and Subflows.",
		QueryVersion: "0",
	}
}

func (q *missingFaultHandler) WhenToRun() []QueryAction { return lexical() }

func (q *missingFaultHandler) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	var out []QueryResult
	for _, tag := range []string{"recordCreates", "recordUpdates", "recordDeletes", "actionCalls", "subflows"} {
		for _, el := range GetByTag(p.Root(), tag) {
			if len(GetByTag(el, "faultConnector")) == 0 {
				r := newResult("MissingFaultHandler", p.GetFlowType())
				r.ElemCode = GetElemString(el)
				r.ElemLine, r.HasLine = el.Line, true
				r.ElemName = GetName(el)
				r.Filename = p.FlowPath()
				out = append(out, r)
			}
		}
	}
	return out
}

// sameRecordUpdate is SameRecordUpdate.
type sameRecordUpdate struct {
	shouldCheck bool
	shouldScan  bool
	flowPath    string
	sources     *varSet
	trigObject  string
}

func newSameRecordUpdate() *sameRecordUpdate {
	return &sameRecordUpdate{shouldCheck: true, trigObject: None}
}

func (q *sameRecordUpdate) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "SameRecordUpdate",
		QueryName: "Same Record Update In Trigger",
		Severity:  SeverityModerate,
		HelpURL:   OptionalHelpURL,
		QueryDescription: "An AfterSave record trigger is modifying the same record. " +
			"Record modifications should be done in BeforeSave triggers, " +
			"not AfterSave triggers. The trigger definition may be in a parent flow that calls " +
			"the current flow as a subflow, passing in the recordId of the trigger record.",
		QueryVersion: "0",
	}
}

func (q *sameRecordUpdate) WhenToRun() []QueryAction { return []QueryAction{ActionProcessElem} }

func (q *sameRecordUpdate) Execute(s *BranchState, _ *Crawler) []QueryResult {
	p := s.Parser()
	if q.shouldCheck {
		scan := p.GetTriggerType() == TriggerRecordAfterSave
		q.shouldCheck = false
		if !scan {
			q.shouldScan = false
			return nil
		}
		q.flowPath = p.FlowPath()
		q.sources = newVarSet()
		q.sources.add(varKey{q.flowPath, "$Record"})
		q.shouldScan = true
		q.trigObject = p.GetTriggerObject()
		if q.trigObject == None {
			q.shouldScan = false
		}
	}
	if !q.shouldScan {
		return nil
	}
	e := s.CurrentElem()
	if GetTag(e) != "recordUpdates" {
		return nil
	}
	if objs := GetByTag(e, "object"); len(objs) > 0 && textOf(objs[0]) != q.trigObject {
		return nil
	}
	name := GetName(e)
	for _, f := range GetFieldOpValuesFromElem(e, "filters") {
		if strings.ToLower(f.field) == "id" {
			if f.operator == None {
				panic(&ScanError{Msg: "AttributeError: 'NoneType' object has no attribute 'lower'"})
			}
			if strings.ToLower(f.operator) == "equalto" {
				if tainted := s.getFlowsFromSources(f.influencer, q.sources, "Id"); tainted != nil {
					return q.filterFlows(tainted, e, "id", p)
				}
			}
		}
	}
	if bulk := GetByTag(e, "inputReference"); len(bulk) == 1 {
		target := pyStr(textOf(bulk[0])) + ".Id"
		if tainted := s.getFlowsFromSources(target, q.sources, "Id"); tainted != nil {
			return q.filterFlows(tainted, e, name, p)
		}
	}
	return nil
}

func (q *sameRecordUpdate) filterFlows(tainted *pathSet, e *Element, influenced string, p *Parser) []QueryResult {
	if tainted.len() == 0 {
		return nil
	}
	name := GetName(e)
	stmt := Statement{
		InfluencedVar: name,
		InfluencerVar: influenced,
		ElementName:   name,
		Comment:       "record value flows into record update",
		FlowPath:      q.flowPath,
		LineNo:        e.Line,
		SourceText:    GetElemString(e),
		SourcePath:    q.flowPath,
	}
	r := newResult("SameRecordUpdate", p.GetFlowType())
	r.Statement = &stmt
	r.Paths, r.HasPaths = tainted.items, true
	return []QueryResult{r}
}

// triggerEntryCriteria is TriggerEntryCriteria.
type triggerEntryCriteria struct{}

func (q *triggerEntryCriteria) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "TriggerEntryCriteria",
		QueryName: "Record Trigger With No Entry Criteria",
		Severity:  SeverityModerate,
		QueryDescription: "The record trigger flow has no entry criteria. " +
			"All record trigger flows should have entry criteria specified in the flow " +
			"trigger definition rather than solely in the flow's own business logic.",
		QueryVersion: "0",
	}
}

func (q *triggerEntryCriteria) WhenToRun() []QueryAction { return lexical() }

func (q *triggerEntryCriteria) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	starts := GetByTag(p.Root(), "start")
	if len(starts) != 1 {
		logDebug("queries.optional_query", "could not find start element in flow %s", p.FlowPath())
		return nil
	}
	start := starts[0]
	if len(GetByTag(start, "recordTriggerType")) != 1 {
		return nil
	}
	if len(GetByTag(start, "filters")) == 0 && len(GetByTag(start, "filterFormula")) == 0 {
		r := newResult("TriggerEntryCriteria", p.GetFlowType())
		r.ElemName = "start"
		r.ElemLine, r.HasLine = start.Line, true
		r.ElemCode = GetElemString(start)
		r.Filename = p.FlowPath()
		return []QueryResult{r}
	}
	return nil
}

// defaultCopy is DefaultCopy.
type defaultCopy struct{}

func (q *defaultCopy) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "DefaultCopy",
		QueryName: "Default Copy Label",
		Severity:  SeverityLow,
		QueryDescription: "An element has the auto-assigned copy name and/or label. " +
			"These names and labels should be changed to make the flow comprehensible " +
			"to maintainers.",
		QueryVersion: "0",
	}
}

func (q *defaultCopy) WhenToRun() []QueryAction { return lexical() }

func (q *defaultCopy) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	els := p.AllNamedElems()
	if len(els) == 0 {
		return nil
	}
	type hit struct {
		name, field string
		el          *Element
	}
	var hits []hit
	for _, el := range els {
		name := GetName(el)
		if name == None {
			panic(&ScanError{Msg: "TypeError: expected string or bytes-like object, got 'NoneType'"})
		}
		if copyNamePattern.MatchString(name) {
			hits = append(hits, hit{name, name, el})
			continue
		}
		for _, label := range GetByTag(el, "label") {
			if label.Text != "" && copyLabelPattern.MatchString(label.Text) {
				hits = append(hits, hit{name, label.Text, el})
				break
			}
		}
	}
	out := []QueryResult{}
	for _, h := range hits {
		r := newResult("DefaultCopy", p.GetFlowType())
		r.ElemCode = GetElemString(h.el)
		r.ElemName = h.name
		r.ElemLine, r.HasLine = h.el.Line, true
		r.Field = h.field
		r.Filename = p.FlowPath()
		out = append(out, r)
	}
	return out
}

// unusedResource is UnusedResource.
type unusedResource struct{}

func (q *unusedResource) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "UnusedResource",
		QueryName: "Unused Resource",
		Severity:  SeverityLow,
		QueryDescription: "A resource is not used elsewhere in the flow. Check that you did not " +
			"intend to use the resource and then delete it.",
		QueryVersion: "0",
	}
}

func (q *unusedResource) WhenToRun() []QueryAction { return lexical() }

func (q *unusedResource) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	root := p.Root()
	type resource struct {
		name string
		el   *Element
	}
	var resources []resource
	for _, tag := range ResourceTags {
		for _, el := range root.FindAllDescendants(tag) {
			resources = append(resources, resource{GetName(el), el})
		}
	}
	refs := GetAllFlowRefs(root)
	var out []QueryResult
	for _, r := range resources {
		found := false
		for _, txt := range refs {
			if contains(strings.Split(txt, "."), r.name) {
				found = true
				break
			}
		}
		if found {
			continue
		}
		res := newResult("UnusedResource", p.GetFlowType())
		res.ElemCode = GetElemString(r.el)
		res.ElemName = r.name
		res.ElemLine, res.HasLine = r.el.Line, true
		res.Field = r.name
		res.Filename = p.FlowPath()
		out = append(out, res)
	}
	return out
}

// missingNextValueConnector is MissingNextValueConnector.
type missingNextValueConnector struct{}

func (q *missingNextValueConnector) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "MissingNextValueConnector",
		QueryName: "Loop Element Without nextValueConnector",
		Severity:  SeverityModerate,
		QueryDescription: "A Loop is missing a nextValue connector. " +
			"Loops should always have nextValue connectors, " +
			"and lack of one usually signifies developer error when " +
			"connecting the loop element to other elements.",
		QueryVersion: "0",
	}
}

func (q *missingNextValueConnector) WhenToRun() []QueryAction { return lexical() }

func (q *missingNextValueConnector) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	var out []QueryResult
	for _, loop := range GetByTag(p.Root(), "loops") {
		if len(loop.FindAllDescendants("nextValueConnector")) == 0 {
			name := GetName(loop)
			r := newResult("MissingNextValueConnector", p.GetFlowType())
			r.ElemCode = GetElemString(loop)
			r.ElemName = name
			r.ElemLine, r.HasLine = loop.Line, true
			r.Field = name
			r.Filename = p.FlowPath()
			out = append(out, r)
		}
	}
	return out
}

// cyclicSubflow is CyclicSubflow.  Its execute does nothing; the executor
// reports cycles through cyclicSubflowAccept.
type cyclicSubflow struct{}

func (q *cyclicSubflow) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "CyclicSubflow",
		QueryName: "Chain of subflow calls forms a cycle",
		Severity:  SeverityModerate,
		QueryDescription: "A subflow calls a parent flow, creating a cycle. Ensure that subflows do not call back" +
			"into a parent.",
		QueryVersion: "0",
	}
}

func (q *cyclicSubflow) WhenToRun() []QueryAction { return lexical() }

func (q *cyclicSubflow) ExecuteLexical(*Parser, *Crawler) []QueryResult { return nil }

func cyclicSubflowAccept(current *Frame) []QueryResult {
	el := current.state.CurrentElem()
	name := current.state.CurrentElemName()
	r := newResult("CyclicSubflow", current.state.Parser().GetFlowType())
	r.ElemCode = GetElemString(el)
	r.ElemName = name
	r.ElemLine, r.HasLine = el.Line, true
	r.Field = name
	r.Filename = current.flowPath
	return []QueryResult{r}
}

// unreachableElement is UnreachableElement.
type unreachableElement struct{}

func (q *unreachableElement) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "UnreachableElement",
		QueryName: "Element is Unreachable",
		Severity:  SeverityModerate,
		QueryDescription: "An element is not connected to the start element of the flow. " +
			"Unreachable elements are usually due to incomplete flows or developer error. " +
			"Connect this element to the start element or remove it from the flow.",
		QueryVersion: "0",
		IsSecurity:   true,
	}
}

func (q *unreachableElement) WhenToRun() []QueryAction { return lexical() }

func (q *unreachableElement) ExecuteLexical(p *Parser, c *Crawler) []QueryResult {
	var crawled []elTuple
	for _, seg := range c.CFG().segments() {
		crawled = append(crawled, seg.Traversed...)
	}
	var out []QueryResult
	for _, x := range p.GetAllTraversableFlowElements() {
		t := elTuple{GetName(x), GetTag(x)}
		missing := true
		for _, y := range crawled {
			if y == t {
				missing = false
				break
			}
		}
		if !missing {
			continue
		}
		el := p.GetByName(t.name)
		if el == nil {
			logError("queries.optional_query", "Unreachable element '%s' not found in flow %s", pyStr(t.name), p.FlowPath())
			continue
		}
		r := newResult("UnreachableElement", p.GetFlowType())
		r.ElemCode = GetElemString(el)
		r.ElemName = t.name
		r.ElemLine, r.HasLine = el.Line, true
		r.Field = t.name
		r.Filename = p.FlowPath()
		out = append(out, r)
	}
	return out
}

// missingDescription is MissingDescription.
type missingDescription struct{}

func (q *missingDescription) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "MissingDescription",
		QueryName: "Missing Description",
		Severity:  SeverityLow,
		QueryDescription: "An element contains a label that is missing a description. Document all elements " +
			"with labels to make the flow comprehensible to future maintainers.",
		QueryVersion: "0",
	}
}

func (q *missingDescription) WhenToRun() []QueryAction { return lexical() }

func (q *missingDescription) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	var missing []*Element
	for _, el := range p.AllNamedElems() {
		if GetTag(el) != "rules" && len(GetByTag(el, "description")) == 0 {
			missing = append(missing, el)
		}
	}
	flowDescMissing := len(GetByTag(p.Root(), "description")) == 0
	if len(missing) == 0 && !flowDescMissing {
		return nil
	}
	var out []QueryResult
	if flowDescMissing {
		r := newResult("MissingDescription", p.GetFlowType())
		r.ElemCode = "<Flow>"
		r.ElemName = "Flow"
		r.ElemLine, r.HasLine = 2, true
		r.Field = "Flow"
		r.Filename = p.FlowPath()
		out = append(out, r)
	}
	for _, el := range missing {
		name := GetName(el)
		r := newResult("MissingDescription", p.GetFlowType())
		r.ElemCode = GetElemString(el)
		r.ElemLine, r.HasLine = el.Line, true
		r.ElemName = name
		r.Field = name
		r.Filename = p.FlowPath()
		out = append(out, r)
	}
	return out
}

// triggerWaitEvent is TriggerWaitEvent.  Its state lasts across the
// subflows of one top-level flow.
type triggerWaitEvent struct {
	shouldScan  bool
	shouldCheck bool
	startElems  []*Element
}

func newTriggerWaitEvent() *triggerWaitEvent { return &triggerWaitEvent{shouldCheck: true} }

func (q *triggerWaitEvent) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "TriggerWaitEvent",
		QueryName: "Wait Event in Trigger",
		Severity:  SeverityHigh,
		QueryDescription: "A wait event is reached during trigger execution. The trigger may be in a parent flow " +
			"that calls the current flow as a subflow. Triggers must be performant and cannot " +
			"contain wait events. For async processing, use scheduled paths within your trigger " +
			"and async callouts, not wait events.",
		QueryVersion: "0",
	}
}

func (q *triggerWaitEvent) WhenToRun() []QueryAction { return lexical() }

func (q *triggerWaitEvent) ExecuteLexical(p *Parser, _ *Crawler) []QueryResult {
	if q.shouldCheck {
		q.shouldCheck = false
		if p.GetFlowType() == FlowTypeTrigger {
			q.shouldScan = true
		} else {
			q.shouldScan = false
			return nil
		}
	} else if !q.shouldScan {
		return nil
	}
	q.startElems = append(q.startElems, p.GetStartElem())
	waits := GetByTag(p.Root(), "waits")
	var out []QueryResult
	for _, w := range waits {
		name := GetName(w)
		r := newResult("TriggerWaitEvent", p.GetFlowType())
		r.ElemCode = GetElemString(w)
		r.ElemName = name
		r.ElemLine, r.HasLine = w.Line, true
		r.Field = name
		r.Filename = p.FlowPath()
		out = append(out, r)
	}
	return out
}

// triggerCallout is TriggerCallout.  Its state lasts across the subflows
// of one top-level flow.
type triggerCallout struct {
	shouldScan       bool
	shouldCheck      bool
	hasScheduledPath bool
	topFlowPath      string
	startEl          *Element
	connTargetEl     *Element
	topParser        *Parser
}

func newTriggerCallout() *triggerCallout {
	return &triggerCallout{shouldCheck: true, topFlowPath: None}
}

func (q *triggerCallout) Description() QueryDescription {
	return QueryDescription{
		QueryID:   "TriggerCallout",
		QueryName: "Trigger Flow Callout in Synchronous Path",
		Severity:  SeverityModerate,
		QueryDescription: "A callout is performed on the synchronous path of a trigger. The trigger may be in a " +
			"parent flow. Triggers must be performant and may only contain callouts on async " +
			"scheduled paths. It is recommended that you create an async path and place " +
			"the callout there.",
		QueryVersion: "0",
		IsSecurity:   true,
	}
}

func (q *triggerCallout) WhenToRun() []QueryAction { return lexical() }

// checkStart reads the start element of the top flow; false means the
// query stops scanning.
func (q *triggerCallout) checkStart(p *Parser) (ok bool) {
	defer func() {
		if r := recover(); r != nil {
			logDebug("queries.optional_query", "exception thrown when searching for start connector target in %s\n %v", pyStr(q.topFlowPath), r)
			q.shouldScan = false
			q.shouldCheck = false
			ok = false
		}
	}()
	if p.GetFlowType() != FlowTypeTrigger {
		q.shouldCheck = false
		q.shouldScan = false
		return false
	}
	q.shouldCheck = false
	q.shouldScan = true
	q.topFlowPath = p.FlowPath()
	q.startEl = p.GetStartElem()
	q.topParser = p
	if len(q.startEl.FindAllPathDescendants("scheduledPaths", "connector")) == 0 {
		q.hasScheduledPath = false
		q.connTargetEl = q.startEl
		return true
	}
	q.hasScheduledPath = true
	conn := GetByTag(q.startEl, "connector")[0]
	target := GetTextOfTag(conn, "targetReference")
	if target == None {
		q.shouldScan = false
		q.shouldCheck = false
		return false
	}
	q.connTargetEl = p.GetByName(target)
	if q.connTargetEl == nil {
		logError("queries.optional_query", "start element pointing to a non-existing connector in flow %s", q.topFlowPath)
		q.shouldScan = false
		q.shouldCheck = false
		return false
	}
	return true
}

func (q *triggerCallout) ExecuteLexical(p *Parser, c *Crawler) []QueryResult {
	if q.shouldCheck {
		if !q.checkStart(p) {
			return nil
		}
	} else if !q.shouldScan {
		return nil
	}
	calls := p.GetActionCallMap()
	if len(calls) == 0 {
		return nil
	}
	callouts := calls["externalService"]
	if len(callouts) == 0 {
		return nil
	}
	var out []QueryResult
	for _, callout := range callouts {
		chain := c.getCallChain(q.connTargetEl, q.topFlowPath, callout.elem, q.topParser)
		if len(chain) == 0 {
			continue
		}
		chain = append([]subflowParent{{q.startEl, q.topFlowPath}}, chain...)
		path := pathFromCallChain(p.in, chain)
		r := newResult("TriggerCallout", FlowTypeTrigger)
		r.Paths, r.HasPaths = []*Path{path}, true
		out = append(out, r)
	}
	return out
}

func pathFromCallChain(in *Interner, chain []subflowParent) *Path {
	assertf(len(chain) > 0, "empty call chain")
	var accum []Statement
	for index, entry := range chain {
		comment := ""
		var influencer string
		if index == 0 {
			if entry.elem != chain[1].elem {
				influencer = GetName(chain[0].elem)
				comment = "start of call chain"
			} else {
				continue
			}
		} else {
			influencer = GetName(chain[index-1].elem)
		}
		influenced := GetName(entry.elem)
		assertf(influenced != None, "call chain element without a name")
		if influencer == "*" {
			influencer = "start"
		}
		if influenced == "*" {
			influenced = "start"
		}
		if comment == "" {
			comment = influenced + " is in the call chain of " + pyStr(influencer)
		}
		accum = append(accum, Statement{
			InfluencedVar: influenced,
			InfluencerVar: influencer,
			ElementName:   influenced,
			Comment:       comment,
			FlowPath:      entry.path,
			SourcePath:    entry.path,
			LineNo:        entry.elem.Line,
			SourceText:    GetElemString(entry.elem),
		})
	}
	return in.newPath(accum, Path{
		InfluencerName: accum[0].InfluencerVar,
		InfluencedName: accum[len(accum)-1].InfluencedVar,
		InfluencedFile: accum[len(accum)-1].FlowPath,
		InfluencerFile: accum[0].FlowPath,
		InfluencedProp: None,
		InfluencerProp: None,
	})
}

// isValidSalesforceID reports whether s looks like a 15 or 18 character
// record Id: the pattern ^[a-zA-Z0-9]{5}0[a-zA-Z0-9]{9}(?:[A-Z0-5]{3})?$
// (where $ also matches before a final newline, as in Python) and, when s
// has 18 characters, a matching checksum suffix.
func isValidSalesforceID(s string) bool {
	body := strings.TrimSuffix(s, "\n")
	if len(body) != 15 && len(body) != 18 {
		return false
	}
	for i := 0; i < 15; i++ {
		c := body[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')) {
			return false
		}
	}
	if body[5] != '0' {
		return false
	}
	for i := 15; i < len(body); i++ {
		c := body[i]
		if !((c >= 'A' && c <= 'Z') || (c >= '0' && c <= '5')) {
			return false
		}
	}
	if len(s) == 18 {
		return s == to18(s[:15])
	}
	return true
}

func to18(id string) string {
	bits := 0
	for i := 0; i < 15; i++ {
		if id[i] >= 'A' && id[i] <= 'Z' {
			bits |= 1 << i
		}
	}
	const uppers = "ABCDEFGHIJKLMNOPQRSTUVWXYZ012345"
	return id + string(uppers[bits&0x1F]) + string(uppers[bits>>5&0x1F]) + string(uppers[bits>>10])
}
