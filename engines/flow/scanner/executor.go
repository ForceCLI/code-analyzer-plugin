package scanner

// cacheEntry is one [inputs] or [inputs, outputs] list of the subflow call
// cache.
type cacheEntry struct {
	inputs    *vecMap
	outputs   *vecMap
	hasOutput bool
}

// Stack runs a flow and the subflows it calls.
type Stack struct {
	frameStack []*Frame
	collected  []*Frame
	resolver   *Resolver
	current    *Frame
	qm         *QueryManager
}

func newStack(rootPath string, resolver *Resolver, qm *QueryManager) (s *Stack, err error) {
	defer recoverScanError(&err)
	frame := buildFrame(rootPath, resolver, nil, qm)
	return &Stack{resolver: resolver, current: frame, qm: qm}, nil
}

func (s *Stack) pop() *Frame {
	if len(s.frameStack) == 0 {
		return nil
	}
	f := s.frameStack[0]
	s.frameStack = s.frameStack[1:]
	return f
}

func (s *Stack) push(f *Frame) {
	s.frameStack = append([]*Frame{f}, s.frameStack...)
}

// run executes frames until the root flow is finished.  A panic, which
// upstream raises as an uncaught exception, becomes the error.
func (s *Stack) run() (err error) {
	defer recoverScanError(&err)
	for {
		next := s.current.execute()
		if next != nil && !s.isCircularReference(next) {
			s.push(s.current)
			s.current = next
			continue
		}
		s.collected = append(s.collected, s.current)
		parent := s.pop()
		if parent == nil {
			for _, f := range s.collected {
				f.state.filterMaps(f.crawler.terminalSteps)
			}
			s.qm.finalQuery()
			s.collected = nil
			return nil
		}
		outputs := s.current.consolidatedOutputVars()
		s.current.updateParentFrame(parent, s.current.state.filterInputVariables(outputs))
		tainted := parent.state.parser.taintedInputs
		if tainted.len() == 0 {
			tainted = s.current.parser.GetTaintedInputs()
		} else {
			tainted.update(s.current.parser.GetTaintedInputs())
		}
		parent.state.parser.taintedInputs = tainted
		s.current = parent
	}
}

func (s *Stack) isCircularReference(next *Frame) bool {
	for _, f := range s.frameStack {
		if f.flowPath == next.flowPath {
			logCritical("flow_scanner.executor", "found circular reference in %s", next.flowPath)
			s.qm.staticAccept("CyclicSubflow", s.current)
			return true
		}
	}
	return false
}

// Frame runs the analysis of one flow.
type Frame struct {
	resolver       *Resolver
	flowPath       string
	parser         *Parser
	crawler        *Crawler
	parentSubflow  *Element
	childSpawned   bool
	qm             *QueryManager
	state          *BranchState
	callCache      map[string][]*cacheEntry
	outputVarCache map[string][]varKey
	prediction     *vecMap
	inputs         *vecMap
}

func buildFrame(path string, resolver *Resolver, parentSubflow *Element, qm *QueryManager) *Frame {
	f := &Frame{resolver: resolver, flowPath: path, qm: qm, parentSubflow: parentSubflow}
	f.parser = qm.parser
	f.crawler = crawlerFromParser(f.parser)
	f.state = stateFromParser(f.parser)
	f.state.currentElem = f.parser.GetStartElem()
	return f
}

// callCarnac returns the cached outputs of a subflow called with equal
// inputs.  With outputs, it records them for the matching inputs instead.
func callCarnac(cache map[string][]*cacheEntry, inputs *vecMap, subPath string, outputs *vecMap, hasOutputs bool) (*vecMap, bool) {
	entries, ok := cache[subPath]
	if cache == nil || !ok {
		return nil, false
	}
	for _, e := range entries {
		if !inputs.equal(e.inputs) {
			continue
		}
		if hasOutputs {
			assertf(!e.hasOutput, "outputs already cached")
			e.outputs, e.hasOutput = outputs, true
			return outputs, true
		}
		if e.hasOutput {
			return e.outputs, true
		}
	}
	return nil, false
}

func addInputsToCallCache(cache map[string][]*cacheEntry, subPath string, inputs *vecMap) map[string][]*cacheEntry {
	if cache == nil {
		return map[string][]*cacheEntry{subPath: {{inputs: inputs}}}
	}
	if _, ok := cache[subPath]; !ok {
		cache[subPath] = []*cacheEntry{{inputs: inputs}}
		return cache
	}
	if _, found := callCarnac(cache, inputs, subPath, nil, false); !found {
		cache[subPath] = append(cache[subPath], &cacheEntry{inputs: inputs})
	}
	return cache
}

// addOutputsToCallCache records the outputs of a subflow.  A nil outputs
// map stands for None, which call_carnac treats as "no outputs given".
func addOutputsToCallCache(cache map[string][]*cacheEntry, inputs, outputs *vecMap, path string) {
	_, ok := cache[path]
	assertf(cache != nil && ok, "inputs must be cached before outputs")
	res, found := callCarnac(cache, inputs, path, outputs, outputs != nil)
	switch {
	case outputs == nil:
		assertf(!found || res == nil, "cached outputs differ from None")
	default:
		assertf(found && res == outputs, "outputs were not cached")
	}
}

func (f *Frame) updateParentFrame(parent *Frame, outputs *vecMap) {
	if parent == nil || f.parentSubflow == nil {
		panic(&ScanError{Msg: "Attempted to update a null parent frame"})
	}
	f.qm.parser = parent.parser
	outVars := append([]varKey(nil), f.parser.outputVariables.items...)
	if parent.outputVarCache == nil {
		parent.outputVarCache = map[string][]varKey{}
	}
	if _, ok := parent.outputVarCache[f.flowPath]; !ok {
		parent.outputVarCache[f.flowPath] = outVars
	}
	outputMap := getOutputVariableMap(f.parentSubflow, outVars)
	parent.state.addVectorsFromOtherFlow(f.flowPath, outputs, outputMap, f.parentSubflow, true)
	if f.prediction == nil {
		logInfo("flow_scanner.executor", "Have not seen these inputs before. Adding to cache.")
		addOutputsToCallCache(parent.callCache, f.inputs, outputs, f.flowPath)
	} else if f.prediction.equal(outputs) {
		logInfo("flow_scanner.executor", "Carnac is right!")
	} else {
		logInfo("flow_scanner.executor", "Carnac was wrong!")
		panic(&ScanError{Msg: "AssertionError: Carnac was wrong"})
	}
}

// consolidatedOutputVars collects the output vectors at every terminal
// step.  Loading a terminal step replaces that step's influence map with a
// copy of the map of the branch it continues, as upstream does.
func (f *Frame) consolidatedOutputVars() *vecMap {
	old := f.state.current
	type entry struct {
		key varKey
		vec *FlowVector
	}
	var accum []entry
	for _, step := range f.crawler.terminalSteps {
		f.state.loadCrawlStep(f.crawler, step)
		for _, o := range f.state.getAllOutputVectors() {
			accum = append(accum, entry{o.key, o.vec})
		}
	}
	f.state.loadCrawlStep(f.crawler, old)
	out := newVecMap()
	for _, e := range accum {
		if existing, ok := out.m[e.key]; ok {
			out.set(e.key, e.vec.addVector(existing))
		} else {
			out.set(e.key, e.vec)
		}
	}
	return out
}

func (f *Frame) spawnChildFrame(subflow *Element, subPath string, inputMap *outputMap, vectors *vecMap) *Frame {
	newParser, err := ParserFromFile(subPath, f.parser, f.parser.in)
	if err != nil {
		panic(err)
	}
	f.qm.parser = newParser
	child := buildFrame(subPath, f.resolver, subflow, f.qm)
	child.state.addVectorsFromOtherFlow(f.flowPath, vectors, inputMap, subflow, false)
	// When this frame already has subflow parents, upstream inserts the new
	// entry into this frame's own list and gives the child the result of
	// list.insert, which is None.
	entry := subflowParent{subflow, f.flowPath}
	if f.crawler.subflowParents == nil {
		child.crawler.subflowParents = []subflowParent{entry}
	} else {
		f.crawler.subflowParents = append([]subflowParent{entry}, f.crawler.subflowParents...)
		child.crawler.subflowParents = nil
	}
	f.childSpawned = true
	return child
}

func (f *Frame) handleSubflows(e *Element) *Frame {
	if f.childSpawned {
		f.childSpawned = false
		return nil
	}
	if IsSubflow(e) {
		return f.processSubflow(e)
	}
	return nil
}

func (f *Frame) execute() *Frame {
	f.qm.lexicalQuery(f.parser, f.crawler)
	f.qm.query(ActionFlowEnter, f.state, f.crawler)
	for {
		cs := f.state.loadCrawlStep(f.crawler, nil)
		if cs == nil {
			return nil
		}
		logDebug("flow_scanner.executor", "flow: %sstep: %dtotal steps: %dbranch: %selem name: %s",
			pyStr(f.state.flowName), f.crawler.currentStep, f.crawler.totalSteps, cs.Visitor.CurrentLabel, pyStr(f.state.currentElemName))
		wire(f.state, f.state.currentElem)
		f.qm.query(ActionProcessElem, f.state, nil)
		if child := f.handleSubflows(f.state.currentElem); child != nil {
			return child
		}
	}
}

// processSubflow returns the frame of the called subflow, or nil when the
// subflow is not followed: it cannot be found, an error occurs, or a
// previous call with equal inputs already gave its outputs.
func (f *Frame) processSubflow(e *Element) (child *Frame) {
	defer func() {
		if r := recover(); r != nil {
			logCritical("flow_scanner.executor", "Error processing subflow:\n%v", r)
			child = nil
		}
	}()
	subName := GetSubflowName(e)
	if subName == None {
		panic(&ScanError{Msg: "AttributeError: 'NoneType' object has no attribute 'lower'"})
	}
	subPath, found := f.resolver.SubflowPath(subName, f.flowPath)
	assertf(!found || subPath != f.flowPath, "subflow calls its own flow")
	if !found {
		logCritical("flow_scanner.executor", "No subflow path found for subflow %s called in flow %s", subName, f.flowPath)
		return nil
	}
	inputMap := GetSubflowInputMap(e)
	vectors := newVecMap()
	for _, x := range inputMap.keys {
		vectors.set(varKey{f.flowPath, x}, f.state.getOrMakeVector(x, "", false, nil))
	}
	prediction, _ := callCarnac(f.callCache, vectors, subPath, nil, false)
	f.callCache = addInputsToCallCache(f.callCache, subPath, vectors)
	if prediction != nil {
		outVars, ok := f.outputVarCache[subPath]
		if !ok {
			panic(&ScanError{Msg: "KeyError: " + subPath})
		}
		outputMap := getOutputVariableMap(e, outVars)
		f.state.addVectorsFromOtherFlow(subPath, prediction, outputMap, e, false)
		logInfo("flow_scanner.executor", "fast forwarded through subflow as it was already invoked with the same input vars")
		return nil
	}
	c := f.spawnChildFrame(e, subPath, inputMap, vectors)
	c.inputs = vectors
	c.prediction = prediction
	return c
}

// getOutputVariableMap maps subflow output variables to parent variables.
// With storeOutputAutomatically each output becomes "subflowName.var".
func getOutputVariableMap(subflow *Element, outputVars []varKey) *outputMap {
	auto, m := GetSubflowOutputMap(subflow)
	if auto {
		name := GetName(subflow)
		for _, v := range outputVars {
			m.set(v.name, pyStr(name)+"."+pyStr(v.name))
		}
	}
	return m
}

// scanRequest holds the report labels of a scan.
type scanRequest struct {
	queries      []string
	hasQueries   bool
	resultID     string
	reportLabel  string
	scanStartNow func() string
}

// parseFlow scans one flow file and its subflows, creating the query
// manager when qm is nil.  On error the caller keeps its previous query
// manager, as upstream's scan loop does when parse_flow raises.
func parseFlow(path string, req *scanRequest, qm *QueryManager, resolver *Resolver, in *Interner) (*QueryManager, error) {
	parser, err := ParserFromFile(path, nil, in)
	if err != nil {
		return nil, err
	}
	if qm == nil {
		qm = buildQueryManager(parser, req.queries, req.hasQueries)
		results := newResultsProcessor(qm.effectivePreset(), in)
		results.ResultID = req.resultID
		results.ServiceVersion = Version
		results.ReportLabel = req.reportLabel
		results.ScanStart = req.scanStartNow()
		results.ScanEnd = results.ScanStart
		qm.results = results
	} else {
		qm.parser = parser
	}
	stack, err := newStack(path, resolver, qm)
	if err != nil {
		if _, ok := err.(*InvalidFlowError); ok {
			logError("flow_scanner.executor", "Error parsing flow %s, skipping", path)
			return qm, nil
		}
		return nil, err
	}
	if err := stack.run(); err != nil {
		return nil, err
	}
	qm.results.ScanEnd = req.scanStartNow()
	return qm, nil
}
