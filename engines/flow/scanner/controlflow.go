package scanner

import "sort"

const maxVisitsPerSegment = 20

// elTuple is an (element name, element tag) pair.
type elTuple struct {
	name string
	tag  string
}

// Segment is a run of elements entered at its label and left through its
// jumps.
type Segment struct {
	Label             string
	Traversed         []elTuple
	Subflows          []int
	Jumps             []Jump
	IsTerminal        bool
	IsMultipleInbound bool
	// seenTokens maps a previous label to the tokens seen from it.  It is
	// mutable state of the otherwise frozen upstream dataclass.
	seenTokens map[string][]string
}

func tokenKey(t [][2]string) string {
	if t == nil {
		return "\x00N"
	}
	v := BranchVisitor{Token: t}
	return v.Key()
}

func (s *Segment) accept(v *BranchVisitor) []*BranchVisitor {
	if len(s.Jumps) == 0 {
		return nil
	}
	prev := v.PreviousLabel
	tk := tokenKey(v.Token)
	if seen, ok := s.seenTokens[prev]; ok && contains(seen, tk) {
		return nil
	}
	count, cycle := findCycles(s.Label, v.History)
	if count > 1 || (count == 1 && len(cycle) == 1) {
		return nil
	}
	s.seenTokens[prev] = append(s.seenTokens[prev], tk)
	return s.sendOutbound(v)
}

func (s *Segment) sendOutbound(v *BranchVisitor) []*BranchVisitor {
	var out []*BranchVisitor
	loopContext := append([]LoopEntry(nil), v.LoopContext...)
	history := append(append([]string(nil), v.History...), s.Label)
	for _, j := range s.Jumps {
		if j.IsLoop {
			loopContext = append(append([]LoopEntry(nil), loopContext...), LoopEntry{j.SrcName, ConnLoop})
		}
		if j.IsFault {
			loopContext = append(append([]LoopEntry(nil), loopContext...), LoopEntry{j.SrcName, ConnException})
		}
		if j.IsNoMoreValues {
			z := rightFind(loopContext, ConnLoop)
			if z == -1 {
				logCritical("flow_scanner.control_flow", "Found a loop exit without loop entrance")
				continue
			}
			loopContext = append([]LoopEntry(nil), loopContext[:z]...)
		}
		next := &BranchVisitor{
			CurrentLabel:  j.Target,
			PreviousLabel: s.Label,
			LoopContext:   loopContext,
			History:       history,
			Token:         v.Token,
		}
		if s.IsMultipleInbound {
			toAdd := [2]string{v.PreviousLabel, v.CurrentLabel}
			if v.Token == nil {
				next.Token = [][2]string{toAdd}
			} else if !containsPair(v.Token, toAdd) {
				next.Token = append([][2]string{toAdd}, v.Token...)
			}
		}
		out = append(out, next)
	}
	return out
}

func containsPair(list [][2]string, p [2]string) bool {
	for _, x := range list {
		if x == p {
			return true
		}
	}
	return false
}

// buildSegment builds the segment that starts at startElem.
func buildSegment(p *Parser, startElem *Element) (seg *Segment) {
	inbound := p.GetTraversableInbound()
	label := GetName(startElem)
	in, ok := inbound[label]
	if !ok {
		panic(&ScanError{Msg: "KeyError: " + pyStr(label)})
	}
	isMultiple := len(in) > 1
	defer func() {
		if r := recover(); r != nil {
			logCritical("flow_scanner.control_flow", "Could not crawl flow %s %v", p.flowPath, r)
			panic(&InvalidFlowError{Msg: "Could not crawl flow", FlowPath: p.flowPath})
		}
	}()
	elem := startElem
	name := GetName(elem)
	tag := GetTag(elem)
	traversed := []elTuple{{name, tag}}
	var subflows []int
	index := 0
	for {
		jumps, terminal := getJumpsAndTerminal(name, tag, elem)
		if IsSubflow(elem) {
			subflows = []int{index}
		}
		if len(jumps) == 1 && tag != "loops" && !terminal {
			next := p.GetByName(jumps[0].Target)
			nextName := GetName(next)
			nextInbound := inbound[nextName]
			if len(nextInbound) == 1 {
				elem = next
				name = nextName
				tag = GetTag(elem)
				for _, t := range traversed {
					assertf(t != elTuple{name, tag}, "element traversed twice")
				}
				traversed = append(traversed, elTuple{name, tag})
				index++
				continue
			}
		}
		return &Segment{Label: label, Subflows: subflows, Traversed: traversed, Jumps: jumps,
			IsMultipleInbound: isMultiple, IsTerminal: terminal, seenTokens: map[string][]string{}}
	}
}

func getJumpsAndTerminal(name, tag string, elem *Element) ([]Jump, bool) {
	var jumps []Jump
	conns := GetConnTargetMap(elem)
	if len(conns) == 0 {
		return jumps, true
	}
	if IsLoop(elem) {
		noMoreSeen := false
		for _, c := range conns {
			isNoMore := GetTag(c.conn) == "noMoreValuesConnector"
			if isNoMore {
				noMoreSeen = true
			}
			jumps = append(jumps, Jump{SrcName: name, Target: c.target, IsGoto: c.connType == ConnGoto,
				IsLoop: !isNoMore, IsNoMoreValues: isNoMore})
		}
		sort.SliceStable(jumps, func(i, j int) bool { return jumps[i].Priority() < jumps[j].Priority() })
		return jumps, !noMoreSeen
	}
	for _, c := range conns {
		jumps = append(jumps, Jump{SrcName: name, IsGoto: c.connType == ConnGoto, Target: c.target,
			IsFault: c.connType == ConnException})
	}
	sort.SliceStable(jumps, func(i, j int) bool { return jumps[i].Priority() < jumps[j].Priority() })
	terminal := false
	if tag == "decisions" {
		terminal = true
		for _, c := range conns {
			if GetTag(c.conn) == "defaultConnector" {
				terminal = false
				break
			}
		}
	} else if len(conns) == 1 && conns[0].connType == ConnException {
		terminal = true
	}
	return jumps, terminal
}

// ControlFlowGraph maps segment labels to segments.
type ControlFlowGraph struct {
	StartLabel string
	// Inbound maps a segment label to the jumps that reach it.
	Inbound map[string][]Jump
	// segmentOrder keeps the insertion order of SegmentMap.
	segmentOrder []string
	SegmentMap   map[string]*Segment
}

func (c *ControlFlowGraph) segments() []*Segment {
	out := make([]*Segment, len(c.segmentOrder))
	for i, l := range c.segmentOrder {
		out[i] = c.SegmentMap[l]
	}
	return out
}

func cfgFromParser(p *Parser) *ControlFlowGraph {
	start := p.GetStartElem()
	cfg := &ControlFlowGraph{StartLabel: GetName(start), Inbound: map[string][]Jump{}, SegmentMap: map[string]*Segment{}}
	var visitedLabels []string
	toVisit := []*Element{start}
	inToVisit := func(e *Element) bool {
		for _, x := range toVisit {
			if x == e {
				return true
			}
		}
		return false
	}
	for len(toVisit) > 0 {
		cur := toVisit[0]
		toVisit = toVisit[1:]
		seg := buildSegment(p, cur)
		if _, ok := cfg.SegmentMap[seg.Label]; !ok {
			cfg.segmentOrder = append(cfg.segmentOrder, seg.Label)
		}
		cfg.SegmentMap[seg.Label] = seg
		if !contains(visitedLabels, seg.Label) {
			visitedLabels = append(visitedLabels, seg.Label)
		}
		for _, j := range seg.Jumps {
			tgtElem := p.GetByName(j.Target)
			if tgtElem == nil {
				continue
			}
			if !contains(visitedLabels, j.Target) && !inToVisit(tgtElem) {
				toVisit = append(toVisit, tgtElem)
				cfg.Inbound[j.Target] = []Jump{j}
			} else {
				if _, ok := cfg.Inbound[j.Target]; !ok {
					panic(&ScanError{Msg: "KeyError: " + j.Target})
				}
				cfg.Inbound[j.Target] = append(cfg.Inbound[j.Target], j)
			}
		}
	}
	return cfg
}

// crawlIter walks the graph depth first and calls yield for each visit.
func crawlIter(cfg *ControlFlowGraph, yield func(*BranchVisitor, *Segment)) {
	visitor := &BranchVisitor{CurrentLabel: cfg.StartLabel, PreviousLabel: None}
	var worklist []*BranchVisitor
	visitorCounts := map[string]int{}
	visitedJumps := map[[2]string]bool{}
	for len(worklist) > 0 || visitor != nil {
		if visitor == nil && len(worklist) > 0 {
			pick := 0
			for i, x := range worklist {
				if !visitedJumps[[2]string{x.PreviousLabel, x.CurrentLabel}] {
					pick = i
					break
				}
			}
			visitor = worklist[pick]
			worklist = append(worklist[:pick:pick], worklist[pick+1:]...)
		}
		cur := visitor.CurrentLabel
		visitedJumps[[2]string{visitor.PreviousLabel, cur}] = true
		seg, ok := cfg.SegmentMap[cur]
		if !ok {
			visitor = nil
			continue
		}
		visitorCounts[cur]++
		if visitorCounts[cur] > maxVisitsPerSegment {
			logInfo("flow_scanner.control_flow", "Attempting to visit %s %d times, stopping this visitor.", cur, visitorCounts[cur])
			visitor = nil
			continue
		}
		yield(visitor, seg)
		next := seg.accept(visitor)
		if len(next) == 0 {
			visitor = nil
			continue
		}
		visitor = next[0]
		for _, nv := range next[1:] {
			found := false
			for _, w := range worklist {
				if w.Key() == nv.Key() {
					found = true
					break
				}
			}
			if !found {
				worklist = append(worklist, nv)
			}
		}
	}
}

func getCrawlData(cfg *ControlFlowGraph) ([]*CrawlStep, []*CrawlStep, map[string][]*CrawlStep) {
	var steps, terminal []*CrawlStep
	el2cs := map[string][]*CrawlStep{}
	step := 0
	crawlIter(cfg, func(v *BranchVisitor, seg *Segment) {
		if seg.IsTerminal {
			last := seg.Traversed[len(seg.Traversed)-1]
			terminal = append(terminal, &CrawlStep{Step: step + len(seg.Traversed) - 1, Visitor: v,
				ElementName: last.name, ElementTag: last.tag, LocalIndex: len(seg.Traversed) - 1})
		}
		for i, t := range seg.Traversed {
			cs := &CrawlStep{Step: step, Visitor: v, ElementName: t.name, ElementTag: t.tag, LocalIndex: i}
			steps = append(steps, cs)
			el2cs[t.name] = append(el2cs[t.name], cs)
			step++
		}
	})
	return steps, terminal, el2cs
}

// subflowParent is a (subflow element, flow path) pair of the call stack.
type subflowParent struct {
	elem *Element
	path string
}

// Crawler holds the crawl schedule of a flow.
type Crawler struct {
	currentStep    int
	totalSteps     int
	cfg            *ControlFlowGraph
	crawlSchedule  []*CrawlStep
	terminalSteps  []*CrawlStep
	historyMaps    map[string]*CrawlStep
	subflowParents []subflowParent
	flowPath       string
	el2cs          map[string][]*CrawlStep
	crawlableElems []elTuple
	hasCrawlable   bool
}

func crawlerFromParser(p *Parser) *Crawler {
	cfg := cfgFromParser(p)
	schedule, terminal, el2cs := getCrawlData(cfg)
	return &Crawler{
		totalSteps:    len(schedule),
		cfg:           cfg,
		crawlSchedule: schedule,
		terminalSteps: terminal,
		historyMaps:   map[string]*CrawlStep{},
		flowPath:      p.flowPath,
		el2cs:         el2cs,
	}
}

// CrawlSchedule returns the steps in execution order.
func (c *Crawler) CrawlSchedule() []*CrawlStep { return c.crawlSchedule }

// CFG returns the control flow graph.
func (c *Crawler) CFG() *ControlFlowGraph { return c.cfg }

func (c *Crawler) loadCrawlStep() *CrawlStep {
	if c.currentStep >= c.totalSteps {
		return nil
	}
	cs := c.crawlSchedule[c.currentStep]
	c.historyMaps[historyKey(cs.Visitor.History)] = cs
	c.currentStep++
	return cs
}

func historyKey(h []string) string {
	v := BranchVisitor{History: h}
	return v.Key()
}

// getLastAncestor always returns nil: upstream's loop condition
// "while res is not None" is false before the first iteration.
func (c *Crawler) getLastAncestor(*CrawlStep) *CrawlStep {
	return nil
}

func (c *Crawler) crawlableElemTuples() []elTuple {
	if !c.hasCrawlable {
		var accum []elTuple
		for _, seg := range c.cfg.segments() {
			accum = append(accum, seg.Traversed...)
		}
		c.crawlableElems = accum
		c.hasCrawlable = true
	}
	return c.crawlableElems
}

// getCallChain returns the chain of (element, path) pairs from a source
// element, possibly in an ancestor flow, to a sink element in the current
// flow, or nil.
func (c *Crawler) getCallChain(sourceEl *Element, sourcePath string, sinkEl *Element, sourceParser *Parser) []subflowParent {
	sourceTag := GetTag(sourceEl)
	sourceName := GetName(sourceEl)
	sinkName := GetName(sinkEl)
	var influenced []string
	if contains(startElems, sourceTag) {
		for _, t := range c.crawlableElemTuples() {
			influenced = append(influenced, t.name)
		}
	} else {
		influenced = sourceParser.GetTraversableDescendantsOfElem(sourceName)
	}
	if len(influenced) == 0 {
		return nil
	}
	if sourcePath == c.flowPath {
		if !contains(influenced, sinkName) {
			return nil
		}
		if sinkName == sourceName {
			return []subflowParent{{sourceEl, sourcePath}}
		}
		return []subflowParent{{sourceEl, sourcePath}, {sinkEl, sourcePath}}
	}
	if len(c.subflowParents) == 0 {
		return nil
	}
	reversed := make([]subflowParent, len(c.subflowParents))
	for i, x := range c.subflowParents {
		reversed[len(reversed)-1-i] = x
	}
	last := -1
	for i, e := range reversed {
		if e.path == sourcePath && contains(influenced, GetName(e.elem)) {
			last = i
		}
	}
	if last == -1 {
		return nil
	}
	out := append([]subflowParent(nil), reversed[last:]...)
	return append(out, subflowParent{sinkEl, c.flowPath})
}

// rightFind returns the index of the entrance of the innermost loop in a
// loop context, or -1.
func rightFind(items []LoopEntry, val ConnType) int {
	n := len(items)
	if n == 0 {
		return -1
	}
	best := -1
	elName := None
	for index := 0; index < n; index++ {
		x := items[n-1-index]
		if elName == None {
			if x.Type == val {
				elName = x.Name
				best = index
			}
		} else if x.Name == elName && x.Type == val {
			best = index
		}
	}
	if best >= 0 {
		return n - 1 - best
	}
	return -1
}
