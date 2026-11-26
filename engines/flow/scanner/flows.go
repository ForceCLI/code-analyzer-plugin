package scanner

// pathSet is a set of paths that iterates in insertion order.  Upstream
// uses Python sets of InfluencePath, whose iteration order changes from
// run to run because string hashes are randomized.
type pathSet struct {
	items []*Path
	idx   map[*Path]bool
}

func newPathSet(paths ...*Path) *pathSet {
	s := &pathSet{idx: map[*Path]bool{}}
	for _, p := range paths {
		s.add(p)
	}
	return s
}

func (s *pathSet) add(p *Path) {
	if !s.idx[p] {
		s.idx[p] = true
		s.items = append(s.items, p)
	}
}

func (s *pathSet) has(p *Path) bool { return s != nil && s.idx[p] }

func (s *pathSet) len() int {
	if s == nil {
		return 0
	}
	return len(s.items)
}

func (s *pathSet) copy() *pathSet {
	if s == nil {
		return nil
	}
	return newPathSet(s.items...)
}

func (s *pathSet) update(o *pathSet) {
	for _, p := range o.items {
		s.add(p)
	}
}

func (s *pathSet) union(o *pathSet) *pathSet {
	out := s.copy()
	out.update(o)
	return out
}

func (s *pathSet) minus(o *pathSet) *pathSet {
	out := newPathSet()
	for _, p := range s.items {
		if !o.has(p) {
			out.add(p)
		}
	}
	return out
}

func (s *pathSet) equal(o *pathSet) bool {
	if s.len() != o.len() {
		return false
	}
	for _, p := range s.items {
		if !o.has(p) {
			return false
		}
	}
	return true
}

// propMap maps property names to path sets; a nil set stands for None.
// A nil *propMap stands for None and an empty one for {}.
type propMap struct {
	keys []string
	m    map[string]*pathSet
}

func newPropMap() *propMap { return &propMap{m: map[string]*pathSet{}} }

func (p *propMap) has(k string) bool {
	if p == nil {
		return false
	}
	_, ok := p.m[k]
	return ok
}

func (p *propMap) set(k string, v *pathSet) {
	if _, ok := p.m[k]; !ok {
		p.keys = append(p.keys, k)
	}
	p.m[k] = v
}

func (p *propMap) copy() *propMap {
	if p == nil {
		return nil
	}
	out := newPropMap()
	for _, k := range p.keys {
		out.set(k, p.m[k].copy())
	}
	return out
}

func (p *propMap) equal(o *propMap) bool {
	if (p == nil) != (o == nil) {
		return false
	}
	if p == nil {
		return true
	}
	if len(p.keys) != len(o.keys) {
		return false
	}
	for _, k := range p.keys {
		ov, ok := o.m[k]
		if !ok {
			return false
		}
		v := p.m[k]
		if (v == nil) != (ov == nil) {
			return false
		}
		if v != nil && !v.equal(ov) {
			return false
		}
	}
	return true
}

// FlowVector holds the flows into a variable: default flows into the
// whole variable, each with overrides for individual properties.
type FlowVector struct {
	defaults []*Path
	maps     map[*Path]*propMap
}

func newFlowVector() *FlowVector { return &FlowVector{maps: map[*Path]*propMap{}} }

func (v *FlowVector) hasDefault(p *Path) bool {
	_, ok := v.maps[p]
	return ok
}

func (v *FlowVector) set(p *Path, m *propMap) {
	if _, ok := v.maps[p]; !ok {
		v.defaults = append(v.defaults, p)
	}
	v.maps[p] = m
}

func (v *FlowVector) copyMaps() *FlowVector {
	out := newFlowVector()
	for _, d := range v.defaults {
		out.set(d, v.maps[d].copy())
	}
	return out
}

// equal compares vectors as Python compares the property map dictionaries.
func (v *FlowVector) equal(o *FlowVector) bool {
	if v == nil || o == nil {
		return v == o
	}
	if len(v.defaults) != len(o.defaults) {
		return false
	}
	for _, d := range v.defaults {
		om, ok := o.maps[d]
		if !ok || !v.maps[d].equal(om) {
			return false
		}
	}
	return true
}

// vectorFromFlows builds a vector whose defaults are the flows.
func vectorFromFlows(flows ...*Path) *FlowVector {
	if len(flows) == 0 {
		panic(&ScanError{Msg: "Called builder with empty default"})
	}
	first := flows[0]
	for _, f := range flows {
		if f.InfluencedName != first.InfluencedName || f.InfluencedProp != first.InfluencedProp || f.InfluencedProp != None {
			panic(&ScanError{Msg: "When creating a FlowVector, all flows need to influence the same variable name and have null influenced_property"})
		}
	}
	v := newFlowVector()
	for _, f := range flows {
		v.set(f, nil)
	}
	return v
}

// getFlowsByProp returns the flows into the member, or every flow when
// member is None.
func (v *FlowVector) getFlowsByProp(member string) *pathSet {
	out := newPathSet()
	if member == None {
		for _, d := range v.defaults {
			pm := v.maps[d]
			if pm == nil {
				continue
			}
			for _, k := range pm.keys {
				if s := pm.m[k]; s != nil {
					for _, f := range s.items {
						out.add(f)
					}
				}
			}
		}
		for _, d := range v.defaults {
			out.add(d)
		}
		return out
	}
	seen := map[*Path]bool{}
	for _, d := range v.defaults {
		pm := v.maps[d]
		if pm == nil || !pm.has(member) {
			continue
		}
		s := pm.m[member]
		if s == nil {
			out.add(restrict(d, member))
			seen[d] = true
			continue
		}
		for _, f := range s.items {
			out.add(f)
			seen[d] = true
		}
	}
	for _, d := range v.defaults {
		if !seen[d] {
			out.add(restrict(d, member))
		}
	}
	return out
}

// setItems iterates a set, raising as Python does when iterating None.
func setItems(s *pathSet) []*Path {
	if s == nil {
		panic(&ScanError{Msg: "TypeError: 'NoneType' object is not iterable"})
	}
	return s.items
}

// addVector returns a vector with the flows of v and o.
func (v *FlowVector) addVector(o *FlowVector) *FlowVector {
	if o == nil {
		return v.copyMaps()
	}
	out := newFlowVector()
	for _, d := range v.defaults {
		if !o.hasDefault(d) {
			out.set(d, v.maps[d].copy())
		}
	}
	for _, d := range o.defaults {
		if v.hasDefault(d) {
			out.set(d, mergeOverride(d, v.maps[d], o.maps[d]))
		}
	}
	for _, d := range o.defaults {
		if !v.hasDefault(d) {
			out.set(d, o.maps[d].copy())
		}
	}
	return out
}

// pushViaFlow pushes the flows of v into influenced through the extension
// path.
func (v *FlowVector) pushViaFlow(ext *Path, influenced *FlowVector, assign, crossFlow bool) *FlowVector {
	if ext.InfluencedProp == None {
		pushed := v.extendByPath(ext, crossFlow)
		if !assign {
			return influenced.addVector(pushed)
		}
		return pushed
	}
	toExtend := v.getFlowsByProp(ext.InfluencerProp)
	if toExtend.len() == 0 {
		return influenced.copyMaps()
	}
	accum := newPathSet()
	for _, f := range toExtend.items {
		accum.add(mustCombine(f, ext, crossFlow))
	}
	return influenced.assignOrAddPropertyFlows(accum, assign)
}

func (v *FlowVector) extendByPath(flow *Path, crossFlow bool) *FlowVector {
	if flow.InfluencedProp != None {
		panic(&ScanError{Msg: "called with flow that has a non-null influencer."})
	}
	out := newFlowVector()
	tgt := flow.InfluencerProp
	if tgt == None {
		for _, d := range v.defaults {
			pushed := mustCombine(d, flow, crossFlow)
			pm := v.maps[d]
			if pm == nil {
				out.set(pushed, nil)
				continue
			}
			npm := newPropMap()
			out.set(pushed, npm)
			for _, prop := range pm.keys {
				s := pm.m[prop]
				if s != nil && s.len() > 0 {
					ns := newPathSet()
					restricted := restrict(flow, prop)
					for _, override := range s.items {
						ns.add(mustCombine(override, restricted, crossFlow))
					}
					npm.set(prop, ns)
				}
			}
		}
		return out
	}
	for _, d := range v.defaults {
		pm := v.maps[d]
		if pm == nil || !pm.has(tgt) {
			pushed := mustCombine(restrict(d, tgt), flow, crossFlow)
			assertf(!out.hasDefault(pushed), "pushed default already present")
			out.set(pushed, nil)
			continue
		}
		for _, x := range setItems(pm.m[tgt]) {
			pushed := mustCombine(x, flow, crossFlow)
			assertf(!out.hasDefault(pushed), "pushed default already present")
			out.set(pushed, nil)
		}
	}
	return out
}

func (v *FlowVector) assignOrAddPropertyFlows(flows *pathSet, assign bool) *FlowVector {
	if flows.len() == 0 {
		return v
	}
	out := v.copyMaps()
	for _, flow := range flows.items {
		prop := flow.InfluencedProp
		if prop == None {
			panic(&ScanError{Msg: "Received flow with null influencer."})
		}
		for _, d := range v.defaults {
			orig := v.maps[d]
			switch {
			case orig == nil || !orig.has(prop):
				safeAdd(out, d, flow, assign)
			case assign:
				out.maps[d].set(prop, newPathSet(flow))
			default:
				s := out.maps[d].m[prop]
				if s == nil {
					panic(&ScanError{Msg: "AttributeError: 'NoneType' object has no attribute 'update'"})
				}
				s.add(flow)
			}
		}
	}
	return out
}

// mergeOverride combines the property maps of one default.
func mergeOverride(d *Path, first, second *propMap) *propMap {
	if first == nil && second == nil {
		return nil
	}
	var keys []string
	seen := map[string]bool{}
	for _, pm := range []*propMap{first, second} {
		if pm == nil || len(pm.keys) == 0 {
			continue
		}
		for _, k := range pm.keys {
			if k != None && !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	out := newPropMap()
	for _, k := range keys {
		induced := newPathSet(restrict(d, k))
		var v1, v2 *pathSet
		if first != nil && len(first.keys) > 0 {
			v1 = first.m[k]
		}
		if second != nil && len(second.keys) > 0 {
			v2 = second.m[k]
		}
		if v1 == nil {
			v1 = induced
		}
		if v2 == nil {
			v2 = induced
		}
		out.set(k, v1.union(v2))
	}
	return out
}

func safeAdd(maps *FlowVector, d *Path, flow *Path, assign bool) {
	prop := flow.InfluencedProp
	var toAdd *pathSet
	if assign {
		toAdd = newPathSet(flow)
	} else {
		toAdd = newPathSet(flow, restrict(d, prop))
	}
	pm := maps.maps[d]
	switch {
	case pm == nil:
		pm = newPropMap()
		pm.set(prop, toAdd)
		maps.maps[d] = pm
	case !pm.has(prop) || pm.m[prop] == nil:
		pm.set(prop, toAdd)
	default:
		pm.m[prop].add(flow)
	}
}
