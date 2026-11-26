package scanner

// initResult holds what wire.initialize finds on an element.
type initResult struct {
	autoStore         OptBool
	outputReference   []*Element
	outputParameters  []*Element
	outputAssignments []*Element
}

func initialize(s *BranchState, e *Element, name string) initResult {
	tag := GetTag(e)
	auto := IsAutoStore(e)
	res := initResult{
		autoStore:         auto,
		outputReference:   GetByTag(e, "outputReference"),
		outputParameters:  GetByTag(e, "outputParameters"),
		outputAssignments: GetByTag(e, "outputAssignments"),
	}
	if auto == BoolTrue {
		s.getOrMakeVector(name, "", true, nil)
	} else if !contains([]string{"start", "startElementReference", "subflows", "decisions", "assignments"}, tag) {
		s.getOrMakeVector(name, "", true, nil)
	}
	return res
}

// wire adds the data flows of an element to the state.
func wire(s *BranchState, e *Element) {
	if e == nil {
		return
	}
	tag := GetTag(e)
	name := GetName(e)
	stored := initialize(s, e, name)
	switch tag {
	case "actionCalls":
		if stored.autoStore != BoolTrue {
			wireApexPluginCalls(s, e, name, stored)
		}
	case "apexPluginCalls":
		wireApexPluginCalls(s, e, name, stored)
	case "assignments":
		wireAssignment(s, e, name)
	case "collectionProcessors":
		wireCollectionProcessor(s, e, name)
	case "loops":
		wireLoop(s, e, name)
	case "orchestratedStages":
		for _, step := range GetByTag(e, "stageSteps") {
			if n := GetName(step); n != None {
				s.getOrMakeVector(n+".Outputs", "", true, nil)
			}
		}
	case "recordCreates":
		if influenced := GetTextOfTag(e, "assignRecordIdToReference"); influenced != None {
			wireAndStore(s, name, influenced, name, e, "id from record Create")
		}
	case "recordLookups":
		wireRecordLookups(s, e, name, stored)
	case "screens":
		wireScreens(s, e, name)
	case "transforms":
		wireTransforms(s, e, name)
	case "waits":
		wireWaits(s, e)
	}
}

func wireWaits(s *BranchState, e *Element) {
	for _, event := range GetByTag(e, "waitEvents") {
		eventName := GetName(event)
		if eventName == None {
			continue
		}
		params := GetByTag(event, "outputParameters")
		s.getOrMakeVector(eventName, "", true, nil)
		for _, param := range params {
			influenced := GetTextOfTag(param, "assignToReference")
			influencer := GetTextOfTag(param, "name")
			if influencer != None && influenced != None {
				wireAndStore(s, eventName+"."+influencer, influenced, eventName, event, "event fired by wait element")
			}
		}
	}
}

func wireAssignment(s *BranchState, e *Element, name string) {
	res := GetAssignmentStatementDicts(e)
	if res == nil {
		logError("flow_scanner.wire", "Could not obtain any assignments from element %s in flow %s", pyStr(name), s.flowPath)
		return
	}
	for _, entry := range res {
		stmt := entry.stmt
		stmt.FlowPath = s.flowPath
		stmt.SourcePath = s.flowPath
		s.propagateFlows(stmt, entry.operator == "Assign", true)
		logDebug("flow_scanner.wire", "Propagated flow for %s", pyStr(name))
	}
}

func wireTransforms(s *BranchState, e *Element, name string) {
	res, ok := GetTransformInfluencers(e)
	if !ok {
		return
	}
	// Upstream de-duplicates through a set and wires in set order, so when
	// two influencers assign one output the one wired last varies from run
	// to run.  Here they are wired in the order the transform lists them.
	type pair struct{ output, influencer string }
	var seen []pair
	for _, r := range res {
		for _, inf := range r.influencers {
			p := pair{r.outputField, inf}
			found := false
			for _, x := range seen {
				if x == p {
					found = true
					break
				}
			}
			if !found {
				seen = append(seen, p)
			}
		}
	}
	for _, p := range seen {
		label := name
		if p.output != None {
			label = pyStr(name) + "." + p.output
		}
		wireAndStore(s, p.influencer, label, name, e, "influence via transform element")
	}
}

func wireRecordLookups(s *BranchState, e *Element, name string, stored initResult) {
	for _, a := range stored.outputAssignments {
		influenced := GetTextOfTag(a, "assignToReference")
		field := GetTextOfTag(a, "field")
		if field != None && influenced != None {
			wireAndStore(s, pyStr(name)+"."+field, influenced, name, e, "output of record Lookup")
		}
	}
	if outRef := GetTextOfTag(e, "outputReference"); outRef != None {
		wireAndStore(s, outRef, name, name, e, "output of record Lookup")
	}
}

func wireApexPluginCalls(s *BranchState, e *Element, name string, stored initResult) {
	for _, out := range stored.outputParameters {
		influenced := GetTextOfTag(out, "assignToReference")
		field := GetTextOfTag(out, "name")
		if field != None && influenced != None {
			wireAndStore(s, pyStr(name)+"."+field, influenced, name, e, "action output value")
		}
	}
}

func wireLoop(s *BranchState, e *Element, name string) {
	refs := GetByTag(e, "collectionReference")
	if len(refs) != 1 {
		logWarning("flow_scanner.wire", "Found Loop without a collection reference in %s", pyStr(name))
		return
	}
	wireAndStore(s, textOf(refs[0]), name, name, e, "assign to loop variable")
}

func wireCollectionProcessor(s *BranchState, e *Element, name string) {
	sub := GetByTag(e, "elementSubtype")
	if len(sub) != 1 || sub[0].Text != "FilterCollectionProcessor" {
		return
	}
	collection := GetByTag(e, "collectionReference")[0]
	wireAndStore(s, textOf(collection), name, name, collection, "collection filter")
}

func wireScreens(s *BranchState, e *Element, name string) {
	p := s.parser
	var stored []string
	for _, action := range GetByTag(e, "actions") {
		actionName := GetName(action)
		assertf(actionName != None, "screen action without a name")
		fixed := actionName + ".Results"
		if !contains(stored, fixed) {
			s.getOrMakeVector(fixed, "", true, nil)
			stored = append(stored, fixed)
		}
	}
	for _, fld := range e.FindAllDescendants("fields") {
		fldType := GetTextOfTag(fld, "fieldType")
		fldName := GetTextOfTag(fld, "name")
		if fldType == None {
			continue
		}
		if fldType == "ObjectProvided" {
			if ref := GetTextOfTag(fld, "objectFieldReference"); ref != None {
				r := p.ResolveByName(ref, "")
				wireAndStore(s, pyStr(name)+"."+pyStr(r.member), ref, name, e, "assignment to object from screen")
			}
		}
		if fldName == None {
			continue
		}
		params := GetByTag(fld, "outputParameters")
		if len(params) > 0 {
			param := params[0]
			assignTo := GetTextOfTag(param, "assignToReference")
			influencerField := GetTextOfTag(param, "name")
			if assignTo != None && influencerField != None {
				if !contains(stored, fldName) {
					s.getOrMakeVector(fldName, "", true, nil)
					stored = append(stored, fldName)
				}
				wireAndStore(s, fldName+"."+influencerField, assignTo, fldName, fld, "output form screen field")
			}
		}
	}
}

func wireAndStore(s *BranchState, influencer, influenced, elName string, e *Element, comment string) {
	s.propagateFlows(Statement{
		InfluencedVar: influenced,
		InfluencerVar: influencer,
		ElementName:   elName,
		SourceText:    GetElemString(e),
		LineNo:        e.Line,
		Comment:       comment,
		FlowPath:      s.flowPath,
		SourcePath:    s.flowPath,
	}, true, true)
}
