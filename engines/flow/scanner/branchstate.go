package scanner

const (
	subflowWireComment    = "output via subflow assignment"
	initializationComment = "Initialization"
	maxFormulaDuplicates  = 3
)

// flowMap maps variables to their flow vectors.
type flowMap map[varKey]*FlowVector

func (m flowMap) copy() flowMap {
	out := make(flowMap, len(m))
	for k, v := range m {
		out[k] = v
	}
	return out
}

// vecMap is an insertion-ordered map of variables to vectors, used where
// upstream iterates a dictionary of vectors.
type vecMap struct {
	keys []varKey
	m    map[varKey]*FlowVector
}

func newVecMap() *vecMap { return &vecMap{m: map[varKey]*FlowVector{}} }

func (v *vecMap) set(k varKey, vec *FlowVector) {
	if _, ok := v.m[k]; !ok {
		v.keys = append(v.keys, k)
	}
	v.m[k] = vec
}

func (v *vecMap) len() int {
	if v == nil {
		return 0
	}
	return len(v.keys)
}

// equal compares two maps as Python compares dictionaries of vectors.
func (v *vecMap) equal(o *vecMap) bool {
	if v.len() != o.len() {
		return false
	}
	if v == nil {
		return true
	}
	for _, k := range v.keys {
		ov, ok := o.m[k]
		if !ok || !v.m[k].equal(ov) {
			return false
		}
	}
	return true
}

// BranchState tracks the data flows of one flow at each crawl step.
type BranchState struct {
	parser          *Parser
	current         *CrawlStep
	influence       map[string]flowMap
	defaultMap      flowMap
	currentElemName string
	currentElem     *Element
	formulaMap      map[varKey]*pathSet
	flowName        string
	flowPath        string
}

func stateFromParser(p *Parser) *BranchState {
	s := &BranchState{
		parser:          p,
		influence:       map[string]flowMap{},
		defaultMap:      flowMap{},
		currentElemName: "*",
		flowPath:        p.flowPath,
	}
	s.flowName = p.GetFlowName()
	s.formulaMap = buildFormulaMap(p)
	populateDefaults(s, p)
	return s
}

// Parser returns the parser of the flow.
func (s *BranchState) Parser() *Parser { return s.parser }

// CurrentElem returns the element of the current crawl step.
func (s *BranchState) CurrentElem() *Element { return s.currentElem }

// CurrentElemName returns the name of the current element.
func (s *BranchState) CurrentElemName() string { return s.currentElemName }

func (s *BranchState) filterMaps(steps []*CrawlStep) {
	keep := map[string]bool{}
	for _, st := range steps {
		keep[st.Key()] = true
	}
	for k := range s.influence {
		if !keep[k] {
			delete(s.influence, k)
		}
	}
}

func (s *BranchState) getAllOutputVectors() []struct {
	key varKey
	vec *FlowVector
} {
	var out []struct {
		key varKey
		vec *FlowVector
	}
	if s.parser.outputVariables.len() == 0 {
		return out
	}
	for _, k := range s.parser.outputVariables.items {
		out = append(out, struct {
			key varKey
			vec *FlowVector
		}{k, s.getOrMakeVector(k.name, k.path, false, nil)})
	}
	return out
}

// propagateFlows extends the influence map by a statement.
func (s *BranchState) propagateFlows(stmt Statement, assign, store bool) *FlowVector {
	if stmt.InfluencerVar == StringLiteralToken {
		return nil
	}
	statementFlow := buildPathFromHistory(s.parser, []Statement{stmt})
	head := newPathSet(statementFlow)
	if _, ok := s.formulaMap[varKey{stmt.FlowPath, statementFlow.InfluencerName}]; ok {
		assertf(statementFlow.InfluencerProp == None, "formulas map scalars to scalars")
		head = extendFormulaMapByFlows(head, s.formulaMap, true)
	}
	tgt := s.getOrMakeVector(statementFlow.InfluencedName, "", false, nil)
	accum := s.propagateFlowsToVec(head, tgt, assign, nil)
	if accum == nil {
		accum = s.getOrMakeVector(statementFlow.InfluencedName, "", false, nil)
	}
	if store {
		s.influenceMap(nil)[varKey{s.flowPath, statementFlow.InfluencedName}] = accum
	}
	return accum
}

// loadCrawlStep moves the state to the next crawl step, or to step when it
// is not nil, copying the influence map of the branch it continues.
func (s *BranchState) loadCrawlStep(c *Crawler, step *CrawlStep) *CrawlStep {
	next := step
	if next == nil {
		next = c.loadCrawlStep()
	}
	if next == nil {
		return nil
	}
	var old flowMap
	switch {
	case s.current == nil:
		old = s.defaultMap
	case next.Visitor.Key() == s.current.Visitor.Key():
		old = s.influence[s.current.Key()]
	default:
		oldHistory := s.current.Visitor.History
		newHistory := next.Visitor.History
		switch {
		case len(oldHistory) == 0 || (len(oldHistory) == 1 && oldHistory[0] == "*"):
			old = s.influence[s.current.Key()]
		case len(newHistory) == len(oldHistory)+1 && equalStrings(newHistory[:len(oldHistory)], oldHistory):
			old = s.influence[s.current.Key()]
		default:
			if anc := c.getLastAncestor(next); anc != nil {
				old = s.influence[anc.Key()]
			} else {
				old = s.defaultMap
			}
		}
	}
	if old == nil {
		panic(&ScanError{Msg: "KeyError: crawl step"})
	}
	s.influence[next.Key()] = old.copy()
	s.current = next
	s.currentElem = s.parser.GetByName(next.ElementName)
	s.currentElemName = next.ElementName
	return next
}

// getFlowsFromSources returns the flows into a variable that start at one
// of the source variables, or nil.  restrict, when not None, keeps only
// flows from that property of the sources.
func (s *BranchState) getFlowsFromSources(influencedVar string, sources *varSet, restrictTo string) *pathSet {
	if sources.len() == 0 || influencedVar == None {
		return nil
	}
	path := s.flowPath
	r := s.parser.ResolveByName(influencedVar, "")
	formulaFlows, hasFormula := s.formulaMap[varKey{path, r.parent}]
	out := newPathSet()
	tgt := s.getOrMakeFlowVector(r.parent, r.typ, true, path, false, nil)
	var influencers *FlowVector
	if hasFormula {
		influencers = s.propagateFlowsToVec(formulaFlows, tgt, true, nil)
	} else {
		influencers = s.getOrMakeVector(r.parent, "", false, nil)
	}
	if influencers != nil {
		for _, p := range influencers.getFlowsByProp(r.member).items {
			first := p.History[0]
			if sources.has(varKey{first.FlowPath, first.InfluencerVar}) {
				if restrictTo != None && p.InfluencerProp != restrictTo {
					continue
				}
				out.add(p)
			}
		}
	}
	if out.len() == 0 {
		return nil
	}
	return out
}

// getOrMakeVector returns the vector of a variable, making one when it is
// missing.  flowPath "" means the current flow.
func (s *BranchState) getOrMakeVector(name, flowPath string, store bool, step *CrawlStep) *FlowVector {
	pathToUse := flowPath
	if pathToUse == "" {
		pathToUse = s.flowPath
	}
	r := s.parser.ResolveByName(name, "")
	if v := s.getVector(pathToUse, r.parent, step); v != nil {
		return v
	}
	return s.getOrMakeFlowVector(r.parent, r.typ, true, "", store, step)
}

func (s *BranchState) isInMap(name string) bool {
	if len(name) > 0 && name[0] == '$' || name == StringLiteralToken {
		return true
	}
	_, ok := s.influenceMap(nil)[varKey{s.flowPath, name}]
	return ok
}

// addVectorsFromOtherFlow wires the vectors of another flow into this
// state through a subflow element: into a subflow's inputs on entry, or
// into the parent's variables on return.
func (s *BranchState) addVectorsFromOtherFlow(srcFlowPath string, outputs *vecMap, src2tgt *outputMap, transition *Element, isReturn bool) {
	if src2tgt == nil || len(src2tgt.keys) == 0 || outputs.len() == 0 {
		return
	}
	in := s.parser.in
	subflowName := GetName(transition)
	subflowSrc := GetElemString(transition)
	line := transition.Line
	outPath := s.flowPath
	srcPath := srcFlowPath
	if isReturn {
		srcPath = outPath
	}
	for _, srcName := range src2tgt.keys {
		srcVec, ok := outputs.m[varKey{srcFlowPath, srcName}]
		if !ok {
			continue
		}
		target := src2tgt.m[srcName]
		r := s.parser.ResolveByName(target, "")
		connect := in.newPath([]Statement{{
			InfluencedVar: target,
			InfluencerVar: srcName,
			ElementName:   subflowName,
			SourceText:    subflowSrc,
			LineNo:        line,
			FlowPath:      outPath,
			SourcePath:    srcPath,
			Comment:       subflowWireComment,
		}}, Path{
			InfluencerName: srcName,
			InfluencerProp: None,
			InfluencedName: target,
			InfluencedProp: None,
			InfluencerFile: srcFlowPath,
			InfluencedFile: outPath,
			Type:           r.typ,
			HasType:        true,
		})
		tgt := s.getOrMakeFlowVector(target, r.typ, true, outPath, false, nil)
		newVec := srcVec.pushViaFlow(connect, tgt, true, true)
		s.setVector(newVec, target, outPath)
	}
}

func (s *BranchState) initializeVariablesFromElems(elems []*Element) {
	for _, e := range elems {
		s.initVecFromElem(e)
	}
}

// getOrMakeFlowVector returns the vector of parent in the map of step,
// making an initialization vector when it is missing.  path "" means the
// current flow.
func (s *BranchState) getOrMakeFlowVector(parent string, typ VariableType, hasType bool, path string, store bool, step *CrawlStep) *FlowVector {
	if path == "" {
		path = s.flowPath
	}
	m := s.influenceMap(step)
	if m == nil {
		panic(&ScanError{Msg: "TypeError: argument of type 'NoneType' is not iterable"})
	}
	key := varKey{path, parent}
	if v, ok := m[key]; ok {
		return v
	}
	logInfo("flow_scanner.branch_state", "variable ('%s', '%s') not found in influence map, creating new flow vector for it.", path, pyStr(parent))
	line := 0
	source := "[builtin]"
	if el := s.parser.GetByName(parent); el != nil {
		line = el.Line
		source = GetElemString(el)
	}
	p := s.parser.in.newPath([]Statement{{
		InfluencedVar: parent,
		InfluencerVar: parent,
		ElementName:   parent,
		SourceText:    source,
		LineNo:        line,
		FlowPath:      path,
		SourcePath:    path,
		Comment:       initializationComment,
	}}, Path{InfluencedName: parent, InfluencedFile: path, InfluencerName: parent, InfluencerFile: path,
		InfluencerProp: None, InfluencedProp: None, Type: typ, HasType: hasType})
	v := vectorFromFlows(p)
	if store {
		m[key] = v
	}
	return v
}

func (s *BranchState) influenceMap(step *CrawlStep) flowMap {
	cs := step
	if cs == nil {
		cs = s.current
	}
	if cs == nil {
		return s.defaultMap
	}
	return s.influence[cs.Key()]
}

func (s *BranchState) propagateFlowsToVec(flows *pathSet, vec *FlowVector, assign bool, step *CrawlStep) *FlowVector {
	var accum *FlowVector
	for _, head := range flows.items {
		if !s.isInMap(head.InfluencerName) {
			logWarning("flow_scanner.branch_state", "variable used in assignment %s is not initialized.", pyStr(head.InfluencerName))
		}
		tail := s.getOrMakeFlowVector(head.InfluencerName, head.Type, head.HasType, "", true, step)
		newVec := tail.pushViaFlow(head, vec, assign, false)
		accum = newVec.addVector(accum)
	}
	return accum
}

func (s *BranchState) setVector(v *FlowVector, name, flowPath string) {
	if flowPath == "" {
		flowPath = s.flowPath
	}
	s.influenceMap(nil)[varKey{flowPath, name}] = v
}

func (s *BranchState) getVector(flowPath, name string, step *CrawlStep) *FlowVector {
	return s.influenceMap(step)[varKey{flowPath, name}]
}

func (s *BranchState) initVecFromElem(e *Element) {
	m := s.influenceMap(nil)
	parent := GetName(e)
	if _, ok := BuildVartypeFromElem(e); !ok {
		panic(&ScanError{Msg: "VariableType.from_elem() could not recognize the type of " + pyStr(parent)})
	}
	key := varKey{s.flowPath, parent}
	if _, ok := m[key]; ok {
		return
	}
	p := buildPathFromHistory(s.parser, []Statement{{
		InfluencedVar: parent,
		InfluencerVar: parent,
		ElementName:   parent,
		SourceText:    GetElemString(e),
		LineNo:        e.Line,
		FlowPath:      s.flowPath,
		SourcePath:    s.flowPath,
		Comment:       initializationComment,
	}})
	m[key] = vectorFromFlows(p)
}

// filterInputVariables reproduces BranchState.filter_input_variables,
// including its handling of the "filtered" flag across defaults.
func (s *BranchState) filterInputVariables(outputs *vecMap) *vecMap {
	flowPath := s.flowPath
	if outputs.len() == 0 {
		return nil
	}
	out := newVecMap()
	for _, k := range outputs.keys {
		vec := outputs.m[k]
		if k.path != flowPath {
			out.set(k, vec)
			continue
		}
		newMaps := newFlowVector()
		filtered := false
		for _, d := range vec.defaults {
			overrides := vec.maps[d]
			if d.InfluencerFile != flowPath {
				newMaps.set(d, overrides)
				continue
			}
			if overrides == nil {
				if !s.parser.inputVariables.has(varKey{flowPath, d.InfluencerName}) {
					newMaps.set(d, overrides)
					continue
				}
			} else {
				for _, prop := range overrides.keys {
					set := overrides.m[prop]
					if set == nil {
						continue
					}
					for _, ip := range set.items {
						if s.parser.inputVariables.has(varKey{flowPath, ip.InfluencerName}) {
							filtered = true
							continue
						}
						if filtered {
							if !newMaps.hasDefault(d) || newMaps.maps[d] == nil {
								newMaps.set(d, newPropMap())
							}
							pm := newMaps.maps[d]
							if pm.has(prop) {
								pm.m[prop].add(ip)
							} else {
								pm.set(prop, newPathSet(ip))
							}
						}
					}
				}
			}
		}
		if filtered {
			out.set(k, newMaps)
		} else {
			out.set(k, vec)
		}
	}
	return out
}

// buildPathFromHistory makes a path from statements, resolving the first
// influencer and last influenced names.
func buildPathFromHistory(p *Parser, history []Statement) *Path {
	if len(history) == 0 {
		panic(&ScanError{Msg: "Attempted to construct a DataInfluencePath with null history"})
	}
	first, last := history[0], history[len(history)-1]
	if first.InfluencerVar == None || last.InfluencedVar == None {
		panic(&ScanError{Msg: "AttributeError: 'NoneType' object has no attribute 'split'"})
	}
	fr := p.ResolveByName(first.InfluencerVar, "")
	lr := p.ResolveByName(last.InfluencedVar, "")
	return p.in.newPath(history, Path{
		InfluencedName: lr.parent,
		InfluencerName: fr.parent,
		InfluencerFile: first.FlowPath,
		InfluencedFile: last.FlowPath,
		InfluencedProp: lr.member,
		InfluencerProp: fr.member,
		Type:           propagate(fr.typ, lr.typ),
		HasType:        true,
	})
}

func buildFormulaMap(p *Parser) map[varKey]*pathSet {
	raw, order := getRawFormulaMap(p)
	out := map[varKey]*pathSet{}
	for _, name := range order {
		out[varKey{p.flowPath, name}] = resolveInfluencers(name, raw, p)
	}
	return out
}

func getRawFormulaMap(p *Parser) (map[string][]Statement, []string) {
	accum := map[string][]Statement{}
	var order []string
	for _, t := range p.GetAllIndirectTuples() {
		name := GetName(t.elem)
		r := []rune(t.elem.Tag())
		short := ""
		if len(r) > len(nsPrefix) {
			short = string(r[len(nsPrefix):])
		}
		stmt := Statement{
			InfluencedVar: name,
			InfluencerVar: t.variable,
			ElementName:   name,
			Comment:       "Parsed from " + short,
			LineNo:        t.elem.Line,
			SourceText:    GetElemString(t.elem),
			FlowPath:      p.flowPath,
			SourcePath:    p.flowPath,
		}
		if _, ok := accum[name]; !ok {
			order = append(order, name)
		}
		accum[name] = append(accum[name], stmt)
	}
	return accum, order
}

func extendFormulaMapByFlows(start *pathSet, formulaMap map[varKey]*pathSet, addMissing bool) *pathSet {
	if start.len() == 0 {
		panic(&ScanError{Msg: "Cannot extend an empty set"})
	}
	accum := newPathSet()
	for _, f := range start.items {
		if m, ok := formulaMap[varKey{f.InfluencerFile, f.InfluencerName}]; ok {
			for _, x := range m.items {
				accum.add(mustCombine(x, f, false))
			}
		} else if addMissing {
			accum.add(f)
		}
	}
	return accum
}

func resolveInfluencers(name string, raw map[string][]Statement, p *Parser) *pathSet {
	accum := newPathSet()
	var toResolve []*Path
	for _, x := range raw[name] {
		toResolve = append(toResolve, buildPathFromHistory(p, []Statement{x}))
	}
	seenResolvers := map[string]bool{}
	for len(toResolve) > 0 {
		cur := toResolve[len(toResolve)-1]
		toResolve = toResolve[:len(toResolve)-1]
		if _, isFormula := raw[cur.InfluencerName]; isFormula && !seenResolvers[cur.InfluencerName] {
			seenResolvers[cur.InfluencerName] = true
			for _, x := range raw[cur.InfluencerName] {
				toResolve = append(toResolve, mustCombine(buildPathFromHistory(p, []Statement{x}), cur, false))
			}
		} else {
			accum.add(cur)
		}
	}
	deduped := newPathSet()
	for _, x := range accum.items {
		if _, isFormula := raw[x.InfluencerName]; !isFormula {
			deduped.add(x)
		}
	}
	// Upstream keeps at most three flows per influencer, choosing them by
	// set iteration order, which changes from run to run.  Here the first
	// three in resolution order are kept.
	seen := map[string]int{}
	out := newPathSet()
	for _, x := range deduped.items {
		if seen[x.InfluencerName] == maxFormulaDuplicates {
			continue
		}
		seen[x.InfluencerName]++
		out.add(x)
	}
	return out
}

func populateDefaults(s *BranchState, p *Parser) {
	var elems []*Element
	elems = append(elems, p.GetAllVariableElems()...)
	elems = append(elems, p.GetTemplates()...)
	elems = append(elems, p.GetFormulas()...)
	elems = append(elems, p.GetChoices()...)
	elems = append(elems, p.GetConstants()...)
	s.initializeVariablesFromElems(elems)
}
